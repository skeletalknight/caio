package claude

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/skeletalknight/caio/internal/model"
)

// Transcripts maps session ids to files.
func Transcripts() map[string]string {
	files, _ := filepath.Glob(filepath.Join(Home(), "projects", "*", "*.jsonl"))
	out := make(map[string]string, len(files))
	for _, f := range files {
		out[strings.TrimSuffix(filepath.Base(f), ".jsonl")] = f
	}
	return out
}

// Read adds what one line of a transcript says to t.
func Read(line []byte, t *model.Transcript) {
	if !bytes.Contains(line, []byte(`"type":"user"`)) && !bytes.Contains(line, []byte(`"type":"assistant"`)) && !bytes.Contains(line, []byte(`"queued_command"`)) {
		return
	}
	var r struct {
		Type        string `json:"type"`
		IsMeta      bool   `json:"isMeta"`
		IsSidechain bool   `json:"isSidechain"`
		IsSummary   bool   `json:"isCompactSummary"` // written by the model to replace earlier messages
		Message     struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
		Attachment struct {
			Type   string          `json:"type"`
			Mode   string          `json:"commandMode"`
			Prompt json.RawMessage `json:"prompt"`
			Origin struct {
				Kind string `json:"kind"`
			} `json:"origin"`
		} `json:"attachment"`
	}
	if json.Unmarshal(line, &r) != nil || r.IsMeta || r.IsSidechain || r.IsSummary {
		return
	}
	switch r.Type {
	case "user", "assistant":
	case "attachment":
		// What the user types while Claude works is recorded only here. Notices of finished tasks and messages of other
		// agents take the same way.
		if a := r.Attachment; a.Type == "queued_command" && a.Mode == "prompt" && a.Origin.Kind == "human" {
			r.Type, r.Message.Content = "user", a.Prompt
			break
		}
		return
	default:
		return
	}
	var text string
	if json.Unmarshal(r.Message.Content, &text) == nil {
		if r.Type == "user" {
			t.Say(true, typed(text))
		}
		return
	}
	var parts []struct {
		Type  string `json:"type"`
		Text  string `json:"text"`
		Name  string `json:"name"`
		Input struct {
			File     string `json:"file_path"`
			Notebook string `json:"notebook_path"`
		} `json:"input"`
	}
	if json.Unmarshal(r.Message.Content, &parts) != nil {
		return
	}
	for _, p := range parts {
		switch {
		case p.Type == "text" && r.Type == "assistant":
			t.Say(false, strings.TrimSpace(p.Text))
		case p.Type == "text":
			t.Say(true, typed(p.Text))
		case p.Type == "tool_use" && (p.Name == "Edit" || p.Name == "Write" || p.Name == "NotebookEdit"):
			t.Touch(p.Input.File + p.Input.Notebook)
		}
	}
}

// Entries returns what one line of a transcript shows to the user.
func Entries(line []byte) []model.Entry {
	var t model.Transcript
	if !bytes.Contains(line, []byte(`"type":"assistant"`)) {
		if Read(line, &t); len(t.Turns) == 0 {
			return nil
		}
		var out []model.Entry
		for _, turn := range t.Turns {
			at, dir := circumstances(line)
			out = append(out, model.Entry{Kind: model.FromUser, Text: turn.Text, Time: at, Dir: dir})
		}
		return out
	}
	var r struct {
		Type        string `json:"type"`
		IsSidechain bool   `json:"isSidechain"`
		Timestamp   string `json:"timestamp"`
		Dir         string `json:"cwd"`
		Message     struct {
			Content []struct {
				Type  string         `json:"type"`
				Text  string         `json:"text"`
				Name  string         `json:"name"`
				Input map[string]any `json:"input"`
			} `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &r) != nil || r.Type != "assistant" || r.IsSidechain {
		return nil
	}
	var out []model.Entry
	for _, p := range r.Message.Content {
		switch p.Type {
		case "text":
			if text := strings.TrimSpace(p.Text); text != "" {
				out = append(out, model.Entry{Kind: model.FromAgent, Text: text, Time: r.Timestamp, Dir: r.Dir})
			}
		case "tool_use":
			if p.Name == "mcp__caio__show_file" {
				path, _ := p.Input["path"].(string)
				caption, _ := p.Input["caption"].(string)
				out = append(out, model.Entry{Kind: model.Shown, Text: model.Line(caption, 300), Time: r.Timestamp, Dir: r.Dir, Files: []model.File{{As: path}}})
				continue
			}
			out = append(out, model.Entry{Kind: model.FromTool, Tool: toolName(p.Name), Text: model.Line(work(p.Input), 300), Time: r.Timestamp})
		}
	}
	return out
}

// circumstances are the time of a line and the directory Claude was in.
func circumstances(line []byte) (at, dir string) {
	var r struct {
		Timestamp string `json:"timestamp"`
		Dir       string `json:"cwd"`
	}
	_ = json.Unmarshal(line, &r)
	return r.Timestamp, r.Dir
}

// toolName shortens the names of tools of MCP servers, "mcp__server__tool".
func toolName(name string) string {
	if rest, ok := strings.CutPrefix(name, "mcp__"); ok {
		return strings.ReplaceAll(rest, "__", " ")
	}
	return name
}

// work says what a tool is asked to do. Most tools have an argument that tells it.
func work(input map[string]any) string {
	for _, name := range []string{"description", "command", "file_path", "notebook_path", "path", "pattern", "url", "query", "skill", "title", "prompt"} {
		if text, ok := input[name].(string); ok && text != "" {
			return text
		}
	}
	if list, ok := input["questions"].([]any); ok && len(list) > 0 {
		if q, ok := list[0].(map[string]any); ok {
			text, _ := q["question"].(string)
			return text
		}
	}
	return ""
}
