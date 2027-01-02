package ui

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

// The console is a pane with a shell in the directory of a session; see host.Console. It stands below the session, which
// stays in sight and in use. It belongs to the directory: a session in another one brings the shell that the user has opened
// there, or none, and whoever comes back finds this one again. It goes when the session ends. Hiding the list does not
// touch it.

type consoleReady struct {
	machine, name, dir string
	shown              string // the session on the right side when it was asked for
	focus              bool   // the user has asked for it; otherwise it comes with its session
	err                error
}

// placeName is how the pane remembers what it was opened for. tmux would take a semicolon at the end for its own.
func placeName(machine, dir string) string { return machine + " " + dir + "/" }

func (st windowState) consolePlace() (machine, dir string) {
	machine, dir, _ = strings.Cut(strings.TrimSuffix(st.place, "/"), " ")
	return machine, dir
}

// placeOf is the directory a key is about: that of the session on the right side, or else of what is selected.
func (m *sidebar) placeOf(inside bool) (machine, dir string) {
	s, ok := m.current()
	if shown, open := m.find(m.shown); open && (inside || !ok) {
		s = shown
	}
	if i := m.index(); !ok && !inside && i >= 0 { // the heading of a directory
		if id, ok := strings.CutPrefix(strings.TrimPrefix(m.rows[i].section, sectionMore), sectionProject); ok {
			if id != model.Scratch {
				machine, dir, _ = strings.Cut(id, " ")
			} else if snap := m.at("").snap; snap != nil {
				dir = snap.Scratch
			}
			return machine, dir
		}
	}
	return s.Machine, s.Dir
}

// console goes to the shell of a directory and opens it if necessary.
func (m *sidebar) console(inside bool) tea.Cmd {
	at, dir := m.placeOf(inside)
	if m.win.console != "" && !m.win.consoleDead && m.win.place == placeName(at, dir) && m.window.focusConsole(m.win) == nil {
		return m.look(false)
	}
	return m.askConsole(at, dir, true)
}

func (m *sidebar) askConsole(at, dir string, focus bool) tea.Cmd {
	machine, leave, shown := m.machine(at), !m.config.KeepEscape, m.shown
	return func() tea.Msg {
		name, err := machine.Console(dir, leave)
		return consoleReady{at, name, dir, shown, focus, err}
	}
}

// followConsole changes the console when the right side has gone on to a session in another directory.
func (m *sidebar) followConsole() tea.Cmd {
	if m.shown == "" || m.shown == m.beside {
		return nil
	}
	s, ok := m.find(m.shown)
	if !ok {
		return nil // it has just been started, and the list will tell its directory
	}
	m.beside = m.shown
	if len(m.consoles) == 0 && m.win.console == "" {
		return nil
	}
	st, err := m.window.state()
	place := placeName(s.Machine, s.Dir)
	switch {
	case err != nil, st.console != "" && !st.consoleDead && st.place == place:
		return nil
	case m.consoles[place]:
		return m.askConsole(s.Machine, s.Dir, false) // which then takes the place of the one that is there
	case st.console != "":
		m.window.closeConsole(st)
		return m.look(false)
	}
	return nil
}

func (m *sidebar) showConsole(msg consoleReady) tea.Cmd {
	place := placeName(msg.machine, msg.dir)
	if msg.shown != m.shown { // the user has gone on to another session meanwhile
		if s, ok := m.find(m.shown); !ok || placeName(s.Machine, s.Dir) != place {
			if msg.focus && msg.err == nil {
				m.consoles[place], m.beside = true, "" // it is there when they come back
			}
			return nil
		}
		msg.focus = false
	}
	if msg.err != nil {
		delete(m.consoles, place)
		if st, err := m.window.state(); err == nil && st.console != "" && st.place != place && !msg.focus {
			m.window.closeConsole(st) // it belongs to the session that was there before
		}
		return tea.Batch(m.look(false), m.fail(msg.err))
	}
	// A view of its own, or this would end the terminal of the session.
	c, err := m.machine(msg.machine).Attach(m.window.id+"c", model.Session{Machine: msg.machine, Host: msg.name})
	if err != nil {
		return m.fail(err)
	}
	// The window can have changed while the machine was asked.
	st, err := m.window.state()
	if err != nil {
		return m.fail(err)
	}
	rows := cmp.Or(m.consoleRows, st.height*2/5)
	if err := m.window.openConsole(st, c, place, max(3, min(rows, st.height-8)), msg.focus); err != nil {
		return m.fail(err)
	}
	m.consoleSince, m.consoles[place] = time.Now(), true
	return m.look(false)
}

