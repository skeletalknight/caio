package ui

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/skeletalknight/caio/internal/model"
)

// viewer is the process that draws a preview; see preview.
type previewer struct {
	path          string
	read          time.Time // time of the file that is shown
	text          previewText
	width, height int
	lines         []string
	up            int // lines below the visible part
	hit           int // the line of what was searched for, counted from the end, or -1
	last          time.Time
}

// Preview runs until the pane is given to something else.
func Preview(args []string) error {
	setTheme(slices.Contains(args, "--light"))
	_, err := tea.NewProgram(previewer{path: args[0], hit: -1}).Run()
	return err
}

type rereadMsg struct{}

func (p previewer) Init() tea.Cmd { return func() tea.Msg { return rereadMsg{} } }

func (p previewer) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		p = p.lay()
	case rereadMsg:
		if info, err := os.Stat(p.path); err == nil && !info.ModTime().Equal(p.read) {
			var next previewText
			if raw, err := os.ReadFile(p.path); err == nil && json.Unmarshal(raw, &next) == nil {
				if next.Count != p.text.Count {
					p.up, p.hit = 0, -1
				}
				p.text, p.read = next, info.ModTime()
				p = p.lay()
			}
		}
		return p, tea.Tick(60*time.Millisecond, func(time.Time) tea.Msg { return rereadMsg{} })
	case tea.MouseWheelMsg:
		if p.up -= 3; msg.Button == tea.MouseWheelUp {
			p.up += 6
		}
	case tea.KeyPressMsg:
		page := max(1, p.room()-2)
		switch msg.String() {
		case "up", "k":
			p.up++
		case "down", "j":
			p.up--
		case "pgup", "ctrl+u", "b":
			p.up += page
		case "pgdown", "ctrl+d":
			p.up -= page
		case "home", "g":
			p.up = len(p.lines)
		case "end", "G", "shift+g":
			p.up = 0
		case "enter":
			typeInList("Enter")
		case "esc", "space", "left":
			typeInList("Escape")
		default:
			if msg.Text != "" {
				typeInList("-l", msg.Text)
			}
		}
	}
	p.up = max(0, min(p.up, len(p.lines)-p.room()))
	return p, nil
}

// room is the number of lines for the conversation, between the title and the hints.
func (p previewer) room() int { return max(1, p.height-4) }

// lay breaks the conversation into lines.
func (p previewer) lay() previewer {
	if p.width < 20 {
		return p
	}
	n := min(p.width-4, 110)
	var lines []string
	hit := -1
	var steps []model.Entry
	add := func(l string) { lines = append(lines, l) }
	work := func() {
		if len(steps) == 0 {
			return
		}
		last := steps[len(steps)-1]
		add("")
		add("  " + faint.Render(fit2(itoa(len(steps))+tr(" 步  ", " steps  ")+last.Tool+" "+last.Text, n)))
		steps = nil
	}
	for _, e := range p.text.Entries {
		if e.Kind == model.FromTool {
			steps = append(steps, e)
			continue
		}
		work()
		if hit < 0 && hasAll(e.Text, p.text.Words) {
			hit = len(lines)
		}
		add("")
		if e.Kind == model.FromUser {
			for _, l := range prose(e.Text, n-2) {
				add(accent.Render("  ▌ ") + highlight(l, p.text.Words, strong))
			}
			continue
		}
		code := false
		for l := range strings.SplitSeq(e.Text, "\n") {
			st, text := plain, l
			trimmed := strings.TrimSpace(l)
			switch {
			case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
				code = !code
				continue
			case code:
				st = dim
			case strings.HasPrefix(trimmed, "#"):
				st, text = strong, strings.TrimLeft(trimmed, "# ")
			default:
				text = strings.ReplaceAll(text, "**", "")
			}
			quoted, marks := false, strings.Count(text, "`")
			for _, w := range prose(text, n) {
				if code || marks == 0 || marks%2 != 0 {
					add("  " + highlight(w, p.text.Words, st))
					continue
				}
				drawn := "  "
				for i, part := range strings.Split(w, "`") {
					if quoted = quoted != (i > 0); quoted { // names and commands within a sentence
						drawn += highlight(part, p.text.Words, st.Background(shownColor))
					} else {
						drawn += highlight(part, p.text.Words, st)
					}
				}
				add(drawn)
			}
		}
	}
	work()
	if len(lines) > 0 {
		lines = lines[1:]
		hit--
	}
	p.lines = lines
	if hit >= 0 && p.hit < 0 { // once, so that the user can scroll away from it
		p.up = len(lines) - hit - p.room()*2/3
	}
	if p.hit = -1; hit >= 0 {
		p.hit = len(lines) - hit
	}
	p.up = max(0, min(p.up, len(lines)-p.room()))
	return p
}

