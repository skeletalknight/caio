package ui

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

// What happens when the right side has nothing more to show.

// ended handles a right side whose program has stopped: the CLI was closed, or the connection was lost.
func (m *sidebar) ended() tea.Cmd {
	msg := endedMsg{machine: m.shownMachine, key: m.shown, pane: m.pane,
		// ssh ends with 255 when it loses the connection. Any other error comes from the command that shows the session.
		early: m.win.viewStatus != 0 && (m.win.viewStatus != 255 || time.Since(m.attachedAt) < 3*time.Second)}
	gone := m.arriving == m.shown
	m.attached, m.shown, m.asked = false, "", time.Time{}
	if gone { // before it was ever in the list, so the next key is for the row it was started from
		m.arriving = ""
		m.refresh()
	}
	if msg.machine == "" && msg.pane == "" {
		if l, ok := m.machines[0].(remote.Local); ok && m.win.viewStatus == 0 && l.Tmux().Has(strings.TrimPrefix(msg.key, "/host/")) {
			m.welcome(tr("另一个终端接管了这个会话\n它仍在运行，选中后按回车可以再次显示。", "Another terminal has taken the session over\nIt keeps running. Press Enter on it to show it again."), true)
			return nil
		}
		return m.explainEnd(msg)
	}
	// Whether the session or only the connection is gone shows in the next snapshots of the machine. The focus stays on
	// the right side until then: the user may be in the middle of a sentence, and in the list its letters are commands.
	if !msg.early {
		m.welcome(" ", false)
	} // otherwise the pane still shows why it could not be attached
	return tea.Tick(2*pollGrace, func(time.Time) tea.Msg { return msg })
}

// pollGrace is a little more than machines take to notice a change.
const pollGrace = 1200 * time.Millisecond

type endedMsg struct {
	machine, key string
	pane         string // of the user's own tmux, if it belonged there
	early        bool   // it could not be shown
}

func (m *sidebar) explainEnd(msg endedMsg) tea.Cmd {
	if m.attached || m.preview.on {
		return nil // the user has opened something else in the meantime
	}
	msg.machine, msg.key = m.present(msg.machine), m.presentKey(msg.key)
	s, ok := m.find(msg.key)
	if msg.pane != "" { // by now it can show another conversation
		i := slices.IndexFunc(m.sessions(), func(v model.Session) bool { return v.Machine == msg.machine && paneID(v.Pane) == msg.pane })
		if ok = i >= 0; ok {
			s = m.sessions()[i]
		}
	}
	if ok && s.Open() && (msg.machine != "" || msg.pane != "") {
		switch {
		case m.at(msg.machine).problem != "":
			m.lost = s.Key()
			m.welcome(fmt.Sprintf(tr("与 %s 的连接已断开\n会话仍在那台机器上运行，重新连上后会自动回到这里。", "The connection to %s was lost\nThe session keeps running there and comes back here once the machine is reachable."), m.label(msg.machine)), false)
		case msg.early:
			return m.fail(errors.New(tr("无法显示这个会话，原因见右侧。在列表里按回车可以重试", "The session cannot be shown, see the right side. Press Enter in the list to try again.")))
		case msg.pane != "":
			m.welcome(tr("已从你的 tmux 会话脱离\n它仍在运行，选中后按回车可以再次打开。", "Detached from your own tmux session\nIt keeps running. Press Enter on it to open it again."), true)
		default:
			return m.display(s) // the machine is back already
		}
		return nil
	}
	m.over = msg.key
	// The focus stays where it is, because the user may still be typing; see welcome.Update.
	m.welcome(endedText(), true)
	return m.foldConsole()
}

func endedText() string {
	return tr("会话已结束\n对话保留在历史列表里，选中后按回车可以继续。没发过消息的不会留下。", "The session has ended\nIts conversation stays in the history, press Enter on it to continue. Without a message there is none.")
}

// welcome fills the right side while it shows no session. keys lets the keys typed there work as they do in the list.
func (m *sidebar) welcome(text string, keys bool) {
	m.endPreview()
	m.window.remember("", "")
	args := []string{"welcome"}
	if isLight {
		args = append(args, "--light")
	}
	if keys {
		args = append(args, "--keys")
	}
	_ = m.window.show(exec.Command(m.program, append(args, text)...))
	m.status()
}
