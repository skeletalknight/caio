package remote

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/stay"
)

// Sharing makes this machine, and the machines it knows, available on another one, usually a server that is always on. This
// machine makes the connection and keeps it, so it needs no public address and opens no port.
//
// Whoever controls that server can use the sessions here, which includes running commands. "watch" is for servers that are
// not trusted that far.

// ShareStatus is what a sharing process says about itself.
type ShareStatus struct {
	PID     int       `json:"pid"`
	Version string    `json:"version"`
	Since   time.Time `json:"since"`             // of the present state
	Problem string    `json:"problem,omitempty"` // why there is no connection
	Running bool      `json:"-"`
}

func shareFile(to, suffix string) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune("/ :@", r) {
			return '-'
		}
		return r
	}, to)
	return filepath.Join(config.StateDir(), "share", host.Socket()+"-"+name+suffix)
}

// Shared reports how sharing with a machine is going.
func Shared(to string) ShareStatus {
	var s ShareStatus
	if raw, err := os.ReadFile(shareFile(to, ".json")); err == nil {
		_ = json.Unmarshal(raw, &s)
	}
	if lock, err := os.Open(shareFile(to, ".lock")); err == nil {
		defer lock.Close()
		s.Running = syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) != nil
	}
	return s
}

// StartSharing starts the processes for the configured shares that are not running. They outlive this process.
func StartSharing(c config.Config, program string) error {
	var failed error
	for to := range c.Share {
		if Shared(to).Running {
			continue
		}
		if err := Background(program, shareFile(to, ".log"), "share", "run", to); err != nil {
			failed = err
		}
	}
	return failed
}

// Background starts caio as a process of its own that writes to a log file.
func Background(program, log string, args ...string) error {
	if err := os.MkdirAll(filepath.Dir(log), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	c := exec.Command(program, args...)
	c.Dir, c.Stdout, c.Stderr = "/", out, out
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

// ErrRunning means that another process does the work already.
var ErrRunning = errors.New("it is running already")

// Only makes sure that one process at a time does something.
func Only(path string) (release func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, ErrRunning
	}
	return func() { f.Close() }, nil
}

// Share keeps the connection to another machine until the settings no longer ask for it.
func (n *Node) Share(to string) error {
	release, err := Only(shareFile(to, ".lock"))
	if err != nil {
		return err
	}
	defer release()
	defer os.Remove(shareFile(to, ".json"))
	n.Guests, n.streams, n.terminals = true, make(chan struct{}, maxStreams), make(chan struct{}, maxTerminals)
	stop := make(chan struct{})
	go func() {
		defer close(stop)
		restart, before := Updated(n.Program), ownSettings(n.Host.Config)
		for range time.Tick(2 * time.Second) {
			c, err := config.Load()
			if err != nil {
				continue // it is being edited
			}
			mode, wanted := c.Share[to]
			if !wanted || (mode == config.Watch) != n.Watch {
				return
			}
			if ownSettings(c) != before { // the simplest way to use them is to start again
				Restart(n.Program)
			}
			restart()
		}
	}()
	go stay.Awake(stop)
	keep(to, n.Program, shareFile(to, ".json"), n.Host.Version, "join "+shellQuote(ShareName())+" "+host.ID(), stop, func(c net.Conn) {
		select {
		case n.streams <- struct{}{}:
			defer func() { <-n.streams }()
			_ = n.Handle(c, c)
		default:
			_ = c.Close()
		}
	})
	return nil
}

// ownSettings are the ones that decide what this machine does for others.
func ownSettings(c config.Config) string {
	c.Share, c.Machines, c.Web, c.Speech, c.Autostart, c.Awake = nil, nil, nil, "", nil, nil // these are looked at again and again anyway
	raw, _ := json.Marshal(c)
	return string(raw)
}

// The other side must not be able to use up the processes and terminals of this computer. Every window and phone there needs
// one stream for each machine behind this one, and one more while it shows a session.
const (
	maxStreams   = 128
	maxTerminals = 32
)

// ShareName is what other machines call this one: the first part of its host name, or what the settings say.
func ShareName() string {
	if c, err := config.Load(); err == nil && c.Name != "" {
		return c.Name
	}
	name, _ := os.Hostname()
	name, _, _ = strings.Cut(strings.ToLower(model.Clean(name)), ".")
	if name = strings.Trim(strings.ReplaceAll(strings.ReplaceAll(name, "@", "-"), " ", "-"), "-"); len(name) > 24 {
		name = name[:24]
	}
	if !goodName.MatchString(name) {
		return "machine"
	}
	return name
}

// Updated returns a function that starts this process again with the same arguments once the program has been replaced.
func Updated(program string) func() {
	first, _ := os.Stat(program)
	changed := 0
	return func() {
		now, err := os.Stat(program)
		if err != nil || first == nil || os.SameFile(first, now) && now.ModTime().Equal(first.ModTime()) {
			changed = 0
			return
		}
		if changed++; changed < 3 {
			return // it may still be written
		}
		Restart(program)
	}
}

// Restart replaces this process by a new one with the same arguments. It returns only if that fails.
func Restart(program string) {
	_ = syscall.Exec(program, append([]string{program}, os.Args[1:]...), os.Environ())
}
