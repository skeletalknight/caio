package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/skeletalknight/caio/internal/config"
)

// welcome fills the right side while no session is shown there.
type welcome struct {
	config        config.Config
	text          string
	keys          bool // keys typed here work as they do in the list
	width, height int
	last          time.Time // of the latest key that was left out
	opening       bool      // the animation is still running
	began         time.Time // when it started
}

// Welcome runs until the pane is given to a session. The arguments are --opening, --truecolor, --keys and a text to show,
// all optional. The first line of the text is its title.
func Welcome(c config.Config, args []string) error {
	w := welcome{config: c}
	var options []tea.ProgramOption
	for ; len(args) > 0 && strings.HasPrefix(args[0], "--"); args = args[1:] {
		switch args[0] {
		case "--keys":
			w.keys = true
		case "--light":
			setTheme(true)
		case "--opening":
			w.opening = true
		case "--truecolor":
			// Inside tmux nothing tells what the terminal around it can do.
			options = append(options, tea.WithColorProfile(colorprofile.TrueColor))
		}
	}
	w.text = strings.Join(args, " ")
	if w.text != "" {
		w.last = time.Now() // it replaces a session
	}
	_, err := tea.NewProgram(w, options...).Run()
	return err
}

type frameMsg struct{}

func (w welcome) Init() tea.Cmd { return nil }

func (w welcome) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next := func() tea.Cmd { return tea.Tick(introFrame, func(time.Time) tea.Msg { return frameMsg{} }) }
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		w.width, w.height = msg.Width, msg.Height
		if w.opening && w.began.IsZero() {
			w.began = time.Now()
			return w, next()
		}
	case frameMsg:
		// The picture depends on the time, not on the number of frames, so a slow connection does not make it longer.
		if w.opening = time.Since(w.began) < introLength; w.opening {
			return w, next()
		}
	case tea.KeyPressMsg:
		if !w.keys {
			break
		}
		// A session has just ended here, and what the user goes on typing was meant for it. A pause tells that it is over.
		if time.Since(w.last) < time.Second {
			w.last = time.Now()
			break
		}
		if name := map[string]string{"up": "Up", "down": "Down", "enter": "Enter", "space": "Space", "tab": "Tab"}[msg.String()]; name != "" {
			typeInList(name)
		} else if msg.Text != "" {
			typeInList("-l", msg.Text)
		}
	}
	return w, nil
}

func (w welcome) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	if w.width < 20 || w.opening && w.began.IsZero() {
		return v
	}
	at := introLength
	if w.opening {
		at = time.Since(w.began)
	}
	// Text appears a little later than the name above it.
	shade := func(final lipgloss.Style, c rgb) lipgloss.Style {
		if at >= introLength {
			return final
		}
		return lipgloss.NewStyle().Foreground(night.blend(c, float64(at-introText)/float64(introLength-introText)).color())
	}
	key, label := shade(accent, rgb{0x5f, 0xd7, 0xff}), shade(dim, rgb{0x8a, 0x8a, 0x8a})

	var body []string
	if title, rest, _ := strings.Cut(w.text, "\n"); w.text != "" {
		n := min(44, w.width-4)
		for _, l := range wrap(title, n, 2) {
			body = append(body, strong.Render(l))
		}
		if rest != "" {
			body = append(body, "")
			for _, l := range wrap(rest, n, 4) {
				body = append(body, dim.Render(l))
			}
		}
	} else {
		hints := [][2]string{
			{tr("回车", "Enter"), tr("打开选中的会话", "open the selected session")},
			{"n", tr("新建会话", "new session")},
			{"/", tr("搜索全部会话", "search all sessions")},
			{keyName(w.config.Key("next")) + " " + keyName(w.config.Key("previous")), tr("切换活跃的会话", "next, previous active session")},
			{keyName(w.config.Key("focus")), tr("在列表和会话之间切换", "list and session")},
			{"?", tr("全部快捷键", "all shortcuts")},
		}
		column := 0
		for _, h := range hints {
			column = max(column, width(h[0])+3)
		}
		for _, h := range hints {
			body = append(body, key.Render(fit(h[0], column))+label.Render(h[1]))
		}
	}
	widest := 0
	for _, l := range body {
		widest = max(widest, width(l))
	}
	top := (w.height - len(body)) / 2
	if room := w.height - len(body); room >= 2*logoSky+logoHeight && w.width > logoWidth+4 {
		// The name and the lines below it share their left edge, and the empty lines above do not count for the middle.
		widest = max(widest, logoWidth)
		body = append(append(logo(at, w.text != ""), "", ""), body...)
		top = (w.height-len(body)-logoSky)/2 + 1
	}
	pad := strings.Repeat(" ", max(0, (w.width-widest)/2))
	v.Content = strings.Repeat("\n", max(0, top)) + pad + strings.Join(body, "\n"+pad)
	return v
}
