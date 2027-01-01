package remote

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/tmux"
)

// SSH is the way to a machine with the user's own ssh configuration and keys.
type SSH struct {
	Destination string
	Program     string   // the running caio binary; binaries for other systems lie next to it
	first       []string // options that come before the common ones and so win

	mu        sync.Mutex
	installed string // the program on the machine, once it is known to be there
}

// GoodDestination checks a name before it is passed to ssh, which would read one that starts with "-" as an option.
func GoodDestination(name string) bool {
	return goodName.MatchString(name) && !strings.ContainsAny(name, "\"'")
}

// options share one connection between the agent and every terminal, so opening a session needs no new login. The user may
// have set a command for the machine, or port forwardings that their own connection already uses.
func options(extra ...string) []string {
	args := []string{"-o", "ConnectTimeout=15", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3", "-o", "RemoteCommand=none", "-o", "ExitOnForwardFailure=no"}
	if dir := controlDir(); dir != "" {
		args = append(args, "-o", "ControlMaster=auto", "-o", "ControlPath="+filepath.Join(dir, "%C"), "-o", "ControlPersist=600")
	}
	return append(args, extra...)
}

func (s *SSH) options(extra ...string) []string {
	return append(slices.Clone(s.first), options(extra...)...)
}

// controlDir is a private directory for the sockets of shared connections, or empty if there is none that is safe.
func controlDir() string {
	dir := filepath.Join(config.StateDir(), "ssh")
	// The path of a socket is limited to 104 bytes on macOS, and ssh adds up to 58 to the directory.
	if len(dir) > 45 {
		dir = fmt.Sprintf("/tmp/caio-%d", os.Getuid())
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	// Anyone can create a name in /tmp. A connection must never be shared through a directory of another user.
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return ""
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
		return ""
	}
	return dir
}

// leftBehind is how long what ssh has started for a ProxyCommand or ProxyJump may keep its output open after it has ended.
// Otherwise a broken connection would not be noticed as long as such a program hangs.
const leftBehind = 2 * time.Second

func (s *SSH) command(script string) *exec.Cmd {
	c := exec.Command("ssh", append(s.options("-o", "BatchMode=yes", "-C", "-T"), s.Destination, "sh -c "+shellQuote("echo; "+script))...)
	c.WaitDelay = leftBehind
	return c
}

func (s *SSH) run(stdin io.Reader, script string) (string, error) {
	c := s.command(script)
	var out, errs tail
	c.Stdin, c.Stdout, c.Stderr = stdin, &out, &errs
	if err := c.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return "", sshError(err, errs.String())
	}
	// Shells read some start-up files for commands, too, and those may print a greeting first, even without a line break.
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	return strings.TrimSpace(lines[len(lines)-1]), nil
}

// findTmux looks in the usual places for a tmux that is new enough if there is none in PATH. A command that comes through
// ssh does not get the PATH of a login, which is where Homebrew, for example, adds its directory.
const findTmux = `for t in tmux "$HOME/.local/bin/tmux" "$HOME/bin/tmux" /opt/homebrew/bin/tmux /usr/local/bin/tmux /home/linuxbrew/.linuxbrew/bin/tmux; do ` +
	`case "$("$t" -V 2>/dev/null)" in ""|"tmux "[12].*|"tmux 3."[0-2]|"tmux 3."[0-2][a-z]*) ;; *) [ "$t" = tmux ] || PATH="${t%/*}:$PATH"; break;; esac; done; ` +
	`PATH="$PATH:/opt/homebrew/bin:/usr/local/bin:$HOME/.local/bin:$HOME/bin:/home/linuxbrew/.linuxbrew/bin"; export PATH; `

// tail keeps the end of what a machine prints, which can be endless. Only the last line is of interest.
type tail struct{ kept []byte }

const tailSize = 1 << 20

func (t *tail) Write(p []byte) (int, error) {
	if t.kept = append(t.kept, p...); len(t.kept) > 2*tailSize {
		t.kept = append(t.kept[:0], t.kept[len(t.kept)-tailSize:]...)
	}
	return len(p), nil
}

func (t *tail) String() string { return string(t.kept) }

func sshError(err error, stderr string) error {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if last := model.Line(lines[len(lines)-1], 200); last != "" {
		return errors.New(last)
	}
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 255 {
		return errors.New("the connection was closed") // ssh itself failed, without saying why
	}
	return err
}

// Check connects, installs caio if needed, and makes sure that the machine can run sessions.
func (s *SSH) Check() error {
	program, err := s.install(nil)
	if err != nil {
		return err
	}
	if _, err := s.run(nil, `"`+program+`" version`); err != nil {
		return err
	}
	version, err := s.run(nil, findTmux+"command -v tmux >/dev/null && tmux -V")
	if err != nil {
		return fmt.Errorf("%w, or not in the PATH of commands run through ssh", tmux.ErrMissing)
	}
	_, err = tmux.CheckVersion(version)
	return err
}

// Output runs a command of caio on the machine and returns the last line it prints.
func (s *SSH) Output(command string, args ...string) (string, error) {
	program, err := s.install(nil)
	if err != nil {
		return "", err
	}
	script := `"` + program + `" ` + command
	for _, a := range args {
		script += " " + shellQuote(a)
	}
	return s.run(nil, findTmux+environment()+script)
}

