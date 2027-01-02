package ui

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

// Sidebar runs the session list in the left pane of a window. The arguments are the name of the window, and what Run has
// found out about the terminal: --light, --no-option, and --new with the directory of a session to begin with.
func Sidebar(h *host.Host, c config.Config, program string, args []string) error {
	w, err := openWindow(args[0])
	if err != nil {
		return err
	}
	if _, err := w.state(); err != nil {
		return err
	}
	m := &sidebar{window: w, config: c, program: program, state: map[string]*machineState{}, ids: map[string]string{}, viewers: map[string]*viewer{}, consoles: map[string]bool{}, whole: map[string]bool{}, width: c.Width, saved: loadSaved()}
	begin := ""
	for i, a := range args {
		switch a {
		case "--light":
			setTheme(true)
		case "--no-option":
			m.optionless = true
		case "--new":
			begin = args[min(i+1, len(args)-1)]
		}
	}
	_, _ = w.tmux.Run("set-option", "-t", w.list, "@caio_holds", "1") // see holdKeys
	m.launched, _ = os.Getwd()
	m.wanted, m.consoleRows = m.saved.Last, m.saved.Console
	if m.saved.Width > 0 && (m.saved.Instead == c.Width || m.saved.Instead == 0) {
		m.config.Width = config.FitWidth(m.saved.Width)
	}
	m.configured = c.Width
	forgetOthers(w.tmux)
	node := remote.NewNode(h, program)
	m.setMachines([]remote.Machine{remote.Local{Host: h, Node: node}})
	if machine, name := w.recall(); name != "" {
		m.attached, m.switchable, m.shownMachine, m.via, m.shown = true, true, machine, machine, model.Session{Machine: machine, Host: name}.Key()
	}
	if begin != "" && !m.attached { // not again if the list has to start anew
		m.launched, m.named = begin, true
		m.startForm(model.Session{})
	}
	closed := make(chan os.Signal, 1)
	signal.Notify(closed, syscall.SIGHUP) // the terminal is gone, and the window with it
	go func() {
		<-closed
		forget(w.id)
		os.Exit(0)
	}()
	p := tea.NewProgram(m)
	go func() {
		// A message can only be sent once the program runs, so this must not hold it up.
		remote.NewFleet(node, remote.ShareName(), func(list []remote.Machine) { p.Send(machinesMsg(list)) },
			func(machine remote.Machine, snap *model.Snapshot, problem string) {
				p.Send(updateMsg{machine.Name(), snap, problem})
			})
	}()
	if _, err = p.Run(); err != nil {
		// tmux starts the list again right away. The pause keeps a lasting problem from turning into a busy loop, and
		// leaves the message on screen long enough to read.
		fmt.Println("caio:", err)
		time.Sleep(3 * time.Second)
	}
	return err
}

type machineState struct {
	snap    *model.Snapshot
	problem string
}

// mode is what the keyboard currently controls.
type mode int

const (
	browsing mode = iota
	searching
	renaming
	creating
	handing // choosing the CLI that takes over
	confirming
	helping
)

