package agy

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/skeletalknight/caio/internal/model"
)

// request is the part of a user step that the user typed. agy wraps it and adds metadata after it.
var request = regexp.MustCompile(`(?s)<USER_REQUEST>\s*(.*?)\s*</USER_REQUEST>`)

// Transcripts maps conversation ids to the logs agy keeps next to its databases, whose own content is protobuf.
func Transcripts() map[string]string {
	files, _ := filepath.Glob(filepath.Join(Home(), "brain", "*", ".system_generated", "logs", "transcript.jsonl"))
	out := make(map[string]string, len(files))
	for _, f := range files {
		out[filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(f))))] = f
	}
	return out
}

// Read adds what one line of a transcript says to t.
func Read(line []byte, t *model.Transcript) {
	var r struct {
		Type    string `json:"type"`
		Content string `json:"content"`
		Media   []struct {
			Type string `json:"mime_type"`
		} `json:"media"`
		Calls []struct {
			Name string         `json:"name"`
			Args map[string]any `json:"args"`
		} `json:"tool_calls"`
	}
	if json.Unmarshal(line, &r) != nil {
		return
	}
	switch r.Type {
	case "USER_INPUT":
		if m := request.FindStringSubmatch(r.Content); m != nil {
			r.Content = m[1]
		}
		pictures := strings.Repeat("[Image] ", len(r.Media)) // the way Claude Code writes them down
		t.Say(true, strings.TrimSpace(pictures+strings.TrimSpace(r.Content)))
	case "PLANNER_RESPONSE":
		t.Say(false, strings.TrimSpace(r.Content))
	}
	for _, c := range r.Calls {
		if strings.Contains(c.Name, "write") || strings.Contains(c.Name, "replace") || strings.Contains(c.Name, "edit") {
			if file, ok := c.Args["TargetFile"].(string); ok {
				t.Touch(strings.Trim(file, `"`))
			}
		}
	}
}

// Entries returns what one line of a transcript shows to the user.
func Entries(line []byte) []model.Entry {
	var r struct {
		Type    string `json:"type"`
		Created string `json:"created_at"`
		Calls   []struct {
			Name string         `json:"name"`
			Args map[string]any `json:"args"`
		} `json:"tool_calls"`
	}
	if json.Unmarshal(line, &r) != nil {
		return nil
	}
	var t model.Transcript
	Read(line, &t)
	var out []model.Entry
	for _, turn := range t.Turns {
		kind := model.FromAgent
		if turn.User {
			kind = model.FromUser
		}
		out = append(out, model.Entry{Kind: kind, Text: turn.Text, Time: r.Created})
	}
	for _, c := range r.Calls {
		text := ""
		for _, name := range []string{"toolSummary", "CommandLine", "TargetFile", "AbsolutePath", "Query", "Url"} {
			if s, ok := c.Args[name].(string); ok && text == "" {
				text = strings.Trim(s, `"`)
			}
		}
		out = append(out, model.Entry{Kind: model.FromTool, Tool: c.Name, Text: model.Line(text, 300), Time: r.Created})
	}
	return out
}