// prose breaks a text into lines and keeps the ones it has, without anything that could control the terminal.
func prose(text string, n int) []string {
	var out []string
	for l := range strings.SplitSeq(text, "\n") {
		l = model.Clean(strings.ReplaceAll(model.StripStyle(l), "\t", "    "))
		indent := l[:len(l)-len(strings.TrimLeft(l, " "))]
		for i, w := range wrap(strings.TrimLeft(l, " "), max(10, n-len(indent)), 1000) {
			if i > 0 && strings.HasPrefix(strings.TrimLeft(l, " "), "- ") {
				w = "  " + w
			}
			out = append(out, indent+w)
		}
	}
	return out
}

// highlight draws a text with the words of a search standing out.
func highlight(text string, words []string, st lipgloss.Style) string {
	found := st.Foreground(lipgloss.Color(colors.accent)).Underline(true)
	var b strings.Builder
	low := strings.ToLower(text)
	if len(low) != len(text) { // rare letters change their length
		words = nil
	}
	for text != "" {
		at, n := len(text), 0
		for _, w := range words {
			if i := strings.Index(low, w); i >= 0 && (i < at || i == at && len(w) > n) {
				at, n = i, len(w)
			}
		}
		if at > 0 {
			b.WriteString(st.Render(text[:at]))
		}
		if n > 0 {
			b.WriteString(found.Render(text[at : at+n]))
		}
		text, low = text[at+n:], low[at+n:]
	}
	return b.String()
}

func (p previewer) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	if p.width < 20 || p.height < 6 || p.read.IsZero() {
		return v
	}
	about := fit2(p.text.About, p.width/2)
	out := []string{"  " + strong.Render(fit(p.text.Title, p.width-width(about)-6)) + "  " + dim.Render(about), line.Render(strings.Repeat("─", p.width))}
	from := max(0, len(p.lines)-p.room()-p.up)
	shown := p.lines[from:min(len(p.lines), from+p.room())]
	if len(p.lines) == 0 {
		shown = []string{"", "  " + dim.Render(tr("没有找到对话内容", "No messages were found"))}
	}
	out = append(out, shown...)
	for len(out) < p.height-2 {
		out = append(out, "")
	}
	place := ""
	if len(p.lines) > p.room() {
		place = itoa(100*min(len(p.lines), from+p.room())/len(p.lines)) + "%"
		if from == 0 {
			place = tr("开头", "top")
			if p.text.More {
				place = "…"
			}
		}
	}
	hint := " "
	for _, k := range [][2]string{{tr("回车", "Enter"), tr("继续这个会话", "go on with it")}, {tr("滚轮", "wheel"), tr("翻看", "scroll")}, {tr("空格", "Space"), tr("返回", "back")}} {
		hint += " " + accent.Render(k[0]) + dim.Render(" "+k[1]+"  ")
	}
	out = append(out, line.Render(strings.Repeat("─", p.width)), hint+strings.Repeat(" ", max(1, p.width-width(hint)-width(place)-2))+faint.Render(place))
	v.Content = strings.Join(out, "\n")
	return v
}