// closeConsole hides the shell, which goes on, until the user asks for it again.
func (m *sidebar) closeConsole() tea.Cmd {
	if st, err := m.window.state(); err == nil && st.console != "" {
		delete(m.consoles, st.place)
		m.window.closeConsole(st)
	}
	return m.look(false)
}

// foldConsole hides the shell after its session has ended, unless the user is typing in it: the rest would go elsewhere.
func (m *sidebar) foldConsole() tea.Cmd {
	if st, err := m.window.state(); err != nil || st.console == "" || st.consoleActive {
		return nil
	}
	return m.closeConsole()
}

// consoleEnded follows the end of what the pane runs: the shell itself, its connection, or only this look at it.
func (m *sidebar) consoleEnded() tea.Cmd {
	machine, _ := m.win.consolePlace()
	status := m.win.consoleStatus
	m.window.closeConsole(m.win)
	delete(m.consoles, m.win.place)
	m.win.console = ""
	switch {
	case status == 0:
	case time.Since(m.consoleSince) < 2*time.Second:
		return tea.Batch(m.look(false), m.fail(errors.New(tr("终端没有打开", "The shell did not open"))))
	case status == remote.LostConnection, status == 255 && machine != "":
		return tea.Batch(m.look(false), m.fail(errors.New(tr("终端的连接断开了，里面的命令还在运行", "The connection of the shell was lost. What runs in it goes on."))))
	}
	return m.look(false)
}

// consoleLine describes the console in the line below both sides.
func (m *sidebar) consoleLine() string {
	if m.win.console == "" {
		return ""
	}
	machine, dir := m.win.consolePlace()
	where := cmp.Or(briefDir(dir, m.home(machine)), "~")
	if machine != "" {
		where = m.label(machine) + ":" + where
	}
	return " #[fg=colour" + colors.strong + "]" + literal(fit2(where, max(10, m.win.width-60)))
}

// inWindows tells whether this is a Linux inside Windows (WSL).
func inWindows() bool { return os.Getenv("WSL_DISTRO_NAME") != "" }

// files shows a directory in the file manager of this computer.
func (m *sidebar) files(at, dir string) tea.Cmd {
	if at != "" {
		return m.fail(errors.New(tr("这个目录在另一台机器上，按 o 可以用编辑器打开", "This directory is on another machine. o opens it in the editor.")))
	}
	if !strings.HasPrefix(dir, "/") {
		dir = m.home("")
	}
	c, name := exec.Command("xdg-open", dir), tr("文件管理器", "the file manager")
	windows := inWindows()
	switch {
	case windows: // the Explorer does not know the paths of Linux, but the directory it is started in
		c = exec.Command("explorer.exe", ".")
		c.Dir = dir
	case runtime.GOOS == "darwin":
		c, name = exec.Command("open", dir), tr("访达", "Finder")
	}
	return m.do("", fmt.Sprintf(tr("已在%s中打开 %s", "Opened in %s: %s"), name, briefDir(dir, m.home(""))), func() error {
		if _, err := os.Stat(dir); err != nil {
			return fmt.Errorf("directory %s does not exist", dir)
		}
		out, err := c.CombinedOutput()
		if _, ended := errors.AsType[*exec.ExitError](err); ended && windows {
			return nil // the Explorer never reports success
		}
		if err != nil {
			return fmt.Errorf("%s: %v %s", c.Args[0], err, strings.TrimSpace(string(out)))
		}
		return nil
	})
}
