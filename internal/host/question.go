package host

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/skeletalknight/caio/internal/model"
)

// Reading what a CLI has drawn: its prompt box, and the menus with which it asks something. This depends on how the CLIs look
// and is the first thing to break when one of them changes.

// Question is a menu that waits for an answer.
type Question struct {
	Text    string   `json:"text"`
	Cut     bool     `json:"cut,omitempty"` // the text may begin further up
	Choices []Choice `json:"choices"`
	Chosen  int      `json:"chosen"`           // the number of choices, if it is the button below them
	Button  string   `json:"button,omitempty"` // the way on, if several choices can be ticked: "Submit" or "Next"
	Mark    string   `json:"mark"`             // changes with the text and the choices, but not with the chosen one

	space, enter bool // the key that ticks a choice, and the one that submits all without a button
}

// Choice is one line of a menu.
type Choice struct {
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	Box    bool   `json:"box,omitempty"` // it can be ticked
	On     bool   `json:"on,omitempty"`  // and is
}

// drawn is what a CLI has put on the screen.
type drawn struct {
	text  string
	cli   model.CLI
	width int
	whole bool // nothing has been scrolled out of it
}

func (p drawn) read() Screen {
	s := Screen{Text: p.text}
	lines := p.lines()
	bare := make([]string, len(lines))
	for i, line := range lines {
		bare[i] = model.StripStyle(line)
	}
	text := strings.Join(lines, "\n")
	var box int
	if s.Draft, box = draft(model.PlainLines(text), bare); box < 0 && p.cli == model.Codex {
		s.Draft, box = shaded(model.UndimmedLines(text), bare, model.Backgrounds(text))
	}
	if box < 0 { // while a CLI asks something, there is no prompt box
		s.Question = p.question(bare)
	} else if s.Ready = true; p.cli == model.Agy {
		s.Draft = strings.TrimSpace(attached(bare[:box-1]) + " " + s.Draft)
	}
	s.Text = model.Reveal(s.Text)
	s.Held = s.Draft != "" && strings.Contains(p.text, "Send or clear your message to answer")
	return s
}

// lines leaves out a second column, which Claude Code can show next to the conversation for changes of files.
func (p drawn) lines() []string {
	lines := strings.Split(p.text, "\n")
	if p.cli != model.Claude || p.width < 100 {
		return lines
	}
	end, count := 0, map[int]int{}
	for _, line := range lines {
		line = model.StripStyle(line)
		if rule := soleRule.FindString(line); rule != "" { // its own rules end where the other column begins
			end = strings.Count(rule, "─")
		}
		for i, r := range line {
			if r == '│' {
				count[ansi.StringWidth(line[:i])]++
			}
		}
	}
	for at, n := range count {
		if at > 30 && n > 8 && n > len(lines)*2/3 {
			end = at
		}
	}
	if end < 30 || end >= p.width-2 {
		return lines
	}
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], end, "")
	}
	return lines
}

// ruler reports whether a CLI has drawn this line at the edge of the screen to separate something.
func ruler(line string) bool {
	return strings.HasPrefix(strings.TrimPrefix(line, " "), "─") && strings.Count(line, "─") >= 20
}

