package ui

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/model"
)

// row is one entry of the list: a heading or a session.
type row struct {
	heading string
	section string // of a heading: what the user folds
	folded  int    // of a heading: the number of sessions it hides
	count   int    // of the heading of a directory: the number of its sessions
	more    bool   // it stands for the rest of a directory
	tight   bool   // no empty line above it
	small   bool   // of an open session: one line instead of two
	inside  bool   // of a session: it stands below the heading of a directory
	session model.Session
}

func (r row) isHeading() bool { return r.heading != "" }

// key identifies what the user can select: a session, or the heading that stands for a folded group. It is empty for
// other headings.
func (r row) key() string {
	switch {
	case !r.isHeading():
		return r.session.Key()
	case r.folded > 0:
		return foldedKey(r.section)
	}
	return ""
}

// foldedKey cannot be the key of a session, which contains a slash before the first space.
func foldedKey(section string) string { return "folded " + section }

type filter struct {
	query string
	cli   model.CLI // empty shows all
	// hits are conversations whose messages contain the query, by identity, with the words around the match.
	hits map[string]string
}

func (f filter) active() bool { return f.query != "" || f.cli != "" }

// identity names a conversation whether it runs or not.
func identity(machine string, cli model.CLI, id string) string {
	return machine + "/" + string(cli) + "/" + id
}

// layout says how the user wants to see the history.
type layout struct {
	folded map[string]bool // what the user has folded, or unfolded, by section
	whole  map[string]bool // directories that show all their sessions, by section
	byTime bool            // by day instead of by directory
	latest map[string]time.Time
	keep   string // key of a session that is not left out: the selected one
	label  func(machine string) string
}

// isFolded tells whether a section is folded. Until the user has decided, this depends on its place in the list.
func (l layout) isFolded(section string, otherwise bool) bool {
	if v, ok := l.folded[section]; ok {
		return v
	}
	return otherwise
}

// The history by directory shows a few sessions of the directories in use, and of the others only the names.
const (
	openProjects  = 4
	shownSessions = 3
	oldProject    = 30 * 24 * time.Hour
)

// project names what a session is listed under. The machine is a part of it, except for quick questions.
func project(s model.Session) string {
	switch p := cmp.Or(s.Project, s.Dir, model.Scratch); p {
	case model.Scratch:
		return p
	default:
		return s.Machine + " " + p
	}
}

func projectSection(s model.Session) string { return sectionProject + project(s) }

// latest is when somebody last worked in each project, whether the session is still open or not.
func latest(sessions []model.Session) map[string]time.Time {
	out := map[string]time.Time{}
	for _, s := range sessions {
		if p := project(s); s.Updated.After(out[p]) {
			out[p] = s.Updated
		}
	}
	return out
}

// Sections that can be folded.
const (
	sectionActive    = "open"
	sectionIdle      = "idle"
	sectionLost      = "lost"
	sectionElsewhere = "elsewhere"
	sectionHistory   = "history"
	sectionProject   = "in "   // followed by the project
	sectionMore      = "more " // followed by the section it is the rest of
	sectionOld       = "old"   // directories that have not been used for long
)

func sectionOf(s model.Session, now time.Time) string {
	switch {
	case s.Open() && s.Active(now):
		return sectionActive
	case s.Open():
		return sectionIdle
	case s.Elsewhere:
		return sectionElsewhere
	case s.Lost:
		return sectionLost
	}
	return sectionHistory
}

