package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
)

// Rename gives a session a name in caio's list. An empty name restores the CLI's own title. A session that is still
// starting has no id; it is named by the tmux session that runs it.
func (h *Host) Rename(cli model.CLI, id, session, name string) error {
	name = model.Line(name, 120)
	if id == "" {
		if !h.tmux.Has(session) {
			return errGone
		}
		_, err := h.tmux.Run("set-option", "-t", "="+session+":", "@caio_name", strings.ReplaceAll(name, separator, " "))
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	native := ""
	for _, s := range h.history[cli] {
		if s.ID == id {
			native = s.Title
		}
	}
	n := h.names()
	key := string(cli) + "/" + id
	if name == "" {
		delete(n, key)
	} else {
		n[key] = customName{Name: name, Native: native}
	}
	return n.store()
}

// customName is a name given in caio's list, and the title it replaced. A name the user gives later in the CLI wins, a
// title the CLI makes up does not. Codex does not say which of the two its titles are, so there caio's name stays.
type customName struct {
	Name   string `json:"name"`
	Native string `json:"native"`
}

type names map[string]customName

// moveNames keeps the names of conversations that go on under another id.
func (h *Host) moveNames(moved map[string]string) {
	n, changed := h.names(), false
	for range moved { // one conversation can move several times
		for from, to := range moved {
			from, to = string(model.Claude)+"/"+from, string(model.Claude)+"/"+to
			if old, ok := n[from]; ok {
				if _, named := n[to]; !named {
					n[to] = old
				}
				delete(n, from)
				changed = true
			}
		}
	}
	if changed {
		_ = n.store()
	}
}

func (n names) store() error {
	raw, err := json.MarshalIndent(n, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFile(namesPath(), append(raw, '\n'))
}

func namesPath() string { return filepath.Join(config.StateDir(), "names.json") }

func (h *Host) names() names {
	n := names{}
	if raw, err := os.ReadFile(namesPath()); err == nil {
		_ = json.Unmarshal(raw, &n)
	}
	return n
}

func (n names) apply(s model.Session) model.Session {
	if c, ok := n[string(s.CLI)+"/"+s.ID]; ok && s.ID != "" && (!s.Named || c.Native == s.Title) {
		s.Title, s.Named = c.Name, true
	}
	return s
}
