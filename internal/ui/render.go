package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

func (m *sidebar) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	if m.width < 10 || m.height < 8 {
		return v
	}
	var lines []string
	m.zones = m.zones[:0]
	switch m.mode {
	case creating:
		lines, v.Cursor = m.formView()
	case helping:
		lines = m.helpView()
	default:
		lines, v.Cursor = m.listView()
	}
	v.Content = strings.Join(lines[:min(len(lines), m.height)], "\n")
	return v
}

const headerLines = 2

// detailLines is the height of the box that describes the selected session.
func (m *sidebar) detailLines() int {
	if m.height < 24 {
		return 0
	}
	return 6
}

func (m *sidebar) listHeight() int { return max(1, m.height-headerLines-m.detailLines()-1) }

func (m *sidebar) listView() ([]string, *tea.Cursor) {
	n := m.width
	var cursor *tea.Cursor
	name, rule := dim, line
	if m.focused() {
		name, rule = accent.Bold(true), accent
	}
	header := " " + name.Render("caio")
	counts := m.counts(n - width(header) - 2)
	if m.mode == searching || m.filter.query != "" {
		text, at := m.input.view(n - 4)
		if m.mode == browsing {
			text = fit(m.filter.query, n-4)
		}
		found := 0
		for _, r := range m.rows {
			found += boolInt(!r.isHeading())
		}
		number := ""
		if m.searched() {
			if number = " " + itoa(found) + " "; width(m.input.String())+width(number) < n-4 {
				text = fit(fit2(text, n-4), n-4-width(number)+1)
			} else {
				number = ""
			}
		}
		header = " " + accent.Render("/") + " " + plain.Render(text) + faint.Render(number)
		m.zone(0, 0, n, func() tea.Cmd {
			if m.mode == browsing {
				return m.startSearch(false)
			}
			return nil
		})
		if m.mode == searching {
			cursor = tea.NewCursor(3+at, 0)
		}
	} else {
		right := counts
		if right == "" && !m.loading() && len(m.rows) > 0 {
			right = faint.Render(fmt.Sprintf(tr("%d 个会话", "%d sessions"), len(m.sessions())))
		}
		if m.filter.cli != "" {
			right = cliStyle(m.filter.cli).Render(tr("只看 ", "only ") + string(m.filter.cli))
		}
		m.zone(0, n-width(right)-1, width(right), func() tea.Cmd {
			if m.filter.cli != "" {
				m.filter.cli = ""
				m.refresh()
				return nil
			}
			return m.nextWaiting()
		})
		header += strings.Repeat(" ", max(1, n-width(header)-width(right)-1)) + right
	}
	lines := []string{header, rule.Render(strings.Repeat("─", n))}

	m.numbers = map[string]int{}
	for i, s := range m.hosted() {
		if i < 9 {
			m.numbers[s.Key()] = i + 1
		}
	}
	height := m.listHeight()
	m.clampTop()
	count := 0
	for i := m.top; i < len(m.rows) && count < height; i++ {
		for _, l := range m.rowView(m.rows[i], i > 0) {
			if count < height {
				lines = append(lines, l)
				count++
			}
		}
	}
	if len(m.rows) == 0 {
		text := tr("还没有会话，按 n 新建", "No sessions yet. Press n to start one.")
		if m.unsearched() {
			text = tr("正在搜索对话内容…", "Searching messages…")
		} else if m.filter.active() {
			text = tr("没有匹配的会话，按 Esc 清除筛选", "No match. Press Esc to clear the filter.")
		} else if m.loading() {
			text = tr("正在读取会话…", "Reading sessions…")
		}
		for _, l := range wrap(text, n-2, 3) {
			if !m.filter.active() && !m.loading() {
				m.keyZone(len(lines), 0, n, letter('n'))
			}
			lines = append(lines, " "+dim.Render(l))
			count++
		}
	}
	for ; count < height; count++ {
		lines = append(lines, "")
	}
	if d := m.detailLines(); d > 0 {
		lines = append(lines, m.detailView(d)...)
	}
	before := len(m.zones)
	last, c := m.footer()
	if c != nil {
		c.Y = m.height - 1
		cursor = c
	}
	// A long message covers the lines above it for a while.
	above := max(headerLines, m.height-len(last))
	m.zones = slices.Concat(slices.DeleteFunc(slices.Clone(m.zones[:before]), func(z zone) bool { return z.line >= above }), m.zones[before:])
	m.covered = max(0, headerLines+height-above)
	return append(lines[:min(len(lines), above)], last...), cursor
}

