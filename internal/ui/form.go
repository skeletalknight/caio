package ui

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

func (m *sidebar) formView() ([]string, *tea.Cursor) {
	n, f := m.width, &m.form
	choices := func(at int, names []string, current int, style func(int) lipgloss.Style, choose func(int) tea.Cmd) string {
		var out []string
		x := 1
		for i, name := range names {
			m.zone(at, x, width(name)+2, func() tea.Cmd { return choose(i) })
			x += width(name) + 2
			if i == current {
				out = append(out, style(i).Reverse(true).Render(" "+name+" "))
			} else {
				out = append(out, dim.Render(" "+name+" "))
			}
		}
		return strings.Join(out, "")
	}
	clis := m.installed(f.machine)
	names, at := make([]string, len(clis)), 0
	for i, c := range clis {
		names[i] = string(c)
		if c == f.cli {
			at = i
		}
	}
	lines := []string{" " + strong.Render(tr("新建会话", "New session")), line.Render(strings.Repeat("─", n)),
		" " + choices(2, names, at, func(i int) lipgloss.Style { return cliStyle(clis[i]) }, func(i int) tea.Cmd { f.cli = clis[i]; return nil })}
	if len(clis) == 0 {
		lines[2] = " " + failure.Render(fit2(tr("这里没有安装 claude、codex 或 agy", "claude, codex and agy are not installed"), n-1))
	}
	if len(m.machines) > 1 {
		names, at = nil, -1
		list := m.usable()
		for i, v := range list {
			name := m.label(v.Name())
			if name == "" {
				name = tr("本机", "here")
			}
			names = append(names, name)
			if v.Name() == f.machine {
				at = i
			}
		}
		from := 0
		for at > 0 && from < at && width(strings.Join(names[from:at+1], "  "))+3 > n {
			from++
		}
		lines = append(lines, " "+choices(3, names[from:], at-from, func(int) lipgloss.Style { return accent }, func(i int) tea.Cmd { return m.chooseMachine(list[from+i].Name()) }))
	}
	lines = append(lines, "")
	text, column := f.dir.view(n - 4)
	if len(f.dir.text) == 0 {
		text = dim.Render(fit(tr("打字筛选，或输入 ~/路径", "Type to filter, or ~/a/path"), n-4))
	} else {
		text = plain.Render(text)
	}
	cursor := tea.NewCursor(3+column, len(lines))
	lines = append(lines, " "+accent.Render("›")+" "+text, "")
	room := m.height - len(lines) - 4
	from := max(0, f.at-room+1)
	for i := from; i < len(f.options) && i < from+room; i++ {
		kind, dir := fit(f.kind(i), 6), fit(fitPath(briefDir(f.options[i], f.home), n-9), n-8)
		m.zone(len(lines), 0, n, func() tea.Cmd { return m.startAt(f.options[i]) })
		if i == f.at {
			on := func(st lipgloss.Style, s string) string { return st.Background(selectedColor).Render(s) }
			lines = append(lines, on(accent, "▌")+on(plain, " "+kind)+on(strong, dir))
		} else {
			lines = append(lines, "  "+faint.Render(kind)+plain.Render(dir))
		}
	}
	for len(lines) < m.height-3 {
		lines = append(lines, "")
	}
	if m.notice != "" && m.bad {
		for _, l := range wrap(m.notice, n-2, 3) {
			lines = append(lines, " "+failure.Render(l))
		}
		return lines, cursor
	}
	keys := []hint{{"Tab", tr("换工具", "CLI"), tab}}
	if len(m.machines) > 1 {
		keys = append(keys, hint{"Shift+Tab", tr("换机器", "machine"), tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}})
	}
	at = len(lines)
	return append(lines, m.hints(at, plain, dim, hint{tr("回车", "Enter"), tr("启动", "start"), enter}, hint{"→", tr("进入目录", "go into"), tea.KeyPressMsg{Code: tea.KeyRight}}),
		m.hints(at+1, plain, dim, keys...), m.hints(at+2, plain, dim, hint{"Esc", tr("取消", "cancel"), escape})), cursor
}

// form collects what a new session needs. There are no fields to walk through: typing always edits the directory,
// Tab changes the CLI and Shift+Tab the machine.
type form struct {
	cli     model.CLI
	machine string
	home    string
	dir     input
	recent  []string // directories of this machine: where the user is, the one for quick questions, and others by last use
	scratch string
	here    bool    // the first one is where the user is
	found   dirsMsg // subdirectories that continue the typed path
	create  string  // the typed path, if it does not exist but could
	options []string
	at      int
	back    bool // it was asked for while the user was in a session, where Esc returns to
}

