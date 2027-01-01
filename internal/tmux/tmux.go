// Package tmux runs commands against one private tmux server. It knows nothing about AI CLIs.
package tmux

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Server is a tmux server on its own socket, separate from any tmux the user runs.
type Server struct {
	Socket string
	Conf   string // configuration file, read when the server starts
}

// Command builds a tmux command line. -u is needed because an SSH session often has no UTF-8 locale, and tmux would
// then print Chinese as underscores.
func (s Server) Command(args ...string) *exec.Cmd {
	base := []string{"-u", "-L", s.Socket}
	if s.Conf != "" {
		base = append(base, "-f", s.Conf)
	}
	for _, a := range args {
		// tmux takes a semicolon at the end of any argument for the end of the command. A lone one is meant that way.
		if a != ";" && strings.HasSuffix(a, ";") {
			a = strings.TrimSuffix(a, ";") + `\;`
		}
		base = append(base, a)
	}
	c := exec.Command("tmux", base...)
	c.Env = CleanEnv()
	return c
}

// Run executes a tmux command and returns its output without the final line break.
func (s Server) Run(args ...string) (string, error) { return s.RunIn("", args...) }

// RunIn executes a tmux command in a directory.
func (s Server) RunIn(dir string, args ...string) (string, error) {
	c := s.Command(args...)
	if dir != "" {
		c.Dir = dir
		c.Env = append(c.Env, "PWD="+dir) // keeps symbolic links in the path as they are
	}
	var out, errs bytes.Buffer
	c.Stdout, c.Stderr = &out, &errs
	if err := c.Run(); err != nil {
		if msg := strings.TrimSpace(errs.String()); msg != "" {
			return "", fmt.Errorf("tmux %s: %s", args[0], msg)
		}
		return "", fmt.Errorf("tmux %s: %w", args[0], err)
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// Spawn is RunIn for a command that starts a program in a terminal. Now and then macOS has no terminal to give ("fork failed:
// Device not configured"), and has one a moment later.
func (s Server) Spawn(dir string, args ...string) (out string, err error) {
	for n := 0; n < 5; n++ {
		if n > 0 {
			time.Sleep(time.Duration(n) * 50 * time.Millisecond)
		}
		if out, err = s.RunIn(dir, args...); err == nil || !strings.Contains(err.Error(), "fork failed") {
			break
		}
	}
	return out, err
}

// Running reports whether the server is up, with or without sessions.
func (s Server) Running() bool {
	_, err := s.Run("show-options", "-s", "exit-empty")
	return err == nil
}

// Reload applies the configuration to a running server. Failures are not fatal: a server that was started before tmux
// was updated may not know a new option, and its sessions must stay usable.
func (s Server) Reload() { _, _ = s.Run("source-file", s.Conf) }

// Has reports whether a session with exactly this name exists.
func (s Server) Has(name string) bool {
	_, err := s.Run("has-session", "-t", "="+name)
	return err == nil
}

// NotRunning reports whether an error means that the server is not up.
func NotRunning(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "no server running") || strings.Contains(err.Error(), "error connecting") || strings.Contains(err.Error(), "server exited"))
}

// NoSessions reports whether an error means that the server is up but empty.
func NoSessions(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "no sessions") || strings.Contains(err.Error(), "no current target"))
}

// ExtendedKeys is a piece of configuration that lets CLIs tell Shift+Enter from Enter. The server decides whether it
// knows the option, because the installed tmux program can be newer than a server that has been running for weeks.
const ExtendedKeys = `%if "#{&&:#{!=:#{version},3.3},#{&&:#{!=:#{version},3.3a},#{!=:#{version},3.4}}}"
set -s extended-keys-format csi-u
%endif
`

// EndedOption tells of a pane that its program has ended: "s" and the exit status, or "k" if it was killed.
const EndedOption = "@caio_ended"

// Ended is a piece of configuration for a hook that runs when a program ends and its pane stays. Before 3.6, tmux crashes
// with all its sessions when the focus moves to or from such a pane if the program had asked for focus events, as all three
// CLIs do. So another program takes the place of the one that has ended and shows its last screen, without the empty lines at
// the end, which would push the first one out of sight.
func (s Server) Ended() string {
	return fmt.Sprintf(`if -F '#{m/r:^3\.[345],#{version}}' { set -pF %s '#{?pane_dead_signal,k,s#{pane_dead_status}}' ; `+
		`run-shell 'f=$(mktemp) && s=$(tmux -u -L %s capture-pane -e -p -t "#{pane_id}") && printf %%s "$s" > $f; tmux -L %s respawn-pane -k -t "#{pane_id}" "stty -echo; cat $f; rm $f; exec sleep 2147483647"' }`, EndedOption, s.Socket, s.Socket)
}

