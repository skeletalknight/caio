package proc

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func signalZero(p *os.Process) bool {
	err := p.Signal(syscall.Signal(0))
	return err == nil || err == syscall.EPERM
}

// Tree maps every process to its parent.
type Tree map[int]int

// ReadTree takes a snapshot of the process table.
func ReadTree() Tree {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=").Output()
	if err != nil {
		return nil
	}
	t := Tree{}
	for line := range strings.Lines(string(out)) {
		if f := strings.Fields(line); len(f) == 2 {
			pid, _ := strconv.Atoi(f[0])
			ppid, _ := strconv.Atoi(f[1])
			t[pid] = ppid
		}
	}
	return t
}

// Commands returns the command line of every process.
func Commands() map[int]string {
	out, _ := exec.Command("ps", "-axww", "-o", "pid=,args=").Output()
	commands := map[int]string{}
	for line := range strings.Lines(string(out)) {
		id, command, _ := strings.Cut(strings.TrimSpace(line), " ")
		if pid, err := strconv.Atoi(id); err == nil {
			commands[pid] = command
		}
	}
	return commands
}

// Under reports whether pid is root or one of its descendants.
func (t Tree) Under(pid, root int) bool {
	for range 64 {
		if pid == root {
			return true
		}
		next, ok := t[pid]
		if !ok || next <= 1 {
			return false
		}
		pid = next
	}
	return false
}