// newSession shows the form from anywhere. The directory of the session the user is in comes first.
func (m *sidebar) newSession(inside bool) tea.Cmd {
	if m.mode == creating {
		return nil
	}
	if m.mode == renaming {
		m.input.set(m.filter.query)
	}
	s, _ := m.current()
	if shown, ok := m.find(m.shown); ok && inside {
		s = shown
	}
	cmd := m.startForm(s)
	m.form.back = inside
	return cmd
}

func (m *sidebar) startForm(s model.Session) tea.Cmd {
	m.mode = creating
	m.form = form{cli: s.CLI, machine: s.Machine}
	if m.form.cli == "" {
		m.form.cli = model.Claude
	}
	m.enterMachine(cmp.Or(s.Real, s.Dir))
	return nil
}

// enterMachine loads the directories of the chosen machine. first is offered before all others.
func (m *sidebar) enterMachine(first string) {
	m.form.found = dirsMsg{}
	m.knowMachine(first)
}

func (m *sidebar) knowMachine(first string) {
	f := &m.form
	f.recent = recentDirs(m.sessions(), f.machine)
	f.home, f.scratch = "", ""
	if snap := m.at(f.machine).snap; snap != nil {
		f.home, f.scratch = snap.Home, snap.Scratch
	}
	// At first the user means the place where caio was started, as with an editor.
	launched := ""
	if f.machine == "" {
		launched = model.Clean(m.launched)
	}
	if launched != "" && (launched != f.home || m.named) && m.last == "" {
		first = launched
	}
	// Who asks from the home directory does not work on anything there, and the next question need not start there, too.
	f.here = first != "" && (first != f.home || m.named && first == launched) && first != f.scratch
	var top []string
	if f.here {
		top = append(top, first)
	}
	if strings.HasPrefix(f.scratch, "/") {
		top = append(top, f.scratch)
	}
	if launched != "" && launched != f.home && !slices.Contains(top, launched) && !slices.Contains(f.recent, launched) {
		top = append(top, launched)
	}
	f.recent = append(top, slices.DeleteFunc(f.recent, func(d string) bool { return slices.Contains(top, d) })...)
	if f.home != "" && !slices.Contains(f.recent, f.home) {
		f.recent = append(f.recent, f.home)
	}
	f.update()
}

// offered is how many directories the form shows before something is typed, which searches all of them.
const offered = 10

func (f *form) update() {
	typed := strings.TrimSpace(f.dir.String())
	f.options, f.at = nil, 0
	if f.isPath(typed) && f.found.typed == typed {
		f.options = append(f.options, f.found.dirs...)
	}
	words := strings.Fields(strings.ToLower(typed))
	for i, d := range f.recent {
		if typed == "" && i >= offered {
			break
		}
		short := strings.ToLower(shortDir(d, f.home))
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(short, w) }) && !slices.Contains(f.options, d) {
			f.options = append(f.options, d)
		}
	}
	f.create = ""
	if f.isPath(typed) && f.found.typed == typed && f.found.free {
		f.create = typed
		if f.options = append(f.options, typed); len(f.options) == 1 {
			f.at = -1 // it may as well be a slip of the finger, so the user has to choose it
		}
	}
}

// kind says why a directory is offered.
func (f *form) kind(i int) string {
	switch d := f.options[i]; {
	case d == f.create:
		return tr("创建", "make")
	case f.here && d == f.recent[0]:
		return tr("当前", "here")
	case d == f.scratch:
		return tr("临时", "quick")
	case slices.Contains(f.recent, d) && (i == 0 || !slices.Contains(f.recent, f.options[i-1]) || f.options[i-1] == f.scratch || f.here && f.options[i-1] == f.recent[0]):
		return tr("最近", "last")
	}
	return ""
}