func (m *sidebar) loading() bool {
	for _, st := range m.state {
		if st.snap == nil && (st.problem == "" || st.problem == remote.Connecting) {
			return true
		}
	}
	return false
}

func rowHeight(r row, spaced bool) int {
	switch {
	case r.isHeading() && spaced && !r.tight:
		return 2
	case r.session.Open() && !r.small:
		return 2
	}
	return 1
}

// chosen reports whether a row is the one the keys act on. While the focus is on the right side, there is none.
func (m *sidebar) chosen(key string) bool { return key == m.selected && m.focused() }

// focused reports whether the keys go to the list.
func (m *sidebar) focused() bool { return !m.win.viewActive || m.mode != browsing }

func (m *sidebar) rowView(r row, spaced bool) []string {
	n := m.width
	if r.isHeading() {
		text := " " + dim.Render(r.heading)
		st, edge, name, number := lipgloss.NewStyle(), " ", dim, faint
		if m.chosen(r.key()) {
			st, edge, name, number = st.Background(selectedColor), "▌", strong, plain
		}
		count := itoa(max(r.count, r.folded))
		switch {
		case r.more:
			text = accent.Inherit(st).Render(edge) + number.Inherit(st).Render(fit(strings.Repeat(" ", 2+2*boolInt(r.inside))+r.heading, n-1))
		case r.folded > 0:
			text = accent.Inherit(st).Render(edge) + name.Inherit(st).Render(fitMiddle2("▸ "+r.heading, n-3-width(count))+" ") + number.Inherit(st).Render(count+" ")
		case r.count > 0:
			text = " " + strong.Render(fitMiddle2("▾ "+r.heading, n-3-width(count))+" ") + faint.Render(count+" ")
			if !m.focused() {
				text = " " + dim.Render(fitMiddle2("▾ "+r.heading, n-3-width(count))+" ") + faint.Render(count+" ")
			}
		}
		if spaced && !r.tight {
			return []string{"", text}
		}
		return []string{text}
	}
	s := r.session
	key := s.Key()
	base, edge, plain, faint := lipgloss.NewStyle(), " ", plain, faint
	if !m.focused() {
		plain = dim
	}
	switch {
	case m.chosen(key):
		base, edge, faint = base.Background(selectedColor), "▌", plain
	case key == m.shown:
		base = base.Background(shownColor)
	}
	on := func(st lipgloss.Style, text string) string { return st.Inherit(base).Render(text) }
	var words []string
	if m.filter.query != "" {
		words = strings.Fields(strings.ToLower(m.filter.query))
	}
	named := func(st lipgloss.Style, columns int) string {
		return highlight(fit(title(s), columns), words, st.Inherit(base))
	}

	tag := map[model.CLI]string{model.Claude: "cl", model.Codex: "cx", model.Agy: "ag"}[s.CLI]
	if !s.Open() && !s.Elsewhere {
		// The headings already tell the age roughly, so another machine is the more useful fact.
		right := age(s.Updated, m.now)
		if s.Machine != "" {
			right = fitMachine(m.label(s.Machine), 9)
		}
		if r.inside && project(s) != model.Scratch { // the heading names the machine
			right = age(s.Updated, m.now)
		}
		indent := ""
		if r.inside {
			indent = "  "
		}
		room := n - 5 - width(right) - 1 - len(indent)
		return []string{on(accent, edge) + on(base, indent) + on(cliStyle(s.CLI), tag) + on(base, " ") + named(plain, room) + on(base, " ") + on(faint, right) + on(base, " ")}
	}
	sign, style := m.marker(s)
	name := plain
	if s.State == model.Waiting || s.Unseen || key == m.shown {
		name = strong
	}
	if !s.Open() || r.small {
		right := fitMachine(m.label(s.Machine), 9)
		return []string{on(accent, edge) + on(style, sign) + on(base, " ") + on(cliStyle(s.CLI), tag) + on(base, " ") + named(name, n-8-width(right)) + on(base, " ") + on(faint, right) + on(base, " ")}
	}
	first := on(accent, edge) + on(style, sign) + on(base, " ") + named(name, n-4) + on(base, " ")
	cli := string(s.CLI)
	number, since := " ", ""
	if i := m.numbers[key]; i > 0 {
		number = itoa(i)
	}
	if s.State == model.Waiting || s.State == model.Working || s.Unseen {
		since = age(s.Since, m.now)
	}
	room := n - 4 - width(cli) - width(since) - boolInt(since != "")
	return []string{first, on(accent, edge) + on(faint, number) + on(base, " ") + on(cliStyle(s.CLI), cli) + on(base, " ") + on(faint, fit(m.where(s, room-1), room)) + on(faint, since) + on(base, strings.Repeat(" ", boolInt(since != "")))}
}