// build arranges sessions the way the list shows them.
//
// Running sessions come first and keep the order in which they were opened. They do not move when their state changes:
// "next session" must mean the same session every time, as it does with terminal tabs. States are shown by markers. Only
// those that have not been used for long stand apart, below the ones the shortcuts step through.
func build(sessions []model.Session, f filter, l layout, now time.Time, home func(machine string) string) []row {
	words := strings.Fields(strings.ToLower(f.query))
	var open, idle, lost, elsewhere, history, mentioned []model.Session
	for _, s := range sessions {
		if f.cli != "" && s.CLI != f.cli {
			continue
		}
		if !matches(s, words, home(s.Machine)) {
			if f.hits[identity(s.Machine, s.CLI, s.ID)] != "" {
				mentioned = append(mentioned, s)
			}
			continue
		}
		switch sectionOf(s, now) {
		case sectionActive:
			open = append(open, s)
		case sectionIdle:
			idle = append(idle, s)
		case sectionLost:
			lost = append(lost, s)
		case sectionElsewhere:
			elsewhere = append(elsewhere, s)
		default:
			history = append(history, s)
		}
	}
	slices.SortFunc(open, byOpened)
	slices.SortFunc(idle, byOpened)
	recent := func(a, b model.Session) int {
		return cmp.Or(b.Updated.Compare(a.Updated), cmp.Compare(a.Key(), b.Key()))
	}
	slices.SortFunc(elsewhere, func(a, b model.Session) int {
		// These cannot be stepped through, so the ones that need attention may come first, and then those at work.
		return cmp.Or(cmp.Compare(boolInt(a.State != model.Waiting), boolInt(b.State != model.Waiting)),
			cmp.Compare(boolInt(a.State != model.Working), boolInt(b.State != model.Working)), recent(a, b))
	})
	slices.SortStableFunc(history, func(a, b model.Session) int {
		// While searching, a hit in the title is more likely the one that is meant than a hit in a prompt or path.
		if len(words) > 0 {
			if c := cmp.Compare(boolInt(!inTitle(a, words)), boolInt(!inTitle(b, words))); c != 0 {
				return c
			}
		}
		return recent(a, b)
	})

	var rows []row
	section := func(name, title string, list []model.Session, always int) {
		if len(list) == 0 {
			return
		}
		// A search looks everywhere, so it also opens what is folded.
		if l.isFolded(name, false) && len(words) == 0 {
			rows = append(rows, row{heading: title, section: name, folded: len(list)})
			return
		}
		rows = append(rows, row{heading: title, section: name})
		if always < 0 || len(words) > 0 || l.byTime {
			always = len(list)
		}
		rows = append(rows, few(name, list, always, l, false)...)
	}
	busy := 0 // those that are doing something stay in sight
	for busy < len(elsewhere) && (elsewhere[busy].State == model.Waiting || elsewhere[busy].State == model.Working) {
		busy++
	}
	section(sectionActive, tr("活跃", "Active"), open, -1)
	section(sectionIdle, tr("闲置，仍在运行", "Idle, still running"), idle, 0)
	slices.SortFunc(lost, recent)
	section(sectionLost, tr("上次中断，按 R 全部恢复", "Interrupted, R reopens all"), lost, -1)
	section(sectionElsewhere, tr("在其他终端运行", "Running in other terminals"), elsewhere, busy)
	if len(words) > 0 {
		section(sectionHistory, tr("历史", "History"), history, -1)
		slices.SortFunc(mentioned, recent)
		section(sectionHistory, tr("对话内容中提到", "Mentioned in messages"), mentioned, -1)
		return rows
	}
	if !l.byTime {
		return append(rows, byProject(history, l, now)...)
	}
	for len(history) > 0 {
		label := day(history[0].Updated, now)
		n := 1
		for n < len(history) && day(history[n].Updated, now) == label {
			n++
		}
		section(sectionHistory+" "+label, label, history[:n], -1)
		history = history[n:]
	}
	return rows
}

// few returns the rows for the first sessions of a section, at least as many as always says, and one that stands for the rest.
func few(section string, list []model.Session, always int, l layout, inside bool) []row {
	shown := max(shownSessions, always)
	if len(list) <= shown+1 || l.whole[section] { // a line that hides one session would save nothing
		shown = len(list)
	}
	var rows []row
	rest := 0
	for i, s := range list {
		// A row that has the selection must not go away because something else was used.
		if i < shown || s.Key() == l.keep {
			rows = append(rows, row{session: s, inside: inside, small: section == sectionIdle})
		} else {
			rest++
		}
	}
	if rest > 0 {
		rows = append(rows, row{heading: tr("还有 ", "") + itoa(rest) + tr(" 个", " more"), section: sectionMore + section, folded: rest, more: true, tight: true, inside: inside})
	}
	return rows
}

// byProject arranges the history, which is sorted by time, by directory. The one used last comes first.
func byProject(history []model.Session, l layout, now time.Time) []row {
	type group struct {
		id, dir, machine string
		sessions         []model.Session
	}
	var groups []*group
	scratch := &group{id: model.Scratch}
	known := map[string]*group{model.Scratch: scratch}
	for _, s := range history {
		id := project(s)
		if known[id] == nil {
			known[id] = &group{id: id, dir: cmp.Or(s.Project, s.Dir), machine: s.Machine}
			groups = append(groups, known[id])
		}
		known[id].sessions = append(known[id].sessions, s)
	}
	slices.SortStableFunc(groups, func(a, b *group) int {
		return cmp.Or(l.latest[b.id].Compare(l.latest[a.id]), cmp.Compare(a.id, b.id))
	})
	names := map[string]int{}
	for _, g := range groups {
		names[g.machine+" "+filepath.Base(g.dir)]++
	}
	var rows []row
	add := func(g *group, name string, folded bool) {
		section := sectionProject + g.id
		selected := slices.ContainsFunc(g.sessions, func(s model.Session) bool { return s.Key() == l.keep })
		head := row{heading: name, section: section, count: len(g.sessions), tight: len(rows) > 0}
		if l.isFolded(section, folded && !selected) {
			head.folded = len(g.sessions)
			rows = append(rows, head)
			return
		}
		rows = append(append(rows, head), few(section, g.sessions, 0, l, true)...)
	}
	name := func(g *group) string {
		name := filepath.Base(g.dir)
		if names[g.machine+" "+name] > 1 {
			name += " · " + filepath.Base(filepath.Dir(g.dir))
		}
		if g.machine != "" {
			name += " @" + l.label(g.machine)
		}
		return name
	}
	old := len(groups)
	for i, g := range groups {
		if now.Sub(l.latest[g.id]) > oldProject {
			old = i
			break
		}
		add(g, name(g), i >= openProjects)
	}
	if len(scratch.sessions) > 0 {
		add(scratch, tr("临时", "Quick questions"), len(groups) > 0)
	}
	switch rest := len(groups) - old; {
	case rest == 0:
	case old == 0: // it would hide everything
		for i, g := range groups {
			add(g, name(g), i >= openProjects)
		}
	case l.isFolded(sectionOld, !slices.ContainsFunc(groups[old:], func(g *group) bool {
		return slices.ContainsFunc(g.sessions, func(s model.Session) bool { return s.Key() == l.keep })
	})):
		rows = append(rows, row{heading: tr("更早的目录", "Older directories"), section: sectionOld, folded: rest, count: rest, tight: len(rows) > 0})
	default:
		rows = append(rows, row{heading: tr("更早的目录", "Older directories"), section: sectionOld, count: rest, tight: len(rows) > 0})
		for _, g := range groups[old:] {
			add(g, name(g), true)
		}
	}
	return rows
}

