package ui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

// Showing sessions on the right side, and moving between them.

// open shows a session, starting its CLI first if necessary.
func (m *sidebar) open(s model.Session, focus bool) tea.Cmd {
	if s.Key() == m.over && s.ID == "" {
		return nil // there is no conversation to go on with
	}
	if s.Open() && s.State != model.Exited && s.Key() != m.over {
		return m.show(s, focus)
	}
	if s.Elsewhere && s.Job == "" {
		text := tr("它正在另一个终端里运行。先在那边退出，或按 f 分叉出一个副本。", "It is running in another terminal. Quit it there, or press f to fork a copy.")
		if s.CLI == model.Codex {
			text += tr("如果刚刚才退出，Codex 约一分钟后才会放开它。", " Codex lets go of it about a minute after it was closed.")
		}
		return m.fail(errors.New(text))
	}
	machine := m.machine(s.Machine)
	request := host.OpenRequest{CLI: s.CLI, ID: s.ID, Dir: s.Dir, Job: s.Job}
	if s.State == model.Exited {
		// Its last screen explains the failure, so show that first. Enter in the list starts it again.
		if m.shown != s.Key() {
			return m.show(s, false)
		}
		return m.start(machine, request, focus, func() error { return machine.Stop(s.Host) })
	}
	return m.start(machine, request, focus, nil)
}

// reopen starts the sessions that a crash or reboot has interrupted, one after another so as not to exhaust the memory
// of a small machine all at once.
func (m *sidebar) reopen() tea.Cmd {
	var lost []model.Session
	for _, s := range m.sessions() {
		if s.Lost {
			lost = append(lost, s)
		}
	}
	slices.SortFunc(lost, byOpened)
	if len(lost) == 0 {
		return m.say(tr("没有中断的会话", "No session was interrupted"))
	}
	m.busy = fmt.Sprintf(tr("正在恢复 %d 个会话…", "Reopening %d sessions…"), len(lost))
	at := make([]remote.Machine, len(lost)) // the list of machines can change meanwhile
	for i, s := range lost {
		at[i] = m.machine(s.Machine)
	}
	return func() tea.Msg {
		var failed error
		for i, s := range lost {
			if _, err := at[i].Open(host.OpenRequest{CLI: s.CLI, ID: s.ID, Dir: s.Dir, Exact: true, Args: m.config.Args[s.CLI], Show: m.config.Phone()}); err != nil {
				failed = fmt.Errorf("%s: %w", title(s), err)
			}
			time.Sleep(500 * time.Millisecond)
		}
		return doneMsg{text: fmt.Sprintf(tr("已恢复 %d 个会话", "Reopened %d sessions"), len(lost)), err: failed}
	}
}

func (m *sidebar) start(machine remote.Machine, r host.OpenRequest, focus bool, before func() error) tea.Cmd {
	r.Args, r.Show = m.config.Args[r.CLI], m.config.Phone()
	m.busy = fmt.Sprintf(tr("正在启动 %s…", "Starting %s…"), r.CLI)
	asked := m.situation(focus)
	return func() tea.Msg {
		if before != nil {
			if err := before(); err != nil {
				return openedMsg{err: err}
			}
		}
		opened, err := machine.Open(r)
		return openedMsg{machine: machine.Name(), opened: opened, err: err, asked: asked}
	}
}

func (m *sidebar) situation(focus bool) situation { return situation{focus, m.touched, m.shown} }

// opened shows a session that has just been started, as far as the user has not gone on to something else.
func (m *sidebar) opened(msg openedMsg) tea.Cmd {
	m.busy = ""
	if msg.err != nil {
		if msg.form && msg.asked.touched == m.touched {
			m.mode = creating // with what has been typed
		}
		return m.fail(msg.err)
	}
	if msg.undone {
		m.undo = model.Session{}
	}
	s := model.Session{Machine: msg.machine, Host: msg.opened.Name}
	var cmds []tea.Cmd
	note := msg.note
	if msg.opened.Dir != "" {
		note = strings.TrimSpace(fmt.Sprintf(tr("没有找到原来的目录，已在 %s 打开。", "Its directory was not found, so it was opened in %s."), shortDir(msg.opened.Dir, m.home(msg.machine))) + " " + note)
	}
	if msg.opened.Bare {
		note = strings.TrimSpace(fmt.Sprintf(tr("%s 不接受这里的启动参数，要在它自己的设置里写。", "%s does not take start options from here, only from its own settings."), m.label(msg.machine)) + " " + note)
	}
	switch {
	case msg.asked.touched == m.touched:
		m.arriving = s.Key()
		cmds = append(cmds, m.show(s, msg.asked.focus))
	case msg.asked.shown == m.shown && !m.win.viewActive:
		cmds = append(cmds, m.display(s))
	case note == "":
		note = tr("会话已就绪，在“活跃”里", "The session is ready, see Active")
	}
	if note != "" {
		cmds = append(cmds, m.say(note))
	}
	return tea.Batch(cmds...)
}

// show puts a running session on the right side and selects it in the list.
func (m *sidebar) show(s model.Session, focus bool) tea.Cmd {
	if focus && !m.signalled {
		m.window.hold() // who presses Enter here may go on typing at once
	}
	cmd := m.display(s)
	if m.shown != s.Key() {
		return cmd // it failed
	}
	if focus {
		m.window.focusView()
		m.win.viewActive = true
	}
	m.choose(s)
	return cmd
}

