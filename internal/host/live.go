package host

import (
	"cmp"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/agy"
	"github.com/skeletalknight/caio/internal/claude"
	"github.com/skeletalknight/caio/internal/codex"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/proc"
	"github.com/skeletalknight/caio/internal/tmux"
)

// pane is a session that runs in caio's own tmux server.
type pane struct {
	name, cli, id, dir string
	from               string // the conversation it was forked from
	label              string // the name it got before it had an id
	created, seen      time.Time
	pid                int
	dead, attached     bool
	moved              bool   // it runs in dir because its own directory is gone
	program, kind      string // what the CLI reports with OSC 7501; tmux 3.9 and later understand it
	title              string
}

// panes lists the sessions caio runs. running is false if there is no tmux server, which happens only before the first
// session and after a crash or reboot, because the server stays when its last session ends.
func (h *Host) panes() (panes []pane, running bool, err error) {
	// The title comes last, because it can contain anything.
	fields := []string{"#{session_name}", "#{@caio_cli}", "#{@caio_id}", "#{@caio_dir}", "#{@caio_opened}", "#{@caio_seen}", "#{pane_pid}", "#{pane_dead}", "#{session_attached}", "#{pane_program_state}", "#{pane_program_kind}", "#{@caio_from}", "#{@caio_moved}", "#{@caio_name}", "#{" + tmux.EndedOption + "}", tmux.Unreaped, "#{pane_title}"}
	out, err := h.tmux.Run("list-panes", "-a", "-F", strings.Join(fields, separator))
	if err != nil {
		if tmux.NoSessions(err) {
			return nil, true, nil
		}
		if tmux.NotRunning(err) {
			return nil, false, nil
		}
		return nil, true, err
	}
	seen, unreaped := map[string]bool{}, false
	for line := range strings.Lines(out) {
		f := strings.SplitN(strings.TrimSuffix(line, "\n"), separator, len(fields))
		// Another program, such as a phone client, can add windows to a session. They inherit its options, but the CLI caio has
		// started is in the first one.
		if len(f) != len(fields) || f[1] == "" || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		p := pane{name: f[0], cli: f[1], id: f[2], dir: f[3], created: unixMilli(f[4]), seen: unixMilli(f[5]), dead: f[7] == "1" && f[15] != "1" || f[14] != "", attached: f[8] != "0", program: f[9], kind: f[10], from: f[11], moved: f[12] != "", label: f[13], title: f[16]}
		p.pid, _ = strconv.Atoi(f[6])
		unreaped = unreaped || f[15] == "1"
		panes = append(panes, p)
	}
	if unreaped {
		h.tmux.Reap()
	}
	return panes, true, nil
}

// watchers tells when somebody last pressed a key in a terminal that shows a session.
func (h *Host) watchers() map[string]time.Time {
	if time.Since(h.watchedAt) < 5*time.Second {
		return h.watched
	}
	h.watchedAt, h.watched = time.Now(), map[string]time.Time{}
	out, _ := h.tmux.Run("list-clients", "-F", "#{client_activity} #{client_session}")
	for line := range strings.Lines(out) {
		at, name, _ := strings.Cut(strings.TrimSpace(line), " ")
		n, err := strconv.ParseInt(at, 10, 64)
		if t := time.Unix(n, 0).Truncate(time.Minute); err == nil && t.After(h.watched[name]) {
			h.watched[name] = t
		}
	}
	return h.watched
}

// separator stands between the fields of a line. tmux replaces control characters in its output.
const separator = "|:|"

func unixMilli(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.UnixMilli(n)
}

// startupLimit is how long a CLI may take before a missing report means that caio does not understand it any more.
const startupLimit = 3 * time.Minute

// observe finds out which conversation a pane shows and what it is doing.
func (h *Host) observe(p pane, processes []claude.Process, owner map[int]int) model.Session {
	s := model.Session{CLI: model.CLI(p.cli), ID: p.id, Dir: p.dir, Host: p.name, Opened: p.created, State: model.Starting}
	switch s.CLI {
	case model.Claude:
		p.id = h.index.Current(p.id)
		s.ID = p.id
		if c := shown(p, processes, owner); c != nil {
			s.ID, s.Dir, s.Since = c.ID, cmp.Or(c.Dir, s.Dir), c.Since()
			if c.Parked != "" { // the background session it was moved to has ended
				s.ID = h.index.Current(c.ID)
			}
			s.State, s.Reason = c.State()
			if c.NameSource == "user" {
				s.Title, s.Named = model.Line(c.Name, 120), true
			}
			if c.Kind == "bg" {
				s.Job = c.Job
			}
		}
	case model.Codex:
		var prefix string
		s.State, s.Reason, prefix = codex.ParseTitle(p.title)
		if prefix != "" && !strings.HasPrefix(s.ID, prefix) {
			s.ID = ""
			for _, known := range h.history[model.Codex] {
				if strings.HasPrefix(known.ID, prefix) {
					s.ID = known.ID
				}
			}
		}
	case model.Agy:
		if r, at, err := readReport(p.name); err == nil && at.After(p.created.Add(-time.Second)) {
			s.State, s.Reason = r.Parse()
			s.Title, s.Since = model.Line(r.Title, 120), at
			s.ID = cmp.Or(r.ID, s.ID) // agy may give a conversation its id only with the first message
		}
	}
	if s.State == model.Starting || s.State == model.Unknown {
		// The CLIs' common way to report their state is the second source, because older tmux versions, which most
		// servers have, do not pass it on.
		switch p.program {
		case "working":
			s.State = model.Working
		case "blocked":
			s.State, s.Reason = model.Waiting, p.kind
		case "idle", "done", "error":
			s.State = model.Idle
		}
	}
	if s.State == model.Starting && time.Since(p.created) > startupLimit {
		s.State = model.Unknown
	}
	if p.dead {
		s.State, s.Reason = model.Exited, ""
	}
	return s
}

