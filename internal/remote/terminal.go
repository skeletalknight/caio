package remote

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"github.com/charmbracelet/x/term"
	"github.com/creack/pty"

	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/tmux"
)

// A terminal stream shows a session on a machine that ssh cannot reach directly. After the first lines both sides send
// frames: a letter, the length in two bytes, and the content.
const (
	frameData = 'd'
	frameSize = 's' // columns and rows, two bytes each
	frameExit = 'x' // exit status
)

// show says which session a terminal shows, and what the terminal is like.
type show struct {
	View    string `json:"view"`
	Host    string `json:"host,omitempty"`
	Pane    string `json:"pane,omitempty"`
	Term    string `json:"term,omitempty"`
	Columns int    `json:"columns,omitempty"`
	Rows    int    `json:"rows,omitempty"`
}

// terminalSpec tells "caio terminal" where to go.
type terminalSpec struct {
	SSH    string `json:"ssh,omitempty"`
	Link   string `json:"link,omitempty"`
	Header header `json:"header"`
}

type frames struct {
	mu sync.Mutex
	w  io.Writer
}

func (f *frames) send(kind byte, content []byte) error {
	raw := append([]byte{kind, 0, 0}, content...)
	binary.BigEndian.PutUint16(raw[1:], uint16(len(content)))
	f.mu.Lock()
	defer f.mu.Unlock()
	_, err := f.w.Write(raw)
	return err
}

func (f *frames) size(columns, rows int) error {
	return f.send(frameSize, binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, uint16(columns)), uint16(rows)))
}

// Write sends terminal data.
func (f *frames) Write(p []byte) (int, error) {
	for at := 0; at < len(p); at += 32 << 10 {
		if err := f.send(frameData, p[at:min(at+32<<10, len(p))]); err != nil {
			return at, err
		}
	}
	return len(p), nil
}

func readFrame(r io.Reader) (kind byte, content []byte, err error) {
	var head [3]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	content = make([]byte, binary.BigEndian.Uint16(head[1:]))
	_, err = io.ReadFull(r, content)
	return head[0], content, err
}

// terminal runs tmux in a terminal of its own and passes on what it shows and what is typed.
func (n *Node) terminal(h header, r *bufio.Reader, w io.Writer) error {
	refuse := func(err error) error { reply(w, err); return err }
	if h.Show == nil {
		return refuse(errors.New("no session was named"))
	}
	if n.terminals != nil {
		select {
		case n.terminals <- struct{}{}:
			defer func() { <-n.terminals }()
		default:
			return refuse(errors.New("too many terminals are open"))
		}
	}
	h.Show.View = h.view(h.Show.View)
	script, err := host.AttachScript(h.Show.View, model.Session{Host: h.Show.Host, Pane: h.Show.Pane})
	if err != nil {
		return refuse(err)
	}
	if h.Watch {
		if h.Show.Host == "" {
			return refuse(errors.New("this machine only lets you watch"))
		}
		script = strings.Replace(script, " attach-session ", " attach-session -r ", 1)
	}
	c := exec.Command("sh", "-c", script)
	c.Env = append(tmux.CleanEnv(), "TERM="+h.Show.term())
	f, err := pty.StartWithSize(c, &pty.Winsize{Cols: uint16(max(h.Show.Columns, 20)), Rows: uint16(max(h.Show.Rows, 5))})
	if err != nil {
		return refuse(err)
	}
	if h.Guest {
		n.Host.Note(h.Origin, "terminal", h.Show.Host+h.Show.Pane)
	}
	reply(w, nil)
	out := &frames{w: w}
	go func() {
		// The other side has gone when nothing more can be read. tmux detaches when it hears that; closing the terminal alone
		// has no effect while nothing is written to it.
		defer func() { _ = c.Process.Signal(syscall.SIGHUP); _ = f.Close() }()
		for {
			kind, content, err := readFrame(r)
			switch {
			case err != nil:
				return
			case kind == frameData:
				_, err = f.Write(content)
			case kind == frameSize && len(content) == 4:
				err = pty.Setsize(f, &pty.Winsize{Cols: binary.BigEndian.Uint16(content), Rows: binary.BigEndian.Uint16(content[2:])})
			}
			if err != nil {
				return
			}
		}
	}()
	_, _ = io.Copy(out, f)
	_ = f.Close()
	_ = c.Wait()
	return out.send(frameExit, []byte{byte(max(0, c.ProcessState.ExitCode()))})
}

// view is the name of a view for the machine that shows it. Who may only watch has names of their own, so that they cannot
// take over the terminal somebody else types in. The names of windows are hexadecimal.
func (h header) view(name string) string {
	if h.Watch {
		return "w" + name
	}
	return name
}

// term is the kind of terminal, if this machine knows it. tmux refuses to run in one it does not know.
func (s *show) term() string {
	if s.Term != "" && !strings.ContainsAny(s.Term, "/ ") && exec.Command("infocmp", s.Term).Run() == nil {
		return s.Term
	}
	return "xterm-256color"
}

// LostConnection is the exit status ssh has when a connection breaks. The window tells it from the end of a session.
const LostConnection = 255

// Terminal shows a session of a machine behind others in this terminal, and returns the exit status.
func Terminal(program, raw string) int {
	complain := func(err error) int { fmt.Println("caio:", err); return 1 }
	var spec terminalSpec
	if err := json.Unmarshal([]byte(raw), &spec); err != nil || spec.Header.Show == nil {
		return complain(errors.New("the terminal is started by caio itself"))
	}
	var w way = &SSH{Destination: spec.SSH, Program: program}
	if spec.Link != "" {
		l, err := linkAt(spec.Link)
		if err != nil {
			return complain(err)
		}
		w = l
	}
	size := func() (int, int) {
		columns, rows, err := term.GetSize(os.Stdout.Fd())
		if err != nil {
			return 80, 24
		}
		return columns, rows
	}
	spec.Header.Show.Term = os.Getenv("TERM")
	spec.Header.Show.Columns, spec.Header.Show.Rows = size()
	s, err := w.open(spec.Header)
	if err != nil {
		return complain(err)
	}
	defer s.stop()
	if old, err := term.MakeRaw(os.Stdin.Fd()); err == nil {
		defer term.Restore(os.Stdin.Fd(), old)
	}
	out := &frames{w: s}
	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)
	resized <- syscall.SIGWINCH // it may have changed while the connection was made
	go func() {
		for range resized {
			_ = out.size(size())
		}
	}()
	go func() { _, _ = io.Copy(out, os.Stdin) }()
	for {
		kind, content, err := readFrame(s)
		switch {
		case err != nil:
			return LostConnection
		case kind == frameData:
			if _, err := os.Stdout.Write(content); err != nil {
				return LostConnection
			}
		case kind == frameExit && len(content) == 1:
			return int(content[0])
		}
	}
}