func (f *form) isPath(s string) bool { return strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~") }

func (m *sidebar) suggested(d dirsMsg) {
	if m.present(d.machine) != m.form.machine || d.typed != strings.TrimSpace(m.form.dir.String()) {
		return // the user went on in the meantime
	}
	m.form.found = d
	m.form.update()
}

func (m *sidebar) suggest() tea.Cmd {
	m.form.update()
	typed := strings.TrimSpace(m.form.dir.String())
	if !m.form.isPath(typed) {
		return nil
	}
	machine := m.machine(m.form.machine)
	return func() tea.Msg {
		dirs, _ := machine.Directories(typed)
		return dirsMsg{machine.Name(), typed, dirs, free(machine, typed, dirs)}
	}
}

func errNoCLI() error {
	return errors.New(tr("这台机器上没有安装 claude、codex 或 agy", "claude, codex and agy are not installed on this machine"))
}

// fitCLI makes sure that the form names a CLI the machine has, which is the one it shows, and tells whether there is any.
func (m *sidebar) fitCLI() bool {
	clis := m.installed(m.form.machine)
	if len(clis) > 0 && !slices.Contains(clis, m.form.cli) {
		m.form.cli = clis[0]
	}
	return len(clis) > 0
}

func (m *sidebar) formKey(k tea.KeyPressMsg) tea.Cmd {
	f := &m.form
	if !m.fitCLI() && k.String() == "tab" {
		return m.fail(errNoCLI())
	}
	switch k.String() {
	case "esc":
		m.mode = browsing
		if f.back {
			m.window.focusView()
		}
		return nil
	case "tab":
		clis := m.installed(f.machine)
		f.cli = clis[(slices.Index(clis, f.cli)+1)%len(clis)]
		return nil
	case "shift+tab":
		list := m.usable()
		i := slices.IndexFunc(list, func(v remote.Machine) bool { return v.Name() == f.machine })
		return m.chooseMachine(list[(i+1)%len(list)].Name())
	case "up", "ctrl+p":
		f.at = max(0, f.at-1)
		return nil
	case "down", "ctrl+n":
		f.at = min(max(0, len(f.options)-1), f.at+1)
		return nil
	case "right":
		// At the end of the text there is nothing to move over, so the key takes the suggestion and goes into it.
		if f.dir.at == len(f.dir.text) && f.at >= 0 && f.at < len(f.options) {
			if typed, inside := strings.CutSuffix(f.dir.String(), "/"); inside && typed != "" && f.at == 0 && len(f.options) > 1 && (typed == shortDir(f.options[0], f.home) || typed == f.options[0]) {
				f.at = 1 // the text already is in this one, so go on to what is below it
			}
			f.dir.set(strings.TrimSuffix(shortDir(f.options[f.at], f.home), "/") + "/")
			return m.suggest()
		}
	case "enter":
		dir := strings.TrimSpace(f.dir.String())
		// Before the machine has answered, the list holds only directories that contain the typed path somewhere.
		if f.at < 0 {
			return m.fail(fmt.Errorf(tr("%s 不存在。要新建它，按 ↓ 选中再回车", "%s does not exist. To make it, choose it with ↓"), dir))
		}
		if f.at < len(f.options) && (f.at > 0 || !f.isPath(dir) || f.found.typed == dir) {
			dir = f.options[f.at]
		}
		if dir == "" {
			return m.fail(fmt.Errorf("%s", tr("请输入目录", "Type a directory")))
		}
		return m.startAt(dir)
	}
	if f.dir.key(k) {
		return m.suggest()
	}
	return nil
}

// startAt starts a session with what the form says, in a directory.
func (m *sidebar) startAt(dir string) tea.Cmd {
	f := &m.form
	if !m.fitCLI() {
		return m.fail(errNoCLI())
	}
	m.mode = browsing
	start := m.start(m.machine(f.machine), host.OpenRequest{CLI: f.cli, Dir: dir, Create: dir == f.create}, true, nil)
	return func() tea.Msg {
		msg := start().(openedMsg)
		msg.form = true
		return msg
	}
}

func (m *sidebar) chooseMachine(name string) tea.Cmd {
	f := &m.form
	f.machine = name
	if clis := m.installed(name); len(clis) > 0 && !slices.Contains(clis, f.cli) {
		f.cli = clis[0]
	}
	m.enterMachine("")
	return m.suggest()
}

// free tells whether a typed directory could be made: it does not exist, but the one above it does.
func free(machine remote.Machine, typed string, found []string) bool {
	path := strings.TrimRight(typed, "/")
	name := filepath.Base(path)
	if path == "" || path == "~" || name == "." || name == ".." || slices.ContainsFunc(found, func(d string) bool { return strings.EqualFold(filepath.Base(d), name) }) {
		return false
	}
	above, _ := machine.Directories(filepath.Dir(path) + "/")
	return len(above) > 0
}

// droppedPath reads a path the way terminals write it when a folder is dropped on them: in quotes, or with backslashes. Of a
// file, it is the folder the file is in.
func droppedPath(text string) string {
	path := strings.TrimSpace(text)
	if n := len(path); n > 1 && (path[0] == '\'' || path[0] == '"') && path[n-1] == path[0] {
		path = path[1 : n-1]
	} else {
		path = regexp.MustCompile(`\\(.)`).ReplaceAllString(path, "$1")
	}
	if !strings.HasPrefix(path, "/") {
		return text
	}
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		path = filepath.Dir(path)
	}
	return path
}

// usable leaves out machines that are reached on another way at the moment.
func (m *sidebar) usable() []remote.Machine {
	return slices.DeleteFunc(slices.Clone(m.machines), func(v remote.Machine) bool { return m.present(v.Name()) != v.Name() })
}

// installed lists the CLIs of a machine. Until the machine has answered, all are offered.
func (m *sidebar) installed(machine string) []model.CLI {
	if snap := m.at(machine).snap; snap != nil && snap.CLIs != nil {
		return snap.CLIs
	}
	return model.CLIs
}
