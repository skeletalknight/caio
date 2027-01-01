package ui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/model"
)

// The rows of the list: which there are, which one is selected, and what is folded.

func (m *sidebar) build() []row {
	return build(m.sessions(), m.filter, m.layout(), m.now, m.home)
}

// layout keeps the order of the directories while the user is busy in the list. Rows that jump are the reason why other
// tools have given up sorting them by use.
func (m *sidebar) layout() layout {
	now := latest(m.sessions())
	if m.latest == nil || !m.focused() || time.Since(m.pressed) > time.Minute {
		m.latest = now
	}
	for p, t := range now {
		if _, ok := m.latest[p]; !ok {
			m.latest[p] = t
		}
	}
	return layout{folded: m.saved.Folded, whole: m.whole, byTime: m.saved.ByTime, latest: m.latest, keep: m.selected, label: m.label}
}

func (m *sidebar) refresh() {
	if i := m.index(); i >= 0 {
		m.place, m.was = i, m.rows[i].session
	}
	m.rows = m.build()
	if len(m.wanted) > 0 { // until the user does something
		for _, r := range m.rows {
			if key := r.key(); key != "" && slices.Contains(m.wanted, key) {
				m.selected, m.wanted = key, nil
				m.reveal()
				break
			}
		}
		if m.touched > 0 {
			m.wanted = nil
		}
	}
	if _, ok := m.find(m.arriving); ok {
		arrived := m.selected == m.arriving
		hidden := arrived && m.index() < 0 && m.filter.active()
		m.arriving = ""
		if hidden { // what the user has just opened must not stay out of sight
			m.filter.cli = ""
			m.clearSearch()
			return
		}
		if arrived {
			m.reveal()
		}
	}
	if m.index() < 0 {
		for _, s := range m.sessions() {
			if s.Host != "" && identity(s.Machine, s.CLI, s.ID) == m.selected {
				m.selected = s.Key() // it runs now, and has moved up in the list
				break
			}
		}
	}
	if m.index() >= 0 || m.arriving != "" && m.selected == m.arriving {
		return
	}
	if s := m.was; s.Open() && s.ID != "" && s.Key() == m.selected && m.selected != m.closed {
		if id := identity(s.Machine, s.CLI, s.ID); id != "" {
			if _, ok := m.find(id); ok {
				before := m.selected
				m.selected = id // it has ended by itself, and Enter goes on with it
				m.rows = m.build()
				if m.index() >= 0 {
					m.reveal()
					return
				}
				m.selected = before
			}
		}
	}
	// Another window has unfolded the section whose heading was selected.
	if section, ok := strings.CutPrefix(m.selected, foldedKey("")); ok {
		if first := m.firstIn(section); first != "" {
			m.selected = first
			return
		}
	}
	// The selected session is gone. Keep the place in the list instead of jumping to its start.
	for i := m.place; i < len(m.rows); i++ {
		if key := m.rows[i].key(); key != "" {
			m.selected = key
			return
		}
	}
	for i := len(m.rows) - 1; i >= 0; i-- {
		if key := m.rows[i].key(); key != "" {
			m.selected = key
			return
		}
	}
	m.selected = ""
}

// index is the selected row, or -1.
func (m *sidebar) index() int {
	return slices.IndexFunc(m.rows, func(r row) bool { return m.selected != "" && r.key() == m.selected })
}

// current is the selected session, if it is one and not the heading of a folded group.
func (m *sidebar) current() (model.Session, bool) {
	if i := m.index(); i >= 0 && !m.rows[i].isHeading() {
		return m.rows[i].session, true
	}
	return model.Session{}, false
}

func (m *sidebar) move(n int) {
	i := m.index()
	step := 1
	if n < 0 {
		step = -1
	}
	for ; n != 0; n -= step {
		j := i + step
		for j >= 0 && j < len(m.rows) && m.rows[j].key() == "" {
			j += step
		}
		if j < 0 || j >= len(m.rows) {
			break
		}
		i = j
	}
	if i >= 0 && i < len(m.rows) {
		m.selected = m.rows[i].key()
	}
}