type sidebar struct {
	window   *window
	config   config.Config
	program  string
	machines []remote.Machine
	state    map[string]*machineState
	ids      map[string]string // of machines by name, also of those that have left the list

	width, height int
	configured    int // width of the list in the settings
	now           time.Time
	win           windowState

	rows     []row
	selected string        // key of the selected session
	place    int           // the row it was last seen in
	was      model.Session // that one, as it was seen there
	closed   string        // key of the session the user has closed last
	over     string        // and of the one that has ended last, which the list can still show for a second
	arriving string        // key of a session that has just been started and is not in the list yet
	top      int           // first visible row
	helpTop  int           // first visible line of the help
	covered  int           // lines at the bottom of the list that a long message hides
	filter   filter

	// touched counts what the user does. Opening a session can take seconds, and its end must not get in the way of what
	// the user does by then.
	touched int

	// What the right side shows. shown is the key of a hosted session, or empty for the welcome screen.
	shown        string
	last         string // the latest one, where the shortcuts go on if none is shown
	shownMachine string
	via          string // the name the machine had when its terminal was attached, which tells the way that takes
	attached     bool   // the right side runs an attach command for shownMachine
	attachedAt   time.Time
	consoles     map[string]bool    // the places with a console that the user has opened and not hidden
	beside       string             // the session the console was last made to fit
	consoleSince time.Time          // when the console was opened
	consoleRows  int                // its height, if the user has chosen one
	switchable   bool               // and it is one that a viewer can switch, not a pane of the user's own tmux
	pane         string             // that pane
	held         []string           // channels of tmux on which keys wait until the right side shows the session they are for
	signalled    bool               // the key that is carried out came from tmux, which holds what follows
	viewers      map[string]*viewer // change the session of the attached terminal, one for each machine
	asked        time.Time          // when a viewer was asked to; zero once it has done so
	lost         string             // key of the session that was shown when its machine became unreachable

	saved   saved
	mode    mode
	burst   burst
	zones   []zone         // what can be clicked apart from the rows of the list
	numbers map[string]int // of the first active sessions, by key; Alt with the number goes there
	input   input
	form    form
	whole   map[string]bool      // directories that show all their sessions, by section
	latest  map[string]time.Time // when each project was last used, as far as the order of the list follows it
	pressed time.Time            // the last key or click in the list

	launched   string        // the directory in which caio was started
	named      bool          // or that the user has named instead
	wanted     []string      // names of the session of the last time, selected as soon as it is there
	optionless bool          // the terminal does not pass on Option with a letter
	before     spot          // where the list was when a search began
	searchBack bool          // and whether it began in a session
	undo       model.Session // the one closed last
	preview    preview       // of a conversation that does not run

	// switching is true while the small window is open; see switcher.
	switching bool
	search    int       // number of the latest content search
	pending   int       // machines that have not answered it yet
	found     time.Time // when it had its first result, and how many keys had been pressed until then
	foundAt   int
	confirm   confirmation
	target    model.Session // of renaming and handing
	notice    string
	offer     func() tea.Cmd // what a click on it does
	noticeN   int
	bad       bool // the notice is an error
	busy      string

	statusSent string
}

// spot is a place in the list.
type spot struct {
	selected string
	top      int
}

type confirmation struct {
	text string
	do   func() tea.Cmd
}

type (
	machinesMsg []remote.Machine
	updateMsg   struct {
		machine string
		snap    *model.Snapshot
		problem string
	}
	tickMsg   time.Time
	openedMsg struct {
		machine string
		opened  host.Opened
		err     error
		asked   situation
		note    string
		form    bool // asked for with the form, which comes back if that fails
		undone  bool // it takes back the last closing
	}
	// situation is what the user was doing when a session was asked for.
	situation struct {
		focus   bool // the session gets the focus if the user has just waited for it
		touched int
		shown   string
	}
	doneMsg struct {
		text  string
		err   error
		offer func() tea.Cmd
	}
	noticeMsg int
	dirsMsg   struct {
		machine, typed string
		dirs           []string
		free           bool // the typed one does not exist, but could be made
	}
	contentMsg struct { // typing has paused
		search int
		query  string
	}
	hitsMsg struct {
		search  int
		machine string
		hits    []host.Hit
		err     error
	}
	windowMsg struct {
		state   windowState
		dragged bool
		err     error
	}
)

func (m *sidebar) Init() tea.Cmd {
	m.now = time.Now()
	return tea.Batch(tick(), m.look(false))
}

func tick() tea.Cmd { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }) }

// look asks tmux what the window looks like. The user can change it with the mouse, and the CLI on the right can end.
// dragged means that the user has just moved the border of the list.
func (m *sidebar) look(dragged bool) tea.Cmd {
	w := *m.window
	return func() tea.Msg {
		st, err := w.state()
		return windowMsg{st, dragged, err}
	}
}

func (m *sidebar) sessions() []model.Session {
	var all []model.Session
	for _, v := range m.machines {
		// A machine whose direct connection is broken may be reachable through another one, which then lists its sessions.
		if st := m.state[v.Name()]; st.snap != nil && m.present(v.Name()) == v.Name() {
			all = append(all, st.snap.Sessions...)
		}
	}
	return all
}

func (m *sidebar) find(key string) (model.Session, bool) {
	for _, s := range m.sessions() {
		if s.Key() == key {
			return s, true
		}
	}
	return model.Session{}, false
}

func (m *sidebar) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := tea.Batch(m.update(msg), m.followConsole())
	if m.asked.IsZero() { // the right side shows what it should
		for _, name := range m.held {
			m.window.release(name)
		}
		m.held = nil
	}
	return m, cmd
}

