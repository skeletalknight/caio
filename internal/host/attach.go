package host

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/tmux"
)

// View makes the terminal that shows a view display another session. A view is one right-hand pane of one UI.
func (h *Host) View(view, name string) error {
	if !goodView.MatchString(view) {
		return errBadView
	}
	if !h.tmux.Has(name) {
		return errGone
	}
	// The process id tells the terminal from another one that has got the same name since.
	out, err := h.tmux.Run("display-message", "-p", "-t", "="+name+":", "#{"+viewOption(view)+"}", ";", "list-clients", "-F", "#{client_tty} #{client_pid}")
	if err != nil {
		return err
	}
	lines := strings.Split(out, "\n")
	if lines[0] == "" || !slices.Contains(lines[1:], lines[0]) {
		return errors.New("the view is not attached")
	}
	tty, _, _ := strings.Cut(lines[0], " ")
	_, err = h.tmux.Run("switch-client", "-c", tty, "-t", "="+name)
	return err
}

// AttachScript is a shell command that shows a session in the terminal it runs in. If caio runs the session, it also
// registers the terminal as a view, which View can then switch to other sessions.
func AttachScript(view string, s model.Session) (string, error) {
	if !goodView.MatchString(view) {
		return "", errBadView
	}
	if s.Host == "" {
		return tmux.UserScript(s.Pane, "caio-"+view+"-"+randomID()[:4])
	}
	t := "tmux -u -L " + quote(Socket())
	// After a lost connection the machine may keep the old terminal of this view for hours. While it is there, its session
	// counts as watched. The process id tells it from another terminal that has got the same name since.
	// With TMUX set, tmux refuses a terminal that has the name of one a failed session had before.
	return fmt.Sprintf(`unset TMUX TMUX_PANE; old=$(%[1]s show-options -gqv %[2]s); case "$old" in ?*) %[1]s list-clients -F "#{client_tty} #{client_pid}" | grep -qxF "$old" && %[1]s detach-client -t "${old%% *}";; esac; `+
		`%[1]s set-option -g %[2]s "$(tty) $$" && exec %[1]s attach-session -t %[3]s`, t, viewOption(view), quote("="+s.Host)), nil
}

// The name of a view becomes part of a script. It can come from another machine.
var goodView = regexp.MustCompile(`^[0-9a-z]{1,32}$`)

var errBadView = errors.New("bad name of a view")

func viewOption(view string) string { return "@caio_view_" + view }
