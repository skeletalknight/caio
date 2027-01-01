// Package host manages the sessions of one machine: the ones caio runs in its private tmux server, the ones other
// terminals run, and the recorded ones nobody runs. The same code serves the local machine and, over SSH, the others.
package host

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/skeletalknight/caio/internal/agy"
	"github.com/skeletalknight/caio/internal/claude"
	"github.com/skeletalknight/caio/internal/codex"
	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/tmux"
)

// Transcript paths and names are looked up again on the next snapshot.
func (h *Host) expire() {
	h.mu.Lock()
	h.readAt = time.Time{}
	h.mu.Unlock()
}

// historyEvery limits how often recorded sessions are read again. Live state is read on every snapshot.
const historyEvery = 5 * time.Second

// Host is one machine.
type Host struct {
	Version string
	Config  config.Config
	Program string // path of the caio binary, which agy calls to report its state

	tmux  tmux.Server
	index *claude.Index

	acting     sync.Map // a lock for each session, so that clients act on it one after the other
	mu         sync.Mutex
	history    map[model.CLI][]model.Session
	readAt     time.Time
	warnings   []string
	last       model.Snapshot
	clis       []model.CLI
	clisAt     time.Time
	stopSearch context.CancelCauseFunc
	treeCache  map[int]int // Claude process id -> pane process id

	placesAt    time.Time
	placesCache map[string]string
	holderCache map[string]int
	watchedAt   time.Time
	watched     map[string]time.Time // by tmux session

	projects projects
	scratch  func() string
	sweptAt  time.Time
}

// Socket is the name of the tmux server that runs the sessions. The environment variable keeps tests apart from real use.
func Socket() string { return cmp.Or(os.Getenv("CAIO_SOCKET"), "caio") }

// New prepares a machine. It starts nothing.
func New(version, program string, c config.Config) *Host {
	return &Host{
		Version: version, Config: c, Program: program,
		tmux:      tmux.Server{Socket: Socket(), Conf: filepath.Join(config.StateDir(), Socket()+".conf")},
		index:     &claude.Index{Cache: filepath.Join(config.CacheDir(), "claude.json")},
		history:   map[model.CLI][]model.Session{},
		treeCache: map[int]int{}, holderCache: map[string]int{},
		scratch: sync.OnceValue(func() string { return resolve(expand(cmp.Or(c.Scratch, config.DefaultScratch))) }),
	}
}

// Tmux gives access to the server that runs the sessions.
func (h *Host) Tmux() tmux.Server { return h.tmux }

