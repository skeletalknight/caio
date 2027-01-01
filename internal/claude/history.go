package claude

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skeletalknight/caio/internal/model"
)

const (
	headBytes = 64 << 10
	tailBytes = 256 << 10
	// cacheVersion changes whenever entry changes meaning, so an old cache is dropped instead of misread.
	cacheVersion = 6
)

// entry is what caio remembers about one transcript file.
type entry struct {
	Size    int64     `json:"size"`  // bytes already read, always ending at a line break
	MTime   time.Time `json:"mtime"` // of the file when it was read
	Custom  string    `json:"custom,omitempty"`
	Auto    string    `json:"auto,omitempty"`
	First   string    `json:"first,omitempty"`
	Last    string    `json:"last,omitempty"`
	Dir     string    `json:"dir,omitempty"`
	Updated time.Time `json:"updated"`
	Script  bool      `json:"script,omitempty"` // started by "claude -p" or an SDK, not by a person
	Next    string    `json:"next,omitempty"`   // the conversation that goes on instead, after a move to the background
	Said    bool      `json:"said,omitempty"`   // it has messages; without one Claude Code cannot open it again
}

// Index lists transcripts and keeps what it learned, so that a refresh costs one stat per file.
// Claude Code has no index of its own, and its transcripts add up to gigabytes.
type Index struct {
	Cache string // file that keeps the index between runs; empty to disable

	mu      sync.Mutex
	loaded  bool
	entries map[string]entry
	moved   map[string]string
}

// Moved maps ids that History leaves out to those under which it lists the same conversation. After a move to the
// background the new one takes over with the first message. Until then it has no transcript, or one without content.
func (x *Index) Moved() map[string]string {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.moved
}

// Current returns the id under which a conversation is listed now.
func (x *Index) Current(id string) string {
	moved := x.Moved()
	for range moved { // it can move several times
		next, ok := moved[id]
		if !ok {
			break
		}
		id = next
	}
	return id
}

type cacheFile struct {
	Version int              `json:"version"`
	Entries map[string]entry `json:"entries"`
}

// History lists the conversations of a person with Claude Code on this machine, newest first.
func (x *Index) History() ([]model.Session, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if !x.loaded {
		x.load()
	}
	files, err := filepath.Glob(filepath.Join(Home(), "projects", "*", "*.jsonl"))
	if err != nil {
		return nil, err
	}
	type job struct {
		path string
		info os.FileInfo
	}
	var jobs []job
	next := make(map[string]entry, len(files))
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		old, ok := x.entries[path]
		if ok && old.MTime.Equal(info.ModTime()) {
			next[path] = old
			continue
		}
		jobs = append(jobs, job{path, info})
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	slots := make(chan struct{}, 8)
	for _, j := range jobs {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			e, err := read(j.path, j.info, x.entries[j.path])
			if err != nil {
				return
			}
			mu.Lock()
			next[j.path] = e
			mu.Unlock()
		})
	}
	wg.Wait()
	changed := len(jobs) > 0 || len(next) != len(x.entries)
	x.entries = next
	if changed {
		x.save()
	}
	said := make(map[string]bool, len(next))
	for path, e := range next {
		said[id(path)] = said[id(path)] || e.Said
	}
	x.moved = map[string]string{}
	before := map[string]entry{}
	for path, e := range next {
		if said[e.Next] {
			x.moved[id(path)], before[e.Next] = e.Next, e
		} else if e.Next != "" && e.Said {
			x.moved[e.Next] = id(path)
		}
	}
	out := make([]model.Session, 0, len(next))
	for path, e := range next {
		// The name the user has given goes along.
		custom := cmp.Or(e.Custom, before[id(path)].Custom)
		title := cmp.Or(custom, e.Auto, e.First, e.Last)
		if title == "" || e.Script || !e.Said || said[e.Next] {
			continue
		}
		out = append(out, model.Session{CLI: model.Claude, ID: id(path), Title: title, Named: custom != "",
			Dir: e.Dir, Prompt: cmp.Or(e.Last, e.First), Updated: e.Updated, State: model.Off})
	}
	slices.SortFunc(out, func(a, b model.Session) int { return b.Updated.Compare(a.Updated) })
	return out, nil
}

