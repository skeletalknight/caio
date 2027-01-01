package ui

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"runtime"
	"slices"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
	"github.com/skeletalknight/caio/internal/speech"
	"github.com/skeletalknight/caio/internal/stay"
	"github.com/skeletalknight/caio/internal/tmux"
)

// verified are the versions caio was last tested with. The CLIs do not promise that what caio reads stays the same.
var verified = map[model.CLI]string{model.Claude: "2.1.358", model.Codex: "0.180.0", model.Agy: "1.6.7"}

// Doctor checks what caio depends on and prints the result.
func Doctor(h *host.Host, c config.Config, program, version string) error {
	good := func(name, text string) { lipgloss.Printf("  %s %s  %s\n", success.Render("✓"), fit(name, 14), text) }
	bad := func(name, text string) { lipgloss.Printf("  %s %s  %s\n", failure.Render("✗"), fit(name, 14), text) }
	note := func(name, text string) { lipgloss.Printf("  %s %s  %s\n", warning.Render("!"), fit(name, 14), text) }

	good("caio", version+"  "+program)
	if version, err := tmux.Version(); err != nil {
		bad("tmux", translate(err))
	} else {
		good("tmux", version)
	}
	snap := h.Snapshot()
	clis, err := h.Installed()
	if err != nil {
		bad(tr("登录 shell", "login shell"), translate(err))
	}
	count := map[model.CLI]int{}
	for _, s := range snap.Sessions {
		count[s.CLI]++
	}
	found := map[model.CLI]bool{}
	for _, cli := range clis {
		found[cli] = true
	}
	for _, cli := range model.CLIs {
		text := fmt.Sprintf(tr("%d 个会话", "%d sessions"), count[cli])
		if found[cli] {
			installed := h.CLIVersion(cli)
			if installed == verified[cli] {
				good(string(cli), installed+"  "+text)
			} else {
				note(string(cli), fmt.Sprintf(tr("%s  %s（caio 最近一次验证的是 %s，状态显示可能有偏差）", "%s  %s (caio was last checked with %s, so states may be off)"), installed, text, verified[cli]))
			}
		} else if err == nil {
			note(string(cli), tr("没有安装，", "not installed, ")+text)
		}
	}
	for _, w := range snap.Warnings {
		bad(tr("读取", "read"), w)
	}
	if model, own := speech.Chosen(c.Speech); own {
		if _, err := speech.Find(model); err != nil {
			bad(tr("语音识别", "speech"), translate(err))
		} else {
			good(tr("语音识别", "speech"), "whisper.cpp  "+model)
		}
	}
	for _, name := range c.Machines {
		m := &remote.SSH{Destination: name, Program: program}
		start := time.Now()
		if err := m.Check(); err != nil {
			bad(name, translate(err))
		} else {
			good(name, fmt.Sprintf(tr("已连接，%.1f 秒", "connected in %.1f s"), time.Since(start).Seconds()))
		}
	}
	for _, to := range slices.Sorted(maps.Keys(c.Share)) {
		if s := remote.Shared(to); !s.Running {
			note(tr("共享到 ", "shared with ")+to, tr("没有运行，打开 caio 窗口时会启动", "not running, it starts with the next window"))
		} else if s.Problem != "" {
			bad(tr("共享到 ", "shared with ")+to, translate(errors.New(s.Problem)))
		} else {
			good(tr("共享到 ", "shared with ")+to, tr("已连接", "connected"))
		}
	}
	if c.Web != nil && c.Web.Through != "" {
		name := tr("手机", "phones")
		if s, ok := remote.Door(c.Web.Through); !ok {
			note(name, fmt.Sprintf(tr("经 %s，没有运行，打开 caio 窗口时会启动", "through %s: not running, it starts with the next window"), c.Web.Through))
		} else if s.Problem != "" {
			bad(name, fmt.Sprintf(tr("经 %s：", "through %s: "), c.Web.Through)+translate(errors.New(s.Problem)))
		} else {
			good(name, fmt.Sprintf(tr("经 %s，已加密连接", "through %s, sealed"), c.Web.Through))
		}
	}
	if c.Phone() {
		name := tr("保持连接", "stay")
		if c.Autostart != nil && *c.Autostart {
			good(name, tr("电脑启动后自动连接", "connects by itself after the computer has started"))
		} else {
			note(name, tr("电脑重启后，打开一次 caio 才会连接。改变它：caio phone --autostart on", "after the computer has started, it connects once caio is opened. To change that: caio phone --autostart on"))
		}
		if stay.Sleeps && (c.Awake == nil || !*c.Awake) {
			note(name, tr("电脑闲置时会睡眠，那时手机连不上。改变它：caio phone --awake on", "phones cannot reach the computer while it sleeps. To change that: caio phone --awake on"))
		}
	}
	if runtime.GOOS == "darwin" {
		if terminal, problem := optionKey(); problem != "" {
			note(tr("终端", "terminal"), terminal+tr("：", ": ")+problem)
		} else if terminal != "" {
			good(tr("终端", "terminal"), terminal)
		}
	}
	return nil
}

// optionKey tells what to change if the terminal turns Option with a letter into a special character, as macOS does. The
// arrow keys work anyway.
func optionKey() (terminal, problem string) {
	vscode := ""
	if raw, err := os.ReadFile(os.Getenv("HOME") + "/Library/Application Support/Code/User/settings.json"); err == nil {
		vscode = string(raw)
	}
	switch t := os.Getenv("TERM_PROGRAM"); {
	case t == "vscode" || os.Getenv("VSCODE_PID") != "":
		if optionIsMeta.MatchString(vscode) {
			return "VS Code", ""
		}
		return "VS Code", tr("Option 加字母还不能用，在设置里打开 terminal.integrated.macOptionIsMeta", "Option with letters does not work yet, turn on terminal.integrated.macOptionIsMeta")
	case t == "Apple_Terminal":
		return "Terminal", tr("要用 Option 加字母，在描述文件的“键盘”里勾选“将 Option 键用作 Meta 键”", "for Option with letters, tick “Use Option as Meta key” under Keyboard in the profile")
	case t == "iTerm.app":
		return "iTerm2", tr("要用 Option 加字母，在 Profiles → Keys 里把 Option 键设为 Esc+", "for Option with letters, set the Option key to Esc+ under Profiles → Keys")
	}
	return "", ""
}

var optionIsMeta = regexp.MustCompile(`(?m)^[^/\n]*"terminal\.integrated\.macOptionIsMeta"\s*:\s*true`)
