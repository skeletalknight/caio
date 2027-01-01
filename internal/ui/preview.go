package ui

import (
	"cmp"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
	"github.com/skeletalknight/caio/internal/tmux"
)

// Space shows what was said in a conversation without starting its CLI, and follows the selection from then on, like Quick
// Look in the Finder. A process on the right side draws it. The list, which has the connections to all machines, writes what
// it reads into a file that this process looks at.

type preview struct {
	key     string // of the session, or empty
	back    string // the session that was on the right side before
	asked   int    // counts requests, of which only the latest matters
	text    previewText
	on      bool // the process is there
	touched int  // what the user had done when it was asked for
}

// previewText is the content of that file.
type previewText struct {
	Title   string        `json:"title"`
	About   string        `json:"about"`
	Entries []model.Entry `json:"entries"`
	Words   []string      `json:"words,omitempty"` // of the search that has found it
	More    bool          `json:"more,omitempty"`  // the beginning is still being read
	Count   int           `json:"count"`           // tells one conversation from the next
}

type previewMsg struct {
	asked int
	part  host.Timeline
	err   error
}

// followMsg says that the selection has rested on a row for a moment.
type followMsg string

const (
	previewPause = 90 * time.Millisecond
	previewPages = 8 // of a long conversation; the end is what people recognise it by
)

func previewPath(window string) string {
	return filepath.Join(config.StateDir(), host.Socket()+"-preview-"+window+".json")
}

// glance shows a session while the focus stays in the list: itself if it runs, or else what was said in it.
func (m *sidebar) glance(s model.Session) tea.Cmd {
	if !s.Open() || s.State == model.Exited {
		return m.lookAt(s)
	}
	if s.Key() == m.shown && m.attached {
		return nil
	}
	return m.open(s, false)
}

// lookAt shows a conversation, or ends that if it is shown already.
func (m *sidebar) lookAt(s model.Session) tea.Cmd {
	if s.ID == "" {
		return m.fail(errEmpty)
	}
	if m.preview.key == s.Key() {
		return m.closePreview()
	}
	m.preview.asked++
	m.preview.key, m.preview.touched = s.Key(), m.touched
	m.preview.text = previewText{Title: title(s), Count: m.preview.asked,
		About: string(s.CLI) + "  " + m.where(model.Session{Machine: s.Machine, Dir: s.Dir}, 60) + "  " + date(s.Updated, m.now)}
	if m.filter.hits[identity(s.Machine, s.CLI, s.ID)] != "" {
		m.preview.text.Words = strings.Fields(strings.ToLower(m.filter.query))
	}
	return m.readPreview(m.machine(s.Machine), s, "", m.preview.asked)
}

func (m *sidebar) readPreview(machine remote.Machine, s model.Session, before string, asked int) tea.Cmd {
	return func() tea.Msg {
		part, err := machine.Timeline(host.TimelineRequest{CLI: s.CLI, ID: s.ID, Before: before})
		return previewMsg{asked, part, err}
	}
}

func (m *sidebar) previewed(msg previewMsg) tea.Cmd {
	p := &m.preview
	s, ok := m.find(p.key)
	if msg.asked != p.asked || !ok {
		return nil
	}
	if !p.on && (p.touched != m.touched || m.win.viewActive) {
		m.endPreview() // it took so long that the user has gone on to something else
		return nil
	}
	if msg.err != nil {
		if len(p.text.Entries) == 0 {
			return tea.Batch(m.closePreview(), m.fail(msg.err))
		}
		return nil
	}
	p.text.Entries = append(msg.part.Entries, p.text.Entries...)
	pages := len(p.text.Entries)/40 + 1
	p.text.More = msg.part.Before != "" && (pages < previewPages || len(p.text.Words) > 0 && pages < 4*previewPages && !mentions(p.text.Entries, p.text.Words))
	raw, err := json.Marshal(p.text)
	if err == nil {
		err = config.WriteFile(previewPath(m.window.id), raw)
	}
	if err != nil {
		return m.fail(err)
	}
	if !p.on {
		args := []string{"preview", previewPath(m.window.id)}
		if isLight {
			args = append(args, "--light")
		}
		if err := m.window.show(exec.Command(m.program, args...)); err != nil {
			return m.fail(err)
		}
		m.window.remember("", "")
		p.on, p.back = true, cmp.Or(m.shown, p.back)
		m.attached, m.shown, m.asked = false, "", time.Time{}
		m.status()
	}
	if p.text.More {
		return m.readPreview(m.machine(s.Machine), s, msg.part.Before, p.asked)
	}
	return nil
}

// follow keeps the preview at the selected session.
func (m *sidebar) followPreview(msg followMsg) tea.Cmd {
	if s, ok := m.current(); ok && m.preview.key != "" && s.Key() == string(msg) && s.Key() != m.preview.key && s.ID != "" {
		return m.lookAt(s)
	}
	return nil
}

func (m *sidebar) selectionMoved() tea.Cmd {
	if m.preview.key == "" || m.selected == m.preview.key {
		return nil
	}
	key := m.selected
	return tea.Tick(previewPause, func(time.Time) tea.Msg { return followMsg(key) })
}

// closePreview returns to what was there before.
func (m *sidebar) closePreview() tea.Cmd {
	back, on := m.preview.back, m.preview.on
	m.endPreview()
	if !on {
		return nil
	}
	if s, ok := m.find(back); ok && s.Open() {
		return m.display(s)
	}
	m.welcome("", true)
	return nil
}

func (m *sidebar) endPreview() {
	if m.preview.key != "" || m.preview.on {
		forget(m.window.id)
	}
	m.preview = preview{asked: m.preview.asked + 1}
}

// forget removes what the parts of a window have told each other. A conversation must not stay on the disk.
func forget(window string) {
	_, _ = os.Remove(previewPath(window)), os.Remove(switcherPath(window))
}

// forgetOthers does that for windows that have gone without a word, because their terminal was closed.
func forgetOthers(s tmux.Server) {
	open, err := s.Run("list-sessions", "-F", "#{session_name}")
	if err != nil {
		return
	}
	files, _ := filepath.Glob(previewPath("*"))
	for _, f := range files {
		id := strings.TrimSuffix(f[strings.LastIndex(f, "-")+1:], ".json")
		if !slices.Contains(strings.Split(open, "\n"), "w"+id) {
			forget(id)
		}
	}
}

func mentions(entries []model.Entry, words []string) bool {
	for _, e := range entries {
		if hasAll(e.Text, words) {
			return true
		}
	}
	return false
}

func hasAll(text string, words []string) bool {
	text = strings.ToLower(text)
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return len(words) > 0
}