func id(path string) string { return strings.TrimSuffix(filepath.Base(path), ".jsonl") }

func (x *Index) load() {
	x.loaded = true
	raw, err := os.ReadFile(x.Cache)
	if err != nil {
		return
	}
	var c cacheFile
	if json.Unmarshal(raw, &c) == nil && c.Version == cacheVersion {
		x.entries = c.Entries
	}
}

func (x *Index) save() {
	if x.Cache == "" {
		return
	}
	raw, err := json.Marshal(cacheFile{cacheVersion, x.entries})
	if err != nil {
		return
	}
	// Several caio processes may refresh at once; the rename keeps readers from seeing half a file.
	_ = os.MkdirAll(filepath.Dir(x.Cache), 0o700)
	tmp, err := os.CreateTemp(filepath.Dir(x.Cache), "claude-*.tmp")
	if err != nil {
		return
	}
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), x.Cache) != nil {
		_ = os.Remove(tmp.Name())
	}
}

// read learns about a transcript from what was appended since the last visit, or from its two ends on the first visit.
// Claude repeats the title and last prompt records throughout the file, so the end is enough to find them.
func read(path string, info os.FileInfo, old entry) (entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return entry{}, err
	}
	defer f.Close()
	size := info.Size()
	e := old
	project := filepath.Base(filepath.Dir(path))
	if old.Size == 0 || size < old.Size || size-old.Size > 32<<20 {
		e = entry{}
		head := make([]byte, min(size, headBytes))
		if _, err := io.ReadFull(f, head); err != nil {
			return entry{}, err
		}
		if size > headBytes {
			e.scan(head[:bytes.LastIndexByte(head, '\n')+1], project)
			from := max(headBytes, size-tailBytes)
			tail := make([]byte, size-from)
			if _, err := f.ReadAt(tail, from); err != nil {
				return entry{}, err
			}
			if i := bytes.IndexByte(tail, '\n'); i >= 0 {
				e.scan(tail[i+1:], project)
			}
			if e.Dir == "" {
				e.Dir = findDir(path, project)
			}
		} else {
			e.scan(head, project)
		}
	} else if size > old.Size {
		more := make([]byte, size-old.Size)
		if _, err := f.ReadAt(more, old.Size); err != nil {
			return entry{}, err
		}
		end := bytes.LastIndexByte(more, '\n') + 1
		e.scan(more[:end], project)
		size = old.Size + int64(end)
	}
	e.Size, e.MTime = size, info.ModTime()
	e.Said = e.Said || size > headBytes // only a part of it has been read
	if e.Updated.IsZero() {
		e.Updated = info.ModTime()
	}
	return e, nil
}

var stamp = []byte(`"timestamp":"`)

