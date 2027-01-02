// Package ui is the part of caio the user sees: a window with the session list on the left and the native interface of
// one CLI on the right.
//
// The window is a tmux session on a server of its own. tmux draws both sides, so caio needs no terminal emulator and the
// CLI looks and behaves as it does without caio. Closing the window ends this tmux session and nothing else.
package ui

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/tmux"
)

// nameParts prepares windows of an earlier version for the configuration, which all windows share.
func nameParts(s tmux.Server) {
	out, _ := s.Run("list-panes", "-a", "-f", "#{==:#{@caio_list},}", "-F", "#{pane_index} #{pane_id}")
	for line := range strings.Lines(out) {
		if part, id, _ := strings.Cut(strings.TrimSpace(line), " "); part == "0" {
			_, _ = s.Run("set-option", "-t", id, "@caio_list", id)
		} else {
			_, _ = s.Run("set-option", "-t", id, "@caio_view", id)
		}
	}
}

// window controls the tmux session the list runs in.
type window struct {
	tmux tmux.Server
	list string // pane of the list
	view string // pane that shows a CLI
	id   string // name of the view on the machines that provide it

	given int // how often the right side and the console have been given something to run
}

func openWindow(id string) (*window, error) {
	w := &window{tmux: server(), list: os.Getenv("TMUX_PANE"), id: id}
	if w.list == "" {
		return nil, errors.New("the sidebar runs inside a caio window, start caio without arguments")
	}
	return w, nil
}

type windowState struct {
	given         int // as it was in window before tmux was asked
	viewDead      bool
	viewStatus    int  // with which it ended
	hidden        bool // the list is
	viewActive    bool // the right side has the focus
	width, height int  // of the whole window
	list          int  // width of the list

	light bool // the terminal is

	console       string // its pane, if it is open
	consoleDead   bool
	consoleActive bool // it has the focus
	consoleStatus int  // with which it ended, or 255 if it was killed
	consoleRows   int
	place         string // what it was opened for; see placeName
}

func (w *window) state() (windowState, error) {
	out, err := w.tmux.Run("list-panes", "-s", "-t", w.list, "-F", "#{pane_id} "+inView+" #{?#{"+tmux.EndedOption+"},1,#{pane_dead}} #{?#{"+tmux.EndedOption+"},#{s/^s//:"+tmux.EndedOption+"},#{?pane_dead_status,#{pane_dead_status},0}} #{pane_active} #{?#{@caio_away},1,#{window_zoomed_flag}} #{window_width} #{window_height} #{pane_width} #{pane_height} #{?#{||:#{pane_dead_signal},#{==:#{"+tmux.EndedOption+"},k}},255,0} #{?#{@caio_light},1,0} "+tmux.Unreaped+" #{@caio_place}")
	if err != nil {
		return windowState{}, err
	}
	st := windowState{given: w.given}
	for line := range strings.Lines(out) {
		f := strings.SplitN(strings.TrimSuffix(line, "\n"), " ", 14)
		if len(f) != 14 {
			continue
		}
		number := func(i int) int { n, _ := strconv.Atoi(f[i]); return n }
		st.light = number(11) == 1
		if number(12) == 1 {
			w.tmux.Reap()
		}
		if f[0] == w.list {
			st.list = number(8)
			continue
		}
		st.viewActive = st.viewActive || number(4) == 1
		st.hidden, st.width, st.height = number(5) == 1, number(6), number(7)
		if number(1) == 1 || w.view == "" {
			w.view, st.viewDead, st.viewStatus = f[0], number(2) == 1, number(3)
		} else {
			st.console, st.consoleDead, st.consoleStatus, st.consoleRows, st.place = f[0], number(2) == 1, max(number(3), number(10)), number(9), f[13]
			st.consoleActive = number(4) == 1
		}
	}
	return st, nil
}

func (w *window) outliving(c *exec.Cmd) []string {
	return w.tmux.Outliving(c.Args, w.list, signals["changed"])
}

// show replaces what the right side runs.
func (w *window) show(c *exec.Cmd) error {
	w.given++
	_, err := w.tmux.Spawn("", append([]string{"set-option", "-pu", "-t", w.view, tmux.EndedOption, ";", "respawn-pane", "-k", "-t", w.view}, w.outliving(c)...)...)
	return err
}

// paste types a text into the right side, marked as pasted, so that its line breaks do not send it.
func (w *window) paste(text string) error {
	c := w.tmux.Command("load-buffer", "-b", "caio-list", "-", ";", "paste-buffer", "-p", "-d", "-b", "caio-list", "-t", w.view)
	c.Stdin = strings.NewReader(text)
	return c.Run()
}

func (w *window) focusView() { _, _ = w.tmux.Run("select-pane", "-Z", "-t", w.view) }

// hold keeps what is typed from now on until release; see holdKeys.
func (w *window) hold() { w.tmux.Press(w.list, holdKey) }

// release lets what has been held go to the right side, or wherever the focus is now.
func (w *window) release(name string) {
	_, _ = w.tmux.Run("run-shell", "-C", "-t", w.list, `wait-for -S "`+name+`"`)
}

// focusList also brings a hidden list back.
func (w *window) focusList() { bringFocus(w.tmux, w.list) }

