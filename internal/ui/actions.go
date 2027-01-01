package ui

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

// What the keys of the list do to the selected session.

func (m *sidebar) renameKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "enter":
		m.mode = browsing
		s, name := m.target, strings.TrimSpace(m.input.String())
		m.input.set(m.filter.query)
		machine := m.machine(s.Machine)
		return m.do("", tr("已重命名", "Renamed"), func() error { return machine.Rename(s.CLI, s.ID, s.Host, name) })
	case "esc":
		m.mode = browsing
		m.input.set(m.filter.query)
		return nil
	}
	m.input.key(k)
	return nil
}

func (m *sidebar) fork(s model.Session) tea.Cmd {
	if s.ID == "" {
		return m.fail(errEmpty)
	}
	if s.CLI == model.Agy {
		return m.fail(fmt.Errorf("%s", tr("agy 只能在会话里用 /fork 分叉", "agy can only fork from inside a session, with /fork")))
	}
	return m.start(m.machine(s.Machine), host.OpenRequest{CLI: s.CLI, ID: s.ID, Dir: s.Dir, Fork: true}, true, nil)
}

func (m *sidebar) stop(s model.Session) tea.Cmd {
	machine := m.machine(s.Machine)
	switch {
	case s.Lost:
		return m.do("", tr("已从中断列表移除，历史仍在", "Removed from the interrupted ones, the history stays"), func() error { return machine.Forget(s.CLI, s.ID) })
	case s.Pane != "":
		return m.say(tr("它在你自己的 tmux 里，请到会话里退出", "It belongs to your own tmux. Quit it from inside."))
	case s.Host == "":
		return m.say(tr("它没有在这里运行", "It is not running here"))
	}
	do := func() tea.Cmd {
		m.closed = s.Key()
		text := tr("已关闭", "Closed")
		if m.undo = s; s.ID != "" {
			text = tr("已关闭，对话保留在历史中。按 u 重新打开", "Closed. The conversation stays in the history. u opens it again.")
		}
		return func() tea.Msg {
			done := doneMsg{text: text, err: machine.Stop(s.Host)}
			if s.ID != "" {
				done.offer = m.reopenClosed
			}
			return done
		}
	}
	var text string
	switch {
	case s.Job != "", s.State == model.Exited:
		return do() // only the display ends: Claude Code keeps running its background sessions, and the other is over
	case s.State == model.Waiting:
		text = tr("“%s”在等你答复，仍要关闭？", "“%s” is waiting for your answer. Close it anyway?")
	case s.State == model.Working:
		text = tr("“%s”还在工作，仍要关闭？", "“%s” is still working. Close it anyway?")
	case s.State == model.Unknown:
		text = tr("看不出“%s”是否在工作，仍要关闭？", "“%s” may be working. Close it anyway?")
	default:
		// What is in the prompt box belongs to no conversation yet, and caio cannot see whether something is.
		text = tr("关闭“%s”？对话会保留，没发送的文字会丢失", "Close “%s”? The conversation stays, unsent text is lost.")
	}
	m.confirm, m.mode = confirmation{fmt.Sprintf(text, fit2(title(s), 40)), do}, confirming
	return nil
}

func (m *sidebar) edit(s model.Session) tea.Cmd {
	editor := m.config.Editor
	if editor == "" {
		editor = "code"
	}
	args := []string{s.Dir}
	if s.Machine != "" {
		if editor != "code" && editor != "cursor" {
			return m.fail(fmt.Errorf("%s", tr("只有 VS Code 系编辑器能打开远程目录", "Only VS Code based editors can open a remote directory")))
		}
		destination, ok := remote.Direct(m.machine(s.Machine))
		if !ok {
			return m.fail(errors.New(tr("编辑器只能打开可以直接 SSH 到的机器", "The editor can only open machines that ssh reaches directly")))
		}
		args = []string{"--remote", "ssh-remote+" + destination, s.Dir}
	}
	if !strings.HasPrefix(s.Dir, "/") {
		return m.fail(errors.New(tr("这个会话没有目录", "This session has no directory")))
	}
	return m.do("", tr("已在编辑器中打开目录", "Opened the directory in the editor"), func() error {
		if out, err := exec.Command(editor, args...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %v %s", editor, err, strings.TrimSpace(string(out)))
		}
		return nil
	})
}

func (m *sidebar) handKey(k tea.KeyPressMsg) tea.Cmd {
	m.mode = browsing
	cli, ok := map[string]model.CLI{"1": model.Claude, "2": model.Codex, "3": model.Agy}[k.String()]
	if !ok || !slices.Contains(m.installed(m.target.Machine), cli) {
		return nil
	}
	s := m.target
	machine := m.machine(s.Machine)
	m.busy = tr("正在整理交接文档…", "Writing the handover document…")
	to, asked := host.OpenRequest{CLI: cli, Dir: s.Dir, Args: m.config.Args[cli], Show: m.config.Phone()}, m.situation(true)
	return func() tea.Msg { return handover(machine, s, to, asked) }
}

// handover starts another CLI in the same directory with a request to continue the task. The request is left in the
// prompt box: the user decides whether and when to send it, and can add what matters.
func handover(machine remote.Machine, s model.Session, to host.OpenRequest, asked situation) tea.Msg {
	path, err := machine.Handover(s.CLI, s.ID, english)
	if err != nil {
		return openedMsg{err: err}
	}
	to.Draft = host.HandoverPrompt(path, english)
	opened, err := machine.Open(to)
	return openedMsg{machine: machine.Name(), opened: opened, err: err, asked: asked,
		note: fmt.Sprintf(tr("交接请求会填进输入框，确认后由你发送。文档：%s", "The request will appear in the prompt box for you to send. Document: %s"), path)}
}

// reopenClosed takes back the last closing.
func (m *sidebar) reopenClosed() tea.Cmd {
	s := m.undo
	if s.ID == "" {
		return m.say(tr("没有刚关闭的会话", "No session was closed here"))
	}
	start := m.start(m.machine(s.Machine), host.OpenRequest{CLI: s.CLI, ID: s.ID, Dir: s.Dir, Job: s.Job}, true, nil)
	return func() tea.Msg {
		// The CLI may take a moment to end, and until then its conversation counts as open.
		msg := start().(openedMsg)
		for range 12 {
			if msg.err == nil || msg.err.Error() != host.ErrOpen.Error() {
				break
			}
			time.Sleep(500 * time.Millisecond)
			msg = start().(openedMsg)
		}
		msg.undone = msg.err == nil
		return msg
	}
}

// goTo opens the session with a number, which the list shows in front of it.
func (m *sidebar) goTo(n int, focus bool) tea.Cmd {
	list := m.hosted()
	if n < 1 || n > len(list) {
		return m.say(fmt.Sprintf(tr("没有第 %d 个活跃的会话", "There is no active session number %d"), n))
	}
	return m.show(list[n-1], focus)
}
