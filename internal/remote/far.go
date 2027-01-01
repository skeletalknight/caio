package remote

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
)

const requestTimeout = 30 * time.Second

// Far is another machine: the next one on some way, or one behind it.
type Far struct {
	name    string
	way     way
	route   []string // what lies behind the next machine
	program string   // the running caio binary
	origin  string
	guest   bool // says so to the machine, see header.Guest

	mu      sync.Mutex
	in      io.WriteCloser
	next    int
	replies map[int]chan message
}

func (f *Far) Name() string { return f.name }

// Gone stands for a machine that has left the list. It refuses everything.
func Gone(name string) Machine { return &Far{name: name} }

// Watch keeps an agent running on the machine and reconnects when the connection drops.
func (f *Far) Watch(stop <-chan struct{}, update func(*model.Snapshot, string)) {
	wait := time.Second
	var last error
	for {
		started := time.Now()
		// What was said before may no longer hold, although nothing better is known yet. Sending the program to a machine
		// behind another one can take minutes.
		err := f.session(stop, update, last)
		select {
		case <-stop:
			return
		default:
		}
		if err == nil {
			err = errors.New("the connection was closed")
		}
		update(nil, err.Error())
		last = err
		if time.Since(started) > time.Minute {
			wait = time.Second
		}
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func (f *Far) session(stop <-chan struct{}, update func(*model.Snapshot, string), last error) error {
	var once sync.Once
	busy := func() { once.Do(func() { update(nil, Connecting) }) }
	h := header{Route: f.route, Op: "agent", Origin: f.origin, Guest: f.guest, busy: busy}
	if away := awayError(""); errors.As(last, &away) {
		h.reached = busy // the machine that was missing is back
	}
	s, err := f.way.open(h)
	if err != nil {
		return err
	}
	select {
	case <-stop: // opening can take long, and by now somebody else may watch the machine
		s.stop()
		return s.wait()
	default:
	}
	f.mu.Lock()
	f.in, f.replies = s, map[int]chan message{}
	f.mu.Unlock()
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(aliveEvery)
		defer t.Stop()
		for {
			_, _ = f.send(request{Op: "alive"})
			select {
			case <-t.C:
			case <-stop:
				s.stop()
				return
			case <-done:
				return
			}
		}
	}()
	defer func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.in != io.WriteCloser(s) {
			return
		}
		f.in = nil
		for _, ch := range f.replies {
			close(ch)
		}
		f.replies = nil
	}()

	sessions := map[string]model.Session{}
	lines := bufio.NewScanner(s)
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		var m message
		if err := json.Unmarshal(lines.Bytes(), &m); err != nil {
			continue
		}
		if m.Head == nil {
			f.mu.Lock()
			if ch := f.replies[m.ID]; ch != nil {
				ch <- m
				delete(f.replies, m.ID)
			}
			f.mu.Unlock()
			continue
		}
		for _, key := range m.Delete {
			delete(sessions, key)
		}
		for _, v := range m.Set {
			if v, ok := v.Trusted(); ok {
				sessions[v.Key()] = v
			}
		}
		snap := *m.Head
		snap.Home, snap.Hostname, snap.Scratch = model.Clean(snap.Home), model.Clean(snap.Hostname), model.Clean(snap.Scratch)
		snap.CLIs = slices.DeleteFunc(snap.CLIs, func(c model.CLI) bool { return !slices.Contains(model.CLIs, c) })
		for i, w := range snap.Warnings {
			snap.Warnings[i] = model.Line(w, 200)
		}
		snap.Neighbours = trusted(snap.Neighbours)
		if !host.ValidID(snap.ID) {
			snap.ID = ""
		}
		snap.Time = time.Now()
		snap.Sessions = make([]model.Session, 0, len(sessions))
		for _, v := range sessions {
			v.Machine = f.name
			snap.Sessions = append(snap.Sessions, v)
		}
		update(&snap, "")
	}
	return s.reason()
}

// send passes a request on and returns the channel its reply will come through.
func (f *Far) send(r request) (<-chan message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.in == nil {
		return nil, fmt.Errorf("%s is not connected", Label(f.name))
	}
	ch := make(chan message, 1)
	if r.Op != "alive" {
		f.next++
		r.ID = f.next
		f.replies[r.ID] = ch
	}
	raw, _ := json.Marshal(r)
	_, err := f.in.Write(append(raw, '\n'))
	return ch, err
}