// Snapshot describes the machine now.
func (h *Host) Snapshot() model.Snapshot {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	hostname, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	snap := model.Snapshot{Version: h.Version, Hostname: hostname, Home: home, Scratch: h.Scratch(), Speech: h.speech() != "", Time: now}
	if now.Sub(h.clisAt) > 10*time.Minute {
		// A login shell can take seconds to start, so the list appears first and this follows with a later snapshot.
		h.clisAt = now
		go func() {
			clis, _ := h.Installed()
			h.mu.Lock()
			h.clis = clis
			h.mu.Unlock()
		}()
	}
	snap.CLIs = h.clis
	// The processes come first: a CLI that has registered by now then has its pane in the list below.
	processes := claude.Processes()
	panes, running, err := h.panes()
	if err != nil {
		if h.last.Sessions != nil {
			// Better a second old than empty. Nothing is concluded from a failed look.
			last := h.last
			last.Time, last.Warnings = now, []string{err.Error()}
			return last
		}
		snap.Warnings = append(snap.Warnings, err.Error())
	}
	// Where a new background session comes from is in the transcript of the old one.
	young := func(p claude.Process) bool {
		return p.Kind == "bg" && now.Sub(time.UnixMilli(p.StartedMS)) < historyEvery
	}
	if now.Sub(h.readAt) > historyEvery || slices.ContainsFunc(processes, young) {
		h.readHistory()
		h.readAt = time.Now()
	}
	h.rejoin(processes)
	snap.Warnings = append(snap.Warnings, h.warnings...)

	// Sessions that no pane of ours shows, by "cli/id". What is left in the end is history.
	rest := map[string]model.Session{}
	for _, list := range h.history {
		for _, s := range list {
			rest[key(s)] = s
		}
	}
	owner := h.owners(processes, panes)
	names := h.names()

	hosted := map[string]bool{}
	var open []model.Session
	for _, p := range panes {
		s := h.observe(p, processes, owner)
		if old, ok := rest[key(s)]; ok && s.ID != "" {
			s.Title, s.Named, s.Prompt, s.Updated = cmp.Or(s.Title, old.Title), s.Named || old.Named, old.Prompt, old.Updated
			if !p.moved {
				s.Dir = cmp.Or(old.Dir, s.Dir)
			}
			if s.Since.IsZero() {
				s.Since = old.Updated
			}
			delete(rest, key(s))
		}
		if s.ID != "" {
			hosted[key(s)] = true
			if s.ID != p.id {
				// Remembering the id lets the session be found again after the CLI has stopped reporting it.
				_, _ = h.tmux.Run("set-option", "-t", "="+p.name+":", "@caio_id", s.ID)
				if p.id != "" && p.from != "" {
					p.from = "" // a new conversation in the same process is no copy any more
					_, _ = h.tmux.Run("set-option", "-u", "-t", "="+p.name+":", "@caio_from")
				}
			}
		}
		c := job(processes, s.Job)
		if c != nil && c.Name != c.Job && s.Title == "" && s.Prompt == "" {
			s.Title = model.Line(c.Name, 120)
		}
		if p.label != "" && s.ID == "" {
			s.Title, s.Named = p.label, true
		} else if p.label != "" {
			names[key(s)] = customName{Name: p.label}
			if names.store() == nil {
				_, _ = h.tmux.Run("set-option", "-u", "-t", "="+p.name+":", "@caio_name")
			}
		}
		if s.Title == "" && s.Prompt == "" && p.from != "" {
			for _, known := range h.history[s.CLI] {
				if known.ID == p.from {
					s.From = names.apply(known).Title
				}
			}
		}
		if s.Updated.IsZero() {
			s.Updated = p.created
		}
		if p.attached {
			s.Watched = h.watchers()[p.name]
			if s.Since.After(p.seen) {
				_, _ = h.tmux.Run("set-option", "-t", "="+p.name+":", "@caio_seen", strconv.FormatInt(now.UnixMilli(), 10))
			}
		} else if s.State == model.Idle && s.Since.After(p.seen) && s.Updated.After(p.created) {
			// Something was said since it was opened. Becoming idle after a mere resume or move is no news.
			s.Unseen = c == nil || !c.Silent
		}
		open = append(open, s)
	}
	lost := map[string]time.Time{}
	if err == nil {
		lost = track(running, open, now)
	}
	for _, s := range open {
		snap.Sessions = append(snap.Sessions, names.apply(s))
	}

	places := h.places(processes, rest)
	for _, p := range processes {
		id := string(model.Claude) + "/" + p.ID
		s, ok := rest[id]
		// What scripts say to each other is no session for the list, and neither is a process that waits for its first use.
		// But any process that has a listed conversation open must keep it from being opened twice, wherever it runs.
		if hosted[id] || !ok && (p.Script() || p.Spare || owner[p.PID] != 0) || job(processes, p.Parked) != nil {
			continue
		}
		if !ok {
			s = model.Session{CLI: model.Claude, ID: p.ID, Title: model.Line(p.Name, 120), Dir: p.Dir, Updated: p.Since()}
		}
		s.Elsewhere = true
		s.State, s.Reason = p.State()
		s.Since = p.Since()
		if p.Kind == "bg" {
			s.Job = p.Job
		}
		if p.StartedMS != 0 {
			s.Opened = time.UnixMilli(p.StartedMS)
		}
		rest[id] = s
	}
	for id, s := range rest {
		if hosted[id] {
			continue
		}
		if s.Elsewhere {
			s.Pane = places[id]
		} else {
			if opened, ok := lost[id]; ok {
				s.Lost, s.Opened = true, opened // R brings them back in the same order
			}
		}
		snap.Sessions = append(snap.Sessions, names.apply(s))
	}
	h.assign(snap.Sessions)
	if running {
		h.sweep(now)
	}
	slices.SortFunc(snap.Sessions, func(a, b model.Session) int {
		return cmp.Or(b.Updated.Compare(a.Updated), cmp.Compare(a.Key(), b.Key()))
	})
	h.last = snap
	return snap
}

// rejoin gives background sessions in which nothing has been said the id of the conversation they continue. That one has
// the transcript, by which it is named, read, searched, and opened again if the process ends without a message.
func (h *Host) rejoin(processes []claude.Process) {
	for i := range processes {
		p := &processes[i]
		if old := h.index.Current(p.ID); p.Kind == "bg" && old != p.ID {
			p.ID, p.Silent = old, true
		}
	}
}

// job finds a session Claude Code runs in the background.
func job(processes []claude.Process, id string) *claude.Process {
	for i, p := range processes {
		if id != "" && p.Kind == "bg" && p.Job == id {
			return &processes[i]
		}
	}
	return nil
}

func key(s model.Session) string { return string(s.CLI) + "/" + s.ID }

func (h *Host) readHistory() {
	h.warnings = nil
	var wg sync.WaitGroup
	var mu sync.Mutex
	for cli, read := range map[model.CLI]func() ([]model.Session, error){model.Claude: h.index.History, model.Codex: codex.History, model.Agy: agy.History} {
		wg.Go(func() {
			list, err := read()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				// Keep the previous list: a busy database is not a reason to empty the screen.
				h.warnings = append(h.warnings, fmt.Sprintf("read %s sessions: %v", cli, err))
				return
			}
			h.history[cli] = list
		})
	}
	wg.Wait()
	slices.Sort(h.warnings)
	h.moveNames(h.index.Moved())
}
