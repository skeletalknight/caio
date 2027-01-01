package host

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/skeletalknight/caio/internal/codex"
	"github.com/skeletalknight/caio/internal/model"
)

// Hit is a conversation that contains what was searched for.
type Hit struct {
	CLI  model.CLI `json:"cli"`
	ID   string    `json:"id"`
	Text string    `json:"text"` // the words around the match
}

// errReplaced ends a search whose result nobody waits for any more.
var errReplaced = errors.New("replaced by a newer search")

// Search finds the conversations in which one message contains all words of the query.
//
// It reads the transcripts instead of keeping a full-text index: a disk reads gigabytes in seconds, the result is never
// stale, and Chinese needs no word splitting, at which the usual indexes fail.
func (h *Host) Search(query string) ([]Hit, error) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	h.mu.Lock()
	if h.stopSearch != nil {
		h.stopSearch(errReplaced)
	}
	h.stopSearch = cancel
	var sessions []model.Session
	for _, list := range h.history {
		sessions = append(sessions, list...)
	}
	h.mu.Unlock()

	// Recent conversations are the more likely ones, and also mostly in memory already.
	slices.SortFunc(sessions, func(a, b model.Session) int { return b.Updated.Compare(a.Updated) })
	sources := map[model.CLI]records{}
	for _, cli := range model.CLIs {
		sources[cli] = recordsOf(cli)
	}
	// Only lines with the rarest word are decoded. The longest one is a good guess.
	probe := finder(slices.MaxFunc(words, func(a, b string) int { return len(a) - len(b) }))

	jobs := make(chan model.Session)
	hits := make([]Hit, 0)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range max(2, runtime.NumCPU()-2) {
		wg.Go(func() {
			for s := range jobs {
				if text, ok := find(ctx, sources[s.CLI], s.ID, probe, words); ok {
					mu.Lock()
					hits = append(hits, Hit{s.CLI, s.ID, text})
					mu.Unlock()
				}
			}
		})
	}
	for _, s := range sessions {
		if ctx.Err() != nil {
			break
		}
		jobs <- s
	}
	close(jobs)
	wg.Wait()
	return hits, context.Cause(ctx)
}

// find returns the surroundings of the first message of a conversation that contains all words.
func find(ctx context.Context, r records, id string, probe func([]byte) bool, words []string) (found string, ok bool) {
	if r.paths[id] == "" {
		return "", false
	}
	parts, _ := r.parts(id)
	for _, p := range parts {
		if p.ID != id {
			continue // what a fork has in common with its origin is found there
		}
		_ = model.EachLine(p.Path, func(line []byte) bool {
			if ctx.Err() != nil {
				return false
			}
			if !probe(line) {
				return true
			}
			if p.Before > 0 && codex.Ordinal(line) >= p.Before {
				return false
			}
			var t model.Transcript
			r.read(line, &t)
			for _, turn := range t.Turns {
				if found, ok = excerpt(turn.Text, words); ok {
					return false
				}
			}
			return true
		})
		if ok || ctx.Err() != nil {
			break
		}
	}
	return found, ok
}

// finder looks for a word in raw bytes without regard to case. Folding the case of gigabytes would take longer than
// reading them, so it goes from one occurrence of the word's rarest letter to the next.
func finder(word string) func([]byte) bool {
	// Transcripts are JSON, in which these two characters are escaped.
	w := []byte(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(word))
	const rare = "qzjxkvbywgpfmucdlhrsnioate"
	at := -1
	for i, b := range w {
		if b >= 'a' && b <= 'z' && (at < 0 || strings.IndexByte(rare, b) < strings.IndexByte(rare, w[at])) {
			at = i
		}
	}
	if at < 0 {
		upper := []byte(strings.ToUpper(string(w)))
		return func(line []byte) bool { return bytes.Contains(line, w) || bytes.Contains(line, upper) }
	}
	return func(line []byte) bool {
		for _, letter := range []byte{w[at], w[at] - 'a' + 'A'} {
			for from := at; from < len(line); from++ {
				i := bytes.IndexByte(line[from:], letter)
				if i < 0 {
					break
				}
				from += i
				if end := from - at + len(w); end <= len(line) && bytes.EqualFold(line[from-at:end], w) {
					return true
				}
			}
		}
		return false
	}
}

// excerpt returns the surroundings of the first word if the text contains all words.
func excerpt(text string, words []string) (string, bool) {
	low := strings.ToLower(text)
	for _, w := range words {
		if !strings.Contains(low, w) {
			return "", false
		}
	}
	at := strings.Index(low, words[0])
	// Lower case can have another length in rare scripts, so the position is only a hint for the original text.
	at = min(at, len(text))
	before, after := []rune(strings.ToValidUTF8(text[:at], "")), []rune(strings.ToValidUTF8(text[at:], ""))
	out := ""
	if len(before) > 24 {
		before, out = before[len(before)-24:], "…"
	}
	return out + model.Line(string(before)+string(after[:min(len(after), 200)]), 160), true
}
