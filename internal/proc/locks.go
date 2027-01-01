// Package proc answers questions about running processes without interfering with them.
package proc

import (
	"os"
	"path/filepath"
	"strings"
)

// Locked returns the base names, without ".lock", of the lock files in dir that some process holds.
// Codex and agy hold one such file for every conversation they have open. The check only looks at the locks:
// taking one, even for a moment, could make the CLI believe the conversation is open elsewhere.
func Locked(dir string) map[string]bool {
	files, _ := filepath.Glob(filepath.Join(dir, "*.lock"))
	if len(files) == 0 {
		return nil
	}
	held := heldLocks(files)
	out := map[string]bool{}
	for _, f := range files {
		if held[f] {
			out[strings.TrimSuffix(filepath.Base(f), ".lock")] = true
		}
	}
	return out
}

// Holder returns the process that holds a lock file, or 0.
func Holder(file string) int { return holder(file) }

// Alive reports whether a process exists.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	return err == nil && signalZero(p)
}
