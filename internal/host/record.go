package host

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
)

// notePath is the record of what other machines and phones have changed here.
func notePath() string { return filepath.Join(config.StateDir(), "remote.log") }

// Note adds a line to that record.
func (h *Host) Note(who, what, about string) {
	if info, err := os.Stat(notePath()); err == nil && info.Size() > 1<<20 {
		_ = os.Rename(notePath(), notePath()+".old")
	}
	_ = os.MkdirAll(config.StateDir(), 0o700)
	f, err := os.OpenFile(notePath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s  %s  %s  %s\n", time.Now().Format("2006-01-02 15:04:05"), model.Line(who, 40), model.Line(what, 20), model.Line(about, 160))
}
