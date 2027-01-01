package host

import (
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/tmux"
)

func (h *Host) ensureServer() error {
	if err := config.WriteFile(h.tmux.Conf, []byte(h.conf())); err != nil {
		return err
	}
	if _, err := tmux.Version(); err != nil {
		return err
	}
	if h.tmux.Running() {
		h.tmux.Reload() // sessions outlive caio updates, so a running server gets the current settings too
		return nil
	}
	// The server is about to start. This is the last chance to notice which sessions ended with the one before.
	h.mu.Lock()
	defer h.mu.Unlock()
	track(false, nil, time.Now())
	return nil
}

// Refresh gives the running sessions the settings of this version of caio, which may be newer than they are.
func (h *Host) Refresh() {
	if h.tmux.Running() {
		_ = h.ensureServer()
	}
}

// conf is the configuration of the server that runs the sessions. It must stay invisible: no status bar and no prefix
// key, so that every key reaches the CLI. The server stays when its last session ends; see panes.
func (h *Host) conf() string {
	return `# Written by caio. Changes are overwritten.
set -s exit-empty off
set -g status off
set -g prefix None
set -g prefix2 None
set -g mouse on
set -s escape-time 0
set -s extended-keys on
set -g focus-events on
set -s set-clipboard on
set -g allow-passthrough on
set -g default-terminal tmux-256color
set -as terminal-features ',*:extkeys:sync:clipboard:hyperlinks:RGB:usstyle'
set -g history-limit 20000
set -g window-size latest
set -g detach-on-destroy on
set -g remain-on-exit failed
set-hook -g pane-died { ` + h.tmux.Ended() + ` }
set -g remain-on-exit-format ''
set -g set-titles on
set -g set-titles-string '#{pane_title}'
unbind -a -T root
bind -T root WheelUpPane if -F '#{||:#{alternate_on},#{||:#{pane_in_mode},#{mouse_any_flag}}}' 'send -M' 'copy-mode -e'
bind -T root WheelDownPane send -M
bind -T root MouseDown1Pane 'select-pane -t =; send -M'
bind -T root MouseDrag1Pane if -F '#{||:#{pane_in_mode},#{mouse_any_flag}}' 'send -M' 'copy-mode -M'
bind -T root C-z ` + undo + `
` + leaving + scrolling + tmux.ExtendedKeys
}

// undo is what Ctrl+Z does. The CLIs would suspend themselves, but there is no shell to bring them back: the one that has
// started them ends, and they end with it. Claude Code has a key to undo typing, which is what the key means elsewhere.
// In a console the shell is there, so there the key does what it always does.
const undo = `if -F '#{==:#{@caio_cli},claude}' 'send-keys C-_' 'if -F "#{!=:#{` + consoleOption + `},}" "send-keys C-z"'`

// scrolling makes tmux behave like a plain terminal after the user has scrolled back: any key goes to the CLI and returns
// to its latest output. By default tmux would take what is typed for commands until the end is reached.
var scrolling = func() string {
	// Before 3.8 tmux treats a change of the focus as a key, which must not end scrolling. The hooks run just before that key
	// and mark the pane for a moment. tmux 3.3 does not have them.
	conf := `%if "#{m:*3.[4-7]*,#{version}}"
set-hook -g client-focus-in { if -F '#{pane_in_mode}' { set -pF @caio_focus '#{e|+:0#{@caio_focus},1}' ; run -b -d 0.1 -C 'set -pu -t "#{pane_id}" @caio_focus' } }
set-hook -g client-focus-out { if -F '#{pane_in_mode}' { set -pF @caio_focus '#{e|+:0#{@caio_focus},1}' ; run -b -d 0.1 -C 'set -pu -t "#{pane_id}" @caio_focus' } }
%endif
`
	for _, table := range []string{"copy-mode", "copy-mode-vi"} {
		conf += strings.ReplaceAll(`unbind -a -T TABLE
bind -T TABLE Any if -F '#{==:#{mouse_x},}' { if -F '#{e|>:0#{@caio_focus},0}' { set -pF @caio_focus '#{e|-:0#{@caio_focus},1}' } { send -X cancel ; send-keys } }
bind -T TABLE C-z { send -X cancel ; UNDO }
bind -T TABLE Escape send -X cancel
bind -T TABLE PPage send -X page-up
bind -T TABLE NPage send -X page-down
bind -T TABLE WheelUpPane { select-pane ; send -X -N 5 scroll-up }
bind -T TABLE WheelDownPane { select-pane ; send -X -N 5 scroll-down }
bind -T TABLE MouseDown1Pane { select-pane ; send -X clear-selection }
bind -T TABLE MouseDrag1Pane { select-pane ; send -X begin-selection }
bind -T TABLE MouseDragEnd1Pane if -F '#{==:#{scroll_position},0}' 'send -X copy-pipe-and-cancel' 'send -X copy-pipe-no-clear'
bind -T TABLE DoubleClick1Pane { select-pane ; send -X select-word ; send -X copy-pipe-no-clear }
bind -T TABLE TripleClick1Pane { select-pane ; send -X select-line ; send -X copy-pipe-no-clear }
`, "TABLE", table)
		conf = strings.ReplaceAll(conf, "UNDO", undo)
	}
	return conf
}()
