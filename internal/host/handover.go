package host

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/agy"
	"github.com/skeletalknight/caio/internal/claude"
	"github.com/skeletalknight/caio/internal/codex"
	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
)

// Transcript reads a conversation of any CLI.
func Transcript(cli model.CLI, id string) (model.Transcript, error) {
	r := recordsOf(cli)
	t := model.Transcript{Path: r.paths[id]}
	if t.Path == "" {
		return t, fs.ErrNotExist
	}
	parts, complete := r.parts(id)
	t.Cut = !complete
	for _, p := range parts {
		if err := model.EachLine(p.Path, func(line []byte) bool {
			if p.Before > 0 && codex.Ordinal(line) >= p.Before {
				return false
			}
			r.read(line, &t)
			return true
		}); err != nil {
			return t, err
		}
	}
	return t, nil
}

// records tells where a CLI keeps its conversations and how to read them.
type records struct {
	paths map[string]string // the current file of each conversation
	files map[string]string // files that others continue, which only Codex has
	read  func([]byte, *model.Transcript)
}

func recordsOf(cli model.CLI) records {
	switch cli {
	case model.Claude:
		return records{paths: claude.Transcripts(), read: claude.Read}
	case model.Codex:
		return records{codex.Transcripts(), codex.Files(), codex.Read}
	case model.Agy:
		return records{paths: agy.Transcripts(), read: agy.Read}
	}
	return records{}
}

// parts lists what makes up a conversation, oldest first.
func (r records) parts(id string) (parts []codex.Part, complete bool) {
	if r.files == nil {
		return []codex.Part{{ID: id, Path: r.paths[id]}}, true
	}
	return codex.Parts(r.files, r.paths[id])
}

// Handover writes a document from which another CLI can continue a conversation, and returns its path.
// It quotes the conversation instead of summarising it: a summary would need a model, and could be wrong unnoticed.
func (h *Host) Handover(cli model.CLI, id string, english bool) (string, error) {
	t, err := Transcript(cli, id)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("read the conversation: %w", err)
	}
	if len(t.Turns) == 0 {
		return "", errors.New("the conversation has no messages yet")
	}
	h.mu.Lock()
	var s model.Session
	for _, v := range h.history[cli] {
		if v.ID == id {
			s = h.names().apply(v)
		}
	}
	h.mu.Unlock()
	now := time.Now()
	path := filepath.Join(config.StateDir(), "handover", now.Format("060102-150405")+"-"+string(cli)+".md")
	return path, config.WriteFile(path, []byte(document(cli, s, t, now, english)))
}

func document(cli model.CLI, s model.Session, t model.Transcript, now time.Time, english bool) string {
	var b strings.Builder
	add := func(zh, en string, args ...any) {
		if english {
			zh = en
		}
		fmt.Fprintf(&b, zh, args...)
	}
	add("# 任务交接：%s\n\n", "# Handover: %s\n\n", s.Title)
	add("这项任务原来由 %s 处理，现在交给你继续。文件的实际内容比本文更可靠：开始前先查看相关文件的现状，再接着做。\n\n",
		"%s has worked on this task so far, and you take over. The files themselves are more reliable than this document: look at their present state first, then go on.\n\n", cli)
	add("- 工作目录：`%s`\n- 交接时间：%s\n- 完整记录：`%s`（JSON 行格式，篇幅可能很大，只在需要细节时查找）\n",
		"- Directory: `%s`\n- Time of the handover: %s\n- Full record: `%s` (JSON lines, possibly very long; look something up there only when you need a detail)\n", s.Dir, now.Format("2006-01-02 15:04"), t.Path)

	if len(t.Files) > 0 {
		add("\n## 改动过的文件\n\n最近改动的在前。\n\n", "\n## Changed files\n\nThe latest change comes first.\n\n")
		for i := range min(len(t.Files), 40) {
			fmt.Fprintf(&b, "- `%s`\n", t.Files[len(t.Files)-1-i])
		}
		if n := len(t.Files) - 40; n > 0 {
			add("- 另有 %d 个较早的文件未列出\n", "- and %d older ones\n", n)
		}
	}

	var asks []string
	last := ""
	for _, turn := range t.Turns {
		if turn.User {
			asks = append(asks, turn.Text)
		} else {
			last = turn.Text
		}
	}
	quoted := func(s string, n int) string { return blockquote(cut(s, n, english)) }
	if len(asks) > 0 {
		add("\n## 用户的要求\n\n按时间顺序，后面的要求优先于前面的。\n", "\n## What the user asked for\n\nIn order of time. Later requests take precedence.\n")
		if t.Cut {
			add("\n（这个会话从另一个会话分叉而来，但找不到分叉之前的记录，因此下面缺少最初的要求。）\n",
				"\n(This conversation is a fork, and the record from before the fork was not found. The first requests are missing.)\n")
		}
		// The first request sets the goal and the latest ones the current direction. What lies between is cut first.
		const recent = 20
		for i, a := range asks {
			if i > 0 && i < len(asks)-recent {
				if i == 1 {
					add("\n（中间 %d 条要求未列出，见完整记录）\n", "\n(%d requests in between are left out, see the full record)\n", len(asks)-recent-1)
				}
				continue
			}
			limit := 1200
			if i == 0 || i >= len(asks)-3 {
				limit = 6000
			}
			add("\n### 第 %d 条\n\n%s\n", "\n### Request %d\n\n%s\n", i+1, quoted(a, limit))
		}
	}
	if last != "" {
		add("\n## 上一个 agent 的最后回复\n\n%s\n", "\n## Last answer of the previous agent\n\n%s\n", quoted(last, 8000))
	}
	return b.String()
}

// blockquote keeps headings and code fences of the quoted text from mixing with the document's own structure.
func blockquote(s string) string { return "> " + strings.ReplaceAll(s, "\n", "\n> ") }

func cut(s string, n int, english bool) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	note := "（此处省略 %d 字）"
	if english {
		note = "(%d characters left out)"
	}
	return string(r[:n]) + "\n" + fmt.Sprintf(note, len(r)-n)
}

// HandoverPrompt is the message that asks the next CLI to take over.
func HandoverPrompt(path string, english bool) string {
	if english {
		return "Please read " + path + " and take over the task in it. Check the present state of the files first, tell me in a few sentences how far it has got and what you will do next, then go on."
	}
	return "请阅读 " + path + "，接手其中的任务。先核对相关文件的现状，用几句话说明目前进展和你打算做的下一步，然后继续。"
}
