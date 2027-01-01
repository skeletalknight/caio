package model

import (
	"bufio"
	"errors"
	"io"
	"os"
	"slices"
)

// Transcript is the readable part of a conversation, without tool output or hidden reasoning.
type Transcript struct {
	Path  string // the CLI's own record, for looking up details
	Turns []Turn
	Files []string // files the agent wrote, in order of the last change
	Cut   bool     // the beginning is missing
}

// Turn is one message.
type Turn struct {
	User bool
	Text string
}

// Entry is one item of a conversation for clients that show it themselves.
type Entry struct {
	Kind string `json:"kind"` // see below
	Text string `json:"text"`
	// Tool names what kind of work an entry of that kind is about.
	Tool string `json:"tool,omitempty"`
	Time string `json:"time,omitempty"` // as the CLI wrote it, in the format of RFC 3339
	// Files are the ones that the text mentions, as far as a phone can show them.
	Files []File `json:"files,omitempty"`
	// Dir is where the CLI was at that time, if its record says so.
	Dir string `json:"-"`
}

// File is one on the machine of a conversation that a phone may fetch.
type File struct {
	As     string `json:"as,omitempty"` // what the text calls it
	Path   string `json:"path"`
	Kind   string `json:"kind"` // see below
	Size   int64  `json:"size"`
	Time   int64  `json:"time"` // of the last change, in milliseconds
	Width  int    `json:"w,omitempty"`
	Height int    `json:"h,omitempty"`
	// Key proves that the machine itself has offered the file.
	Key string `json:"key"`
}

// Kinds of files.
const (
	Picture  = "picture"
	PDF      = "pdf"
	Text     = "text"
	Document = "document" // something only another app can show
)

// Kinds of entries.
const (
	FromUser  = "user"
	FromAgent = "agent"
	FromTool  = "tool"
	Shown     = "show" // a file the agent wants the user to see, with a caption; see the package show
)

// Say appends a message. Consecutive messages of the agent belong to one turn, of which the last one counts:
// the earlier ones announce tool calls.
func (t *Transcript) Say(user bool, text string) {
	if text == "" {
		return
	}
	if n := len(t.Turns); n > 0 && !user && !t.Turns[n-1].User {
		t.Turns[n-1].Text = text
		return
	}
	t.Turns = append(t.Turns, Turn{user, text})
}

// Touch records a file change.
func (t *Transcript) Touch(path string) {
	if path == "" {
		return
	}
	if i := slices.Index(t.Files, path); i >= 0 {
		t.Files = slices.Delete(t.Files, i, i+1)
	}
	t.Files = append(t.Files, path)
}

// EachLine calls f for every line of a file, however long the line is, until f returns false.
func EachLine(path string, f func([]byte) bool) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	r := bufio.NewReaderSize(file, 1<<20)
	for {
		line, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			long := slices.Clone(line)
			var rest []byte
			rest, err = r.ReadBytes('\n')
			line = append(long, rest...)
		}
		if len(line) > 0 && !f(line) {
			return nil
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
