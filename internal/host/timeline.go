package host

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/skeletalknight/caio/internal/agy"
	"github.com/skeletalknight/caio/internal/claude"
	"github.com/skeletalknight/caio/internal/codex"
	"github.com/skeletalknight/caio/internal/model"
)

// TimelineRequest asks for a piece of a conversation. With neither place it is the end of it.
type TimelineRequest struct {
	CLI    model.CLI `json:"cli"`
	ID     string    `json:"id"`
	Before string    `json:"before,omitempty"` // what precedes this place
	After  string    `json:"after,omitempty"`  // what has been added since
}

// Timeline is a piece of a conversation. Conversations can have a hundred megabytes, so they are read from their end, a
// piece at a time.
type Timeline struct {
	Entries []model.Entry `json:"entries"`
	Before  string        `json:"before,omitempty"` // where the piece begins, empty at the beginning of the conversation
	After   string        `json:"after"`            // where it ends
	Reset   bool          `json:"reset,omitempty"`  // the conversation goes on elsewhere, so forget what came before
}

const (
	timelineChunk   = 512 << 10
	timelineRead    = 24 << 20  // at most, for one piece
	timelineEntries = 40        // enough to fill a screen
	timelineText    = 256 << 10 // of all entries together
	entryText       = 24 << 10  // of one
)

// place is a position in one of the files of a conversation. A file is named by a hash, as a client keeps the place.
func place(path string, at int64) string { return fileKey(path) + ":" + strconv.FormatInt(at, 10) }

func fileKey(path string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(path))
	return strconv.FormatUint(h.Sum64(), 36)
}

func readEntries(cli model.CLI) func([]byte) []model.Entry {
	return map[model.CLI]func([]byte) []model.Entry{model.Claude: claude.Entries, model.Codex: codex.Entries, model.Agy: agy.Entries}[cli]
}

// Timeline reads a piece of a conversation.
func (h *Host) Timeline(r TimelineRequest) (Timeline, error) {
	t, err := h.timeline(r)
	h.filesOf(r.CLI, r.ID).complete(t.Entries)
	return t, err
}

func (h *Host) timeline(r TimelineRequest) (Timeline, error) {
	read := readEntries(r.CLI)
	if read == nil {
		return Timeline{}, fmt.Errorf("unknown CLI %q", r.CLI)
	}
	records := recordsOf(r.CLI)
	if records.paths[r.ID] == "" {
		return Timeline{Entries: []model.Entry{}}, nil // nothing has been said yet
	}
	parts, _ := records.parts(r.ID)
	find := func(where string) (int, int64) {
		key, at, _ := strings.Cut(where, ":")
		n, err := strconv.ParseInt(at, 10, 64)
		if err != nil || n < 0 {
			return -1, 0
		}
		return slices.IndexFunc(parts, func(p codex.Part) bool { return fileKey(p.Path) == key }), n
	}
	if r.After != "" {
		if i, at := find(r.After); i == len(parts)-1 {
			t, err := following(parts[i].Path, at, read)
			if err == nil || !errors.Is(err, errShorter) {
				return t, err
			}
		}
		r.Before, r.After = "", ""
		t, err := h.timeline(r)
		t.Reset = true
		return t, err
	}
	i, end := len(parts)-1, int64(-1)
	if r.Before != "" {
		if i, end = find(r.Before); i < 0 {
			return Timeline{}, errors.New("this place is gone")
		}
	}
	return preceding(parts, i, end, read)
}

var errShorter = errors.New("the file has become shorter")

// following reads what has been added to a file since a position.
func following(path string, from int64, read func([]byte) []model.Entry) (Timeline, error) {
	t := Timeline{Entries: []model.Entry{}, After: place(path, from)}
	f, err := os.Open(path)
	if err != nil {
		return t, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.Size() < from {
		return t, errShorter
	}
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return t, err
	}
	in, size := bufio.NewReaderSize(f, 1<<20), 0
	for size < timelineText {
		line, err := in.ReadBytes('\n')
		if err != nil {
			break // the last line may still be written
		}
		from += int64(len(line))
		for _, e := range read(line) {
			t.Entries = append(t.Entries, shortened(e))
			size += len(e.Text)
		}
	}
	t.After = place(path, from)
	return t, nil
}

// preceding reads backwards from a position until there is enough to show. A negative one means the end of the file.
func preceding(parts []codex.Part, i int, end int64, read func([]byte) []model.Entry) (Timeline, error) {
	t := Timeline{Entries: []model.Entry{}}
	budget, size := int64(timelineRead), 0
	for ; i >= 0; i, end = i-1, -1 {
		p := parts[i]
		f, err := os.Open(p.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return t, nil
			}
			return t, err
		}
		if end < 0 {
			if end, err = lastLine(f); err != nil {
				f.Close()
				return t, err
			}
		}
		if t.After == "" {
			t.After = place(p.Path, end)
		}
		for end > 0 {
			from := max(0, end-timelineChunk)
			var raw []byte
			// The piece begins somewhere in a line, which belongs to the piece before unless that line is longer than it.
			for {
				raw = make([]byte, end-from)
				if _, err := f.ReadAt(raw, from); err != nil {
					f.Close()
					return t, err
				}
				if from == 0 {
					break
				}
				if at := bytes.IndexByte(raw, '\n'); at >= 0 && at+1 < len(raw) {
					raw, from = raw[at+1:], from+int64(at)+1
					break
				}
				from = max(0, from-4*timelineChunk)
			}
			budget -= end - from
			var found []model.Entry
			for line := range bytes.Lines(raw) {
				if p.Before > 0 && codex.Ordinal(line) >= p.Before {
					continue
				}
				for _, e := range read(line) {
					found = append(found, shortened(e))
					size += len(e.Text)
				}
			}
			t.Entries, end = append(found, t.Entries...), from
			if len(t.Entries) >= timelineEntries || size >= timelineText || budget <= 0 {
				f.Close()
				if end > 0 || i > 0 {
					t.Before = place(p.Path, end)
				}
				return t, nil
			}
		}
		f.Close()
	}
	return t, nil
}

// lastLine is where the last complete line of a file ends.
func lastLine(f *os.File) (int64, error) {
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	buffer := make([]byte, 64<<10)
	for end := info.Size(); end > 0; {
		from := max(0, end-int64(len(buffer)))
		part := buffer[:end-from]
		if _, err := f.ReadAt(part, from); err != nil {
			return 0, err
		}
		if at := bytes.LastIndexByte(part, '\n'); at >= 0 {
			return from + int64(at) + 1, nil
		}
		end = from
	}
	return 0, nil
}

func shortened(e model.Entry) model.Entry {
	if len(e.Text) > entryText {
		e.Text = strings.ToValidUTF8(e.Text[:entryText], "") + "…"
	}
	return e
}