func bringFocus(s tmux.Server, list string) {
	_, _ = s.Run("if-shell", "-F", "-t", list, "#{@caio_away}", "run-shell -C -t "+list+strings.TrimPrefix(bringList, "run -C"), "select-pane -t "+list)
}

// hideList leaves the whole window to the right side.
func (w *window) hideList(st windowState) {
	args := []string{"if-shell", "-F", "-t", w.list, "#{pane_active}", "select-pane -t " + w.view, ";"}
	if st.console == "" {
		args = append(args, "resize-pane", "-Z", "-t", w.view)
	} else {
		args = append(args, w.sendAway(st)...)
	}
	_, _ = w.tmux.Run(args...)
}

// sendAway moves the list to a window of its own. There it keeps its size, so it need not draw itself again.
func (w *window) sendAway(st windowState) []string {
	columns := strconv.Itoa(st.list)
	return []string{"set-option", "-t", w.view, "@caio_away", columns, ";", "break-pane", "-d", "-s", w.list,
		";", "resize-window", "-t", w.list, "-x", columns, "-y", strconv.Itoa(max(1, st.height))}
}

// openConsole shows a command below the view, or in place of what the console shows.
func (w *window) openConsole(st windowState, c *exec.Cmd, place string, rows int, focus bool) error {
	w.given++
	if st.console != "" {
		args := slices.Concat([]string{"set-option", "-pu", "-t", st.console, tmux.EndedOption, ";", "respawn-pane", "-k", "-t", st.console}, w.outliving(c),
			[]string{";", "set-option", "-p", "-t", st.console, "@caio_place", place})
		if focus {
			args = append(args, ";", "select-pane", "-t", st.console)
		}
		_, err := w.tmux.Spawn("", args...)
		return err
	}
	var away []string
	if st.hidden {
		away = append(w.sendAway(st), ";")
	}
	split := []string{"split-window", "-v", "-t", w.view, "-l", strconv.Itoa(rows), "-P", "-F", "#{pane_id}"}
	if !focus {
		split = append(split, "-d")
	}
	pane, err := w.tmux.Run(slices.Concat(away, split, w.outliving(c))...)
	if err == nil {
		_, err = w.tmux.Run("set-option", "-p", "-t", pane, "@caio_place", place)
	}
	return err
}

func (w *window) focusConsole(st windowState) error {
	_, err := w.tmux.Run("select-pane", "-t", st.console)
	return err
}

// closeConsole gives its place back to the view.
func (w *window) closeConsole(st windowState) {
	args := []string{"if-shell", "-F", "-t", st.console, "#{pane_active}", "select-pane -t " + w.view, ";", "kill-pane", "-t", st.console}
	if away, _ := w.tmux.Run("display-message", "-p", "-t", w.view, "#{@caio_away}"); away != "" {
		args = append(args, ";", "join-pane", "-d", "-h", "-b", "-f", "-l", away, "-s", w.list, "-t", w.view, ";", "set-option", "-u", "-t", w.view, "@caio_away",
			";", "resize-pane", "-Z", "-t", w.view)
	}
	_, _ = w.tmux.Run(args...)
}

func (w *window) resize(columns int) {
	_, _ = w.tmux.Run("resize-pane", "-t", w.list, "-x", strconv.Itoa(columns))
}

// client is the terminal the window is in.
func (w *window) client() string {
	client, _ := w.tmux.Run("list-clients", "-t", w.list, "-F", "#{client_name}")
	client, _, _ = strings.Cut(client, "\n")
	return client
}

// message shows a text in the line below both sides, for the time in which the list is hidden.
func (w *window) message(text string, stay time.Duration) {
	if client := w.client(); client != "" {
		_, _ = w.tmux.Run("display-message", "-c", client, "-d", strconv.Itoa(int(stay.Milliseconds())), " "+literal(text))
	}
}

// typeInList passes a key typed on the right side on to the list and moves the focus there.
func typeInList(key ...string) {
	s, pane := server(), os.Getenv("TMUX_PANE")
	if list, err := s.Run("display-message", "-p", "-t", pane, "#{@caio_list}"); err == nil && pane != "" && list != "" {
		bringFocus(s, list)
		_, _ = s.Run(append([]string{"send-keys", "-t", list, signals["changed"], ";", "send-keys", "-t", list}, key...)...)
	}
}

// status fills the line below both sides, which stays visible while the list is hidden.
func (w *window) status(left, shell, right, title string) {
	_, _ = w.tmux.Run("set-option", "-t", w.list, "@caio_left", left, ";", "set-option", "-t", w.list, "@caio_shell", shell, ";", "set-option", "-t", w.list, "@caio_right", right, ";", "set-option", "-t", w.list, "@caio_title", title)
}

// remember notes what the right side shows, for a list that has to start again.
func (w *window) remember(machine, name string) {
	_, _ = w.tmux.Run("set-option", "-t", w.list, "@caio_machine", machine, ";", "set-option", "-t", w.list, "@caio_host", name)
}

func (w *window) recall() (machine, name string) {
	machine, _ = w.tmux.Run("show-options", "-qv", "-t", w.list, "@caio_machine")
	name, _ = w.tmux.Run("show-options", "-qv", "-t", w.list, "@caio_host")
	return machine, name
}

func (w *window) close() { _, _ = w.tmux.Run("kill-session", "-t", w.list) }
