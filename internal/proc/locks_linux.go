package proc

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// heldLocks reads /proc/locks, because F_GETLK on Linux does not see locks taken with flock(2).
func heldLocks(files []string) map[string]bool {
	owners := lockOwners()
	out := map[string]bool{}
	for _, name := range files {
		if _, ok := owners[inode(name)]; ok {
			out[name] = true
		}
	}
	return out
}

func holder(file string) int { return lockOwners()[inode(file)] }

// lockOwners maps the inode of every locked file to a process that holds the lock.
func lockOwners() map[uint64]int {
	raw, err := os.ReadFile("/proc/locks")
	if err != nil {
		return nil
	}
	owners := map[uint64]int{}
	for line := range strings.Lines(string(raw)) {
		// 1: FLOCK  ADVISORY  WRITE 1234 08:02:131090 0 EOF
		// A line with "->" is a process that waits for the lock, not its holder.
		f := strings.Fields(line)
		if len(f) < 6 || f[1] == "->" {
			continue
		}
		parts := strings.Split(f[5], ":")
		n, err := strconv.ParseUint(parts[len(parts)-1], 10, 64)
		if pid, perr := strconv.Atoi(f[4]); err == nil && perr == nil {
			owners[n] = pid
		}
	}
	return owners
}

func inode(name string) uint64 {
	var st syscall.Stat_t
	if syscall.Stat(name, &st) != nil {
		return 0
	}
	return st.Ino
}