// display puts a running session on the right side. The focus and the list stay as they are.
func (m *sidebar) display(s model.Session) tea.Cmd {
	target := m.machine(s.Machine)
	key := s.Key()
	var cmd tea.Cmd
	switch {
	case key == m.shown && m.attached && m.via == s.Machine:
		m.endPreview() // of one that has not come yet
		return nil
	case m.attached && m.switchable && s.Host != "" && s.Machine == m.via && m.viewers[s.Machine] != nil:
		// Changing the session of an attached terminal is instant. Attaching again would redraw everything.
		m.asked = time.Now()
		cmd = m.viewers[target.Name()].view(target, m.window.id, s.Host)
	default:
		if err := m.attach(target, s); err != nil {
			return m.fail(err)
		}
	}
	m.endPreview()
	m.attached, m.switchable, m.shown, m.last, m.shownMachine, m.lost = true, s.Host != "", key, key, s.Machine, ""
	m.pane = paneID(s.Pane)
	m.window.remember(s.Machine, s.Host)
	if last := []string{key, identity(s.Machine, s.CLI, s.ID)}; !slices.Equal(last, m.saved.Last) {
		m.remember(func(v *saved) { v.Last = last })
	}
	m.status()
	return cmd
}

func (m *sidebar) attach(target remote.Machine, s model.Session) error {
	c, err := target.Attach(m.window.id, s)
	if err != nil {
		return err
	}
	m.attachedAt, m.asked, m.via = time.Now(), time.Time{}, target.Name()
	return m.window.show(c)
}

// viewer asks a machine to change what an attached terminal shows. It works in the background, because a machine behind
// a bad connection may take long to answer, and one request at a time: when keys are pressed faster than the machine
// follows, only the last session counts.
type viewer struct {
	mu   sync.Mutex
	next *viewRequest
	busy bool
}

type viewRequest struct {
	machine    remote.Machine
	view, name string
}

type viewedMsg struct {
	machine, name string
	err           error
}

func (v *viewer) view(machine remote.Machine, view, name string) tea.Cmd {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.next = &viewRequest{machine, view, name}
	if v.busy {
		return nil
	}
	v.busy = true
	return func() tea.Msg {
		var done viewedMsg
		for {
			v.mu.Lock()
			r := v.next
			v.next = nil
			if r == nil {
				v.busy = false
				v.mu.Unlock()
				return done
			}
			v.mu.Unlock()
			done = viewedMsg{r.machine.Name(), r.name, r.machine.View(r.view, r.name)}
		}
	}
}

// viewed attaches anew if the terminal could not be changed, for example because its connection has just gone.
func (m *sidebar) viewed(msg viewedMsg) tea.Cmd {
	key := model.Session{Machine: msg.machine, Host: msg.name}.Key()
	if m.viewers[msg.machine] == nil { // that way has left the list
		if s, ok := m.find(m.shown); ok && m.attached && m.via == msg.machine && !m.asked.IsZero() {
			if err := m.attach(m.machine(s.Machine), s); err != nil {
				return m.fail(err)
			}
			m.status()
		}
		return nil
	}
	if key != m.shown || !m.attached {
		if name, ok := strings.CutPrefix(m.shown, msg.machine+"/host/"); ok && m.attached && msg.err == nil {
			// The answer came so late that it changed a newer terminal, which has to show its own session again.
			return m.viewers[msg.machine].view(m.machine(msg.machine), m.window.id, name)
		}
		return nil
	}
	m.asked = time.Time{}
	m.status()
	if msg.err == nil {
		return nil
	}
	if _, ok := m.find(key); !ok && key != m.arriving {
		return nil // the attachment will end, and ended deals with it
	}
	if err := m.attach(m.machine(msg.machine), model.Session{Machine: msg.machine, Host: msg.name}); err != nil {
		return m.fail(err)
	}
	return nil
}

// hosted lists the sessions the shortcuts step through, in list order: the active ones, or all open ones if there are none.
func (m *sidebar) hosted() []model.Session {
	var out, idle []model.Session
	for _, s := range m.sessions() {
		if s.Open() && s.Active(m.now) {
			out = append(out, s)
		} else if s.Open() {
			idle = append(idle, s)
		}
	}
	if len(out) == 0 {
		out = idle
	}
	slices.SortFunc(out, byOpened)
	return out
}

// step shows the next or previous open session. It works while the focus is inside a CLI, and keeps the focus there.
func (m *sidebar) step(n int) tea.Cmd {
	list := m.hosted()
	if len(list) == 0 {
		return nil
	}
	i := slices.IndexFunc(list, func(s model.Session) bool { return s.Key() == cmp.Or(m.shown, m.last) })
	if i < 0 && n < 0 {
		i = 0
	}
	at := ((i+n)%len(list) + len(list)) % len(list)
	cmd := m.show(list[at], false)
	if m.win.hidden { // otherwise the list itself shows it
		cmd = tea.Batch(cmd, m.switcher(list, at))
	}
	return cmd
}

// nextWaiting shows the next session that needs the user, or else the next one that has finished.
func (m *sidebar) nextWaiting() tea.Cmd {
	list := m.hosted()
	at := slices.IndexFunc(list, func(s model.Session) bool { return s.Key() == cmp.Or(m.shown, m.last) })
	for _, want := range []func(model.Session) bool{
		func(s model.Session) bool { return s.State == model.Waiting || s.State == model.Exited },
		func(s model.Session) bool { return s.Unseen },
	} {
		for i := 1; i <= len(list); i++ {
			if s := list[(at+i+len(list))%len(list)]; want(s) && s.Key() != m.shown {
				return m.show(s, true)
			}
		}
	}
	if s, ok := m.find(m.shown); ok && s.State == model.Waiting {
		return m.show(s, true)
	}
	for _, s := range m.sessions() {
		if s.State == model.Waiting && !s.Open() {
			m.choose(s)
			return m.say(fmt.Sprintf(tr("“%s”在另一个终端里等你", "“%s” waits for you in another terminal"), fit2(title(s), 40)))
		}
	}
	return m.say(tr("没有会话在等你", "No session is waiting for you"))
}
