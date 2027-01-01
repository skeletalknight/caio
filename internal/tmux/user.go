package tmux

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// UserPane is a pane of the tmux server the user runs without caio.
type UserPane struct {
	PID    int
	Target string // "session:@window.%pane"
}

// UserPanes lists the panes of the user's default tmux server, if there is one.
func UserPanes() []UserPane {
	c := exec.Command("tmux", "-u", "list-panes", "-a", "-F", "#{pane_pid} #{@caio_view} #{session_name}:#{window_id}.#{pane_id}")
	c.Env = CleanEnv() // without TMUX, which could point to another server
	out, err := c.Output()
	if err != nil {
		return nil
	}
	var panes []UserPane
	seen := map[int]bool{}
	for line := range strings.Lines(string(out)) {
		f := strings.SplitN(strings.TrimSuffix(line, "\n"), " ", 3)
		if len(f) != 3 || f[1] != "" {
			continue // a session UserScript has made
		}
		target := f[2]
		// A window shared by a group of sessions is listed once for each of them.
		if n, err := strconv.Atoi(f[0]); err == nil && !seen[n] {
			seen[n] = true
			panes = append(panes, UserPane{n, target})
		}
	}
	return panes
}

// UserScript is a shell command that shows a pane of the user's own tmux. It joins the session as a second member of a
// group with an active pane of its own, so that nothing changes in another terminal, and leaves no trace afterwards.
// tmux 3.8 has dropped the active pane of its own, so there the pane also becomes the active one in the other terminal.
func UserScript(target, name string) (string, error) {
	i := strings.LastIndex(target, ":@")
	if i < 0 {
		return "", fmt.Errorf("bad tmux target %q", target)
	}
	window, pane, ok := strings.Cut(target[i+1:], ".")
	if !ok {
		return "", fmt.Errorf("bad tmux target %q", target)
	}
	// TMUX names the server of the window this runs in, and a command without -L would go there.
	return fmt.Sprintf(`unset TMUX TMUX_PANE; exec tmux -u new-session -f active-pane -t %s -s %s \; set-option @caio_view 1 \; set-option destroy-unattached on \; select-window -t %s \; select-pane -t %s`,
		quote("="+target[:i]), quote(name), quote(name+":"+window), quote(pane)), nil
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
