package host

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/skeletalknight/caio/internal/agy"
	"github.com/skeletalknight/caio/internal/claude"
	"github.com/skeletalknight/caio/internal/codex"
	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
)

// OpenRequest asks for a running session: a new conversation, a recorded one, or a fork of a recorded one.
type OpenRequest struct {
	CLI   model.CLI `json:"cli"`
	ID    string    `json:"id,omitempty"`
	Dir   string    `json:"dir,omitempty"`
	Fork  bool      `json:"fork,omitempty"`
	Job   string    `json:"job,omitempty"`   // a Claude Code background session to show
	Draft string    `json:"draft,omitempty"` // typed into the prompt box and left there for the user to send
	// Args are the user's own arguments for the CLI. The window sends them along, so that a setting such as a sandbox
	// applies on every machine.
	Args []string `json:"args,omitempty"`
	// Guest is set when the request comes from a machine this one has joined. What may be done here is then up to the settings
	// here, so Args does not count.
	Guest bool `json:"-"`
	// Exact refuses to open a recorded session in another directory than its own.
	Exact bool `json:"exact,omitempty"`
	// Show is set when somebody may look at the session on a phone. Its agent then gets the tool to show files there.
	Show bool `json:"show,omitempty"`
	// Create makes the directory of a new conversation if it does not exist.
	Create bool `json:"create,omitempty"`
}

// ErrOpen refuses a conversation that another process has open.
var ErrOpen = errors.New("the session is open in another terminal")

// Opened is a session that has been started.
type Opened struct {
	Name string // of the tmux session that runs it
	Dir  string // where it runs, if that is not the directory it was recorded in
	Bare bool   // it was started without the arguments of the request
}

// Open starts the CLI of a session, unless it runs already.
func (h *Host) Open(r OpenRequest) (Opened, error) {
	if !slices.Contains(model.CLIs, r.CLI) {
		return Opened{}, fmt.Errorf("unknown CLI %q", r.CLI)
	}
	// These become arguments of a CLI, which would take one that starts with "-" for an option.
	if r.ID != "" && !goodID.MatchString(r.ID) || r.Job != "" && !goodID.MatchString(r.Job) {
		return Opened{}, errors.New("bad session id")
	}
	// Between looking whether a conversation is open and starting it, another request or window could do the same.
	unlock, err := lockOpening()
	if err != nil {
		return Opened{}, err
	}
	defer unlock()
	if r.ID != "" {
		// The client may not know yet that the conversation has moved to the background.
		h.expire()
		sessions := h.Snapshot().Sessions
		if r.CLI == model.Claude {
			r.ID = h.index.Current(r.ID)
		}
		for _, s := range sessions {
			if r.Fork || s.CLI != r.CLI || s.ID != r.ID {
				continue
			}
			if s.Host != "" && s.State != model.Exited {
				return Opened{Name: s.Host}, nil
			}
			if s.Elsewhere && s.Job == "" {
				// Two processes writing one conversation can lose messages.
				return Opened{}, ErrOpen
			}
			r.Job = s.Job
		}
	}
	dir := cmp.Or(expand(r.Dir), homeDir())
	// A handover starts a new conversation, but goes on with the work of a recorded one.
	recorded := r.ID != "" || r.Draft != ""
	if recorded && !r.Exact {
		// The CLIs can go on with a conversation whose directory was moved or deleted. The user is told where.
		for !isDir(dir) && len(dir) > 1 {
			dir = filepath.Dir(dir)
		}
	}
	if resolve(dir) == h.Scratch() {
		_ = os.MkdirAll(dir, 0o700)
	}
	if r.Create && !recorded {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Opened{}, err
		}
	}
	if !isDir(dir) {
		return Opened{}, fmt.Errorf("directory %s does not exist", dir)
	}
	if err := h.ensureServer(); err != nil {
		return Opened{}, err
	}
	name := h.newName(r.CLI, dir)
	args := h.args(r, name)
	line := make([]string, len(args))
	for i, a := range args {
		line[i] = quote(a)
	}
	id, from := r.ID, ""
	if r.Fork {
		id, from = "", r.ID
	}
	// The shell stays out of the way: it only provides the user's PATH, aliases and proxy settings.
	// The session starts where the tmux client runs. The -c option would expand "#" in the name of the directory.
	_, err = h.tmux.RunIn(dir, "new-session", "-d", "-s", name, "-x", "120", "-y", "40",
		"-e", "DISABLE_AUTO_UPDATE=true", "-e", "AGY_CLI_OSC7501=on", h.shell(), h.shellFlags(), strings.Join(line, " "),
		";", "set-option", "-t", "="+name+":", "@caio_cli", string(r.CLI),
		";", "set-option", "-t", "="+name+":", "@caio_id", id,
		";", "set-option", "-t", "="+name+":", "@caio_from", from,
		";", "set-option", "-t", "="+name+":", "@caio_dir", dir,
		";", "set-option", "-t", "="+name+":", "@caio_opened", strconv.FormatInt(time.Now().UnixMilli(), 10))
	if err != nil {
		return Opened{}, err
	}
	if r.Draft != "" {
		// The window or the connection may be gone before the CLI is ready, so a process of its own waits for that.
		c := exec.Command(h.Program, "draft", name, string(r.CLI))
		c.Stdin, c.SysProcAttr = strings.NewReader(r.Draft), &syscall.SysProcAttr{Setsid: true}
		if err := c.Start(); err != nil {
			return Opened{}, err
		}
		go func() { _ = c.Wait() }()
	}
	h.expire()
	_, own := h.Config.Args[r.CLI]
	opened := Opened{Name: name, Bare: r.Guest && !own && len(r.Args) > 0}
	if recorded && dir != expand(r.Dir) {
		opened.Dir = dir
		_, _ = h.tmux.Run("set-option", "-t", "="+name+":", "@caio_moved", "1")
	}
	return opened, nil
}

