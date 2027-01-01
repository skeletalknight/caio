package ui

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"charm.land/lipgloss/v2"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/remote"
)

// Left tells that this machine is shared no longer. err says why the other one could not be told.
func Left(to string, err error) {
	if err != nil {
		lipgloss.Printf("%s %s\n", warning.Render("!"), fmt.Sprintf(tr("已停止共享，但没能通知 %s：%s。那边和手机上还会显示这台机器的旧会话，状态是未连接，14 天后消失", "No longer shared, but %s could not be told: %s. It and phones go on showing the sessions of this machine as offline, for 14 days"), to, translate(err)))
		return
	}
	lipgloss.Printf("%s %s\n", success.Render("✓"), fmt.Sprintf(tr("已停止共享，%s 和手机上不再显示这台机器", "No longer shared. %s and phones do not show this machine any more"), to))
}

// Shares prints where this machine can be used from.
func Shares(c config.Config) {
	if len(c.Share) == 0 {
		fmt.Println(tr("没有共享到任何机器。用 caio share add <SSH 名称> 添加。", "Not shared with any machine. Add one with caio share add <ssh destination>."))
	}
	for _, to := range slices.Sorted(maps.Keys(c.Share)) {
		mode := tr("可以操作", "full access")
		if c.Share[to] == config.Watch {
			mode = tr("只能查看", "watch only")
		}
		s := remote.Shared(to)
		switch {
		case !s.Running || s.PID == 0:
			lipgloss.Printf("%s %s  %s\n", warning.Render("…"), to, tr("正在启动", "starting"))
		case s.Problem != "":
			lipgloss.Printf("%s %s  %s\n", failure.Render("✗"), to, translate(errors.New(s.Problem)))
		default:
			lipgloss.Printf("%s %s  %s\n", success.Render("✓"), to, fmt.Sprintf(tr("已连接，那边叫 %s，%s", "connected, called %s there, %s"), remote.ShareName(), mode))
		}
	}
}