// where says in at most n columns where a session runs. The machine is never cut off: the same name can exist on several.
func (m *sidebar) where(s model.Session, n int) string {
	machine := ""
	if s.Machine != "" {
		machine = fitMachine(m.label(s.Machine), max(8, n/2)) + ":"
	}
	n = max(0, n-width(machine))
	if s.Pane != "" {
		// The name of the tmux session is what the user knows it by.
		return machine + fit2("tmux "+s.Pane[:max(0, strings.LastIndex(s.Pane, ":@"))], n)
	}
	return machine + fitPath(briefDir(s.Dir, m.home(s.Machine)), n)
}

func (m *sidebar) detailView(n int) []string {
	lines := []string{line.Render(strings.Repeat("─", m.width))}
	if s, ok := m.current(); ok {
		w := m.width - 2
		for _, l := range wrap(title(s), w, 2) {
			lines = append(lines, " "+plain.Render(l))
		}
		here := s
		here.Pane = "" // the list shows the tmux session, this the directory
		lines = append(lines, " "+cliStyle(s.CLI).Render(string(s.CLI))+dim.Render(" "+m.where(here, w-1-width(string(s.CLI)))))
		text := m.describe(s)
		if hit := m.filter.hits[identity(s.Machine, s.CLI, s.ID)]; hit != "" && hit != title(s) {
			text = "» " + hit
		}
		if text != "" {
			for _, l := range wrap(text, w, n-1-len(lines)) {
				lines = append(lines, " "+dim.Render(l))
			}
		}
		if s.State == model.Off && !s.Lost && len(lines) < n-1 {
			lines = append(lines, " "+faint.Render(tr("最后使用 ", "Last used ")+date(s.Updated, m.now)))
		}
		for len(lines) < n-1 {
			lines = append(lines, "")
		}
		if m.focused() && m.mode == browsing {
			lines = append(lines[:n-1], m.hints(headerLines+m.listHeight()+n-1, dim, faint, m.actions(s)...))
		}
	} else if i := m.index(); i >= 0 {
		lines = append(lines, " "+plain.Render(m.rows[i].heading),
			" "+dim.Render(foldedText(m.rows[i])))
	}
	for len(lines) < n {
		lines = append(lines, "")
	}
	return lines[:n]
}

// actions are the keys for the selected session, the likeliest first.
func (m *sidebar) actions(s model.Session) []hint {
	look, rename := hint{tr("空格", "Space"), tr("预览", "look"), space}, hint{"r", tr("改名", "rename"), letter('r')}
	fork, hand := hint{"f", tr("分叉", "fork"), letter('f')}, hint{"t", tr("交接", "hand over"), letter('t')}
	switch {
	case s.Lost:
		return []hint{{"R", tr("全部恢复", "reopen all"), letter('R')}, {"x", tr("移除", "remove"), letter('x')}, look}
	case s.Open():
		return []hint{{"x", tr("关闭", "close"), letter('x')}, rename, fork, hand}
	case s.Elsewhere:
		return []hint{look, fork, hand, rename}
	}
	return []hint{look, rename, fork, hand}
}

// describe says in words what the marker of a session means, or repeats its last prompt.
func (m *sidebar) describe(s model.Session) string {
	since := ""
	if !s.Since.IsZero() {
		since = " · " + age(s.Since, m.now)
	}
	switch {
	case s.State == model.Waiting:
		return map[string]string{
			"permission": tr("等你批准", "Waits for your approval"),
			"question":   tr("在问你问题", "Has a question for you"),
			"sign-in":    tr("需要登录", "Needs you to sign in"),
		}[s.Reason] + mapEmpty(s.Reason, tr("在等你", "Waits for you")) + since
	case s.State == model.Exited:
		return tr("异常退出。回车看最后画面，再按一次重新启动", "It failed. Enter shows its last screen, Enter again restarts it.")
	case s.State == model.Starting:
		return tr("启动中，也可能在等你确认信任这个目录", "Starting, or asking whether you trust this directory")
	case s.State == model.Unknown:
		return tr("运行中，但看不出它在做什么", "Running, but what it does is unknown")
	case s.State == model.Working && s.Reason == "shell":
		return tr("回答完了，后台命令还在运行", "Answered, a background command still runs") + since
	case s.State == model.Working:
		return tr("工作中", "Working") + since
	case s.Lost:
		return tr("上次使用时意外中断。R 全部恢复，x 移除", "Interrupted while in use. R reopens all, x removes it.")
	case s.Job != "" && !s.Open():
		return tr("由 Claude Code 在后台运行，回车接入", "Run by Claude Code in the background, Enter attaches") + since
	case s.Unseen:
		return tr("已完成，还没看", "Finished, not seen yet") + since
	case s.Elsewhere:
		return tr("在另一个终端里空闲", "Idle in another terminal") + since
	}
	if s.Prompt != "" && s.Prompt != title(s) {
		return "› " + s.Prompt
	}
	return ""
}

