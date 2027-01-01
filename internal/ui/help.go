package ui

import (
	"fmt"
	"runtime"
	"strings"
)

func (m *sidebar) helpView() []string {
	key := func(action string) string { return keyName(m.config.Key(action)) }
	entry := func(k, text string) string {
		return " " + accent.Render(fit(k, 14)) + plain.Render(fit2(text, m.width-16))
	}
	option := keyName("M-")
	folder := tr("在文件管理器里打开目录", "show in the file manager")
	if runtime.GOOS == "darwin" {
		folder = tr("在访达里打开目录", "show in Finder")
	}
	lines := []string{
		" " + strong.Render(fmt.Sprintf(tr("随处可用，在列表里不用按 %s", "Anywhere, in the list without %s"), option)),
		entry(key("previous")+" "+key("next"), tr("切换活跃的会话", "active sessions")),
		entry(option+"1 … "+option+"9", tr("第几个活跃的会话", "the one with this number")),
		entry(key("focus"), tr("列表 / 会话", "list / session")),
		entry(key("collapse"), tr("收起 / 展开列表", "hide / show the list")),
		entry(key("waiting"), tr("下一个等你的", "next one waiting")),
		entry(key("search"), tr("搜索", "search")),
		entry(key("new"), tr("新建会话", "new session")),
		entry(key("console"), tr("随手终端，Esc 收起", "a shell, Esc hides it")),
		entry(key("files"), folder),
		"",
		" " + strong.Render(tr("只在列表里", "Only in the list")),
		entry(tr("回车", "Enter"), tr("打开", "open")),
		entry(tr("空格", "Space"), tr("看一眼，不进去", "look without going in")),
		entry("Esc", tr("回到会话", "back to the session")),
		entry("←", tr("折叠目录 / 收起列表", "fold / hide the list")),
		entry("x  u", tr("关闭 / 重新打开", "close / open again")),
		entry("r", tr("改名", "rename")),
		entry("f", tr("分叉出一个副本", "fork")),
		entry("t", tr("交接给另一个工具", "hand over")),
		entry("o", tr("用编辑器打开目录", "open in the editor")),
		entry("Tab", tr("只看一种工具", "one CLI only")),
		entry("s", tr("历史按目录 / 按时间", "by directory / by time")),
		entry("z  Z", tr("折叠分组 / 全部", "fold a group / all")),
		entry("R", tr("恢复中断的会话", "reopen interrupted")),
		entry("q", tr("关窗口，会话继续", "close the window only")),
		"",
		" " + strong.Render(tr("标记", "Markers")),
		" " + warning.Render("!") + dim.Render(tr(" 等你   ", " waiting ")) + success.Render("●") + dim.Render(tr(" 完成未看", " finished")),
		" " + accent.Render("⠋") + dim.Render(tr(" 工作中 ", " working ")) + dim.Render(tr("○ 空闲  ", "○ idle ")) + failure.Render("x") + dim.Render(tr(" 出错 ", " failed ")) + dim.Render(tr("? 未知", "? unknown")),
	}
	room := m.height - 1
	last := tr("按任意键返回", "Any key to return")
	if len(lines) > room {
		last = tr("↑↓ 翻看，其他键返回", "↑↓ scroll, other keys return")
	}
	m.helpTop = max(0, min(m.helpTop, len(lines)-room))
	lines = lines[m.helpTop:min(len(lines), m.helpTop+room)]
	for len(lines) < room {
		lines = append(lines, "")
	}
	return append(lines, " "+dim.Render(last))
}

// keyName writes a tmux key the way people do.
func keyName(k string) string {
	if i := strings.LastIndex(k, "-") + 1; i > 0 && len(k) == i+1 {
		k = k[:i] + strings.ToUpper(k[i:])
	}
	arrows := strings.NewReplacer("Up", "↑", "Down", "↓", "Left", "←", "Right", "→")
	if runtime.GOOS == "darwin" {
		return strings.NewReplacer("C-", "⌃", "S-", "⇧", "M-", "⌥").Replace(arrows.Replace(k))
	}
	return strings.NewReplacer("C-", "Ctrl+", "S-", "Shift+", "M-", "Alt+").Replace(arrows.Replace(k))
}
