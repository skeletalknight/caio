package ui

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/tmux"
)

// The switcher is a small window in the corner. While the list is hidden, it shows for a moment between which sessions the
// shortcuts move. It is a popup of tmux, which takes the whole keyboard, so its process passes every key on: those of caio
// to the list, and all others to the session.

const (
	switcherStays = 1500 * time.Millisecond // after the last step
	switcherWidth = 46
	// switcherQuiet is how long it stays after a letter for the session. What reaches it in the very moment it closes is lost in
	// tmux, and on a busy computer that moment is long enough for the next letter. So it does not close while somebody types,
	// but at the first pause.
	switcherQuiet = 300 * time.Millisecond
	switcherRaw   = 120 * time.Millisecond // until it has surely taken over the terminal
)

// switcherView is what the list tells the switcher, through a file that both look at.
type switcherView struct {
	Lines []string  `json:"lines"`
	Until time.Time `json:"until"`
}

func switcherPath(window string) string {
	return filepath.Join(config.StateDir(), host.Socket()+"-switcher-"+window+".json")
}

func readSwitcher(window string) (v switcherView, ok bool) {
	raw, err := os.ReadFile(switcherPath(window))
	return v, err == nil && json.Unmarshal(raw, &v) == nil && time.Now().Before(v.Until)
}

// switcherDone says that the small window has gone.
type switcherDone struct{}

// switcher shows the small window, or what has changed in it.
func (m *sidebar) switcher(list []model.Session, at int) tea.Cmd {
	n := min(switcherWidth, m.win.width) - 2
	rows := min(len(list), max(1, m.height-3))
	top := max(0, min(at-rows/2, len(list)-rows))
	v := switcherView{Until: time.Now().Add(switcherStays)}
	for i, s := range list[top : top+rows] {
		sign, style := m.marker(s)
		number := " "
		if top+i < 9 {
			number = itoa(top + i + 1)
		}
		name := " " + fit(title(s), n-6-width(string(s.CLI))) + " "
		if top+i == at {
			on := func(st lipgloss.Style) lipgloss.Style { return st.Background(selectedColor) }
			v.Lines = append(v.Lines, on(accent).Render("▌")+on(plain).Render(number+" ")+on(style).Render(sign)+on(strong).Render(name)+on(cliStyle(s.CLI)).Render(string(s.CLI)+" "))
		} else {
			v.Lines = append(v.Lines, faint.Render(" "+number+" ")+style.Render(sign)+plain.Render(name)+cliStyle(s.CLI).Render(string(s.CLI)))
		}
	}
	raw, err := json.Marshal(v)
	if err != nil || config.WriteFile(switcherPath(m.window.id), raw) != nil || m.switching {
		return nil
	}
	return m.openSwitcher(len(v.Lines))
}

func (m *sidebar) openSwitcher(lines int) tea.Cmd {
	m.switching = true
	w, program, columns := *m.window, m.program, min(switcherWidth, m.win.width)
	return func() tea.Msg {
		if client := w.client(); client != "" {
			// What was typed until now still waits; see holdKeys. Since tmux 3.8 these keys, too, go to the small window once it
			// is open. So they go on in the same moment, or they would come after the ones that are typed into it.
			// The command lasts until the small window closes.
			_, _ = w.tmux.Run("if-shell", "-F", "-t", w.list, tmux.Before38, "", "run-shell -C -t "+w.list+" 'wait-for -S \""+turnName+"\"'", ";", "display-popup", "-E", "-c", client, "-t", w.view, "-x", "0", "-y", "0", "-w", strconv.Itoa(columns), "-h", strconv.Itoa(lines+2),
				"-b", "rounded", "-S", "fg=colour"+colors.faint, "-T", " "+keyName(m.config.Key("previous"))+" "+keyName(m.config.Key("next"))+" ", program, "switcher", w.id, w.list, w.view, client)
		}
		return switcherDone{}
	}
}

// switcherClosed opens the small window again if a key was pressed just when its time was over.
func (m *sidebar) switcherClosed() tea.Cmd {
	m.switching = false
	if v, ok := readSwitcher(m.window.id); ok && m.win.hidden {
		return m.openSwitcher(len(v.Lines))
	}
	_ = os.Remove(switcherPath(m.window.id))
	return nil
}

// switcher is the process in the small window.
type switcher struct {
	config           config.Config
	window           string
	list, view       string // panes
	client           string
	began            time.Time // to read keys
	closing          bool
	lines            []string
	typed            [][]string    // arguments of send-keys, not passed on yet
	last             time.Time     // of these keys
	end              string        // names the channel on which tmux waits for this process at its end
	steps            []string      // signals for the list, not sent yet
	settled          chan struct{} // closed when the right side shows the session that was asked for last
	columns, visible int
}