// scan reads complete lines. Most of a transcript is tool output, so a line is decoded only if it can matter.
func (e *entry) scan(b []byte, project string) {
	if i := bytes.LastIndex(b, stamp); i >= 0 {
		rest := b[i+len(stamp):]
		if j := bytes.IndexByte(rest, '"'); j > 0 && j < 40 {
			if t, err := time.Parse(time.RFC3339, string(rest[:j])); err == nil && t.After(e.Updated) {
				e.Updated = t
			}
		}
	}
	e.Said = e.Said || bytes.Contains(b, []byte(`"type":"user"`))
	for len(b) > 0 {
		line := b
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			line, b = b[:i], b[i+1:]
		} else {
			b = nil
		}
		wantsDir := e.Dir == "" && bytes.Contains(line, []byte(`"cwd":"`))
		wantsPrompt := (e.First == "" || e.Next != "") && bytes.Contains(line, []byte(`"type":"user"`))
		if !wantsDir && !wantsPrompt && !bytes.Contains(line, []byte(`"continued-in"`)) && !bytes.Contains(line, []byte(`"custom-title"`)) && !bytes.Contains(line, []byte(`"ai-title"`)) && !bytes.Contains(line, []byte(`"last-prompt"`)) {
			continue
		}
		var r struct {
			Type        string `json:"type"`
			CustomTitle string `json:"customTitle"`
			AITitle     string `json:"aiTitle"`
			LastPrompt  string `json:"lastPrompt"`
			ContinuedIn string `json:"continuedInSessionId"`
			Cwd         string `json:"cwd"`
			Entrypoint  string `json:"entrypoint"`
			IsMeta      bool   `json:"isMeta"`
			IsSidechain bool   `json:"isSidechain"`
			IsSummary   bool   `json:"isCompactSummary"`
			Message     struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &r) != nil {
			continue
		}
		if e.Dir == "" {
			e.Dir = projectDir(r.Cwd, project)
		}
		if strings.HasPrefix(r.Entrypoint, "sdk") {
			e.Script = true
		}
		switch r.Type {
		case "custom-title":
			e.Custom = model.Line(r.CustomTitle, 120)
		case "ai-title":
			e.Auto = model.Line(r.AITitle, 120)
		case "last-prompt":
			if p := prompt(r.LastPrompt); p != "" {
				e.Last = p
			}
		case "continued-in":
			e.Next = r.ContinuedIn
		case "user":
			if r.IsMeta || r.IsSidechain || r.IsSummary {
				break
			}
			e.Next = "" // the user came back to this one
			if e.First == "" {
				e.First = prompt(content(r.Message.Content))
			}
		}
	}
}

// projectDir returns cwd, or the directory above it, that the project folder of a transcript is named after. A session can
// move between directories, and resuming works from this one.
func projectDir(cwd, project string) string {
	for d := cwd; len(d) > 1; d = filepath.Dir(d) {
		if name := encode(d); name == project || len(name) > 200 && strings.HasPrefix(project, name[:200]+"-") {
			return d
		}
	}
	return ""
}

// encode is how Claude Code names the folder of a project: every UTF-16 unit that is not a letter or digit becomes a
// dash. Names of more than 200 characters are cut there and get a checksum.
func encode(dir string) string {
	var b strings.Builder
	for _, r := range dir {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case r > 0xFFFF:
			b.WriteString("--")
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}

// findDir reads a whole transcript for its directory. Few need this: the ones that began in another directory. If no
// message was written in the directory the folder is named after, the last one the session worked in is the best guess.
func findDir(path, project string) string {
	var found, last string
	var seen []byte
	key := []byte(`"cwd":"`)
	_ = model.EachLine(path, func(line []byte) bool {
		i := bytes.Index(line, key)
		if i < 0 {
			return true
		}
		raw := line[i+len(key)-1:]
		if len(seen) > 0 && bytes.HasPrefix(raw, seen) {
			return true
		}
		var cwd string
		d := json.NewDecoder(bytes.NewReader(raw))
		if d.Decode(&cwd) != nil || !filepath.IsAbs(cwd) {
			return true
		}
		seen, last = slices.Clone(raw[:d.InputOffset()]), cwd
		found = projectDir(cwd, project)
		return found == ""
	})
	return cmp.Or(found, last)
}

func content(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	for _, p := range parts {
		if p.Type == "text" && prompt(p.Text) != "" {
			return p.Text
		}
	}
	return ""
}

// pasted matches the tags Claude Code puts around text the user pasted.
var pasted = regexp.MustCompile(`</?pasted_content(?: id="[^"]*")?>\n?`)

// typed returns what the user wrote or pasted, and nothing for texts that Claude Code itself added to the user turn.
func typed(s string) string {
	s = strings.TrimSpace(pasted.ReplaceAllString(s, ""))
	if strings.HasPrefix(s, "Caveat:") || strings.HasPrefix(s, "[Request interrupted") || model.StartsWithTag(s, "task-notification", "system-reminder",
		"command-name", "command-message", "command-args", "local-command-stdout", "local-command-stderr", "local-command-caveat",
		"bash-input", "bash-stdout", "bash-stderr", "artifact-content-authored-by-others") {
		return ""
	}
	return s
}

func prompt(s string) string { return model.Line(typed(s), 300) }