// question finds a menu at the bottom of a screen: lines that begin in the same column, one of them with an arrow.
func (p drawn) question(lines []string) *Question {
	lines = slices.Clone(lines)
	for i := range lines {
		lines[i] = strings.TrimRight(strings.ReplaceAll(lines[i], "\u00a0", " "), " │┃")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	at, onButton := -1, false
	column := 0 // where the text of the choices begins
	for i := len(lines) - 1; i >= max(0, len(lines)-60) && at < 0; i-- {
		if m := menuLine.FindStringSubmatch(lines[i]); m != nil {
			at, column, onButton = i, len([]rune(lines[i]))-len([]rune(m[3])), button(m[3])
		}
	}
	if at < 0 {
		return nil
	}
	if onButton { // the button is further to the right than the choices above it
		for at--; at >= 0 && !numbered.MatchString(content(lines[at])); at-- {
			if ruler(lines[at]) {
				return nil
			}
		}
		if at < 0 {
			return nil
		}
		column = indent(lines[at])
	}
	var kinds map[int]kind
	begins := true
	if n := number(lines[at], column); n > 0 {
		kinds, begins = p.numberedMenu(lines, at, column, n)
	} else {
		kinds = plainMenu(lines, at, column)
	}
	first, last := at, at
	for i := range kinds {
		first, last = min(first, i), max(last, i)
	}
	below := lines[last+1:]
	if len(strings.Fields(strings.Join(below, " "))) > 60 || len(slices.DeleteFunc(slices.Clone(below), func(l string) bool { return strings.TrimSpace(l) == "" })) > 4 {
		return nil // something scrolled up
	}
	q := &Question{Chosen: -1, space: slices.ContainsFunc(below, spaceHint.MatchString), enter: slices.ContainsFunc(below, enterHint.MatchString)}
	for i := first; i <= last; i++ {
		switch kinds[i] {
		case choice:
			if i == at {
				q.Chosen = len(q.Choices)
			}
			c := Choice{Text: numbered.ReplaceAllString(string([]rune(lines[i])[column:]), "")}
			if m := checkbox.FindStringSubmatch(c.Text); m != nil {
				c.Text, c.Box, c.On = checkbox.ReplaceAllString(c.Text, ""), true, m[1] != " "
			}
			if parts := columns.Split(c.Text, 2); len(parts) == 2 {
				c.Text, c.Detail = parts[0], parts[1]
			}
			q.Choices = append(q.Choices, c)
		case detail:
			c := &q.Choices[len(q.Choices)-1]
			text := strings.TrimLeft(strings.TrimLeft(content(lines[i]), "❯› "), " ")
			if button(text) && c.Box {
				q.Button = text
				continue
			}
			c.Detail = strings.TrimSpace(c.Detail + " " + text)
		}
	}
	if len(q.Choices) < 2 {
		return nil
	}
	if onButton {
		q.Chosen = len(q.Choices)
	}
	q.Text, q.Cut = p.above(lines[:first])
	q.Cut = q.Cut || !begins || slices.ContainsFunc(lines, clipped.MatchString)
	sum := sha256.New()
	sum.Write([]byte(q.Text))
	for _, c := range q.Choices {
		sum.Write([]byte("\x00" + c.Text)) // details can depend on which one is chosen
		if c.On {
			sum.Write([]byte("\x01"))
		}
	}
	q.Mark = hex.EncodeToString(sum.Sum(nil)[:8])
	// Whoever approves something must see all of it.
	q.Text = model.Reveal(q.Text)
	for i := range q.Choices {
		q.Choices[i].Text, q.Choices[i].Detail = model.Reveal(q.Choices[i].Text), model.Reveal(q.Choices[i].Detail)
	}
	return q
}

// kind is what a line of a menu is.
type kind int

func content(line string) string { return strings.TrimLeft(line, " │┃|") }

func indent(line string) int { return len([]rune(line)) - len([]rune(content(line))) }

// number returns the number a choice in this column has.
func number(line string, column int) int {
	r := []rune(line)
	if len(r) <= column || strings.Trim(string(r[:column]), " │┃|❯›>") != "" || r[column] == ' ' {
		return 0
	}
	n := 0
	if m := numbered.FindStringSubmatch(string(r[column:])); m != nil {
		_, _ = fmt.Sscan(m[1], &n)
	}
	return n
}

// numberedMenu follows the numbers from the chosen line in both directions, because everything else can also be part of a
// question or command above the menu, or of a description. begins tells whether it got to number 1.
func (p drawn) numberedMenu(lines []string, at, column, n int) (kinds map[int]kind, begins bool) {
	const far = 20 // lines between two choices
	kinds = map[int]kind{at: choice}
	fill := func(from, to int) {
		for i := from + 1; i < to; i++ {
			if strings.TrimSpace(lines[i]) != "" && !ruler(lines[i]) {
				kinds[i] = detail
			}
		}
	}
	first, last := at, at
	for want := n - 1; want > 0; want-- {
		i := first - 1
		for i >= max(0, first-far) && number(lines[i], column) != want {
			i--
		}
		if i < max(0, first-far) {
			break
		}
		kinds[i] = choice
		fill(i, first)
		first = i
	}
	boxes := checkbox.MatchString(numbered.ReplaceAllString(string([]rune(lines[at])[column:]), ""))
	for want := n + 1; ; want++ {
		i := last + 1
		// What follows a rule below choices that can be ticked comes after the button.
		for i < min(len(lines), last+far) && number(lines[i], column) != want && !(boxes && ruler(lines[i])) {
			i++
		}
		if i >= min(len(lines), last+far) || number(lines[i], column) != want {
			break
		}
		kinds[i] = choice
		fill(last, i)
		last = i
	}
	for i := last + 1; i < len(lines); i++ { // the last one can have a description, too
		// agy continues a long choice at the edge of the screen.
		if m := menuLine.FindStringSubmatch(lines[i]); m != nil && button(m[3]) {
			kinds[i] = detail
			break
		}
		if lines[i] == "" || ruler(lines[i]) || hintLine.MatchString(lines[i]) || clipped.MatchString(lines[i]) || indent(lines[i]) <= column && p.cli != model.Agy {
			break
		}
		kinds[i] = detail
	}
	return kinds, number(lines[first], column) == 1
}

// plainMenu finds the lines around the chosen one that look like it.
func plainMenu(lines []string, at, column int) map[int]kind {
	kinds := map[int]kind{at: choice}
	of := func(line string) kind {
		switch {
		case content(line) == "" || hintLine.MatchString(line) || ruler(line) || clipped.MatchString(line) || menuLine.MatchString(line):
			return 0
		case indent(line) == column && !numbered.MatchString(content(line)):
			return choice
		case indent(line) > column:
			return detail
		}
		return 0
	}
	first := at
	for i := at - 1; i >= 0 && of(lines[i]) != 0; i-- {
		if of(lines[i]) == choice {
			first = i // what precedes the first choice belongs to the question, also if it is indented
		}
	}
	for i := first; i < at; i++ {
		kinds[i] = of(lines[i])
	}
	for i := at + 1; i < len(lines) && of(lines[i]) != 0; i++ {
		kinds[i] = of(lines[i])
	}
	return kinds
}

// button tells whether a line is the way on below choices that can be ticked.
func button(text string) bool { return text == "Submit" || text == "Next" }

// above returns the text that belongs to a menu below it. It can contain a command with anything in it, so only what no
// command can imitate ends it for certain. cut means that it may begin further up.
func (p drawn) above(lines []string) (text string, cut bool) {
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	top, cut := p.begin(lines[:end])
	var kept []string
	margin := 1000
	for _, line := range lines[top:end] {
		if strings.Count(line, "╌") >= 20 || line == "" && len(kept) == 0 {
			continue
		}
		kept = append(kept, line)
		if line != "" {
			margin = min(margin, len(line)-len(strings.TrimLeft(line, " ")))
		}
	}
	for i := range kept {
		kept[i] = kept[i][min(margin, len(kept[i])):]
	}
	return strings.TrimSpace(strings.Join(kept, "\n")), cut
}

func (p drawn) begin(lines []string) (top int, cut bool) {
	end := len(lines)
	blank := func(i int) bool { return strings.TrimSpace(lines[i]) == "" }
	switch p.cli {
	case model.Claude: // it indents everything it asks about, so only a rule of its own begins at the edge
		for i := end - 1; i >= 0; i-- {
			if strings.HasPrefix(lines[i], "─") && ruler(lines[i]) {
				return i + 1, false
			}
		}
	case model.Agy:
		// A title and a rule over the whole width. The rest of a long line also begins at the edge, but never below an empty one.
		for i := end - 1; i >= 0; i-- {
			if strings.HasPrefix(lines[i], "Accessing workspace:") { // whether to trust the directory
				return i, false
			}
			if i > 1 && soleRule.MatchString(lines[i]) && strings.Count(lines[i], "─") >= p.width-2 && title.MatchString(lines[i-1]) && blank(i-2) {
				return i + 1, false
			}
		}
	case model.Codex:
		// What it asks about has the same indentation as its headings, so the first one counts, and only if it can be seen that
		// the dialog begins there: above it are parts of the conversation, or nothing has left the screen.
		edge := end - 1
		for edge >= 0 && (lines[edge] == "" || lines[edge][0] == ' ') {
			edge--
		}
		for i := edge + 1; i < end; i++ {
			if heading.MatchString(lines[i]) {
				if edge >= 0 || p.whole {
					return i, false
				}
				return 0, true
			}
		}
	}
	// Without such a sign: up to the frame of a plan, or to the conversation, which begins at the edge above an empty line.
	gap := -1 // below the first two empty lines, where the question may begin
	for top = end; top > 0 && end-top < 200; top-- {
		line := lines[top-1]
		if strings.Trim(line, " ─") == "" && strings.Count(line, "─") >= 20 {
			return top, true
		}
		if blank(top - 1) {
			if gap < 0 && top < end && blank(top) {
				gap = top + 1
			}
		} else if gap >= 0 && line[0] != ' ' && !strings.HasPrefix(line, "╌") {
			return gap, true
		}
	}
	return top, top > 0 || !p.whole
}

// draft finds the prompt box, which all three CLIs can draw between two rules, and returns what has been typed into it. lines
// are without what is dim or gray, such as the suggestion in an empty box. box is its first line, or -1.
func draft(lines, bare []string) (text string, box int) {
	longest := 0
	for _, line := range bare {
		longest = max(longest, strings.Count(line, "─"))
	}
	for i := len(lines) - 1; i > 0; i-- {
		m := boxLine.FindStringSubmatch(bare[i])
		if m == nil || !ruler(bare[i-1]) {
			continue
		}
		end := i + 1
		for end < len(lines) && !ruler(bare[end]) {
			end++
		}
		// agy also draws a rule above every message of the past, a little shorter than those of the box, and lists commands in
		// the same way below the box.
		if end == len(lines) || m[1] == ">" && min(strings.Count(bare[i-1], "─"), strings.Count(bare[end], "─")) < longest {
			continue
		}
		var typed []string
		for j := i; j < end; j++ {
			line := strings.TrimSpace(strings.ReplaceAll(lines[j], "\u00a0", " "))
			if j == i && m[1] != "!" { // that one belongs to what is typed: it makes it a command for the shell
				line = strings.TrimSpace(strings.TrimPrefix(line, m[1]))
			}
			typed = append(typed, line)
		}
		return strings.TrimSpace(strings.Join(typed, "\n")), i
	}
	return "", -1
}

// shaded does the same for Codex on a terminal that tells its background. Then the box has no rules but a background of its
// own, which begins with an empty line. Menus have it as well, but begin with a title, and so do messages of the past, but
// below those the conversation goes on at the edge. Below the box are only hints, which are indented.
func shaded(lines, bare, behind []string) (text string, box int) {
	end := len(bare)
	for end > 0 && behind[end-1] == "" {
		if end--; strings.TrimLeft(bare[end], " ") != "" && bare[end][0] != ' ' {
			return "", -1
		}
	}
	top := end
	for top > 0 && behind[top-1] != "" && behind[top-1] == behind[end-1] {
		top--
	}
	// At the edge of the screen it may be the rest of something longer.
	if box = top + 1; top == 0 || box >= end || strings.TrimSpace(bare[top]) != "" {
		return "", -1
	}
	if m := boxLine.FindStringSubmatch(bare[box]); m == nil || m[1] != "›" {
		return "", -1
	}
	typed := []string{strings.TrimPrefix(strings.TrimSpace(lines[box]), "›")}
	typed = append(typed, lines[box+1:end]...)
	for i := range typed {
		typed[i] = strings.TrimSpace(typed[i])
	}
	return strings.TrimSpace(strings.Join(typed, "\n")), box
}

// attached tells of pictures that wait to be sent. agy shows them above its prompt box, which stays empty. Below them may be
// a list. Pictures that have been sent are called images.
func attached(above []string) string {
	for i := len(above) - 1; i >= 0 && strings.TrimSpace(above[i]) != "" && !ruler(above[i]); i-- {
		if m := media.FindStringSubmatch(above[i]); m != nil {
			return "[📎 " + m[1] + "]"
		}
	}
	return ""
}

var (
	menuLine  = regexp.MustCompile(`^([ │┃|]*)([❯›>]) +(\S.*)$`)
	numbered  = regexp.MustCompile(`^(\d+)\. *`)
	checkbox  = regexp.MustCompile(`^\[(.)\] ?`)
	hintLine  = regexp.MustCompile(`(?i)(↑|↓|\benter\b|\besc\b|\btab\b|\bspace\b|\bctrl\+).*(confirm|cancel|select|navigate|toggle|continue|switch|amend|approve|edit)`)
	spaceHint = regexp.MustCompile(`(?i)\bspace (to )?toggle`)
	enterHint = regexp.MustCompile(`(?i)\benter submit`)
	soleRule  = regexp.MustCompile(`^─{30,}( |$)`)
	clipped   = regexp.MustCompile(`^ *(↑ \d+ more lines?|\[… \d+ lines?\].*)$`) // the CLI itself says that it leaves out something
	media     = regexp.MustCompile(`^ *[▸▾] 📎 (\d+) [Mm]edia(\(s\))? attached`)
	heading   = regexp.MustCompile(`^  (Would you like to (run|make|grant|allow) .*|Do you want to approve .*|Question \d+/\d+.*|Field \d+/\d+.*)$`)
	title     = regexp.MustCompile(`^\p{Lu}[\p{L} ]{2,40}$`)
	columns   = regexp.MustCompile(` {3,}`)
	boxLine   = regexp.MustCompile(`^ ?([❯›>!])(?:[\s\x{00a0}]|$)`)
)

const (
	choice kind = iota + 1
	detail      // more about the choice above it
)
