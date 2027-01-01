package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
)

// lostFor is how long caio offers to reopen sessions that a crash or reboot has ended.
const lostFor = 7 * 24 * time.Hour

// openSet remembers which sessions were running, so that they can be reopened after the tmux server has gone. The
// conversations themselves are safe in the history of each CLI; what would be lost is knowing which ones were in use.
type openSet struct {
	Open []openEntry `json:"open"`
	Lost []openEntry `json:"lost,omitempty"`
}

type openEntry struct {
	CLI    model.CLI `json:"cli"`
	ID     string    `json:"id"`
	Dir    string    `json:"dir"`
	Lost   time.Time `json:"lost,omitzero"`
	Opened time.Time `json:"opened,omitzero"`
}

func (e openEntry) key() string { return string(e.CLI) + "/" + e.ID }

func openSetPath() string {
	name := Socket() + "-open"
	// Servers of a cluster often share the home directory, but each has sessions of its own. A Mac has not, and its name can
	// change with the network.
	if hostname, err := os.Hostname(); err == nil && runtime.GOOS == "linux" {
		name += "-" + hostname
	}
	return filepath.Join(config.StateDir(), name+".json")
}

func readOpenSet() openSet {
	var s openSet
	if raw, err := os.ReadFile(openSetPath()); err == nil {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

func (s openSet) write() {
	if raw, err := json.MarshalIndent(s, "", "  "); err == nil {
		_ = config.WriteFile(openSetPath(), append(raw, '\n'))
	}
}

// track updates the record from what runs now and returns the sessions to offer for reopening.
func track(running bool, hosted []model.Session, now time.Time) map[string]time.Time {
	old := readOpenSet()
	next := openSet{Lost: old.Lost}
	if running {
		for _, s := range hosted {
			if s.ID != "" && s.State != model.Exited {
				next.Open = append(next.Open, openEntry{CLI: s.CLI, ID: s.ID, Dir: s.Dir, Opened: s.Opened})
			}
		}
	} else {
		// The server does not end by itself, so whatever was open has been interrupted.
		for _, e := range old.Open {
			if !slices.ContainsFunc(next.Lost, func(l openEntry) bool { return l.key() == e.key() }) {
				e.Lost = now
				next.Lost = append(next.Lost, e)
			}
		}
	}
	next.Lost = slices.DeleteFunc(slices.Clone(next.Lost), func(e openEntry) bool {
		return now.Sub(e.Lost) > lostFor || slices.ContainsFunc(next.Open, func(o openEntry) bool { return o.key() == e.key() })
	})
	slices.SortFunc(next.Open, func(a, b openEntry) int { return compare(a.key(), b.key()) })
	same := func(a, b openEntry) bool { return a.key() == b.key() && a.Dir == b.Dir && a.Opened.Equal(b.Opened) }
	if !slices.EqualFunc(old.Open, next.Open, same) || !slices.EqualFunc(old.Lost, next.Lost, same) {
		next.write()
	}
	lost := map[string]time.Time{}
	for _, e := range next.Lost {
		lost[e.key()] = e.Opened
	}
	return lost
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Forget stops offering an interrupted session for reopening.
func (h *Host) Forget(cli model.CLI, id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := readOpenSet()
	s.Lost = slices.DeleteFunc(s.Lost, func(e openEntry) bool { return e.CLI == cli && e.ID == id })
	s.write()
	return nil
}
