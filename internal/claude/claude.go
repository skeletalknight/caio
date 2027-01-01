// Package claude reads the sessions of Claude Code and knows how to start it.
package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/proc"
)

// Home is the directory Claude Code keeps its data in.
func Home() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

// Process is a running Claude Code, as it describes itself in ~/.claude/sessions/<pid>.json.
type Process struct {
	PID        int    `json:"pid"`
	ID         string `json:"sessionId"`
	Dir        string `json:"cwd"`
	Name       string `json:"name"`
	NameSource string `json:"nameSource"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	WaitingFor string `json:"waitingFor"`
	SinceMS    int64  `json:"statusUpdatedAt"`
	StartedMS  int64  `json:"startedAt"`
	ProcStart  string `json:"procStart"`
	Job        string `json:"jobId"`       // of a background session
	Parked     string `json:"parkedJobId"` // the background session this one was moved to; the process only waits
	Spare      bool   `json:"spare"`       // Claude Code keeps it ready for the next background session
	Entrypoint string `json:"entrypoint"`
	Silent     bool   `json:"-"` // moved to the background, and nothing has been said since
}

// Script reports whether a program runs the session, for example "claude -p", and not a person. The agent of a session
// often starts such processes itself, and they come and go below the one the user sees.
func (p Process) Script() bool { return strings.HasPrefix(p.Entrypoint, "sdk") }

var (
	verifiedMu sync.Mutex
	verified   = map[int]string{} // process id -> start time that was found to match
)

// Processes lists the running sessions. The files are the same source "claude agents --json" uses, which takes
// half a second to start and so cannot be polled.
func Processes() []Process {
	files, _ := filepath.Glob(filepath.Join(Home(), "sessions", "*.json"))
	var found []Process
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var p Process
		if json.Unmarshal(raw, &p) == nil && p.ID != "" && proc.Alive(p.PID) {
			// ps pads the days 1 to 9 with a second space.
			p.ProcStart = strings.Join(strings.Fields(p.ProcStart), " ")
			found = append(found, p)
		}
	}
	// A crashed session leaves its file behind, and its process id may belong to another program by now.
	verifiedMu.Lock()
	defer verifiedMu.Unlock()
	var ask []int
	for _, p := range found {
		if p.ProcStart != "" && verified[p.PID] != p.ProcStart {
			ask = append(ask, p.PID)
		}
	}
	started := proc.Started(ask)
	var out []Process
	for _, p := range found {
		if p.ProcStart != "" && verified[p.PID] != p.ProcStart {
			if started[p.PID] != p.ProcStart {
				continue
			}
			verified[p.PID] = p.ProcStart
		}
		out = append(out, p)
	}
	return out
}

// State translates the status Claude Code reports.
func (p Process) State() (model.State, string) {
	switch p.Status {
	case "waiting":
		switch {
		case strings.Contains(p.WaitingFor, "permission"):
			return model.Waiting, "permission"
		case strings.Contains(p.WaitingFor, "input"):
			return model.Waiting, "question"
		}
		return model.Waiting, "dialog"
	case "busy":
		return model.Working, ""
	case "shell": // the turn is over, a command it started still runs
		return model.Working, "shell"
	case "idle":
		return model.Idle, ""
	}
	return model.Unknown, ""
}

// Since is when the current status began.
func (p Process) Since() time.Time {
	if p.SinceMS == 0 {
		return time.Time{}
	}
	return time.UnixMilli(p.SinceMS)
}

// AttachArgs returns the command line that shows a session Claude Code runs in the background.
func AttachArgs(job string) []string { return []string{"claude", "attach", job} }

// Args returns the command line for a new, resumed or forked conversation. program, if it is not empty, is caio, whose tool to
// show files this process gets; the settings of the user stay as they are.
func Args(id string, fork bool, program string) []string {
	args := []string{"claude"}
	if program != "" {
		servers, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"caio": map[string]any{"command": program, "args": []string{"mcp"}}}})
		// Both options take several values. With "=" they leave what follows alone.
		args = append(args, "--mcp-config="+string(servers), "--allowedTools=mcp__caio__show_file")
	}
	if id != "" {
		args = append(args, "--resume", id)
		if fork {
			args = append(args, "--fork-session")
		}
	}
	return args
}