var goodID = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z_-]{0,127}$`)

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// newName is readable, because other tools that list tmux sessions, such as phone clients, show nothing else.
func (h *Host) newName(cli model.CLI, dir string) string {
	project := strings.Trim(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			return r
		}
		return '-' // tmux gives "." and ":" a meaning in names
	}, filepath.Base(dir)), "-")
	if dir == homeDir() || project == "" {
		project = "home"
	}
	if r := []rune(project); len(r) > 24 {
		project = string(r[:24])
	}
	return string(cli) + "-" + project + "-" + randomID()[:4]
}

func (h *Host) args(r OpenRequest, name string) []string {
	var args []string
	show := "" // agy writes a link to every file by itself, and its tools would need a directory of their own, which it then explores
	if c, err := config.Load(); err == nil && (r.Show || c.Phone()) && (c.ShowFiles == nil || *c.ShowFiles) {
		show = h.Program
	}
	switch r.CLI {
	case model.Claude:
		if r.Job != "" {
			args = claude.AttachArgs(r.Job)
			args[0] = h.program(r.CLI)
			return args
		}
		args = claude.Args(r.ID, r.Fork, show)
	case model.Codex:
		args = codex.Args(r.ID, r.Fork, show)
	case model.Agy:
		_ = os.Remove(reportPath(name))
		args = agy.Args(r.ID, quote(h.Program)+" report "+name)
	}
	args[0] = h.program(r.CLI)
	if own, ok := h.Config.Args[r.CLI]; ok {
		return append(args, own...) // a machine with settings of its own keeps them
	}
	if r.Guest {
		return args
	}
	return append(args, r.Args...)
}

// lockOpening makes the processes of caio on this machine open sessions one after another.
func lockOpening() (unlock func(), err error) {
	if err := os.MkdirAll(config.StateDir(), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(config.StateDir(), "open.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

// Stop ends the process of a session. The conversation stays in the history of its CLI.
func (h *Host) Stop(name string) error {
	if !h.tmux.Has(name) {
		return errGone
	}
	_, err := h.tmux.Run("kill-session", "-t", "="+name)
	_ = os.Remove(reportPath(name))
	h.expire()
	return err
}

var errGone = errors.New("the session is no longer running")
