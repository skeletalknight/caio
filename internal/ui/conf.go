package ui

import (
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/tmux"
)

func server() tmux.Server {
	return tmux.Server{Socket: host.Socket() + "-ui", Conf: filepath.Join(config.StateDir(), host.Socket()+"-ui.conf")}
}

// signals are keys no person presses. The shortcuts that work inside a CLI are tmux key bindings, and this is how they
// reach the list without starting a process for every key press.
var signals = map[string]string{
	"next":         "S-F5",
	"previous":     "S-F6",
	"waiting":      "S-F7",
	"changed":      "S-F8", // the window looks different now
	"dragged":      "S-F9", // the user has moved the border
	"new":          "S-F10",
	"new here":     "S-F11", // the same, while the focus is on the right side
	"console":      "C-F10",
	"console here": "C-F11",
	"console done": "C-F12", // from inside the console
	"files":        "C-F8",
	"files here":   "C-F9",
	"files there":  "C-F7", // from inside the console
	"hide":         "S-F12",
	"settle":       "C-F6", // see holdKeys
	"settle small": "C-F5", // the same for the switcher
	"search":       "C-S-F10",
	"search here":  "C-S-F11",
	"1":            "C-S-F1", "2": "C-S-F2", "3": "C-S-F3", "4": "C-S-F4", "5": "C-S-F5", "6": "C-S-F6", "7": "C-S-F7", "8": "C-S-F8", "9": "C-S-F9", // the session with this number
}

// The parts of the window, as the line below them calls them.
func focusList() string { return tr("列表", "list") }

func focusView() string { return tr("会话", "session") }

func focusConsole() string { return tr("终端", "shell") }

// The window has the list on the left and the view of a session on the right, with the console below the view if it is open.
// Their places change, so options of the window hold which pane is which. What is neither the list nor the view is the
// console.
//
// To hide the list, tmux makes the view fill the window. With a console that would hide the console, too, so then the list
// moves to a window of its own, which nobody sees. @caio_away is its width as long as it is there.
const (
	inList    = `#{==:#{pane_id},#{@caio_list}}`
	inView    = `#{==:#{pane_id},#{@caio_view}}`
	inConsole = `#{==:#{||:` + inList + `,` + inView + `},0}`

	toList    = `run -C "select-pane -t '#{@caio_list}'"`
	toView    = `run -C "select-pane -t '#{@caio_view}'"`
	bringList = `run -C "join-pane -h -b -f -l '#{@caio_away}' -s '#{@caio_list}' -t '#{@caio_view}' ; set-option -u @caio_away"`
	showList  = `if -F '#{@caio_away}' { ` + bringList + ` } { ` + toList + ` }`
)

// tellList presses a key that no person presses.
func tellList(signal string) string {
	return `run -C "send-keys -t '#{@caio_list}' ` + signals[signal] + `"`
}

// A machine needs time to show another session on the right side, and a far one needs more. What is typed meanwhile must not
// go to the session before. So tmux keeps all keys, in order, until the list says that the other session is there. Should it
// never say so, they go on after holdLimit.
//
// For that, the key asks the list to tell, and then waits for a channel of tmux. Every time has a channel of its own, because
// tmux remembers a signal nobody has waited for. The time limit needs a process: the commands of tmux itself would wait
// behind the keys. A list of an earlier version does not know all this, and then nothing waits.
const (
	holdLimit = 2 // seconds
	turnName  = `caio-#{@caio_list}-#{@caio_turn}`
	stepName  = `caio-#{@caio_list}-#{@caio_step}`
	endName   = `caio-#{@caio_list}-#{@caio_end}`

	// No person presses these, either. They go through the bindings of tmux, and what is typed after them waits.
	holdKey = "User0"
	endKey  = "User1" // waits for the switcher and not for the list
)

func holdKeys() string {
	return fmt.Sprintf(`if -F '#{@caio_holds}' { %s ; set -F @caio_turn '#{e|+:#{@caio_turn},1}' ; %s }`, tellList("settle"), waitFor(turnName))
}