// Unreaped is a format that is 1 for a pane whose program has ended without tmux knowing how. Version 3.4 at times misses
// the signal on a busy machine. The pane then stays in this state, and a session that was closed looks like one that failed.
const Unreaped = "#{?#{&&:#{pane_dead},#{==:#{pane_dead_status}#{pane_dead_signal},}},1,0}"

// Reap makes tmux look after its processes: the end of this one brings the signal again.
func (s Server) Reap() { _, _ = s.Run("run-shell", "-b", "true") }

var fragile = regexp.MustCompile(`^3\.[345]`)

// Outliving returns a command that runs another one and stays when that has ended, for the panes next to which the focus moves.
// There Ended can come too late, if tmux misses the signal. notify is a pane that gets the key when it happens.
func (s Server) Outliving(args []string, notify, key string) []string {
	if version, _ := s.Run("display-message", "-p", "#{version}"); !fragile.MatchString(version) {
		return args
	}
	script := fmt.Sprintf(`trap : INT QUIT; exec 3>&2 2>/dev/null; "$@" 2>&3 3>&-; s=$?; stty -echo; case $s in 129|1[345]?) s=k;; *) s=s$s;; esac
tmux -L %s set-option -p -t "$TMUX_PANE" %s $s \; send-keys -t %s %s; exec sleep 2147483647`, s.Socket, EndedOption, notify, key)
	return append([]string{"sh", "-c", script, "caio"}, args...)
}

// Before38 is a format that is 1 on a server older than 3.8, which has changed how keys wait for commands.
const Before38 = `#{m/r:^3\.[3-7],#{version}}`

// Press makes the terminal that shows a pane press a key, with what is bound to it, after some other commands. What is typed
// there afterwards waits until this is done. It takes one command, because the next letter may already be on its way. tmux
// can do it since 3.4. Since 3.8 the key waits in line with the commands of whoever sends it, so there the terminal itself
// has to send it, which a command in the background does.
func (s Server) Press(pane, key string, before ...string) {
	send := `-C "send-keys -K -c '#{client_name}' ` + key + `"`
	c := s.Command(append(slices.Clone(before), "if-shell", "-F", "-t", pane, `#{m/r:^3\.3,#{version}}`, "",
		fmt.Sprintf("if-shell -F -t '%s' '%s' { run-shell %s } { run-shell -b %s }", pane, Before38, send, send))...)
	c.Env = append(c.Env, "TMUX_PANE="+pane) // says which terminal is meant
	_ = c.Run()
}

var versionNumber = regexp.MustCompile(`(\d+)\.(\d+)`)

var (
	// ErrMissing means that tmux is not installed.
	ErrMissing = errors.New("tmux is not installed")
	// ErrOld means that the installed tmux lacks something caio needs.
	ErrOld = errors.New("tmux 3.3 or newer is required")
)

// Version returns the version of the tmux program, and an error if caio cannot work with it.
func Version() (string, error) {
	out, err := exec.Command("tmux", "-V").Output()
	if errors.Is(err, exec.ErrNotFound) {
		return "", ErrMissing
	}
	if err != nil {
		return "", err
	}
	return CheckVersion(string(out))
}

// CheckVersion does the same with the output of "tmux -V", which may come from another machine.
func CheckVersion(out string) (string, error) {
	m := versionNumber.FindStringSubmatch(out)
	if m == nil {
		return "", fmt.Errorf("unknown tmux version %q", strings.TrimSpace(out))
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major < 3 || major == 3 && minor < 3 {
		return m[0], fmt.Errorf("%w, this is %s", ErrOld, m[0])
	}
	return m[0], nil
}

// CleanEnv drops variables that describe the terminal or agent caio happens to be started from. A tmux server keeps the
// environment of its first client for its whole life, so a leaked CLAUDE_CODE_CHILD_SESSION, for example, would make
// every later Claude Code believe it is a subprocess of another one.
func CleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, value, _ := strings.Cut(kv, "=")
		drop := slices.Contains([]string{"CLAUDECODE", "TMUX", "TMUX_PANE", "COLORTERM", "GIT_ASKPASS", "AI_AGENT", "COREPACK_ENABLE_AUTO_PIN", "NoDefaultCurrentDirectoryInExePath"}, name)
		// Claude Code sets this so that git does not open an editor for its own commands.
		drop = drop || name == "GIT_EDITOR" && value == "true"
		for _, p := range []string{"CLAUDE_CODE_", "CLAUDE_PID", "CLAUDE_EFFORT", "VSCODE_", "TERM_PROGRAM", "ELECTRON_", "CODEX_THREAD", "CODEX_SANDBOX", "AGY_CLI_"} {
			drop = drop || strings.HasPrefix(name, p)
		}
		if !drop {
			env = append(env, kv)
		}
	}
	// tmux passes 24-bit colour through, and the CLIs look at this variable to decide whether to use it.
	return append(env, "COLORTERM=truecolor")
}