// choose selects a session and brings its row into sight, because the keys act on the selected one.
func (m *sidebar) choose(s model.Session) {
	section := sectionOf(s, m.now)
	if section == sectionHistory {
		in := []string{projectSection(s), sectionOld}
		if m.saved.ByTime {
			in = []string{section + " " + day(s.Updated, m.now)}
		}
		for _, name := range in {
			if m.isFolded(name) {
				// It is about to be opened and then stands elsewhere. Until then the heading stands for it.
				m.selected = foldedKey(name)
				m.refresh()
				m.reveal()
				return
			}
		}
	}
	if m.saved.Folded[section] {
		m.remember(func(v *saved) { delete(v.Folded, section) })
	}
	m.selected = s.Key()
	if _, known := m.find(m.selected); known && m.filter.active() {
		m.rows = m.build()
		if m.index() < 0 {
			m.filter.cli = ""
			m.clearSearch()
		}
	}
	m.refresh()
	m.reveal()
}

// searched reports whether a search shows what is folded, too.
func (m *sidebar) searched() bool { return strings.TrimSpace(m.filter.query) != "" }

func (m *sidebar) isFolded(section string) bool {
	return slices.ContainsFunc(m.rows, func(r row) bool { return r.section == section && r.folded > 0 })
}

// firstIn is the key of the first session in a section.
func (m *sidebar) firstIn(section string) string {
	i := slices.IndexFunc(m.rows, func(r row) bool { return r.section == section })
	if i < 0 || i+1 == len(m.rows) {
		return ""
	}
	return m.rows[i+1].key()
}

// sectionAt is the section a row belongs to.
func (m *sidebar) sectionAt(i int) string {
	for ; i >= 0; i-- {
		if m.rows[i].isHeading() {
			return m.rows[i].section
		}
	}
	return ""
}

// fold hides the sessions of a section or shows them again. The heading of a folded section takes the place of a selected
// session in it, so the same key unfolds it.
func (m *sidebar) fold(section string) {
	if m.searched() {
		return
	}
	if whole, ok := strings.CutPrefix(section, sectionMore); ok {
		m.whole[whole] = true
		selected := m.selected == foldedKey(section)
		i := slices.IndexFunc(m.rows, func(r row) bool { return r.section == section })
		m.rows = m.build()
		if selected && i >= 0 && i < len(m.rows) {
			m.selected = m.rows[i].key() // the first session that has come into sight
		}
		m.refresh()
		m.reveal()
		return
	}
	folded := !m.isFolded(section)
	inside := strings.TrimPrefix(m.sectionAt(m.index()), sectionMore) == section
	delete(m.whole, section)
	if folded && inside {
		m.selected = foldedKey(section) // its session would keep it open
	}
	m.remember(func(s *saved) { s.Folded[section] = folded })
	m.rows = m.build()
	switch {
	case folded && inside:
		m.selected = foldedKey(section)
	case !folded && m.selected == foldedKey(section):
		m.selected = m.firstIn(section)
	default:
		m.refresh()
		m.clampTop() // the click was somewhere else than the selected session, which need not come into sight
		return
	}
	m.refresh()
	m.reveal()
}

// foldAll shows everything that is folded, or else folds the whole history.
func (m *sidebar) foldAll() {
	if m.searched() {
		return
	}
	history := func(r row) bool {
		return r.isHeading() && !r.more && (strings.HasPrefix(r.section, sectionHistory) || strings.HasPrefix(r.section, sectionProject))
	}
	// By directory some are always folded, so there the key goes back and forth between the usual view and names only.
	some := slices.ContainsFunc(m.rows, func(r row) bool { return r.folded > 0 && !r.more })
	if !m.saved.ByTime {
		some = !slices.ContainsFunc(m.rows, func(r row) bool { return history(r) && r.folded == 0 })
	}
	rows, section := m.rows, m.sectionAt(m.index())
	clear(m.whole)
	m.remember(func(s *saved) {
		clear(s.Folded)
		for _, r := range rows {
			if !some && history(r) {
				s.Folded[r.section] = true
			}
		}
	})
	if m.saved.Folded[section] {
		m.selected = foldedKey(section)
	}
	m.refresh()
	m.reveal()
}

// arrange changes between the history by directory and by day.
func (m *sidebar) arrange() tea.Cmd {
	m.remember(func(s *saved) { s.ByTime = !s.ByTime })
	m.refresh()
	m.reveal()
	if m.saved.ByTime {
		return m.say(tr("历史按时间排列，再按 s 按目录", "History by time. s arranges it by directory."))
	}
	return m.say(tr("历史按目录排列，再按 s 按时间", "History by directory. s arranges it by time."))
}