func (f *Far) call(r request) (message, error) {
	ch, err := f.send(r)
	if err != nil {
		return message{}, err
	}
	limit := requestTimeout
	if r.Speech != nil {
		limit = host.SpeechLimit + 10*time.Second
	}
	select {
	case m, ok := <-ch:
		if !ok {
			return m, fmt.Errorf("the connection to %s was lost", Label(f.name))
		}
		if m.Error != "" {
			return m, errors.New(model.Line(m.Error, 200))
		}
		for i := range m.Hits {
			m.Hits[i].Text = model.Line(m.Hits[i].Text, 200)
		}
		m.List = slices.DeleteFunc(m.List, func(d string) bool { return !strings.HasPrefix(d, "/") || model.Clean(d) != d })
		return m, nil
	case <-time.After(limit):
		return message{}, fmt.Errorf("%s does not answer", Label(f.name))
	}
}

func (f *Far) Open(o host.OpenRequest) (host.Opened, error) {
	m, err := f.call(request{Op: "open", Open: &o})
	return host.Opened{Name: model.Clean(m.Text), Dir: model.Clean(m.Dir), Bare: m.Bare}, err
}

func (f *Far) Stop(name string) error {
	_, err := f.call(request{Op: "stop", Name: name})
	return err
}

func (f *Far) Console(dir string, leave bool) (string, error) {
	m, err := f.call(request{Op: "console", Name: dir, Leave: leave})
	return model.Clean(m.Text), err
}

func (f *Far) Rename(cli model.CLI, id, session, name string) error {
	_, err := f.call(request{Op: "rename", CLI: cli, SID: id, Host: session, Name: name})
	return err
}

func (f *Far) View(view, name string) error {
	_, err := f.call(request{Op: "view", View: view, Name: name})
	return err
}

func (f *Far) Directories(typed string) ([]string, error) {
	m, err := f.call(request{Op: "directories", Name: typed})
	return m.List, err
}

func (f *Far) Handover(cli model.CLI, id string, english bool) (string, error) {
	m, err := f.call(request{Op: "handover", CLI: cli, SID: id, English: english})
	return model.Clean(m.Text), err
}

func (f *Far) Search(query string) ([]host.Hit, error) {
	m, err := f.call(request{Op: "search", Name: query})
	return m.Hits, err
}

func (f *Far) Forget(cli model.CLI, id string) error {
	_, err := f.call(request{Op: "forget", CLI: cli, SID: id})
	return err
}

func (f *Far) Timeline(r host.TimelineRequest) (host.Timeline, error) {
	m, err := f.call(request{Op: "timeline", Timeline: &r})
	if m.Timeline == nil {
		return host.Timeline{}, err
	}
	return *m.Timeline, err
}

func (f *Far) Screen(name string) (host.Screen, error) {
	return screenOf(f.call(request{Op: "screen", Name: name}))
}

func (f *Far) Act(a host.Action) (host.Screen, error) {
	return screenOf(f.call(request{Op: "act", Act: &a}))
}

func (f *Far) Recognise(s host.Speech) (string, error) {
	m, err := f.call(request{Op: "speech", Speech: &s})
	return model.Line(m.Text, 4000), err
}

func (f *Far) Upload(u host.Upload) (string, error) {
	m, err := f.call(request{Op: "upload", Upload: &u})
	return model.Clean(m.Text), err
}

func (f *Far) Files(cli model.CLI, id string) ([]model.File, error) {
	m, err := f.call(request{Op: "files", CLI: cli, SID: id})
	return m.Files, err
}

func (f *Far) File(r host.FileRequest) (host.FilePiece, error) {
	m, err := f.call(request{Op: "file", File: &r})
	if m.File == nil {
		return host.FilePiece{}, err
	}
	return *m.File, err
}

func screenOf(m message, err error) (host.Screen, error) {
	if m.Screen == nil {
		return host.Screen{}, err
	}
	return *m.Screen, err
}

// Attach shows a session of the next machine with ssh itself. Its terminal reaches further only through a stream.
func (f *Far) Attach(view string, v model.Session) (*exec.Cmd, error) {
	if f.way == nil {
		return nil, fmt.Errorf("%s is not connected", Label(f.name))
	}
	if s, ok := f.way.(*SSH); ok && len(f.route) == 0 {
		script, err := host.AttachScript(view, v)
		return exec.Command("ssh", append(options("-t", "-e", "none"), s.Destination, "sh -c "+shellQuote(findTmux+script))...), err
	}
	spec := terminalSpec{Header: header{Route: f.route, Op: "terminal", Origin: f.origin, Guest: f.guest, Show: &show{View: view, Host: v.Host, Pane: v.Pane}}}
	switch w := f.way.(type) {
	case *SSH:
		spec.SSH = w.Destination
	case link:
		spec.Link = w.dir
	}
	raw, err := json.Marshal(spec)
	return exec.Command(f.program, "terminal", string(raw)), err
}
