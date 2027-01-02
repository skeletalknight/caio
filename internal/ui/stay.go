package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/stay"
)

// AskToStay asks once, after a phone has been paired, whether the computer shall always be within its reach.
func AskToStay(c config.Config, program string) error {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return nil
	}
	in := bufio.NewReader(os.Stdin)
	ask := func(question string) (on, answered bool) {
		fmt.Print("\n" + question + " [y/N] ")
		line, err := in.ReadString('\n')
		line = strings.ToLower(strings.TrimSpace(line))
		return line == "y" || line == "yes" || line == "是", err == nil
	}
	start, awake := "", ""
	if c.Autostart == nil && !inWindows() { // which does not start its Linux by itself
		on, ok := ask(tr("电脑重启并登录后，自动连接，不用先打开 caio 吗？", "Connect by itself after the computer has been started and you have logged in, without opening caio first?"))
		if !ok {
			return nil
		}
		start = onOff(on)
	}
	if stay.Sleeps && c.Awake == nil {
		on, ok := ask(tr("接通电源时，不让电脑因为闲置而睡眠吗？睡眠后手机连不上。屏幕照常关闭。", "Keep the computer from falling asleep while it has power? A phone cannot reach it then. The screen still turns off."))
		if !ok {
			return nil
		}
		awake = onOff(on)
	}
	if start == "" && awake == "" {
		return nil
	}
	fmt.Println()
	return Stay(program, start, awake)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// Stay changes one of the settings, or both, and says what holds now.
func Stay(program, start, awake string) error {
	tell := func(on bool, yes, no string) {
		if on {
			lipgloss.Printf("%s %s\n", success.Render("✓"), yes)
		} else {
			lipgloss.Printf("%s %s\n", faint.Render("-"), no)
		}
	}
	if start != "" {
		if err := stay.SetStart(start == "on", program); err != nil {
			return err
		}
		if start == "on" && inWindows() {
			fmt.Println(tr("Windows 启动后不会自己启动 WSL，所以仍要先打开一次 Ubuntu 或 caio。", "Windows does not start WSL by itself, so Ubuntu or caio still has to be opened once."))
		}
		tell(start == "on", fmt.Sprintf(tr("电脑启动后会自动连接（%s）。用 caio phone --autostart off 关闭", "It connects by itself after the computer has started (%s). Turn it off with caio phone --autostart off"), stay.Where()),
			tr("电脑启动后不自动连接，打开一次 caio 才会连上。用 caio phone --autostart on 打开", "After the computer has started, it connects once caio is opened. Change this with caio phone --autostart on"))
	}
	if awake != "" {
		if !stay.Sleeps {
			fmt.Println(tr("这台机器不会因为闲置而睡眠，不需要这个设置。", "This machine does not fall asleep by itself, so there is nothing to set."))
			return nil
		}
		if err := config.EditSwitch("awake", awake == "on"); err != nil {
			return err
		}
		tell(awake == "on", tr("接通电源时不会因为闲置而睡眠。用 caio phone --awake off 关闭", "It does not fall asleep while it has power. Turn this off with caio phone --awake off"),
			tr("闲置时照常睡眠，睡眠后手机连不上。用 caio phone --awake on 改变", "It falls asleep as usual, and phones cannot reach it then. Change this with caio phone --awake on"))
	}
	return nil
}