func mapEmpty(reason, text string) string {
	switch reason {
	case "permission", "question", "sign-in":
		return ""
	}
	return text
}

// counts sums up what goes on, as far as there is room for it. What waits for the user comes first.
func (m *sidebar) counts(room int) string {
	var waiting, working, unseen int
	for _, s := range m.sessions() {
		switch {
		case s.State == model.Waiting:
			waiting++
		case s.State == model.Working:
			working++
		case s.Unseen:
			unseen++
		}
	}
	var parts []string
	if waiting > 0 {
		parts = append(parts, warning.Render(fmt.Sprintf(tr("%d 等你", "%d waiting"), waiting)))
	}
	if unseen > 0 {
		parts = append(parts, success.Render(fmt.Sprintf(tr("%d 完成", "%d done"), unseen)))
	}
	if working > 0 {
		parts = append(parts, accent.Render(fmt.Sprintf(tr("%d 工作中", "%d busy"), working)))
	}
	for ; ; parts = parts[:len(parts)-1] {
		if s := strings.Join(parts, dim.Render(" · ")); width(s) <= room || len(parts) < 2 {
			return s
		}
	}
}

func (m *sidebar) footer() ([]string, *tea.Cursor) {
	n := m.width
	text := func(style lipgloss.Style, s string, lines int) []string {
		out := wrap(s, n-2, lines)
		for i := range out {
			out[i] = " " + style.Render(strings.TrimRight(out[i], " "))
		}
		return out
	}
	switch {
	case m.mode == renaming:
		label := tr("新名字 ", "Name ")
		text, at := m.input.view(n - 2 - width(label))
		if len(m.input.text) == 0 {
			text = dim.Render(fit(tr("留空就恢复原来的标题", "empty for its own title"), n-2-width(label)))
		}
		return []string{" " + dim.Render(fit2(fmt.Sprintf(tr("给“%s”改名", "Rename “%s”"), fit2(title(m.target), n-12)), n-2)), " " + accent.Render(label) + text}, tea.NewCursor(1+width(label)+at, 0)
	case m.mode == handing:
		var choices []hint
		for i, c := range model.CLIs {
			if slices.Contains(m.installed(m.target.Machine), c) {
				choices = append(choices, hint{itoa(i + 1), string(c), letter(rune('1' + i))})
			}
		}
		head := text(accent, fmt.Sprintf(tr("把“%s”交给：", "Hand “%s” over to:"), fit2(title(m.target), 40)), 3)
		return append(head, m.hints(m.height-1, accent, plain, append(choices, hint{"Esc", tr("取消", "cancel"), escape})...)), nil
	case m.mode == confirming:
		return append(text(warning, m.confirm.text, 4), m.hints(m.height-1, warning, warning, hint{"y", tr("确定", "yes"), letter('y')}, hint{"n", tr("取消", "no"), letter('n')})), nil
	case m.pending > 0:
		return text(accent, tr("正在搜索对话内容…", "Searching messages…"), 1), nil
	case m.busy != "":
		return text(accent, m.busy, 2), nil
	case m.notice != "":
		style := success
		if m.bad {
			style = failure
		}
		said := text(style, m.notice, 5)
		for i := range said { // a click does what it offers, or puts it away
			m.zone(m.height-len(said)+i, 0, n, func() tea.Cmd {
				m.notice = ""
				if m.offer != nil {
					return m.offer()
				}
				return nil
			})
		}
		return said, nil
	}
	switch {
	case m.mode == searching:
		return []string{m.hints(m.height-1, plain, dim, hint{tr("回车", "Enter"), tr("打开", "open"), enter}, hint{"Tab", tr("预览", "look"), tab}, hint{"Esc", tr("取消", "cancel"), escape})}, nil
	case m.preview.key != "" && m.focused():
		return []string{m.hints(m.height-1, plain, dim, hint{tr("回车", "Enter"), tr("打开", "open"), enter}, hint{"↑↓", tr("换一个", "others"), tea.KeyPressMsg{Code: tea.KeyDown}}, hint{"Esc", tr("返回", "back"), escape})}, nil
	case m.optionless && !m.saved.Option:
		return text(warning, tr("这个终端还没有把 Option 键交给程序，⌥ 加字母不起作用。运行 caio doctor 看怎么打开", "This terminal does not pass Option on, so ⌥ with a letter does nothing. caio doctor says how to change that."), 4), nil
	}
	var failed, asleep []string
	for _, v := range m.machines {
		switch name := v.Name(); {
		case m.at(name).problem == "" || m.at(name).problem == remote.Connecting || m.present(name) != name:
		case m.asleep(name):
			asleep = append(asleep, m.label(name))
		default:
			failed = append(failed, name)
		}
	}
	if len(failed) > 1 {
		for i := range failed {
			failed[i] = m.label(failed[i])
		}
		return text(failure, strings.Join(failed, tr("、", ", "))+tr(" 未连接", " offline"), 3), nil
	}
	if len(failed) == 1 {
		return text(failure, fmt.Sprintf(tr("%s 未连接：%s", "%s offline: %s"), m.label(failed[0]), translate(errors.New(m.at(failed[0]).problem))), 3), nil
	}
	for _, v := range m.machines {
		if st := m.at(v.Name()); (st.snap == nil && st.problem == "" || st.problem == remote.Connecting) && v.Name() != "" && m.present(v.Name()) == v.Name() {
			return text(dim, fmt.Sprintf(tr("正在连接 %s…", "Connecting to %s…"), m.label(v.Name())), 1), nil
		} else if st.snap != nil && len(st.snap.Warnings) > 0 {
			return text(failure, st.snap.Warnings[0], 3), nil
		}
	}
	keys, texts := plain, dim
	if !m.focused() { // there these keys would be typed into the session, but a click still counts
		keys, texts = faint, faint
	}
	last := m.hints(m.height-1, keys, texts, hint{"n", tr("新建", "new"), letter('n')}, hint{"/", tr("搜索", "search"), letter('/')}, hint{"?", tr("帮助", "help"), letter('?')})
	if rest := n - width(last) - 2; len(asleep) > 0 && rest > 8 {
		last += " " + faint.Render(fit2(tr("离线 ", "away: ")+strings.Join(asleep, tr("、", ", ")), rest))
	}
	return []string{last}, nil
}

