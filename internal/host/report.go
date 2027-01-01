package host

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/skeletalknight/caio/internal/agy"
	"github.com/skeletalknight/caio/internal/config"
)

// Report stores the status JSON agy sends for the session that runs in the named tmux session. It stands in for the
// user's own status line command, so it also runs that one, which writes to out.
func Report(name string, in io.Reader, out io.Writer) error {
	status, err := io.ReadAll(io.LimitReader(in, 1<<20))
	if err != nil {
		return err
	}
	err = report(name, status)
	if own := agy.StatusCommand(); own != "" {
		c := exec.Command("sh", "-c", own)
		c.Stdin, c.Stdout = bytes.NewReader(status), out
		err = errors.Join(err, c.Run())
	}
	return err
}

func report(name string, status []byte) error {
	if name == "" || name != filepath.Base(name) {
		return errors.New("bad session name")
	}
	var r agy.Report
	if err := json.Unmarshal(status, &r); err != nil {
		return err
	}
	// agy also reports when only token counts change. The file is left alone then, so its time tells when the state began.
	if old, _, err := readReport(name); err == nil && old == r {
		return nil
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return config.WriteFile(reportPath(name), raw)
}

func readReport(name string) (agy.Report, time.Time, error) {
	path := reportPath(name)
	info, err := os.Stat(path)
	if err != nil {
		return agy.Report{}, time.Time{}, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return agy.Report{}, time.Time{}, err
	}
	var r agy.Report
	return r, info.ModTime(), json.Unmarshal(raw, &r)
}

func reportPath(name string) string { return filepath.Join(config.StateDir(), "agy", name+".json") }
