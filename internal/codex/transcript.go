package codex

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/skeletalknight/caio/internal/model"
)

// patched finds the files of an apply_patch call inside a JSON string, where a line break is written as \n.
var patched = regexp.MustCompile(`\*\*\* (?:Update|Add) File: (.+?)(?:\\n|\\r|")`)

// Transcripts maps conversations to their current files. Going back to an earlier message makes Codex continue in a new
// file and leave the old one as it is. Only the database tells which one counts.
func Transcripts() map[string]string {
	db, err := database()
	if err != nil || db == nil {
		return nil
	}
	defer db.Close()
	rows, err := db.Query("SELECT id, rollout_path FROM threads")
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, path string
		if rows.Scan(&id, &path) == nil {
			out[id] = path
		}
	}
	return out
}

// Files maps the ids of files to their paths. The first file of a conversation has the same id as the conversation.
func Files() map[string]string {
	files, _ := filepath.Glob(filepath.Join(Home(), "sessions", "*", "*", "*", "*.jsonl"))
	out := make(map[string]string, len(files))
	for _, f := range files {
		// rollout-2026-12-31T01-32-28-<conversation>.jsonl or, after going back, …-<conversation>_<file>.jsonl
		if name := strings.TrimSuffix(filepath.Base(f), ".jsonl"); len(name) > 36 {
			out[name[len(name)-36:]] = f
		}
	}
	return out
}

// Part is the beginning of a file, up to a line number that Codex calls ordinal. Zero means all of it.
type Part struct {
	ID     string // the conversation the file belongs to
	Path   string
	Before int
}

// Parts lists what makes up the conversation with this current file, oldest first. A file that continues another one, after a
// fork or after going back, holds only what is new and names the file it continues. complete is false if that one cannot
// be found any more.
func Parts(files map[string]string, path string) (parts []Part, complete bool) {
	before := 0
	for range 32 { // forks of forks; the limit is for damaged files
		if path == "" {
			return parts, false
		}
		parts = slices.Insert(parts, 0, Part{threadID.FindString(filepath.Base(path)), path, before})
		var first struct {
			Payload struct {
				Base struct {
					File   string `json:"thread_id"` // the id of a file, in spite of its name
					Before int    `json:"end_ordinal_exclusive"`
				} `json:"history_base"`
			} `json:"payload"`
		}
		_ = model.EachLine(path, func(line []byte) bool {
			_ = json.Unmarshal(line, &first)
			return false
		})
		base := first.Payload.Base
		if base.File == "" || base.Before == 0 {
			return parts, true
		}
		path = files[base.File]
		// A fork of the middle of a fork can start before the point at which the outer one began.
		if before == 0 || base.Before < before {
			before = base.Before
		}
	}
	return parts, false
}

// Ordinal is the number of a line, or 0 if it has none.
func Ordinal(line []byte) int {
	var r struct {
		Ordinal int `json:"ordinal"`
	}
	_ = json.Unmarshal(line, &r)
	return r.Ordinal
}

