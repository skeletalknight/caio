package proc

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// heldLocks relies on F_GETLK, which on macOS also reports locks taken with flock(2).
func heldLocks(files []string) map[string]bool {
	out := map[string]bool{}
	for _, name := range files {
		f, err := os.OpenFile(name, os.O_RDWR, 0)
		if err != nil {
			continue
		}
		l := syscall.Flock_t{Type: syscall.F_WRLCK}
		if syscall.FcntlFlock(f.Fd(), syscall.F_GETLK, &l) == nil && l.Type != syscall.F_UNLCK {
			out[name] = true
		}
		f.Close()
	}
	return out
}

// holder asks lsof, because the kernel does not say who took a lock with flock(2).
func holder(file string) int {
	out, _ := exec.Command("lsof", "-t", "--", file).Output()
	line, _, _ := strings.Cut(string(out), "\n")
	pid, _ := strconv.Atoi(line)
	return pid
}
