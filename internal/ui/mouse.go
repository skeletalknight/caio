package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// zone is a part of a line that does something when it is clicked. Whatever names a key can be clicked instead.
type zone struct {
	line, from, to int // columns, without the last
	do             func() tea.Cmd
}

func (m *sidebar) zone(line, from, columns int, do func() tea.Cmd) {
	m.zones = append(m.zones, zone{line, from, from + columns, do})
}

// keyZone stands for a key.
func (m *sidebar) keyZone(line, from, columns int, key tea.KeyPressMsg) {
	m.zone(line, from, columns, func() tea.Cmd { return m.key(key) })
}

func letter(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

func (m *sidebar) click(msg tea.MouseClickMsg) tea.Cmd {
	m.touched++
	m.win.viewActive, m.pressed = false, time.Now()
	if msg.Button != tea.MouseLeft {
		return nil
	}
	for _, z := range m.zones {
		if z.line == msg.Y && msg.X >= z.from && msg.X < z.to {
			return z.do()
		}
	}
	switch m.mode {
	case helping, confirming, handing: // a click beside it leaves it
		m.mode = browsing
	case browsing, searching:
		i := m.rowAt(msg.Y)
		switch {
		case i < 0:
		case m.rows[i].isHeading():
			m.fold(m.rows[i].section)
		default:
			m.selected = m.rows[i].session.Key()
			m.mode = browsing
			return m.openFound(m.rows[i].session)
		}
	}
	return nil
}

// hint is a key with what it does. It can be clicked, too.
type hint struct {
	key, text string
	press     tea.KeyPressMsg
}

// hints draws as many of them as there is room for.
func (m *sidebar) hints(line int, keys, texts lipgloss.Style, list ...hint) string {
	out := ""
	for _, h := range list {
		part := " " + keys.Render(h.key) + texts.Render(" "+h.text+" ")
		if width(out)+width(part) > m.width+1 {
			break
		}
		m.keyZone(line, width(out), width(part), h.press)
		out += part
	}
	return out
}

var (
	enter  = tea.KeyPressMsg{Code: tea.KeyEnter}
	escape = tea.KeyPressMsg{Code: tea.KeyEscape}
	tab    = tea.KeyPressMsg{Code: tea.KeyTab}
	space  = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
)
