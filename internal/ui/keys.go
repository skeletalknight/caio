package ui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/model"
)

// key carries out a key. A session that has just appeared may have taken the focus after the key was pressed. If the list
// now asks for something, the focus comes back, or the answer would go to the session.
func (m *sidebar) key(k tea.KeyPressMsg) tea.Cmd {
	mode, away := m.mode, m.win.viewActive
	cmd := m.carryOut(k)
	m.signalled = false
	if away && m.mode != mode && m.mode != browsing {
		m.window.focusList()
		m.win.viewActive = false
	}
	return cmd
}

func (m *sidebar) carryOut(k tea.KeyPressMsg) tea.Cmd {
	// Shortcuts that also work inside a CLI arrive as signals from tmux; see signals.
	switch k.String() {
	case "shift+f8":
		m.burst.until = time.Time{}
		return m.look(false)
	case "shift+f9":
		return m.look(true)
	case "ctrl+f6":
		m.held = append(m.held, turnName)
		return nil
	case "ctrl+f5":
		m.held = append(m.held, stepName)
		return nil
	}
	m.touched++
	switch k.String() {
	case "shift+f5", "shift+f6", "shift+f7", "shift+f10", "shift+f11", "shift+f12", "ctrl+f7", "ctrl+f8", "ctrl+f9", "ctrl+f10", "ctrl+f11", "ctrl+f12":
		if m.mode == confirming || m.mode == handing {
			m.mode = browsing // the question is about a session that is selected no more
		}
		switch k.String() { // the others can also come from an arrow key or a click
		case "shift+f10", "shift+f11", "ctrl+f7", "ctrl+f8", "ctrl+f9", "ctrl+f10", "ctrl+f11", "ctrl+f12":
			m.optionWorks()
		}
	}
	if n, ok := strings.CutPrefix(k.String(), "ctrl+shift+f"); ok {
		if m.mode == confirming || m.mode == handing {
			m.mode = browsing
		}
		m.optionWorks()
		switch n {
		case "10", "11":
			return m.startSearch(n == "11")
		}
		m.signalled = true
		return m.goTo(int(n[0]-'0'), true)
	}
	m.signalled = slices.Contains([]string{"shift+f5", "shift+f6", "shift+f7"}, k.String())
	switch k.String() {
	case "shift+f5":
		return m.step(1)
	case "shift+f6":
		return m.step(-1)
	case "shift+f7":
		return m.nextWaiting()
	case "shift+f10", "shift+f11":
		return m.newSession(k.String() == "shift+f11")
	case "ctrl+f10", "ctrl+f11":
		return m.console(k.String() == "ctrl+f11")
	case "ctrl+f12":
		return m.closeConsole()
	case "ctrl+f7":
		st, err := m.window.state() // not m.win: the shell can have opened a moment ago
		if err != nil {
			return m.fail(err)
		}
		return m.files(st.consolePlace())
	case "ctrl+f8", "ctrl+f9":
		return m.files(m.placeOf(k.String() == "ctrl+f9"))
	case "shift+f12":
		return m.hideList()
	}
	m.win.viewActive, m.pressed = false, time.Now() // any other key can only come from here
	if m.mode == browsing {
		if wait, held := m.hold(k); held {
			return wait
		}
	}
	return m.act(k)
}

// burst is text that arrives at once. An input method, dictation or a tool writes like that, and no person does. Such a text
// is meant for the session, although its letters are also commands of the list.
type burst struct {
	keys  []tea.KeyPressMsg
	moves bool      // so far they are only j and k, which have been carried out: a key that is held down is as quick
	from  spot      // where the list was before that
	count int       // tells one burst from the next
	until time.Time // what arrives before this belongs to a text that has been passed on
}

type burstMsg int

const (
	burstPause = 25 * time.Millisecond
	burstRest  = 400 * time.Millisecond
)

// hold keeps a letter for a moment, until it is clear that it stands alone.
func (m *sidebar) hold(k tea.KeyPressMsg) (tea.Cmd, bool) {
	b := &m.burst
	if len(b.keys) == 0 && time.Now().Before(b.until) { // the rest of a text, which came in pieces
		b.until = time.Now().Add(burstRest)
		if k.Text != "" {
			_ = m.window.paste(k.Text)
			return nil, true
		}
		_, _ = m.window.tmux.Run("send-keys", "-t", m.window.view, tmuxKey(k.Keystroke()))
		return nil, true
	}
	if k.Text == "" {
		if len(b.keys) == 0 {
			return nil, false
		}
		before := m.release()
		if m.mode == browsing {
			if cmd, held := m.hold(k); held {
				return tea.Batch(before, cmd), true
			}
		}
		return tea.Batch(before, m.act(k)), true
	}
	move := k.Text == "j" || k.Text == "k"
	if len(b.keys) == 0 {
		b.moves, b.from = true, spot{m.selected, m.top}
	}
	if b.moves && !move && len(b.keys) > 0 {
		m.selected, m.top = b.from.selected, b.from.top
	}
	b.moves = b.moves && move
	b.keys = append(b.keys, k)
	b.count++
	n := b.count
	wait := tea.Tick(burstPause, func(time.Time) tea.Msg { return burstMsg(n) })
	if b.moves {
		return tea.Batch(m.act(k), wait), true
	}
	return wait, true
}

// release carries out what has been held back.
func (m *sidebar) release() tea.Cmd {
	keys := m.burst.keys
	m.burst.keys = nil
	if m.burst.moves {
		return nil
	}
	text := ""
	for _, k := range keys {
		text += k.Text
	}
	if len(keys) == 1 || strings.HasPrefix(text, "/") || strings.HasPrefix(text, "／") { // a search, over a slow connection
		var cmds []tea.Cmd
		for _, k := range keys {
			cmds = append(cmds, m.act(k))
		}
		return tea.Batch(cmds...)
	}
	return m.typed(text)
}

