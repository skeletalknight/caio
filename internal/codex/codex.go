// Package codex reads the sessions of the OpenAI Codex CLI and knows how to start it.
package codex

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/proc"
	"github.com/skeletalknight/caio/internal/store"
)

// Home is the directory Codex keeps its data in.
func Home() string {
	if d := os.Getenv("CODEX_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".codex")
}

// Locks is the directory with one lock file for each conversation that is open.
func Locks() string { return filepath.Join(Home(), "thread-writer-locks") }

// database opens the list of conversations. It is nil if there is none yet.
func database() (*sql.DB, error) {
	// The number in the file name is a schema version. Codex bumps it and leaves the old file behind.
	files, _ := filepath.Glob(filepath.Join(Home(), "state_*.sqlite"))
	if len(files) == 0 {
		return nil, nil
	}
	db, err := store.OpenReadOnly(slices.MaxFunc(files, func(a, b string) int { return schema(a) - schema(b) }))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return db, err
}

// History lists the conversations Codex has recorded, newest first.
func History() ([]model.Session, error) {
	db, err := database()
	if err != nil || db == nil {
		return nil, err
	}
	defer db.Close()
	cols, err := store.Columns(db, "threads")
	if err != nil {
		return nil, err
	}
	// Subagents, side chats and "codex exec" runs are not conversations a person would come back to.
	rows, err := db.Query("SELECT id, " + store.Pick(cols, "name", "NULL") + ", title, cwd, updated_at, first_user_message, " +
		store.Pick(cols, "preview", "''") + " FROM threads WHERE archived = 0 AND source <> 'exec' AND source NOT LIKE '{%' AND " +
		"coalesce(" + store.Pick(cols, "thread_source", "'user'") + ", 'user') = 'user' AND first_user_message <> '' ORDER BY updated_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	open := proc.Locked(Locks())
	var out []model.Session
	for rows.Next() {
		var id, title, cwd, first string
		var name, preview *string
		var updated int64
		if err := rows.Scan(&id, &name, &title, &cwd, &updated, &first, &preview); err != nil {
			return nil, err
		}
		s := model.Session{CLI: model.Codex, ID: id, Title: model.Line(title, 120), Dir: cwd, Prompt: model.Line(first, 300), Updated: time.Unix(updated, 0), State: model.Off, Elsewhere: open[id]}
		if name != nil && *name != "" {
			// Codex fills "name" both for /rename and for its own generated names, and does not say which it was.
			s.Title = model.Line(*name, 120)
		}
		if s.Elsewhere {
			s.State = model.Unknown // the database does not tell what a running session is doing
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func schema(path string) int {
	n := 0
	for _, r := range strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "state_"), ".sqlite") {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// Args returns the command line for a new, resumed or forked conversation. program, if it is not empty, is caio, whose tool to
// show files this process gets.
func Args(id string, fork bool, program string) []string {
	args := []string{"codex"}
	switch {
	case id != "" && fork:
		args = append(args, "fork", id)
	case id != "":
		args = append(args, "resume", id)
	}
	// Codex reports its state and thread id in the terminal title, but only when asked to. The override lasts for this
	// process, so the user's config.toml stays as it is.
	args = append(args, "-c", `tui.terminal_title=["activity","run-state","thread-id"]`)
	if program != "" {
		path, _ := json.Marshal(program) // as a string of TOML, too
		args = append(args, "-c", `mcp_servers.caio={command=`+string(path)+`,args=["mcp"],default_tools_approval_mode="approve"}`)
	}
	return args
}

var threadID = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{1,12}`)

// ParseTitle reads the state and the thread id, possibly cut short, from the terminal title requested by Args.
func ParseTitle(title string) (state model.State, reason, idPrefix string) {
	idPrefix = threadID.FindString(title)
	switch {
	case strings.Contains(title, "Action Required"):
		return model.Waiting, "permission", idPrefix
	case strings.Contains(title, "Ready"):
		return model.Idle, "", idPrefix
	case strings.Contains(title, "Working"), strings.Contains(title, "Thinking"), strings.Contains(title, "Reviewing"), strings.Contains(title, "Waiting"):
		return model.Working, "", idPrefix
	case strings.Contains(title, "Starting"):
		return model.Starting, "", idPrefix
	case idPrefix != "":
		return model.Unknown, "", idPrefix
	}
	// The title still is what the shell or tmux had set.
	return model.Starting, "", ""
}