func byOpened(a, b model.Session) int {
	return cmp.Or(a.Opened.Compare(b.Opened), cmp.Compare(a.Machine, b.Machine), cmp.Compare(a.Host+a.Pane, b.Host+b.Pane), cmp.Compare(a.Key(), b.Key()))
}

func matches(s model.Session, words []string, home string) bool {
	// The home directory is part of nearly every path, so its letters would match everywhere.
	text := strings.ToLower(strings.Join([]string{s.Title, shortDir(s.Dir, home), s.Prompt, string(s.CLI), s.Machine}, "\n"))
	for _, w := range words {
		if home != "" {
			w = strings.Replace(w, strings.ToLower(home), "~", 1)
		}
		// Short words would find some id by chance.
		if !strings.Contains(text, w) && !(len(w) >= 8 && strings.HasPrefix(s.ID, w)) {
			return false
		}
	}
	return true
}

func inTitle(s model.Session, words []string) bool {
	title := strings.ToLower(s.Title)
	for _, w := range words {
		if !strings.Contains(title, w) {
			return false
		}
	}
	return true
}

func day(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !t.Before(midnight):
		return tr("今天", "Today")
	case !t.Before(midnight.AddDate(0, 0, -1)):
		return tr("昨天", "Yesterday")
	case !t.Before(midnight.AddDate(0, 0, -7)):
		return tr("7 天内", "Last 7 days")
	case !t.Before(midnight.AddDate(0, 0, -30)):
		return tr("30 天内", "Last 30 days")
	}
	return tr("更早", "Earlier")
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// title is what the list calls a session.
func title(s model.Session) string {
	if s.Title != "" {
		return s.Title
	}
	if s.Prompt != "" {
		return s.Prompt
	}
	if s.From != "" {
		return tr("分叉：", "Fork of ") + s.From
	}
	return tr("新会话", "New session")
}

// shortDir abbreviates the home directory.
func shortDir(dir, home string) string {
	dir = model.Clean(dir)
	if home != "" && dir == home {
		return "~"
	}
	if home != "" && strings.HasPrefix(dir, home+"/") {
		return "~" + dir[len(home):]
	}
	return dir
}

// briefDir leaves out where macOS keeps cloud drives, which would fill the line. It is only for reading.
func briefDir(dir, home string) string {
	dir = shortDir(dir, home)
	if rest, ok := strings.CutPrefix(dir, "~/Library/CloudStorage/"); ok {
		return rest
	}
	return dir
}

// recentDirs lists the directories of a machine by last use, for the new session form.
func recentDirs(sessions []model.Session, machine string) []string {
	last := map[string]time.Time{}
	for _, s := range sessions {
		// Scratch directories of agents and tests would crowd out the ones people work in.
		dir := cmp.Or(s.Real, s.Dir)
		if s.Machine != machine || dir == "" || strings.HasPrefix(dir, "/tmp/") || strings.HasPrefix(dir, "/private/") || strings.HasPrefix(dir, "/var/") {
			continue
		}
		if dir := filepath.Clean(dir); s.Updated.After(last[dir]) {
			last[dir] = s.Updated
		}
	}
	dirs := make([]string, 0, len(last))
	for d := range last {
		dirs = append(dirs, d)
	}
	slices.SortFunc(dirs, func(a, b string) int { return cmp.Or(last[b].Compare(last[a]), cmp.Compare(a, b)) })
	return dirs
}