// environment passes on what keeps tests apart from real use.
func environment() string {
	if v := os.Getenv("CAIO_SOCKET"); v != "" {
		return "export CAIO_SOCKET=" + shellQuote(v) + "; "
	}
	return ""
}

// Leave tells the machine to forget this one, which has joined it before.
func (s *SSH) Leave(id string) error {
	_, err := s.run(nil, environment()+`"`+remoteDir+`/caio" leave `+shellQuote(id))
	return err
}

const remoteDir = "$HOME/.cache/caio/bin"

// install makes sure that the machine has this version of caio and returns the shell expression of its path.
func (s *SSH) install(busy func()) (string, error) {
	platform, err := s.run(nil, "uname -sm")
	if err != nil {
		return "", err
	}
	path, err := s.binary(platform)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	target := remoteDir + "/caio-" + hex.EncodeToString(sum[:6])
	// The stable name is what running sessions refer to, so it must exist across updates.
	link := fmt.Sprintf(`ln -sf "%s" "%s/caio"`, target, remoteDir)
	// Every version is another 10 MB. Old ones go after a month; none of them is needed by a running session.
	link += fmt.Sprintf(` && find "%s" -name 'caio-*' ! -name "%s" -mtime +30 -exec rm -f {} +`, remoteDir, filepath.Base(target))
	present := func() bool {
		out, err := s.run(nil, fmt.Sprintf(`test -x "%[1]s" && [ "$(wc -c < "%[1]s")" -eq %[2]d ] && %[3]s && echo present`, target, len(raw), link))
		return err == nil && out == "present"
	}
	if present() {
		return target, nil
	}
	if busy != nil {
		busy()
	}
	// The windows and the background processes of this computer notice a new version at the same time. One sends it.
	name := sha256.Sum256([]byte(s.Destination))
	if lock, err := os.OpenFile(filepath.Join(config.StateDir(), "upload-"+hex.EncodeToString(name[:6])), os.O_CREATE|os.O_RDWR, 0o600); err == nil {
		defer lock.Close()
		if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil && syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) == nil && present() {
			return target, nil
		}
	}
	// cat also succeeds when the connection ends in the middle, so the size decides whether the file is used.
	// Nothing may stay behind on a full disk, where each attempt would take what the user has just freed.
	script := fmt.Sprintf(`umask 077; t="%[2]s.$$"; mkdir -p "%[1]s" || exit 1; find "%[1]s" -name 'caio-*.*' -mmin +60 -exec rm -f {} +; cat > "$t" || { rm -f "$t"; exit 1; }; `+
		`if [ "$(wc -c < "$t")" -eq %[3]d ]; then chmod 700 "$t" && mv "$t" "%[2]s" && %[4]s; else rm -f "$t"; echo "the upload was interrupted" >&2; exit 1; fi`,
		remoteDir, target, len(raw), link)
	_, err = s.run(bytes.NewReader(raw), script)
	return target, err
}

// binary finds the caio build for a machine, given its "uname -sm".
func (s *SSH) binary(platform string) (string, error) {
	f := strings.Fields(strings.ToLower(platform))
	if len(f) != 2 {
		return "", fmt.Errorf("unknown system %q", platform)
	}
	arch := map[string]string{"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64"}[f[1]]
	if f[0] != "linux" && f[0] != "darwin" || arch == "" { // this becomes a part of a path
		return "", fmt.Errorf("no caio build for %s", model.Line(platform, 60))
	}
	if f[0] == runtime.GOOS && arch == runtime.GOARCH {
		return s.Program, nil
	}
	path := filepath.Join(filepath.Dir(s.Program), "caio-"+f[0]+"-"+arch)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("no caio build for %s: %s is missing", platform, path)
	}
	return path, nil
}

// open runs caio on the machine and passes it a stream.
func (s *SSH) open(h header) (*stream, error) {
	s.mu.Lock()
	program := s.installed
	s.mu.Unlock()
	if program == "" {
		var err error
		if program, err = s.install(h.busy); err != nil {
			return nil, err
		}
	}
	remember := func(program string) {
		s.mu.Lock()
		s.installed = program
		s.mu.Unlock()
	}
	remember(program)
	st, err := s.start(`exec "` + program + `" agent`)
	if err != nil {
		return nil, err
	}
	explain := st.wait
	st.wait = func() error {
		err := explain()
		if err != nil && !st.answered.Load() {
			remember("") // the file may have been deleted
		}
		return err
	}
	if err := st.begin(h); err != nil {
		return nil, err
	}
	return st, nil
}

// start runs a command on the machine that talks to this one through its input and output. Other programs may write
// something first.
func (s *SSH) start(script string) (*stream, error) {
	c := s.command(findTmux + environment() + script)
	var errs tail
	c.Stderr = &errs
	in, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	st := &stream{Reader: out, WriteCloser: in, stop: func() {
		// When it is asked to end, it also ends what it has started, which it cannot do when it is killed.
		_ = c.Process.Signal(syscall.SIGTERM)
		time.AfterFunc(time.Second, func() { _ = c.Process.Kill() })
	}}
	st.wait = sync.OnceValue(func() error {
		err := c.Wait()
		if err == nil || errors.Is(err, exec.ErrWaitDelay) {
			return nil
		}
		if st.answered.Load() && c.ProcessState.ExitCode() == 255 {
			return errors.New("the connection was closed") // what the machine wrote before has nothing to do with it
		}
		return sshError(err, errs.String())
	})
	return st, nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
