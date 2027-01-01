package proc

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// Started returns when processes were started, in the notation Claude Code records as procStart: clock ticks since boot
// on Linux, and a UTC date on macOS. A process id alone is not enough to recognise a process, because the system uses the
// ids of ended processes again, after a reboot even at once.
func Started(pids []int) map[int]string {
	out := map[int]string{}
	if len(pids) == 0 {
		return out
	}
	if runtime.GOOS == "linux" {
		for _, pid := range pids {
			raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
			if err != nil {
				continue
			}
			// The second field is the program name in parentheses and may contain anything, so count from its end.
			i := strings.LastIndexByte(string(raw), ')')
			if f := strings.Fields(string(raw)[i+1:]); i >= 0 && len(f) > 19 {
				out[pid] = f[19]
			}
		}
		return out
	}
	list := make([]string, len(pids))
	for i, pid := range pids {
		list[i] = strconv.Itoa(pid)
	}
	c := exec.Command("ps", "-o", "pid=,lstart=", "-p", strings.Join(list, ","))
	c.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC0")
	raw, _ := c.Output() // ps also fails when only some of the processes exist
	for line := range strings.Lines(string(raw)) {
		f := strings.Fields(line)
		if pid, err := strconv.Atoi(first(f)); err == nil {
			out[pid] = strings.Join(f[1:], " ")
		}
	}
	return out
}

func first(f []string) string {
	if len(f) == 0 {
		return ""
	}
	return f[0]
}
