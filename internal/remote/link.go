package remote

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/proc"
)

// A machine that has joined this one is represented by a directory "<name>@<id>". As long as it is connected, the directory
// contains a socket that leads to it. After a break the old connection can seem alive for a while, so each has a socket of
// its own and the latest one counts.
type link struct {
	name, id string
	dir      string
	socket   string    // of the latest connection, empty if there is none
	since    time.Time // when it has gone
}

// linkKept is how long a machine that does not come back stays in the list.
const linkKept = 14 * 24 * time.Hour

func linksDir() string { return filepath.Join(config.StateDir(), "links", host.Socket()) }

func links() []link {
	dirs, _ := filepath.Glob(filepath.Join(linksDir(), "*@*"))
	var found, out []link
	for _, dir := range dirs {
		l, err := linkAt(dir)
		if err != nil {
			continue
		}
		if l.socket == "" {
			info, err := os.Stat(dir)
			if err != nil {
				continue
			}
			if l.since = info.ModTime(); time.Since(l.since) > linkKept {
				l.remove()
				continue
			}
		}
		found = append(found, l)
	}
	for _, l := range found {
		// A machine that has got another name leaves the old one behind.
		if l.socket == "" && slices.ContainsFunc(found, func(o link) bool { return o.id == l.id && (o.socket != "" || o.since.After(l.since)) }) {
			continue
		}
		if slices.ContainsFunc(out, func(o link) bool { return o.name == l.name }) {
			l.name += "-" + l.id[:4]
		}
		out = append(out, l)
	}
	return out
}

func linkAt(dir string) (link, error) {
	name, id, _ := strings.Cut(filepath.Base(dir), "@")
	l := link{name: name, id: id, dir: dir}
	if !goodName.MatchString(name) || !host.ValidID(id) {
		return l, fmt.Errorf("%s is no link", dir)
	}
	l.socket = latest(dir)
	return l, nil
}

// latest finds the socket of the latest connection in a directory, and removes those of connections that have ended.
func latest(dir string) (found string) {
	sockets, _ := filepath.Glob(filepath.Join(dir, "*.sock"))
	// The names begin with the time, so the last one is the latest.
	for _, socket := range slices.Backward(sockets) {
		if locked(socket) && found == "" {
			found = socket
		}
	}
	return found
}

// locked reports whether the process that has made a socket still runs, and removes what is left of one that does not.
func locked(socket string) bool {
	lock := strings.TrimSuffix(socket, ".sock") + ".lock"
	f, err := os.Open(lock)
	if err != nil {
		_ = os.Remove(socket)
		return false
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) != nil {
		return true
	}
	_, _ = os.Remove(socket), os.Remove(lock)
	return false
}

// remove deletes what stands for a machine that is not connected. It reports whether nothing is left.
func (l link) remove() bool {
	locks, _ := filepath.Glob(filepath.Join(l.dir, "*.lock"))
	for _, lock := range locks { // of processes that were killed, or of one that is about to end
		f, err := os.Open(lock)
		if err != nil {
			continue
		}
		if syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) == nil {
			_ = os.Remove(lock)
		}
		f.Close()
	}
	err := os.Remove(l.dir)
	return err == nil || errors.Is(err, os.ErrNotExist)
}

func (l link) open(h header) (*stream, error) {
	now, err := linkAt(l.dir) // it may have come back since
	if err != nil || now.socket == "" {
		return nil, awayError(l.name)
	}
	c, err := net.Dial("unix", now.socket)
	if err != nil {
		return nil, awayError(l.name)
	}
	if h.reached != nil {
		h.reached()
	}
	s := &stream{Reader: c, WriteCloser: c, stop: func() { _ = c.Close() }, wait: func() error { return errors.New("the connection was closed") }}
	if err := s.begin(h); err != nil {
		return nil, err
	}
	return s, nil
}

// awayError says that a machine on the way is missing, which is all that is known about those behind it.
type awayError string

func (e awayError) Error() string { return string(e) + " is not connected" }