// Read adds what one line of a transcript says to t.
func Read(line []byte, t *model.Transcript) {
	if !bytes.Contains(line, []byte(`"response_item"`)) {
		return
	}
	if bytes.Contains(line, []byte("*** Begin Patch")) {
		for _, m := range patched.FindAllSubmatch(line, -1) {
			t.Touch(string(m[1]))
		}
	}
	if !bytes.Contains(line, []byte(`"message"`)) {
		return
	}
	var r struct {
		Payload struct {
			Type    string `json:"type"`
			Role    string `json:"role"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &r) != nil || r.Payload.Type != "message" || r.Payload.Role != "user" && r.Payload.Role != "assistant" {
		return
	}
	for _, p := range r.Payload.Content {
		text := strings.TrimSpace(p.Text)
		user := r.Payload.Role == "user"
		// Codex puts AGENTS.md and environment notes into user messages.
		if user && (strings.HasPrefix(text, "# AGENTS.md") || model.StartsWithTag(text, "environment_context", "user_instructions", "turn_aborted",
			"user_shell_command", "codex_internal_context", "permissions", "skill", "image", "/image")) {
			continue
		}
		t.Say(user, text)
	}
}

// Entries returns what one line of a transcript shows to the user.
func Entries(line []byte) []model.Entry {
	var r struct {
		Timestamp string `json:"timestamp"`
		Type      string `json:"type"`
		Payload   struct {
			Type      string `json:"type"`
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
			Item      struct {
				Type    string   `json:"type"`
				Command []string `json:"command"`
				Changes any      `json:"changes"`
				Server  string   `json:"server"`
				Tool    string   `json:"tool"`
				Query   string   `json:"query"`
				// What a tool has been given can have any form.
				Arguments json.RawMessage `json:"arguments"`
			} `json:"item"`
		} `json:"payload"`
	}
	if bytes.Contains(line, []byte(`"response_item"`)) && bytes.Contains(line, []byte(`"message"`)) {
		var t model.Transcript
		Read(line, &t)
		var out []model.Entry
		_ = json.Unmarshal(line, &r)
		for _, turn := range t.Turns {
			kind := model.FromAgent
			if turn.User {
				kind = model.FromUser
			}
			out = append(out, model.Entry{Kind: kind, Text: turn.Text, Time: r.Timestamp})
		}
		return out
	}
	if !bytes.Contains(line, []byte(`"item_completed"`)) && !bytes.Contains(line, []byte(`"function_call"`)) || json.Unmarshal(line, &r) != nil {
		return nil
	}
	tool := func(name, text string) []model.Entry {
		return []model.Entry{{Kind: model.FromTool, Tool: name, Text: model.Line(text, 300), Time: r.Timestamp}}
	}
	switch p := r.Payload; {
	case p.Type == "item_completed":
		switch p.Item.Type {
		case "CommandExecution":
			return tool("Shell", command(p.Item.Command))
		case "FileChange":
			return tool("Edit", strings.Join(changed(p.Item.Changes), ", "))
		case "McpToolCall":
			if p.Item.Server == "caio" && p.Item.Tool == "show_file" {
				var a struct{ Path, Caption string }
				_ = json.Unmarshal(p.Item.Arguments, &a)
				return []model.Entry{{Kind: model.Shown, Text: model.Line(a.Caption, 300), Time: r.Timestamp, Files: []model.File{{As: a.Path}}}}
			}
			return tool(p.Item.Tool, "")
		case "WebSearch":
			return tool("WebSearch", p.Item.Query)
		}
	case p.Type == "function_call": // versions before 0.17x record tools only this way
		var a struct {
			Command any    `json:"command"`
			Cmd     string `json:"cmd"`
		}
		_ = json.Unmarshal([]byte(p.Arguments), &a)
		if list, ok := a.Command.([]any); ok {
			var words []string
			for _, w := range list {
				if s, ok := w.(string); ok {
					words = append(words, s)
				}
			}
			a.Cmd = command(words)
		} else if s, ok := a.Command.(string); ok {
			a.Cmd = s
		}
		return tool(p.Name, a.Cmd)
	}
	return nil
}

// command is what a shell was asked to run.
func command(words []string) string {
	if n := len(words); n == 3 && strings.HasSuffix(words[0], "sh") && strings.HasPrefix(words[1], "-") {
		return words[2]
	}
	return strings.Join(words, " ")
}

// changed lists the files of a change, which is a map by path or a list, depending on the version.
func changed(changes any) []string {
	var out []string
	switch c := changes.(type) {
	case map[string]any:
		for path := range c {
			out = append(out, filepath.Base(path))
		}
	case []any:
		for _, v := range c {
			if m, ok := v.(map[string]any); ok {
				if path, ok := m["path"].(string); ok {
					out = append(out, filepath.Base(path))
				}
			}
		}
	}
	slices.Sort(out)
	return out
}