// Switcher runs until the time is over, or a key comes that is not about switching.
func Switcher(c config.Config, args []string) error {
	signal.Ignore(syscall.SIGHUP) // tmux sends it when it closes the window, and a last key may still have to be passed on
	s := switcher{config: c, window: args[0], list: args[1], view: args[2], client: args[3], began: time.Now(), end: "end" + strconv.Itoa(os.Getpid())}
	last, err := tea.NewProgram(s.ask()).Run() // the step that has opened the window may not be done yet
	if s, ok := last.(switcher); ok {
		if s.finish(); s.closing {
			return nil // it has lost its terminal, which was meant
		}
	}
	return err
}

func (s switcher) Init() tea.Cmd { return s.look() }

type lookMsg struct{}

func (s switcher) look() tea.Cmd {
	return tea.Tick(20*time.Millisecond, func(time.Time) tea.Msg { return lookMsg{} })
}

func (s switcher) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.columns, s.visible = msg.Width, msg.Height
	case lookMsg:
		if s.closing {
			return s.finish(), tea.Quit
		}
		if s.waits() { // for the list, and so does what was typed
			return s, s.look()
		}
		if len(s.steps) > 0 {
			return s.ask(), s.look()
		}
		s = s.pass()
		v, ok := readSwitcher(s.window)
		if ok {
			s.lines = v.Lines
		}
		if s.last.IsZero() && !ok || !s.last.IsZero() && time.Since(s.last) > switcherQuiet {
			return s.close()
		}
		return s, s.look()
	case tea.PasteMsg:
		s = s.pass().await()
		_ = (&window{tmux: server(), view: s.view}).paste(msg.Content)
		s.last = time.Now()
	case tea.KeyPressMsg:
		if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			if n := len(s.typed); n > 0 && s.typed[n-1][0] == "-l" {
				s.typed[n-1] = []string{"-l", s.typed[n-1][1] + msg.Text}
			} else {
				s.typed = append(s.typed, []string{"-l", msg.Text})
			}
			s.last = time.Now()
			return s, nil
		}
		key := tmuxKey(msg.Keystroke())
		// Until this process has taken over the terminal, that turns Enter into a line feed.
		if key == "C-j" && time.Since(s.began) < switcherRaw {
			key = "Enter"
		}
		switch s.action(key) {
		case "next":
			s, s.last = s.step("next"), time.Time{}
		case "previous":
			s, s.last = s.step("previous"), time.Time{}
		case "waiting":
			s, s.last = s.step("waiting"), time.Now()
		case "focus", "collapse": // the list is hidden, so both bring it back
			s = s.pass()
			bringFocus(server(), s.list)
			s.run("send-keys", "-t", s.list, signals["changed"])
			s.last = time.Now()
			return s.close()
		case "console", "files":
			s, s.last = s.pass(), time.Now()
			next, cmd := s.close() // there can be only one popup
			s.run("send-keys", "-t", s.list, signals[s.action(key)+" here"])
			return next, cmd
		case "new", "search":
			s = s.pass()
			bringFocus(server(), s.list)
			s.run("send-keys", "-t", s.list, signals[s.action(key)+" here"])
			s.last = time.Now()
			return s.close()
		default:
			if n, ok := strings.CutPrefix(key, "M-"); ok && len(n) == 1 && n >= "1" && n <= "9" { // which it shows
				s, s.last = s.step(n), time.Now()
				return s, nil
			}
			s.typed, s.last = append(s.typed, []string{key}), time.Now()
		}
	}
	return s, nil
}

func (s switcher) View() tea.View {
	v := tea.NewView(strings.Join(s.lines[:min(len(s.lines), max(0, s.visible))], "\n"))
	v.AltScreen = true
	return v
}

func (s switcher) run(args ...string) { _, _ = server().Run(args...) }

// step tells the list to show another session. While it is at the one before, more steps come together, so that a far machine
// does not have to follow each of them.
func (s switcher) step(signal string) switcher {
	s = s.pass()
	s.steps = append(s.steps, signals[signal])
	if s.waits() {
		return s
	}
	return s.ask()
}