// Leave makes this machine forget one that no longer wants to be here. One that is only away for a while stays in the list.
func Leave(id string) error {
	if !host.ValidID(id) {
		return errors.New("bad id of a machine")
	}
	for n := 0; ; n++ {
		dirs, _ := filepath.Glob(filepath.Join(linksDir(), "*@"+id))
		left := 0
		for _, dir := range dirs {
			l, err := linkAt(dir)
			if err != nil {
				continue
			}
			if l.socket == "" {
				if !l.remove() {
					left++
				}
				continue
			}
			left++
			if n == 20 { // its connection only seems to be alive
				_, pid, _ := strings.Cut(strings.TrimSuffix(filepath.Base(l.socket), ".sock"), "-")
				// Servers that share a home directory see each other's files, but the number means another process there.
				if p, err := strconv.Atoi(pid); err == nil && p > 1 && strings.Contains(proc.Commands()[p], " join "+l.name+" "+id) {
					_ = syscall.Kill(p, syscall.SIGTERM)
				}
			}
		}
		if left == 0 {
			return nil
		}
		if n == 40 {
			return errors.New("it is still connected")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// multiplex carries many streams over one connection. It also notices within a minute that the other side is gone.
func multiplex() *yamux.Config {
	c := yamux.DefaultConfig()
	c.KeepAliveInterval = 15 * time.Second
	c.ConnectionWriteTimeout = 20 * time.Second
	c.StreamOpenTimeout = 30 * time.Second
	c.StreamCloseTimeout = 30 * time.Second
	// How much can be on its way. To a server far away a file takes twice as long with the usual 256 KB, and with much more
	// an answer to something else would have to wait behind it.
	c.MaxStreamWindowSize = 1 << 20
	c.LogOutput = io.Discard
	return c
}

// Join is the side of the machine that is joined. It runs there, started through ssh by the machine that joins, and passes
// streams from local programs on to that one.
func Join(name, id string, in io.Reader, out io.WriteCloser) error {
	if !goodName.MatchString(name) || strings.Contains(name, "@") || !host.ValidID(id) {
		err := fmt.Errorf("%q is no name for a machine", name)
		reply(out, err)
		return err
	}
	return receive(filepath.Join(linksDir(), name+"@"+id), in, out)
}

// receive passes what connects to a socket in a directory on to the machine that has started it, until that one goes.
func receive(dir string, in io.Reader, out io.WriteCloser) error {
	fail := func(err error) error { reply(out, err); return err }
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fail(err)
	}
	base := filepath.Join(dir, fmt.Sprintf("%d-%d", time.Now().Unix(), os.Getpid()))
	lock, err := os.OpenFile(base+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fail(err)
	}
	defer lock.Close()
	defer os.Remove(base + ".lock")
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fail(err)
	}
	listener, err := net.Listen("unix", base+".sock")
	if err != nil {
		if len(base) > 95 {
			err = fmt.Errorf("the path %s.sock is too long for a socket, use a shorter name", base)
		}
		return fail(err)
	}
	defer listener.Close()
	if err := os.Chmod(base+".sock", 0o600); err != nil {
		return fail(err)
	}
	reply(out, nil)
	session, err := yamux.Client(pipe{in, out}, multiplex())
	if err != nil {
		return err
	}
	// The session is not closed at the end: that would wait for the connection, which can seem alive for a long time after
	// the other side has gone. The process ends anyway.
	go func() {
		<-session.CloseChan()
		_ = listener.Close()
	}()
	for {
		c, err := listener.Accept()
		if err != nil {
			return nil // the connection has ended
		}
		go func() {
			s, err := session.OpenStream()
			if err != nil {
				reply(c, err)
				_ = c.Close()
				return
			}
			splice(c, c, &stream{Reader: s, WriteCloser: s, stop: func() { _ = s.Close() }, wait: func() error { return nil }})
		}()
	}
}

// pipe makes one connection of two halves.
type pipe struct {
	io.Reader
	io.WriteCloser
}
