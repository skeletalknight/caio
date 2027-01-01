package host

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/tmux"
)

// Asking the login shell, which knows the PATH, the aliases and the proxy settings of the user.

// Installed finds the CLIs the user can start. A login shell is asked, because that is where PATH and aliases are set.
func (h *Host) Installed() ([]model.CLI, error) {
	out := []model.CLI{} // not nil, which means that nothing is known
	script, look := "", "command -v %s >/dev/null 2>&1 && echo caio:%s\n"
	if h.csh() {
		look = "which %s >& /dev/null && echo caio:%s\n"
	}
	for _, c := range model.CLIs {
		script += fmt.Sprintf(look, quote(h.program(c)), c)
	}
	raw, _ := h.ask(script + "echo caio:end")
	if !strings.Contains(raw, "caio:end\n") {
		return nil, fmt.Errorf("the login shell %s did not run a command, its start-up files may start another program", h.shell())
	}
	for _, c := range model.CLIs {
		if strings.Contains(raw, "caio:"+string(c)+"\n") {
			out = append(out, c)
		}
	}
	return out, nil
}

var version = regexp.MustCompile(`\d+\.\d+\.\d+`)

// CLIVersion asks a CLI for its version.
func (h *Host) CLIVersion(c model.CLI) string {
	out, _ := h.ask("echo caio:version; " + quote(h.program(c)) + " --version")
	_, out, _ = strings.Cut(out, "caio:version\n") // start-up files print versions, too
	return cmp.Or(version.FindString(out), "?")
}

func (h *Host) program(c model.CLI) string { return cmp.Or(h.Config.Commands[c], string(c)) }

// ask runs a script the way a new terminal window would, so aliases, PATH and proxy settings apply.
func (h *Host) ask(script string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, h.shell(), h.shellFlags(), script)
	c.Env = append(tmux.CleanEnv(), "DISABLE_AUTO_UPDATE=true")
	// An interactive shell makes itself the foreground job of the terminal it finds. Without a session of its own it
	// would take the keyboard away from the list, which could never read a key again.
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// A program that the start-up files leave in the background keeps the output open.
	c.WaitDelay = time.Second
	out, err := c.Output()
	return string(out), err
}

func (h *Host) shell() string { return cmp.Or(h.Config.Shell, os.Getenv("SHELL"), "/bin/sh") }

func (h *Host) csh() bool { return strings.HasSuffix(filepath.Base(h.shell()), "csh") }

// shellFlags: csh and tcsh take -l only as their sole flag.
func (h *Host) shellFlags() string {
	if h.csh() {
		return "-ic"
	}
	return "-lic"
}

func quote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@%+,", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