// shown finds the Claude process whose conversation a pane shows. The CLI the user sees can start others below it.
func shown(p pane, processes []claude.Process, owner map[int]int) *claude.Process {
	var main *claude.Process
	for i, c := range processes {
		if owner[c.PID] == p.pid && !c.Script() && (main == nil || c.StartedMS < main.StartedMS) {
			main = &processes[i]
		}
	}
	for i, c := range processes {
		// A session in the background runs in a process of its own, which the pane only displays.
		if c.Kind == "bg" && (main == nil && c.ID == p.id || main != nil && c.Job != "" && c.Job == main.Parked) {
			return &processes[i]
		}
	}
	return main
}

// owners maps each Claude process that runs inside one of our panes to the process of that pane, and others to 0.
func (h *Host) owners(processes []claude.Process, panes []pane) map[int]int {
	roots := map[int]bool{}
	for _, p := range panes {
		if p.cli == string(model.Claude) {
			roots[p.pid] = true
		}
	}
	owner := map[int]int{}
	var tree proc.Tree
	for _, c := range processes {
		if root, ok := h.treeCache[c.PID]; ok && (root == 0 || roots[root]) {
			owner[c.PID] = root
			continue
		}
		if tree == nil {
			if tree = proc.ReadTree(); tree == nil {
				return owner // try again next time instead of remembering a wrong answer
			}
		}
		h.treeCache[c.PID] = 0
		for root := range roots {
			if tree.Under(c.PID, root) {
				h.treeCache[c.PID] = root
			}
		}
		owner[c.PID] = h.treeCache[c.PID]
	}
	for pid := range h.treeCache {
		if _, ok := owner[pid]; !ok {
			delete(h.treeCache, pid)
		}
	}
	return owner
}

// placesEvery limits how often the user's own tmux server is looked at.
const placesEvery = 3 * time.Second

// places finds sessions that run in the user's own tmux, which caio can show although it did not start them. The result
// maps "cli/id" to the tmux pane.
func (h *Host) places(processes []claude.Process, sessions map[string]model.Session) map[string]string {
	if time.Since(h.placesAt) < placesEvery {
		return h.placesCache
	}
	h.placesAt = time.Now()
	h.placesCache = map[string]string{}
	panes := tmux.UserPanes()
	if len(panes) == 0 {
		return h.placesCache
	}
	pids := map[string]int{}
	for _, c := range processes {
		if c.Kind == "bg" {
			continue
		}
		if b := job(processes, c.Parked); b != nil {
			c.ID = b.ID // which it shows
		}
		pids["claude/"+c.ID] = c.PID
	}
	for cli, dir := range map[model.CLI]string{model.Codex: codex.Locks(), model.Agy: agy.Locks()} {
		var ids []string
		for _, s := range h.history[cli] {
			if s.Elsewhere {
				ids = append(ids, s.ID)
			}
		}
		for id, pid := range h.holders(dir, ids) {
			pids[string(cli)+"/"+id] = pid
		}
	}
	tree := proc.ReadTree()
	commands := map[int]string{}
	for key := range sessions {
		// The lock of a Codex conversation can belong to a server process that all terminals share. Then only the command
		// line "codex resume <id>" tells which terminal shows it.
		id, ok := strings.CutPrefix(key, string(model.Codex)+"/")
		if !ok || !sessions[key].Elsewhere {
			continue
		}
		if len(commands) == 0 {
			commands = proc.Commands()
		}
		for pid, command := range commands {
			if strings.Contains(command, id) && strings.Contains(command, "codex") {
				for _, p := range panes {
					if tree.Under(pid, p.PID) {
						h.placesCache[key] = p.Target
					}
				}
			}
		}
	}
	for key, pid := range pids {
		for _, p := range panes {
			if tree.Under(pid, p.PID) {
				h.placesCache[key] = p.Target
			}
		}
	}
	return h.placesCache
}

// holders finds the processes that have conversations open. Asking is slow on macOS, so answers are kept until the
// process is gone.
func (h *Host) holders(dir string, ids []string) map[string]int {
	out := map[string]int{}
	for _, id := range ids {
		file := filepath.Join(dir, id+".lock")
		pid := h.holderCache[file]
		if !proc.Alive(pid) {
			pid = proc.Holder(file)
			h.holderCache[file] = pid
		}
		if pid != 0 {
			out[id] = pid
		}
	}
	return out
}

// Running is the number of sessions caio runs at the moment.
func (h *Host) Running() int {
	panes, _, _ := h.panes()
	return len(panes)
}
