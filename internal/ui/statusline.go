package ui

import (
	"fmt"
	"time"

	"github.com/skeletalknight/caio/internal/model"
)

// status updates the line below both sides.
func (m *sidebar) status() {
	waiting, unseen := 0, 0
	for _, s := range m.sessions() {
		if s.State == model.Waiting && s.Key() != m.shown {
			waiting++
		} else if s.Unseen {
			unseen++
		}
	}
	names := max(width(focusList()), width(focusView()), width(focusConsole()))
	right, free := "", m.win.width-2-names
	// Who waits stands at the top of the list, and here only while that is hidden. A click goes there.
	news := ""
	if waiting > 0 {
		text := fmt.Sprintf(tr("%d 个在等你", "%d waiting"), waiting)
		free -= width(text) + 1
		news += fmt.Sprintf("#[fg=colour%s]#[bold]%s#[default] ", colors.warning, text)
	}
	if unseen > 0 {
		text := fmt.Sprintf(tr("%d 个已完成", "%d done"), unseen)
		free -= width(text) + 1
		news += fmt.Sprintf("#[fg=colour%s]%s#[default] ", colors.success, text)
	}
	if news != "" {
		right = "#{?#{||:#{window_zoomed_flag},#{@caio_away}},#[range=user|waiting]" + news + "#[norange],}"
	}
	hint, out := " "+keyName(m.config.Key("focus"))+" ", " "+keyName(m.config.Key("console"))+" "+tr("收起", "hides it")
	right += "#[range=user|focus]#[fg=colour" + colors.barFaint + "]" + fmt.Sprintf("#{?%s,%s,%s#{?%s,%s,%s}} ", inConsole, out, hint, inList, focusView(), focusList()) + "#[norange]"
	free -= max(width(hint)+names, width(out)) + 2
	left, windowTitle := "", "caio"
	if s, ok := m.find(m.shown); ok {
		sign, _ := m.marker(s)
		if s.State == model.Working {
			sign = "◐"
		}
		here := s
		here.Pane = ""
		// tmux would cut the right side first, but who waits matters more than the end of a title or the start of a path.
		free -= 5 + width(string(s.CLI)) // the marker and spaces
		name := fit2(title(s), max(10, min(60, free-min(20, width(m.where(here, 200))))))
		place := m.where(here, max(0, free-width(name)))
		left = fmt.Sprintf(" %s #[fg=colour%s]%s #[fg=colour%s]%s#[fg=colour%s] %s", sign, colors.strong, literal(name), colors.cli[s.CLI], literal(string(s.CLI)), colors.barFaint, literal(place))
		if !m.asked.IsZero() && time.Since(m.asked) > 700*time.Millisecond {
			// Until the machine has answered, the right side still shows the session before.
			left = " #[fg=colour" + colors.warning + "]" + tr("正在切换到", "Switching to") + left
		}
		windowTitle = title(s)
	}
	if waiting > 0 { // the terminal can be in the background
		windowTitle = fmt.Sprintf("(%d) %s", waiting, windowTitle)
	}
	shell := m.consoleLine()
	if now := left + "\n" + shell + "\n" + right + "\n" + windowTitle; now != m.statusSent {
		m.statusSent = now
		m.window.status(left, shell, right, windowTitle)
	}
}
