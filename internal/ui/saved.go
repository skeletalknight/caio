package ui

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/skeletalknight/caio/internal/config"
)

// saved is what the list remembers between windows.
type saved struct {
	Folded map[string]bool `json:"folded,omitempty"`
	ByTime bool            `json:"by_time,omitempty"` // the history by day instead of by directory
	Width  int             `json:"width,omitempty"`
	// Last are the names of the session that was shown last: as it runs, and as it is found in the history.
	Last    []string `json:"last,omitempty"`
	Console int      `json:"console,omitempty"` // height of the shell
	Option  bool     `json:"option,omitempty"`  // a shortcut with Option and a letter has arrived
	// Instead is the width in the settings that Width replaced. A later change of the settings counts again.
	Instead int `json:"instead,omitempty"`
}

func savedPath() string { return filepath.Join(config.StateDir(), "list.json") }

func loadSaved() saved {
	s := saved{}
	if raw, err := os.ReadFile(savedPath()); err == nil {
		_ = json.Unmarshal(raw, &s)
	}
	if s.Folded == nil {
		s.Folded = map[string]bool{}
	}
	return s
}

func (s saved) store() {
	if raw, err := json.Marshal(s); err == nil {
		_ = config.WriteFile(savedPath(), raw)
	}
}

// remember changes what is stored. Another window may have changed something else in the meantime.
func (m *sidebar) remember(change func(*saved)) {
	m.saved = loadSaved()
	change(&m.saved)
	m.saved.store()
}
