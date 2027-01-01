package host

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// This file is for clients that are no terminals, such as a phone. They see what a session shows, and act on it with keys,
// as its CLI offers no other way that works for every question it can ask. What a key means depends on the screen at the
// moment it arrives, so everything that matters is checked against the screen right before.

// Screen is what a session shows at the moment.
type Screen struct {
	Text     string    `json:"text"` // with colour sequences
	Question *Question `json:"question,omitempty"`
	Ready    bool      `json:"ready,omitempty"` // there is a prompt box
	Draft    string    `json:"draft,omitempty"` // what is in it and has not been sent
	Held     bool      `json:"held,omitempty"`  // Claude Code has a question, but waits until the draft is out of the way
}

// Action is something a client does to a session.
type Action struct {
	Host string `json:"host"`
	Text string `json:"text,omitempty"` // send this message
	// Files come before the message; see Upload.
	Files  []string `json:"files,omitempty"`
	Join   bool     `json:"join,omitempty"`   // even if it is appended to a draft
	Choice *int     `json:"choice,omitempty"` // answer the question with this choice
	Submit bool     `json:"submit,omitempty"` // hand in the ticked choices
	Key    string   `json:"key,omitempty"`    // press this key
	Type   string   `json:"type,omitempty"`   // put this text where the cursor is, without sending it
	Mark   string   `json:"mark,omitempty"`   // of the question the user has seen
}

// String describes an action for the record.
func (a Action) String() string {
	switch {
	case a.Choice != nil:
		return fmt.Sprintf("%s choice %d", a.Host, *a.Choice+1)
	case a.Submit:
		return a.Host + " submit"
	case a.Key != "":
		return a.Host + " key " + a.Key
	}
	what := a.Host + " text " + a.Text + a.Type
	for _, f := range a.Files {
		what += " + " + filepath.Base(f)
	}
	return what
}

var (
	errChanged  = errors.New("the question has changed")
	errQuestion = errors.New("the session asks a question, answer it first")
	errDraft    = errors.New("there is unsent text in the prompt box")
	errNotTaken = errors.New("the session did not take the text")
	errReach    = errors.New("the choice could not be reached")
)

// Screen reads what a session shows.
func (h *Host) Screen(name string) (Screen, error) {
	if !h.tmux.Has(name) {
		return Screen{}, errGone
	}
	out, err := h.tmux.Run("display-message", "-p", "-t", "="+name+":", "#{pane_width} #{history_size} #{alternate_on} #{@caio_cli}", ";", "capture-pane", "-e", "-p", "-t", "="+name+":")
	if err != nil {
		return Screen{}, err
	}
	head, text, _ := strings.Cut(out, "\n")
	p := drawn{text: text}
	var gone, alternate int
	_, _ = fmt.Sscan(head, &p.width, &gone, &alternate, &p.cli)
	p.whole = gone == 0 && alternate == 0
	return p.read(), nil
}

// Act carries out an action and returns what the session shows then.
func (h *Host) Act(a Action) (Screen, error) {
	lock, _ := h.acting.LoadOrStore(a.Host, &sync.Mutex{})
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	s, err := h.Screen(a.Host)
	if err != nil {
		return s, err
	}
	// After scrolling back, keys would go to tmux instead of the CLI.
	_, _ = h.tmux.Run("if-shell", "-F", "-t", "="+a.Host+":", "#{pane_in_mode}", "send-keys -X -t '="+a.Host+":' cancel")
	switch {
	case a.Choice != nil:
		err = h.choose(a.Host, s, *a.Choice, a.Mark)
	case a.Submit:
		err = h.submit(a.Host, s, a.Mark)
	case a.Key != "":
		err = h.press(a.Host, s, a.Key, a.Mark)
	case a.Type != "":
		if a.Mark != markOf(s) {
			err = errChanged
		} else {
			err = h.paste(a.Host, printable(a.Type))
		}
	case a.Text != "" || len(a.Files) > 0:
		if err = uploaded(a.Files); err == nil {
			err = h.send(a.Host, s, a.Files, a.Text, a.Join)
		}
	default:
		err = errors.New("nothing to do")
	}
	if err != nil {
		s, _ = h.Screen(a.Host)
		return s, err
	}
	time.Sleep(300 * time.Millisecond) // what it leads to
	return h.Screen(a.Host)
}

func (h *Host) keys(name string, keys ...string) error {
	_, err := h.tmux.Run(append([]string{"send-keys", "-t", "=" + name + ":"}, keys...)...)
	return err
}

// choose moves to a choice and confirms it, or ticks it.
func (h *Host) choose(name string, s Screen, choice int, mark string) error {
	if q := s.Question; q == nil || q.Mark != mark || choice < 0 || choice >= len(q.Choices) {
		return errChanged
	}
	s, err := h.reach(name, s, choice)
	if err != nil {
		return err
	}
	if s.Question.space && s.Question.Choices[choice].Box {
		return h.keys(name, "Space")
	}
	return h.keys(name, "Enter")
}