func (m *sidebar) act(k tea.KeyPressMsg) tea.Cmd {
	if m.mode == browsing || m.mode == confirming || m.mode == handing || m.mode == helping {
		k = halfWidth(k)
	}
	switch m.mode {
	case searching:
		return m.searchKey(k)
	case renaming:
		return m.renameKey(k)
	case creating:
		return m.formKey(k)
	case handing:
		return m.handKey(k)
	case confirming:
		m.mode = browsing
		if k.String() == "y" || k.String() == "enter" {
			return m.confirm.do()
		}
		return nil
	case helping:
		switch k.String() {
		case "up", "k":
			m.helpTop--
		case "down", "j":
			m.helpTop++
		case "pgup":
			m.helpTop -= m.height - 2
		case "pgdown", "space":
			m.helpTop += m.height - 2
		default:
			m.mode = browsing
		}
		return nil
	}
	return m.browseKey(k)
}

func (m *sidebar) browseKey(k tea.KeyPressMsg) tea.Cmd {
	s, ok := m.current()
	if n := map[string]int{"up": -1, "k": -1, "down": 1, "j": 1, "pgup": -10, "ctrl+u": -10, "pgdown": 10, "ctrl+d": 10,
		"home": -len(m.rows), "g": -len(m.rows), "end": len(m.rows), "G": len(m.rows), "shift+g": len(m.rows)}[k.String()]; n != 0 {
		m.move(n)
		m.reveal()
		return m.selectionMoved()
	}
	switch k.String() {
	case "enter", "l", "right":
		if ok {
			return m.openFound(s)
		}
		if i := m.index(); i >= 0 {
			m.fold(m.rows[i].section)
		}
		return nil
	case "space", " ":
		if !ok {
			if i := m.index(); i >= 0 {
				m.fold(m.rows[i].section)
			}
			return nil
		}
		return m.glance(s)
	case "/":
		return m.startSearch(false)
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		return m.goTo(int(k.String()[0]-'0'), true)
	case "esc":
		if m.preview.key != "" {
			return m.closePreview()
		} else if m.filter.active() {
			m.filter.cli = ""
			m.clearSearch()
		} else if m.attached {
			m.window.focusView()
		}
	case "tab":
		i := slices.Index(model.CLIs, m.filter.cli) + 1
		if i == len(model.CLIs) {
			m.filter.cli = ""
		} else {
			m.filter.cli = model.CLIs[i]
		}
		m.refresh()
	case "n":
		return m.startForm(s)
	case "w":
		return m.nextWaiting()
	case "c":
		return m.console(false)
	case "e":
		return m.files(m.placeOf(false))
	case "left": // up in the tree first, as in every list with folders
		if section := strings.TrimPrefix(m.sectionAt(m.index()), sectionMore); strings.HasPrefix(section, sectionProject) && !m.isFolded(section) {
			m.fold(section)
			return nil
		}
		return m.hideList()
	case "h":
		return m.hideList()
	case "u":
		return m.reopenClosed()
	case "r":
		if ok {
			m.target, m.mode = s, renaming
			m.input.set(s.Title)
		}
	case "f":
		if ok {
			return m.fork(s)
		}
	case "t":
		if ok {
			if s.ID == "" {
				return m.fail(errEmpty)
			}
			m.target, m.mode = s, handing
		}
	case "x":
		if ok {
			return m.stop(s)
		}
	case "o":
		if ok {
			return m.edit(s)
		}
	case "R", "shift+r":
		return m.reopen()
	case "z":
		if section := m.sectionAt(m.index()); section != "" {
			m.fold(section)
		}
	case "Z", "shift+z":
		m.foldAll()
	case "s":
		return m.arrange()
	case "?":
		m.mode, m.helpTop = helping, 0
	case "q":
		m.endPreview()
		m.window.close()
		return tea.Quit
	default:
		// No command consists of Chinese, for example. Who types that means the session.
		if strings.ContainsFunc(k.Text, func(r rune) bool { return r > 0x2000 }) {
			return m.typed(k.Text)
		}
	}
	m.reveal()
	return nil
}

// field is the text field that has the keyboard, if any.
func (m *sidebar) field() *input {
	switch m.mode {
	case searching, renaming:
		return &m.input
	case creating:
		return &m.form.dir
	}
	return nil
}

// halfWidth turns the marks of a Chinese input method into the ones on the keys.
func halfWidth(k tea.KeyPressMsg) tea.KeyPressMsg {
	if r := map[string]rune{"？": '?', "／": '/', "、": '/'}[k.Text]; r != 0 {
		return letter(r)
	}
	return k
}

// typed passes on a text that cannot have been meant for the list.
func (m *sidebar) typed(text string) tea.Cmd {
	if m.mode != browsing || strings.TrimSpace(text) == "" {
		return nil
	}
	if !m.attached {
		return m.say(tr("现在是在列表里，打开一个会话再输入", "This is the list. Open a session to type into it."))
	}
	if err := m.window.paste(text); err != nil {
		return m.fail(err)
	}
	m.window.focusView()
	m.win.viewActive, m.burst.until = true, time.Now().Add(burstRest)
	return nil
}

// optionWorks remembers that the terminal passes Option with a letter on, so nothing has to be said about it.
func (m *sidebar) optionWorks() {
	if m.optionless && !m.saved.Option {
		m.remember(func(s *saved) { s.Option = true })
	}
	m.optionless = false
}