func foldedText(r row) string {
	if r.section == sectionOld {
		return fmt.Sprintf(tr("%d 个目录，30 天没有用过，回车展开", "%d directories, not used for 30 days, Enter unfolds"), r.folded)
	}
	return fmt.Sprintf(tr("%d 个会话，回车展开", "%d sessions, Enter unfolds"), r.folded)
}

// clampTop keeps the scroll position inside the list.
func (m *sidebar) clampTop() {
	height, used, last := m.listHeight(), 0, len(m.rows)
	for last > 0 {
		used += rowHeight(m.rows[last-1], last-1 > 0)
		if used > height {
			break
		}
		last--
	}
	m.top = max(0, min(m.top, last))
}

// reveal scrolls just far enough to show the selected session.
func (m *sidebar) reveal() {
	i := m.index()
	if i < 0 {
		return
	}
	first := i
	if i > 0 && m.rows[i-1].isHeading() {
		first-- // its heading says what it is
	}
	if first < m.top {
		m.top = first
	}
	for m.top < i {
		used := 0
		for j := m.top; j <= i; j++ {
			used += rowHeight(m.rows[j], j > 0)
		}
		if used <= m.listHeight() {
			break
		}
		m.top++
	}
	m.clampTop()
}

// rowAt finds the row at a screen line.
func (m *sidebar) rowAt(y int) int {
	line := headerLines
	if y < line || y >= line+m.listHeight()-m.covered {
		return -1
	}
	for i := m.top; i < len(m.rows); i++ {
		h := rowHeight(m.rows[i], i > 0)
		if y < line+h {
			if m.rows[i].isHeading() && y < line+h-1 {
				return -1 // the gap above it
			}
			return i
		}
		line += h
	}
	return -1
}
