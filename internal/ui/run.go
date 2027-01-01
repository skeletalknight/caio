package ui

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"charm.land/lipgloss/v2"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/remote"
	"github.com/skeletalknight/caio/internal/tmux"
)

// Run shows a window in the current terminal until it is closed. With a directory, it begins with a new session there.
func Run(c config.Config, h *host.Host, program, dir string) error {
	if inside() {
		return fmt.Errorf(tr("这里已经是 caio 了。%s 去列表，%s 新建会话", "this is caio already. %s goes to the list, %s starts a session"), keyName(c.Key("focus")), keyName(c.Key("new")))
	}
	if _, err := tmux.Version(); err != nil {
		return errors.New(translate(err) + installHint(err))
	}
	s := server()
	if err := config.WriteFile(s.Conf, []byte(conf(c))); err != nil {
		return err
	}
	if s.Running() {
		s.Reload()
		nameParts(s)
	}
	_ = remote.StartSharing(c, program) // after a restart of the computer nobody else does
	raw := make([]byte, 3)
	_, _ = rand.Read(raw)
	id := hex.EncodeToString(raw)
	list, welcome := []string{program, "sidebar", id}, []string{program, "welcome", "--opening", "--keys"}
	if v := os.Getenv("COLORTERM"); v == "truecolor" || v == "24bit" {
		welcome = append(welcome, "--truecolor")
	}
	style := "dark"
	if c.Theme == "light" || c.Theme == "" && !lipgloss.HasDarkBackground(os.Stdin, os.Stdout) {
		style = "light"
		list, welcome = append(list, "--light"), append(welcome, "--light")
	}
	if dir != "" {
		list = append(list, "--new", dir)
	}
	if _, problem := optionKey(); problem != "" {
		list = append(list, "--no-option")
	}
	chain := slices.Concat([]string{"new-session", "-s", "w" + id}, list,
		[]string{";", "set-option", "@caio_light", map[string]string{"light": "1"}[style],
			";", "split-window", "-h"}, welcome, []string{
			";", "set-option", "-F", "-t", ":.0", "@caio_list", "#{pane_id}",
			";", "set-option", "-F", "-t", ":.1", "@caio_view", "#{pane_id}",
			";", "resize-pane", "-t", ":.0", "-x", strconv.Itoa(c.Width),
			";", "select-pane", "-t", ":.0",
			// Without a terminal there is nothing to show, so the window goes away with it. The sessions run elsewhere.
			";", "set-option", "destroy-unattached", "on"})
	// The Terminal of older versions of macOS knows only 256 colours and shows others as something else.
	if os.Getenv("TERM_PROGRAM") != "Apple_Terminal" || os.Getenv("COLORTERM") != "" {
		chain = append([]string{"-T", "RGB"}, chain...)
	}
	cmd := s.Command(chain...)
	if cmd.Err != nil {
		return cmd.Err
	}
	if t := os.Getenv("TERM"); exec.Command("infocmp", t).Run() != nil && exec.Command("infocmp", "xterm-256color").Run() == nil {
		cmd.Env = append(cmd.Env, "TERM=xterm-256color") // tmux refuses a terminal it does not know
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	signal.Ignore(syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTSTP)
	err := cmd.Run()
	forget(id)
	if err != nil {
		return err
	}
	// In place of the "[exited]" of tmux, which sounds as if everything was over.
	fmt.Printf("\x1b[1A\x1b[2K%s\n", farewell(h))
	return nil
}

// inside reports whether this terminal is a part of a window of caio, or of a session in one.
func inside() bool {
	socket, _, _ := strings.Cut(os.Getenv("TMUX"), ",")
	name := filepath.Base(socket)
	return name == host.Socket() || name == server().Socket
}

func farewell(h *host.Host) string {
	switch n := h.Running(); {
	case n == 1:
		return tr("窗口已关闭，1 个会话仍在后台运行。运行 caio 回来。", "The window is closed, and 1 session goes on in the background. Run caio to come back.")
	case n > 1:
		return fmt.Sprintf(tr("窗口已关闭，%d 个会话仍在后台运行。运行 caio 回来。", "The window is closed, and %d sessions go on in the background. Run caio to come back."), n)
	}
	return tr("窗口已关闭，没有会话在运行。", "The window is closed. No session is running.")
}

// installHint says how to get tmux on this system.
func installHint(err error) string {
	how := "https://github.com/tmux/tmux/wiki/Installing"
	if runtime.GOOS == "darwin" {
		how = "brew install tmux"
	} else if errors.Is(err, tmux.ErrMissing) {
		for _, v := range [][2]string{{"apt", "sudo apt install tmux"}, {"dnf", "sudo dnf install tmux"}, {"pacman", "sudo pacman -S tmux"}, {"zypper", "sudo zypper install tmux"}, {"apk", "sudo apk add tmux"}} {
			if _, err := exec.LookPath(v[0]); err == nil {
				how = v[1]
				break
			}
		}
	}
	return tr("。安装：", ". To install it: ") + how
}
