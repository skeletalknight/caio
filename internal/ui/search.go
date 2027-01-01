package ui

import (
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/model"
)

// Searching, first in titles and directories, then in all messages.

// startSearch puts the cursor into the search field. back means that the user comes from a session, where Esc returns to.
func (m *sidebar) startSearch(back bool) tea.Cmd {
	switch m.mode {
	case searching:
		return nil
	case renaming:
		m.input.set(m.filter.query)
	}
	if m.filter.query == "" {
		m.before = spot{m.selected, m.top}
	}
	m.mode, m.searchBack = searching, back
	return nil
}

func (m *sidebar) searchKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "enter":
		m.mode = browsing
		if s, ok := m.current(); ok {
			return m.openFound(s)
		}
		return nil
	case "esc":
		m.mode = browsing
		m.clearSearch()
		if m.before.selected != "" { // as if nothing had been searched
			m.selected, m.top = m.before.selected, m.before.top
			m.refresh()
			m.clampTop()
		}
		if m.searchBack {
			m.searchBack = false
			m.window.focusView()
			m.win.viewActive = true
		}
		return nil
	case "up", "ctrl+p":
		m.move(-1)
		m.reveal()
		return nil
	case "down", "ctrl+n":
		m.move(1)
		m.reveal()
		return nil
	case "tab": // to look at one after the other
		m.mode = browsing
		if s, ok := m.current(); ok && s.ID != "" && m.preview.key != s.Key() {
			return m.glance(s)
		}
		return nil
	}
	if m.input.key(k) {
		return m.edited()
	}
	return nil
}

// openFound opens the selected session. A search has served its purpose then, and an unfiltered list shows where the session
// belongs.
func (m *sidebar) openFound(s model.Session) tea.Cmd {
	if m.filter.query != "" {
		m.clearSearch()
		m.choose(s)
	}
	return m.open(s, true)
}

// edited follows up a change of the text field.
func (m *sidebar) edited() tea.Cmd {
	switch m.mode {
	case searching:
		m.filter.query, m.filter.hits = m.input.String(), nil
		m.search++
		m.pending = 0
		m.rows = m.build()
		m.selected, m.top = "", 0
		m.selectFirst()
		msg := contentMsg{m.search, strings.TrimSpace(m.filter.query)}
		return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return msg })
	case creating:
		return m.suggest()
	}
	return nil
}

func (m *sidebar) selectFirst() {
	for _, r := range m.rows {
		if !r.isHeading() {
			m.selected = r.session.Key()
			return
		}
	}
}

func (m *sidebar) clearSearch() {
	m.filter.query, m.filter.hits = "", nil
	m.search++
	m.pending = 0
	if m.mode != renaming {
		m.input.set("")
	}
	m.refresh()
	m.reveal()
}

// enough reports whether a query is worth a look at all messages. One letter or character would match nearly everything.
func enough(query string) bool { return utf8.RuneCountInString(query) >= 2 }

// unsearched reports whether the messages can still bring results.
func (m *sidebar) unsearched() bool {
	return enough(strings.TrimSpace(m.filter.query)) && (m.filter.hits == nil || m.pending > 0)
}

// searchContent looks for the query in the messages of all conversations on all machines.
func (m *sidebar) searchContent(msg contentMsg) tea.Cmd {
	if msg.search != m.search || !enough(msg.query) {
		return nil
	}
	m.filter.hits = map[string]string{}
	var cmds []tea.Cmd
	for _, machine := range m.machines {
		if m.at(machine.Name()).snap == nil || m.at(machine.Name()).problem != "" {
			continue
		}
		m.pending++
		cmds = append(cmds, func() tea.Msg {
			hits, err := machine.Search(msg.query)
			return hitsMsg{msg.search, machine.Name(), hits, err}
		})
	}
	return tea.Batch(cmds...)
}