// waitFor is the piece of configuration that waits.
func waitFor(name string) string {
	return fmt.Sprintf(`run -b -d %d '%s' ; run -C 'wait-for "%s"'`, holdLimit, letGo(name), name)
}

// letGo is a shell command that lets the keys go on.
func letGo(name string) string {
	return fmt.Sprintf(`tmux -L %s wait-for -S "%s"`, server().Socket, name)
}

// conf is the configuration of the window.
func conf(c config.Config) string {
	var b strings.Builder
	b.WriteString(`# Written by caio. Changes are overwritten.
set -g prefix None
set -g prefix2 None
set -g mouse on
set -s escape-time 0
set -s extended-keys on
set -g focus-events on
set -s set-clipboard on
set -g allow-passthrough on
set -g default-terminal tmux-256color
set -as terminal-features ',*:extkeys:sync:clipboard:hyperlinks:usstyle'
set -g history-limit 0
set -g base-index 0
set -g pane-base-index 0
set -g remain-on-exit on
set -g remain-on-exit-format ''
set -g status-position bottom
set -g status-interval 0
set -g status-left-length 200
set -g status-right-length 80
set -g status-right '#{E:@caio_note}#{E:@caio_right}'
set -g window-status-format ''
set -g window-status-current-format ''
set -g set-titles on
set -g set-titles-string '#{@caio_title}'
set -g monitor-bell on
set -g bell-action any
set -g visual-bell off
unbind -a -T root
bind -T root MouseDrag1Pane if -F '#{||:#{pane_in_mode},#{mouse_any_flag}}' 'send -M' ''
bind -T root MouseDrag1Border 'resize-pane -M'
bind -T root WheelUpPane 'send -M'
bind -T root WheelDownPane 'send -M'
`)
	// What is bright has the focus: the line between the sides belongs to the right one, the list lights up by itself. tmux
	// decides, so it changes at once, and the word below also tells while the list is hidden.
	fmt.Fprintf(&b, `set -g pane-border-lines heavy
set -g pane-border-indicators off
set -g pane-border-style 'fg=%[1]s'
set -g pane-active-border-style 'fg=#{?%[2]s,%[1]s,%[3]s}'
set -g status-style 'bg=%[4]s,fg=%[5]s'
set -g message-style 'bg=%[4]s,fg=%[6]s'
set -g status-left '#[range=user|focus]#[fg=%[7]s,bg=%[8]s,bold] #{?%[2]s,%[9]s,#{?%[10]s,%[11]s,%[12]s}} #[norange]#[default]#{?%[13]s,#{E:@caio_shell},#{E:@caio_left}}'
`, themed(func(p palette) string { return p.line }), inList, themed(func(p palette) string { return p.accent }),
		themed(func(p palette) string { return p.bar }), themed(func(p palette) string { return p.barText }), themed(func(p palette) string { return p.warning }),
		themed(func(p palette) string { return p.onTag }), themed(func(p palette) string { return p.tag }),
		focusList(), inView, focusView(), focusConsole(), inConsole)
	// A selection vanishes when the button is released, so something else has to say that it was copied. Not every terminal
	// lets a program fill the clipboard, but on a Mac there is another way.
	clipboard := ""
	if runtime.GOOS == "darwin" {
		clipboard = fmt.Sprintf(" ; run -b 'tmux -L %s save-buffer - | LC_ALL=en_US.UTF-8 pbcopy'", server().Socket)
	}
	fmt.Fprintf(&b, "set-hook -g pane-set-clipboard { set @caio_note ' #[fg=%s]✓ %s#[default] ' ; run -b -d 1.6 -C 'set -u -t \"=#{session_name}:\" @caio_note'%s }\n",
		themed(func(p palette) string { return p.success }), tr("已复制", "copied"), clipboard)
	if c.Theme == "" { // the terminal follows the time of day, for example
		b.WriteString("%if \"#{m/r:^3\\\\.([6-9]|[1-9][0-9])|^[4-9],#{version}}\"\nset-hook -g client-light-theme 'set @caio_light 1'\nset-hook -g client-dark-theme 'set -u @caio_light'\n%endif\n")
	}
	fmt.Fprintf(&b, "bind -T root MouseDown1Pane { select-pane -t = ; send -M ; %s }\n", tellList("changed"))
	fmt.Fprintf(&b, "bind -T root MouseDragEnd1Border { %s }\n", tellList("dragged"))
	b.WriteString(tmux.ExtendedKeys)
	jump := func(signal string) string {
		return fmt.Sprintf("if -F '%s' { %s } ; %s ; %s", inConsole, toView, tellList(signal), holdKeys())
	}
	// tmux itself knows best which side has the focus and whether the list is hidden. The list would decide on what it
	// saw up to a second ago. Selecting a hidden pane brings it back.
	change := fmt.Sprintf("if -F '%s' { %s } { %s } ; %s", inList, toView, showList, tellList("changed"))
	bring := func(action string) string {
		return fmt.Sprintf("if -F '%s' { %s } { %s ; %s }", inList, tellList(action), showList, tellList(action+" here"))
	}
	where := func(action, there string) string {
		return fmt.Sprintf("if -F '%s' { %s } { if -F '%s' { %s } { %s } }", inList, tellList(action), inView, tellList(action+" here"), tellList(there))
	}
	does := map[string]string{
		"next": jump("next"), "previous": jump("previous"), "waiting": jump("waiting"), "focus": change,
		// Who brings the list back wants to use it, so the focus goes there. Who hides it goes on where the focus is.
		"collapse": fmt.Sprintf("if -F '#{||:#{window_zoomed_flag},#{@caio_away}}' { %s } { if -F '%s' { %s } ; if -F '#{==:#{window_panes},3}' { %s } { %s } } ; %s",
			showList, inList, toView, tellList("hide"), `run -C "resize-pane -Z -t '#{@caio_view}'"`, tellList("changed")),
		"new": bring("new"), "search": bring("search"), "console": where("console", "console done"), "files": where("files", "files there"),
	}
	fmt.Fprintf(&b, "bind -T root %s { %s }\nbind -T root %s { %s }\n", holdKey, holdKeys(), endKey, waitFor(endName))
	for n := 1; n <= 9; n++ {
		fmt.Fprintf(&b, "bind -T root M-%d { %s }\n", n, jump(strconv.Itoa(n)))
	}
	// The keys the user has chosen come last, because they win over the ones of caio.
	for _, own := range []bool{false, true} {
		for _, action := range slices.Sorted(maps.Keys(does)) {
			if (c.Keys[action] != "") == own {
				for _, k := range c.Bound(action) {
					fmt.Fprintf(&b, "bind -T root %s { %s }\n", quoteKey(k), does[action])
				}
			}
		}
	}
	// What stands in the line below can be clicked. Before 3.4 tmux knows only its two ends.
	fmt.Fprintf(&b, "bind -T root MouseDown1Status { if -F '#{==:#{mouse_status_range},waiting}' { %s } { if -F '#{==:#{mouse_status_range},focus}' { %s } } }\n", jump("waiting"), change)
	fmt.Fprintf(&b, "bind -T root MouseDown1StatusLeft { %s }\nbind -T root MouseDown1StatusRight { %s }\n", change, change)
	// The list restarts by itself should it ever fail. The right side is the list's business.
	fmt.Fprintf(&b, "set-hook -g pane-died { if -F '%s' { respawn-pane } { %s ; %s } }\n", inList, server().Ended(), tellList("changed"))
	return b.String()
}

func quoteKey(k string) string { return "'" + strings.ReplaceAll(k, "'", "") + "'" }

// literal keeps tmux from expanding "#", which can even run commands, and "%", which stands for parts of a date.
var literal = strings.NewReplacer("#", "##", "%", "%%").Replace
