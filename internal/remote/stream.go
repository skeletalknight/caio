package remote

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/skeletalknight/caio/internal/model"
)

// Everything between machines travels in streams. A stream starts with one line that says where it goes and what for. A
// machine that is not the last one on the route passes the stream on without looking into it, so a machine behind others is
// used in the same way as one next to this one.

// header is the first line of a stream.
type header struct {
	Route  []string `json:"route,omitempty"` // the machines still to pass, as each one calls the next
	Op     string   `json:"op"`              // "agent" or "terminal"
	Watch  bool     `json:"watch,omitempty"` // changes nothing; a machine on the way can add this but nobody can take it away
	Guest  bool     `json:"guest,omitempty"` // comes from a machine the user has joined, or from a phone; it stays on like Watch
	Show   *show    `json:"show,omitempty"`
	Origin string   `json:"origin,omitempty"` // who asks, for the record of the machine

	reached func() // called when the first machine has been reached, which does not mean the last one
	busy    func() // called when it takes long for a good reason, such as sending the program to a machine
}

// answer is the first line that comes back. What precedes it was written by something else, such as a login message.
type answer struct {
	Caio  string `json:"caio"` // "ready" or "error", and before that "wait" as long as somebody on the way is busy
	Error string `json:"error,omitempty"`
}

// way is a direct connection to another machine.
type way interface {
	open(header) (*stream, error)
}

// stream is an open connection to the machine at the end of a route.
type stream struct {
	io.Reader
	io.WriteCloser
	stop     func()       // ends it at once
	wait     func() error // tells why it has ended
	answered atomic.Bool
}

// openTimeout allows for machines on the way that receive the program for the first time.
const openTimeout = 2 * time.Minute

// begin sends the header and waits until the machine at the end is ready.
func (s *stream) begin(h header) error {
	raw, err := json.Marshal(h)
	if err != nil {
		return err
	}
	_, _ = s.Write(append(raw, '\n')) // if this fails, there is no answer either
	return s.ready(h.busy)
}

// ready waits for the first line of the other side.
func (s *stream) ready(busy func()) error {
	var late atomic.Bool
	timer := time.AfterFunc(openTimeout, func() { late.Store(true); s.stop() })
	defer timer.Stop()
	fail := func() error {
		if err := s.reason(); err != nil && !late.Load() {
			return err
		}
		return errors.New("the machine does not answer")
	}
	r := bufio.NewReaderSize(s.Reader, 64<<10)
	s.Reader = r
	for range 10000 {
		line, err := r.ReadSlice('\n')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return fail()
		}
		var a answer
		if json.Unmarshal(line, &a) != nil {
			continue
		}
		switch a.Caio {
		case "wait":
			timer.Reset(openTimeout)
			if busy != nil {
				busy()
			}
		case "ready":
			s.answered.Store(true)
			return nil
		case "error":
			s.answered.Store(true)
			s.stop()
			_ = s.wait() // or what has carried it stays behind as a zombie
			return errors.New(model.Line(a.Error, 200))
		}
	}
	return fail()
}

// reason tells why the stream has ended. What carries it normally ends by itself and then says more than after a kill.
func (s *stream) reason() error {
	t := time.AfterFunc(3*time.Second, s.stop)
	defer t.Stop()
	return s.wait()
}

func reply(w io.Writer, err error) {
	a := answer{Caio: "ready"}
	if err != nil {
		a = answer{Caio: "error", Error: err.Error()}
	}
	raw, _ := json.Marshal(a)
	_, _ = w.Write(append(raw, '\n'))
}

// Connecting is given as the problem of a machine while something is being done about it.
const Connecting = "connecting"

const (
	waitEvery = 10 * time.Second
	waitLimit = 20 * time.Minute // for a program of 15 MB on a slow line
)

// patient tells the other side to go on waiting from the first call of busy until done is called.
func patient(w io.Writer) (busy, done func()) {
	stop, ended := make(chan struct{}), make(chan struct{})
	var once, last sync.Once
	busy = func() {
		once.Do(func() {
			go func() {
				defer close(ended)
				t := time.NewTicker(waitEvery)
				defer t.Stop()
				for limit := time.After(waitLimit); ; {
					raw, _ := json.Marshal(answer{Caio: "wait"})
					if _, err := w.Write(append(raw, '\n')); err != nil {
						return
					}
					select {
					case <-stop:
						return
					case <-limit:
						return
					case <-t.C:
					}
				}
			}()
		})
	}
	return busy, func() {
		once.Do(func() { close(ended) }) // nobody has waited
		last.Do(func() { close(stop) })
		<-ended // what comes next must not be mixed with it
	}
}

// splice passes everything on between two connections until one of them ends.
func splice(a io.Reader, b io.WriteCloser, s *stream) {
	var once sync.Once
	done := make(chan struct{})
	finish := func() { once.Do(func() { close(done) }) }
	go func() { _, _ = io.Copy(s, a); finish() }()
	go func() { _, _ = io.Copy(b, s); finish() }()
	<-done
	_ = s.Close()
	s.stop()
	_ = b.Close()
	_ = s.wait()
}
