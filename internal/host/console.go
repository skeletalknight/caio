package host

import (
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/proc"
)

// A console is a shell for commands that are no business of an agent. There is at most one for each directory, started when
// it is asked for first. It runs next to the sessions, but has no CLI, so it is in no list.

const consoleOption = "@caio_console" // holds its directory

// leaveOption is set if Esc at the prompt ends the terminal that shows a console. The shell goes on.
const leaveOption = "@caio_leave"

// leaving is what Esc does. Programs that run in a console, such as an editor, need it themselves.
const leaving = `bind -T root Escape if -F '#{&&:#{` + leaveOption + `},#{m/r:^(ba|z|fi|da|k|mk|c|tc|elvi|xon|pw)?sh$|^nu$,#{pane_current_command}}}' detach-client 'send-keys Escape'
`

// Console returns the tmux session of the console of a directory. leave says that Esc is a way out of it.
func (h *Host) Console(dir string, leave bool) (string, error) {
	unlock, err := lockOpening()
	if err != nil {
		return "", err
	}
	defer unlock()
	if dir = expand(dir); !strings.HasPrefix(dir, "/") {
		dir = homeDir()
	}
	for !isDir(dir) && len(dir) > 1 {
		dir = filepath.Dir(dir)
	}
	real := resolve(dir)
	if err := h.ensureServer(); err != nil {
		return "", err
	}
	way := ""
	if leave {
		way = "1"
	}
	out, _ := h.tmux.Run("list-sessions", "-F", "#{session_name} #{"+consoleOption+"}")
	for line := range strings.Lines(out) {
		if name, at, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " "); at == real {
			_, _ = h.tmux.Run("set-option", "-t", "="+name+":", leaveOption, way)
			return name, nil
		}
	}
	name := "console-" + randomID()
	login := "-l"
	if h.csh() {
		login = "-i"
	}
	_, err = h.tmux.RunIn(dir, "new-session", "-d", "-s", name, "-x", "100", "-y", "24", h.shell(), login,
		";", "set-option", "-t", "="+name+":", consoleOption, real,
		";", "set-option", "-t", "="+name+":", leaveOption, way,
		";", "set-option", "-w", "-t", "="+name+":", "remain-on-exit", "off") // it is over with the shell, whatever its last command returned
	return name, err
}

const (
	consoleIdle = 12 * time.Hour
	sweepEvery  = 10 * time.Minute
)

// sweep ends the consoles that nobody has used for long. One in which something runs stays, and so does one that has
// written something since.
func (h *Host) sweep(now time.Time) {
	if now.Sub(h.sweptAt) < sweepEvery {
		return
	}
	h.sweptAt = now
	out, _ := h.tmux.Run("list-panes", "-a", "-f", "#{&&:#{!=:#{"+consoleOption+"},},#{==:#{session_attached},0}}", "-F", "#{session_name} #{pane_pid} #{session_created} #{session_last_attached} #{window_activity}")
	var tree proc.Tree
	for line := range strings.Lines(out) {
		f := strings.Fields(line)
		var last int64
		for _, v := range f[min(len(f), 2):] {
			n, _ := strconv.ParseInt(v, 10, 64)
			last = max(last, n)
		}
		if len(f) < 3 || now.Sub(time.Unix(last, 0)) < consoleIdle {
			continue
		}
		shell, _ := strconv.Atoi(f[1])
		if tree == nil {
			if tree = proc.ReadTree(); tree == nil {
				return
			}
		}
		if busy := slices.Contains(slices.Collect(maps.Values(tree)), shell); !busy {
			_, _ = h.tmux.Run("kill-session", "-t", "="+f[0])
		}
	}
}
