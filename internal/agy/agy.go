// Package agy reads the sessions of the Google Antigravity CLI and knows how to start it.
package agy

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/proc"
	"github.com/skeletalknight/caio/internal/store"
)

// Home is the directory the CLI keeps its data in. The desktop app uses a sibling directory.
func Home() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".gemini", "antigravity-cli")
}

// Locks is the directory with one lock file for each conversation that has been open. Only held ones count.
func Locks() string { return filepath.Join(Home(), "presence") }

// History lists the conversations of the CLI, newest first.
func History() ([]model.Session, error) {
	path := filepath.Join(Home(), "conversation_summaries.db")
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	cols, err := store.Columns(db, "conversation_summaries")
	if err != nil {
		return nil, err
	}
	// The table also lists conversations of the desktop app, which the CLI cannot resume, and subagents.
	rows, err := db.Query("SELECT conversation_id, title, preview, workspace_uris, CAST(last_modified_time AS TEXT), status, " +
		store.Pick(cols, "has_waiting_steps", "0") + " FROM conversation_summaries WHERE parent_conversation_id = '' AND step_count > 0 AND " +
		"coalesce(" + store.Pick(cols, "non_top_level", "0") + ", 0) = 0 AND " + // runs of "agy -p"
		store.Pick(cols, "app_data_dir", "'antigravity-cli'") + " IN ('', 'antigravity-cli') ORDER BY last_modified_time DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	open := proc.Locked(Locks())
	var out []model.Session
	for rows.Next() {
		var id, title, preview, workspaces, modified, status string
		var waiting bool
		if err := rows.Scan(&id, &title, &preview, &workspaces, &modified, &status, &waiting); err != nil {
			return nil, err
		}
		if title == "" {
			title = preview
		}
		s := model.Session{CLI: model.Agy, ID: id, Title: model.Line(title, 120), Dir: workspace(workspaces), Prompt: model.Line(preview, 300), Updated: parseTime(modified), State: model.Off, Elsewhere: open[id]}
		if s.Elsewhere {
			switch {
			case waiting:
				s.State = model.Waiting
			case status == "CASCADE_RUN_STATUS_RUNNING":
				s.State = model.Working
			default:
				s.State = model.Idle
			}
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func workspace(raw string) string {
	var uris []string
	if json.Unmarshal([]byte(raw), &uris) != nil || len(uris) == 0 {
		return ""
	}
	u, err := url.Parse(uris[0])
	if err != nil {
		return ""
	}
	return u.Path
}

func parseTime(s string) time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05.999999999-07:00", time.RFC3339Nano, "2006-01-02 15:04:05.999999999 -0700 MST"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// Args returns the command line for a new or resumed conversation. report is a shell command that receives agy's
// status JSON on stdin each time the state changes. It takes the place of the user's own status line command, if there is
// one, and has to run that itself.
func Args(id, report string) []string {
	args := []string{"agy"}
	if id != "" {
		args = append(args, "--conversation", id)
	}
	line := statusLine()
	if command(line) == "" {
		line = map[string]any{"type": "command", "stack_with_default": true} // keeps agy's own status line visible
	}
	line["command"], line["enabled"] = report, true
	// --settings applies to this process only.
	settings, _ := json.Marshal(map[string]any{"statusLine": line})
	return append(args, "--settings", string(settings))
}

// Report is the part of agy's status JSON that caio uses.
type Report struct {
	ID      string `json:"conversation_id"`
	Title   string `json:"conversation_title"`
	State   string `json:"agent_state"`
	Pending bool   `json:"tool_confirmation_pending"`
}

// Parse turns a report into a state.
func (r Report) Parse() (model.State, string) {
	switch {
	case r.Pending:
		return model.Waiting, "permission"
	case r.State == "authenticating":
		return model.Waiting, "sign-in"
	case r.State == "working", r.State == "tool_use", r.State == "reviewing":
		return model.Working, ""
	case r.State == "", r.State == "idle", r.State == "error":
		return model.Idle, ""
	case r.State == "initializing":
		return model.Starting, ""
	}
	return model.Unknown, ""
}

// StatusCommand is the status line command from the user's settings, or empty.
func StatusCommand() string { return command(statusLine()) }

func statusLine() map[string]any {
	raw, err := os.ReadFile(filepath.Join(Home(), "settings.json"))
	if err != nil {
		return nil
	}
	var s struct {
		StatusLine map[string]any `json:"statusLine"`
	}
	_ = json.Unmarshal(raw, &s)
	return s.StatusLine
}

func command(line map[string]any) string {
	if on, ok := line["enabled"].(bool); ok && !on {
		return "" // "/statusline off" keeps the command in the file
	}
	c, _ := line["command"].(string)
	return strings.TrimSpace(c)
}