// submit hands in the ticked choices.
func (h *Host) submit(name string, s Screen, mark string) error {
	q := s.Question
	if q == nil || q.Mark != mark {
		return errChanged
	}
	line := len(q.Choices)
	if q.Button == "" { // Enter does it from any choice that can be ticked, but may mean something else on other lines
		if line = q.Chosen; line >= len(q.Choices) || !q.Choices[line].Box || !q.enter {
			line = slices.IndexFunc(q.Choices, func(c Choice) bool { return c.Box })
		}
		if line < 0 {
			return errReach
		}
	}
	s, err := h.reach(name, s, line)
	if err != nil {
		return err
	}
	if q.Button == "" && !s.Question.enter {
		return errReach
	}
	return h.keys(name, "Enter")
}

// reach moves to a line of the menu and returns the last look at it. Numbers would be quicker, but not every menu has them,
// and only this way that look shows what is about to be confirmed.
func (h *Host) reach(name string, s Screen, line int) (Screen, error) {
	mark := s.Question.Mark
	for began := time.Now(); time.Since(began) < 5*time.Second; {
		if s.Question == nil || s.Question.Mark != mark {
			return s, errChanged
		}
		if s.Question.Chosen == line {
			return s, nil
		}
		key, steps := "Down", line-s.Question.Chosen
		if steps < 0 {
			key, steps = "Up", -steps
		}
		for range steps {
			if err := h.keys(name, key); err != nil {
				return s, err
			}
			time.Sleep(30 * time.Millisecond)
		}
		// Descriptions below a choice can appear and disappear, so look until the menu has settled.
		for range 20 {
			time.Sleep(50 * time.Millisecond)
			var err error
			if s, err = h.Screen(name); err != nil {
				return s, err
			}
			if s.Question != nil && s.Question.Chosen == line {
				break
			}
		}
	}
	return s, errReach
}

// pressable are the keys a client may press. The first ones only move or cancel.
var pressable = []string{"Escape", "Up", "Down", "Left", "Right", "Tab", "BTab", "PageUp", "PageDown", "Enter", "Space", "BSpace"}

func (h *Host) press(name string, s Screen, key, mark string) error {
	// Ctrl+S puts a draft aside, but only while Claude Code offers that.
	if !slices.Contains(pressable, key) && !(key == "C-s" && s.Held) {
		return errors.New("unknown key")
	}
	// Enter and Space can confirm something, so the user must have seen what is there now.
	if now := markOf(s); (key == "Enter" || key == "Space") && mark != now {
		return errChanged
	}
	return h.keys(name, key)
}

func markOf(s Screen) string {
	if s.Question == nil {
		return ""
	}
	return s.Question.Mark
}

// send puts a message into the prompt box and sends it.
func (h *Host) send(name string, s Screen, files []string, text string, join bool) error {
	// A screen can be caught while it is being drawn.
	for n := 0; !s.Ready && s.Question == nil && n < 10; n++ {
		time.Sleep(50 * time.Millisecond)
		var err error
		if s, err = h.Screen(name); err != nil {
			return err
		}
	}
	switch {
	case s.Question != nil:
		return errQuestion
	case !s.Ready:
		return errNotTaken
	case s.Draft != "" && !join:
		return errDraft
	}
	if text = strings.TrimSpace(printable(text)); text == "" && len(files) == 0 {
		return errors.New("the message is empty")
	}
	// The path of a picture that is pasted alone becomes the picture.
	pieces := []string{}
	for _, f := range files {
		pieces = append(pieces, f+" ")
	}
	if text != "" {
		pieces = append(pieces, text)
	}
	for before, i := s.Draft, 0; i < len(pieces); i++ {
		if err := h.paste(name, pieces[i]); err != nil {
			return err
		}
		// Only when the text is in the box, Enter sends it and nothing else. A CLI can also show a long text as a placeholder.
		there := false
		for n := 0; n < 40 && !there; n++ {
			time.Sleep(50 * time.Millisecond)
			now, err := h.Screen(name)
			if err != nil {
				return err
			}
			if now.Question != nil {
				return errChanged
			}
			if there = now.Draft != before && now.Draft != ""; there {
				before = now.Draft
			}
		}
		if !there {
			return errNotTaken
		}
	}
	// Codex takes an Enter that follows a paste at once for a part of it.
	for i, wait := range []time.Duration{250 * time.Millisecond, 700 * time.Millisecond} {
		time.Sleep(wait)
		// A session that works can open a question at any moment, and Enter would answer it.
		now, err := h.Screen(name)
		for n := 0; err == nil && now.Draft == "" && now.Question == nil && n < 5; n++ { // it may be half drawn
			time.Sleep(50 * time.Millisecond)
			now, err = h.Screen(name)
		}
		if err != nil {
			return err
		}
		if now.Draft == "" {
			if i > 0 {
				return nil // the first Enter has worked meanwhile, and may have opened something in place of the box
			}
			return errChanged
		}
		if err := h.keys(name, "Enter"); err != nil {
			return err
		}
		for range 14 {
			time.Sleep(50 * time.Millisecond)
			if now, err := h.Screen(name); err != nil || now.Ready && now.Draft == "" {
				return err
			} else if now.Question != nil {
				return nil // it was sent, and the answer is a question already
			}
		}
	}
	// Codex takes a message while it starts, but shows it in the box until it is ready.
	for range 75 {
		time.Sleep(200 * time.Millisecond)
		if now, err := h.Screen(name); err != nil || now.Draft == "" {
			return err
		}
	}
	return errors.New("the message is in the prompt box, but was not sent")
}

// printable removes control characters, which a terminal would take for keys.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.ReplaceAll(text, "\r\n", "\n"))
}
