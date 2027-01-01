package ui

import (
	"fmt"
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/skeletalknight/caio/internal/model"
)

// palette are numbers of the 256 colours every terminal has. The session itself keeps its own colours.
type palette struct {
	dim, faint, line, plain, strong    string
	accent, warning, failure, success  string
	selected, shown                    string // behind the row the keys act on, and behind the one on the right side
	bar, barText, barFaint, tag, onTag string // of the line below both sides
	cli                                map[model.CLI]string
}

var (
	dark = palette{dim: "245", faint: "242", line: "237", plain: "252", strong: "255",
		accent: "81", warning: "214", failure: "203", success: "114", selected: "24", shown: "236",
		bar: "235", barText: "250", barFaint: "243", tag: "81", onTag: "16",
		cli: map[model.CLI]string{model.Claude: "173", model.Codex: "115", model.Agy: "111"}}
	light = palette{dim: "241", faint: "245", line: "252", plain: "237", strong: "232",
		accent: "25", warning: "166", failure: "160", success: "28", selected: "153", shown: "254",
		bar: "254", barText: "239", barFaint: "244", tag: "25", onTag: "231",
		cli: map[model.CLI]string{model.Claude: "130", model.Codex: "29", model.Agy: "62"}}
)

// What follows is set by setTheme.
var (
	colors                            palette
	dim, faint, line, plain, strong   lipgloss.Style
	accent, warning, failure, success lipgloss.Style
	selectedColor, shownColor         color.Color // the first is strong, because it tells that the keys go to the list
	night                             rgb         // what the opening fades in from
	logoColors                        [3]rgb      // the colours of the three CLIs, which run into each other
	isLight                           bool
	darkLogo                          = [3]rgb{{0xd7, 0x87, 0x5f}, {0x87, 0xd7, 0xaf}, {0x87, 0xaf, 0xff}}
	lightLogo                         = [3]rgb{{0xc0, 0x68, 0x40}, {0x3a, 0xa0, 0x70}, {0x4a, 0x72, 0xd0}}
)

func init() { setTheme(false) }

// setTheme chooses the colours for a dark or a light terminal.
func setTheme(onLight bool) {
	colors, night, logoColors, isLight = dark, rgb{0x16, 0x16, 0x16}, darkLogo, onLight
	if onLight {
		colors, night, logoColors = light, rgb{0xf4, 0xf4, 0xf4}, lightLogo
	}
	in := func(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }
	dim, faint, line, plain, strong = in(colors.dim), in(colors.faint), in(colors.line), in(colors.plain), in(colors.strong).Bold(true)
	accent, warning, failure, success = in(colors.accent), in(colors.warning).Bold(true), in(colors.failure), in(colors.success)
	selectedColor, shownColor = lipgloss.Color(colors.selected), lipgloss.Color(colors.shown)
}

func cliStyle(c model.CLI) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colors.cli[c]))
}

// themed lets tmux choose a colour, because windows in terminals of both kinds share one configuration.
func themed(of func(palette) string) string {
	return fmt.Sprintf("#{?#{@caio_light},colour%s,colour%s}", of(light), of(dark))
}

// marker shows the state of a running session in one column.
func (m *sidebar) marker(s model.Session) (string, lipgloss.Style) {
	switch {
	case s.State == model.Waiting:
		return "!", warning
	case s.State == model.Exited:
		return "x", failure
	case s.State == model.Starting:
		return "…", dim
	case s.State == model.Unknown:
		return "?", dim
	case s.State == model.Working:
		return string([]rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")[m.now.Unix()%10]), accent
	case s.Unseen:
		return "●", success
	}
	return "○", dim
}
