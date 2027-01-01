// Package model holds the small contracts shared by the CLI adapters, the machine agent and the UI.
// It contains no behaviour that touches files, processes or terminals.
package model

import (
	"slices"
	"strings"
	"time"
)

// CLI identifies a vendor command line tool.
type CLI string

const (
	Claude CLI = "claude"
	Codex  CLI = "codex"
	Agy    CLI = "agy"
)

// CLIs lists the supported tools in display order.
var CLIs = []CLI{Claude, Codex, Agy}

// ParseCLI accepts the names users type for a tool.
func ParseCLI(s string) (CLI, bool) {
	switch strings.ToLower(s) {
	case "claude", "cc", "c":
		return Claude, true
	case "codex", "cx", "x":
		return Codex, true
	case "agy", "antigravity", "a":
		return Agy, true
	}
	return "", false
}

// State is what a session is doing, as far as the user is concerned.
type State string

const (
	Waiting  State = "waiting" // blocked until the user approves or answers
	Working  State = "working"
	Idle     State = "idle"     // the turn is over, the process is alive
	Starting State = "starting" // the CLI has not reported yet; it may also show a question about trusting the directory
	Exited   State = "exited"   // the CLI failed and its last screen is kept
	Unknown  State = "unknown"  // it runs, but caio does not understand what the CLI reports
	Off      State = "off"      // history only, no process
)

// Scratch stands for the project of sessions that belong to none, such as a quick question in the home directory.
const Scratch = "scratch"

// Session is one conversation of one CLI on one machine, running or not.
type Session struct {
	CLI     CLI       `json:"cli"`
	ID      string    `json:"id,omitempty"` // vendor session id; empty until the CLI has created one
	Title   string    `json:"title,omitempty"`
	Named   bool      `json:"named,omitempty"` // the title was chosen by the user
	From    string    `json:"from,omitempty"`  // the title of the conversation this one was forked from, until it has its own
	Dir     string    `json:"dir,omitempty"`
	Real    string    `json:"real,omitempty"`    // Dir without links, if it differs
	Project string    `json:"project,omitempty"` // the folder it is listed under, or Scratch
	Prompt  string    `json:"prompt,omitempty"`  // last user prompt, shortened; search text and preview
	Updated time.Time `json:"updated"`

	State  State     `json:"state"`
	Reason string    `json:"reason,omitempty"` // why it waits: permission, question, dialog
	Since  time.Time `json:"since,omitzero"`   // when the state began, if known

	// Host is the tmux session that runs it, when caio started it on this machine, and Opened is when that was. An
	// interrupted session keeps the time, so that it comes back in its old place.
	Host   string    `json:"host,omitempty"`
	Opened time.Time `json:"opened,omitzero"`
	// Elsewhere is true when a process outside caio has the conversation open.
	Elsewhere bool `json:"elsewhere,omitempty"`
	// Pane is where it runs in the user's own tmux, if it does. caio can show it there.
	Pane string `json:"pane,omitempty"`
	// Job is the number under which Claude Code runs it in the background, outside any terminal.
	Job string `json:"job,omitempty"`
	// Lost is true when it was open in caio until a crash or reboot.
	Lost bool `json:"lost,omitempty"`
	// Unseen is true when a hosted session finished a turn after the user last looked at it.
	Unseen bool `json:"unseen,omitempty"`
	// Watched is the minute in which somebody last used a terminal that shows it. A window can stay open for days.
	Watched time.Time `json:"watched,omitzero"`

	// Machine is filled in by the UI, which merges the snapshots of several machines.
	Machine string `json:"-"`
}

// Trusted checks a session that another machine reports and removes what could do harm here. That machine may be
// compromised, while its sessions are shown, and their directories passed to programs, on this one.
func (s Session) Trusted() (Session, bool) {
	if !slices.Contains(CLIs, s.CLI) {
		return s, false
	}
	if !strings.HasPrefix(s.Dir, "/") || Clean(s.Dir) != s.Dir {
		s.Dir = ""
	}
	if !strings.HasPrefix(s.Real, "/") || Clean(s.Real) != s.Real {
		s.Real = ""
	}
	if s.Project != Scratch && (!strings.HasPrefix(s.Project, "/") || Clean(s.Project) != s.Project) {
		s.Project = ""
	}
	for _, field := range []*string{&s.ID, &s.Host, &s.Pane, &s.Job, &s.Reason} {
		if Clean(*field) != *field {
			return s, false
		}
	}
	s.Title, s.From, s.Prompt = Line(s.Title, 200), Line(s.From, 200), Line(s.Prompt, 400)
	return s, true
}

// activeFor is how long an open session counts as active after it was used.
const activeFor = 12 * time.Hour

// Active tells whether the user is busy with an open session. The shortcuts step through these only: what has been left
// open for days would be in the way.
func (s Session) Active(now time.Time) bool {
	if s.Unseen || s.State != Idle && s.State != Unknown {
		return true
	}
	for _, t := range []time.Time{s.Updated, s.Opened, s.Watched} {
		if now.Sub(t) < activeFor {
			return true
		}
	}
	return false
}

// Open reports whether the session runs where caio can show it.
func (s Session) Open() bool { return s.Host != "" || s.Pane != "" }

// Key identifies a session across refreshes. A hosted session keeps its key while the vendor id changes under it,
// which happens on /clear, /resume and /branch.
func (s Session) Key() string {
	if s.Host != "" {
		return s.Machine + "/host/" + s.Host
	}
	return s.Machine + "/" + string(s.CLI) + "/" + s.ID
}

// Snapshot is everything the UI needs to know about one machine at one moment.
type Snapshot struct {
	Version  string    `json:"version"`
	Hostname string    `json:"hostname"`
	Home     string    `json:"home"`
	Scratch  string    `json:"scratch,omitempty"` // directory for quick questions; it is created when it is used
	Time     time.Time `json:"time"`
	CLIs     []CLI     `json:"clis"`             // installed on this machine
	Speech   bool      `json:"speech,omitempty"` // it can turn speech into text
	Watch    bool      `json:"watch,omitempty"`  // who asks may only look
	Sessions []Session `json:"sessions"`
	Warnings []string  `json:"warnings,omitempty"`

	ID         string      `json:"id,omitempty"` // of the machine
	Neighbours []Neighbour `json:"neighbours,omitempty"`
}

// Neighbour is a machine that can be reached through another one.
type Neighbour struct {
	Name string `json:"name"`
	ID   string `json:"id,omitempty"`   // if it is known
	Away bool   `json:"away,omitempty"` // it has been here, but is not connected now
}