// ask sends the steps to the list, which tells when the right side shows the session; see holdKeys.
func (s switcher) ask() switcher {
	id := strconv.FormatInt(time.Now().UnixNano(), 10)
	name := "caio-" + s.list + "-" + id
	command := []string{"if-shell", "-F", "-t", s.list, "#{@caio_holds}", fmt.Sprintf(`set-option -t %[1]s @caio_step %[2]s ; send-keys -t %[1]s %[3]s %[4]s ; run-shell -b -d %[5]d '%[6]s' ; wait-for "%[7]s"`,
		s.list, id, strings.Join(s.steps, " "), signals["settle small"], holdLimit, letGo(name), name)}
	if len(s.steps) > 0 { // a list of an earlier version
		command = append(command, "send-keys -t "+s.list+" "+strings.Join(s.steps, " "))
	}
	settled := make(chan struct{})
	go func() {
		defer close(settled)
		s.run(command...)
	}()
	s.steps, s.settled = nil, settled
	return s
}

// waits tells whether the list is still at it.
func (s switcher) waits() bool {
	select {
	case <-s.settled:
		return false
	default:
		return s.settled != nil
	}
}

// await returns when all steps are done.
func (s switcher) await() switcher {
	for {
		if s.settled != nil {
			<-s.settled
		}
		if len(s.steps) == 0 {
			return s
		}
		s = s.ask()
	}
}

// pass sends what has been typed to the session.
func (s switcher) pass() switcher {
	if len(s.typed) > 0 {
		s = s.await()
	}
	for _, keys := range s.typed {
		if keys[len(keys)-1] == ";" { // alone it would separate commands
			keys = []string{"-H", "3b"}
		}
		s.run(append([]string{"send-keys", "-t", s.view}, keys...)...)
	}
	s.typed = nil
	return s
}

// close lets tmux take the window away while this process still reads. If the process ended first, what is typed until tmux
// notices would be lost. In the same moment tmux begins to keep the keys, which now come to it again: the ones this process
// has got before go first.
func (s switcher) close() (tea.Model, tea.Cmd) {
	if !s.last.IsZero() {
		_ = os.Remove(switcherPath(s.window)) // so the list does not open it again
	}
	s = s.pass()
	s.closing = true
	server().Press(s.list, endKey, "set-option", "-t", s.list, "@caio_end", s.end, ";", "display-popup", "-C", "-c", s.client, ";")
	return s, s.look()
}

// finish passes on the last keys and lets tmux go on with the ones after them.
func (s switcher) finish() switcher {
	s = s.pass().await()
	s.run("wait-for", "-S", "caio-"+s.list+"-"+s.end)
	return s
}

// action is what a key does everywhere in caio. As in conf, the keys the user has chosen win.
func (s switcher) action(key string) string {
	for _, own := range []bool{true, false} {
		for _, action := range slices.Sorted(maps.Keys(config.Actions)) {
			if (s.config.Keys[action] != "") == own && slices.ContainsFunc(s.config.Bound(action), func(k string) bool { return sameKey(k, key) }) {
				return action
			}
		}
	}
	return ""
}

// tmuxKey turns the name of a key, such as "ctrl+alt+up", into the one tmux knows.
func tmuxKey(name string) string {
	prefix := ""
	for _, m := range [][2]string{{"ctrl+", "C-"}, {"alt+", "M-"}, {"shift+", "S-"}} {
		if rest, ok := strings.CutPrefix(name, m[0]); ok && rest != "" {
			name, prefix = rest, prefix+m[1]
		}
	}
	if known := map[string]string{"up": "Up", "down": "Down", "left": "Left", "right": "Right", "enter": "Enter", "esc": "Escape", "tab": "Tab", "space": "Space",
		"backspace": "BSpace", "delete": "DC", "insert": "IC", "home": "Home", "end": "End", "pgup": "PPage", "pgdown": "NPage"}[name]; known != "" {
		name = known
	} else if len(name) > 1 && name[0] == 'f' {
		name = strings.ToUpper(name)
	}
	if prefix+name == "S-Tab" {
		return "BTab"
	}
	return prefix + name
}

// sameKey compares two keys in the notation of tmux, which has several names for some.
func sameKey(a, b string) bool {
	plain := func(k string) string {
		if len(k) == 2 && k[0] == '^' {
			k = "C-" + strings.ToLower(k[1:])
		}
		var modifiers []string
		for len(k) > 2 && k[1] == '-' {
			modifiers, k = append(modifiers, strings.ToUpper(k[:1])), k[2:]
		}
		if len(k) > 1 {
			k = strings.ToLower(k)
			if same := map[string]string{"pageup": "ppage", "pgup": "ppage", "pagedown": "npage", "pgdn": "npage", "delete": "dc", "insert": "ic"}[k]; same != "" {
				k = same
			}
		}
		slices.Sort(modifiers)
		return strings.Join(append(modifiers, k), "-")
	}
	return plain(a) == plain(b)
}