func (m *sidebar) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m.look(false)
	case tickMsg:
		m.now = time.Time(msg)
		if !m.asked.IsZero() {
			m.status()
		}
		return tea.Batch(tick(), m.look(false))
	case windowMsg:
		return m.windowChanged(msg)
	case machinesMsg:
		m.setMachines(msg)
		m.refresh()
		m.status()
	case updateMsg:
		return m.updated(msg)
	case openedMsg:
		return m.opened(msg)
	case viewedMsg:
		return m.viewed(msg)
	case endedMsg:
		return m.explainEnd(msg)
	case consoleReady:
		return m.showConsole(msg)
	case switcherDone:
		return m.switcherClosed()
	case doneMsg:
		m.busy = ""
		if msg.err != nil {
			return m.fail(msg.err)
		}
		cmd := m.say(msg.text)
		m.offer = msg.offer
		return cmd
	case noticeMsg:
		if int(msg) == m.noticeN {
			m.notice = ""
		}
	case dirsMsg:
		m.suggested(msg)
	case contentMsg:
		return m.searchContent(msg)
	case hitsMsg:
		if msg.search != m.search {
			return nil
		}
		m.pending--
		if m.selected == "" && len(msg.hits) > 0 {
			m.place = 0 // nothing was found until now, so start with the first hit
			m.found, m.foundAt = time.Now(), m.touched
		}
		for _, h := range msg.hits {
			m.filter.hits[identity(msg.machine, h.CLI, h.ID)] = h.Text
		}
		m.refresh()
		// The machines answer one after the other. The selection stays at the top until somebody can have seen it.
		if m.touched == m.foundAt && time.Since(m.found) < 300*time.Millisecond {
			m.selectFirst()
		}
	case tea.PasteMsg:
		m.touched++
		if in := m.field(); in != nil {
			text := msg.Content
			if m.mode == creating {
				text = droppedPath(text)
			}
			in.insert(text)
			return m.edited()
		}
		return m.typed(msg.Content)
	case burstMsg:
		if int(msg) == m.burst.count && len(m.burst.keys) > 0 {
			return m.release()
		}
	case previewMsg:
		return m.previewed(msg)
	case followMsg:
		return m.followPreview(msg)
	case tea.MouseWheelMsg:
		m.pressed = time.Now()
		up := msg.Button == tea.MouseWheelUp
		switch m.mode {
		case browsing, searching:
			if m.top += 3; up {
				m.top -= 6
			}
			m.clampTop()
		case helping:
			if m.helpTop += 3; up {
				m.helpTop -= 6
			}
		case creating:
			if m.form.at = min(max(0, len(m.form.options)-1), m.form.at+1); up {
				m.form.at = max(0, m.form.at-2)
			}
		}
	case tea.MouseClickMsg:
		return m.click(msg)
	case tea.KeyPressMsg:
		return m.key(msg)
	}
	return nil
}

func (m *sidebar) windowChanged(msg windowMsg) tea.Cmd {
	if msg.err != nil {
		return tea.Quit
	}
	old := m.win
	m.win = msg.state
	if old.width == 0 && m.win.console != "" { // the list had to start again
		m.consoles[m.win.place] = true
	}
	if m.win.light != isLight {
		setTheme(m.win.light)
		m.statusSent = ""
		m.status()
	}
	if m.win.viewActive && !old.viewActive && m.attached {
		m.touched++ // the user went on with the session on the right
	}
	want := min(m.config.Width, m.win.width/2)
	if m.win.width != old.width || m.win.console != old.console || m.win.place != old.place {
		m.status()
	}
	if msg.dragged && m.win.console != "" {
		if m.consoleRows = m.win.consoleRows; m.consoleRows != m.saved.Console {
			m.remember(func(s *saved) { s.Console = m.consoleRows })
		}
	}
	switch {
	case m.win.hidden:
		m.status()
	case m.win.list == want:
	case msg.dragged:
		m.config.Width = config.FitWidth(m.win.list)
		m.remember(func(s *saved) { s.Width, s.Instead = m.config.Width, m.configured })
		if m.config.Width != m.win.list {
			m.window.resize(min(m.config.Width, m.win.width/2))
		}
	case m.win.width != old.width || old.hidden:
		// tmux shares a size change between both sides. The list keeps its width.
		m.window.resize(want)
	}
	if m.win.given != m.window.given && (m.win.viewDead || m.win.consoleDead) {
		return m.look(false) // what has ended may have been replaced since tmux was asked
	}
	var cmds []tea.Cmd
	if m.win.console != "" && m.win.consoleDead {
		cmds = append(cmds, m.consoleEnded())
	}
	// If a session ends just before another one is to take its place, viewed notices that and attaches the other one.
	if m.win.viewDead && m.attached && (m.via != "" || m.asked.IsZero()) {
		cmds = append(cmds, m.ended())
	}
	return tea.Batch(cmds...)
}

// hideList leaves the window to the right side.
func (m *sidebar) hideList() tea.Cmd {
	if st, err := m.window.state(); err == nil && !st.hidden {
		m.window.hideList(st)
	}
	return m.look(false)
}
