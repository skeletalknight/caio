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
// stays in sight and in use. Once it is open, it stays until the user closes it, whatever happens to the list or the
// session.

type consoleReady struct {
	machine, name, dir string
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
	machine, leave := m.machine(at), !m.config.KeepEscape
	return func() tea.Msg {
		name, err := machine.Console(dir, leave)
		return consoleReady{at, name, dir, err}
	}
}

func (m *sidebar) showConsole(msg consoleReady) tea.Cmd {
	if msg.err != nil {
		return m.fail(msg.err)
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
	if err := m.window.openConsole(st, c, placeName(msg.machine, msg.dir), max(3, min(rows, st.height-8))); err != nil {
		return m.fail(err)
	}
	m.consoleSince = time.Now()
	return m.look(false)
}

// closeConsole hides the shell, which goes on.
func (m *sidebar) closeConsole() tea.Cmd {
	if st, err := m.window.state(); err == nil && st.console != "" {
		m.window.closeConsole(st)
	}
	return m.look(false)
}

// consoleEnded follows the end of what the pane runs: the shell itself, its connection, or only this look at it.
func (m *sidebar) consoleEnded() tea.Cmd {
	machine, _ := m.win.consolePlace()
	status := m.win.consoleStatus
	m.window.closeConsole(m.win)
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

// files shows a directory in the file manager of this computer.
func (m *sidebar) files(at, dir string) tea.Cmd {
	if at != "" {
		return m.fail(errors.New(tr("这个目录在另一台机器上，按 o 可以用编辑器打开", "This directory is on another machine. o opens it in the editor.")))
	}
	if !strings.HasPrefix(dir, "/") {
		dir = m.home("")
	}
	program, name := "xdg-open", tr("文件管理器", "the file manager")
	if runtime.GOOS == "darwin" {
		program, name = "open", tr("访达", "Finder")
	}
	return m.do("", fmt.Sprintf(tr("已在%s中打开 %s", "Opened in %s: %s"), name, briefDir(dir, m.home(""))), func() error {
		if _, err := os.Stat(dir); err != nil {
			return fmt.Errorf("directory %s does not exist", dir)
		}
		if out, err := exec.Command(program, dir).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %v %s", program, err, strings.TrimSpace(string(out)))
		}
		return nil
	})
}
