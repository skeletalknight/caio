package remote

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
)

// Node is this machine as others see it: its own sessions, and the machines that can be reached through it.
type Node struct {
	Host    *host.Host
	Program string
	Watch   bool // lets others look but change nothing
	Guests  bool // what comes in does so from guests, whose changes are recorded

	streams, terminals chan struct{} // what is in use, if that is limited

	mu         sync.Mutex
	ways       map[string]way
	neighbours []model.Neighbour
	readAt     time.Time
}

// nodeEvery is how often a node looks which machines are next to it.
const nodeEvery = 2 * time.Second

// Neighbours lists the machines next to this one: the configured ones, and the ones that have joined it.
func (n *Node) Neighbours() []model.Neighbour {
	n.mu.Lock()
	defer n.mu.Unlock()
	if time.Since(n.readAt) < nodeEvery {
		return n.neighbours
	}
	n.readAt = time.Now()
	machines := n.Host.Config.Machines
	if c, err := config.Load(); err == nil {
		machines = c.Machines
	}
	old := n.ways
	n.ways, n.neighbours = map[string]way{}, nil
	for _, name := range machines {
		if w, ok := old[name].(*SSH); ok {
			n.ways[name] = w
		} else {
			n.ways[name] = &SSH{Destination: name, Program: n.Program}
		}
		n.neighbours = append(n.neighbours, model.Neighbour{Name: name})
	}
	for _, l := range links() {
		if n.ways[l.name] != nil {
			l.name += "-" + l.id[:4] // two machines with one name; the user's own configuration has the older right to it
		}
		n.ways[l.name] = l
		n.neighbours = append(n.neighbours, model.Neighbour{Name: l.name, ID: l.id, Away: l.socket == ""})
	}
	return n.neighbours
}

// way finds the connection to a neighbour.
func (n *Node) way(name string) (way, error) {
	n.Neighbours()
	n.mu.Lock()
	defer n.mu.Unlock()
	if w := n.ways[name]; w != nil {
		return w, nil
	}
	return nil, fmt.Errorf("machine %s is not in the list", name)
}

// Snapshot describes this machine and what is next to it.
func (n *Node) Snapshot() model.Snapshot {
	s := n.Host.Snapshot()
	s.ID, s.Neighbours = host.ID(), n.Neighbours()
	return s
}

// poll reports the state of the machine every second.
func (n *Node) poll(stop <-chan struct{}, emit func(model.Snapshot)) {
	t := time.NewTicker(pollEvery)
	defer t.Stop()
	for {
		emit(n.Snapshot())
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

// Handle answers one stream.
func (n *Node) Handle(in io.Reader, out io.WriteCloser) error {
	defer out.Close()
	r := bufio.NewReaderSize(in, 64<<10)
	if c, ok := in.(net.Conn); ok { // whoever connects says at once what for
		_ = c.SetReadDeadline(time.Now().Add(20 * time.Second))
	}
	line, err := r.ReadSlice('\n')
	if err != nil {
		return err
	}
	if c, ok := in.(net.Conn); ok {
		_ = c.SetReadDeadline(time.Time{})
	}
	var h header
	if err := json.Unmarshal(line, &h); err != nil {
		return fmt.Errorf("read header: %w", err)
	}
	h.Watch, h.Guest = h.Watch || n.Watch, h.Guest || n.Guests
	if len(h.Route) > 0 {
		w, err := n.way(h.Route[0])
		if err == nil {
			h.Route = h.Route[1:]
			var s *stream
			busy, done := patient(out)
			h.busy = busy
			s, err = w.open(h)
			done()
			if err == nil {
				reply(out, nil)
				splice(r, out, s)
				return nil
			}
		}
		reply(out, err)
		return err
	}
	switch h.Op {
	case "agent":
		reply(out, nil)
		return n.serve(h, r, out)
	case "terminal":
		return n.terminal(h, r, out)
	}
	err = errors.New("unknown stream")
	reply(out, err)
	return err
}

// maxNeighbours of one machine are used, as each of them costs a process.
const maxNeighbours = 32

// goodName is what a machine may be called. Names come from other machines, and end up on the screen and in routes.
var goodName = regexp.MustCompile(`^[^\s/>\pC-][^\s/>\pC]{0,63}$`)

// trusted drops what a machine cannot rightly say about its neighbours.
func trusted(list []model.Neighbour) []model.Neighbour {
	return slices.DeleteFunc(slices.Clone(list[:min(len(list), maxNeighbours)]), func(v model.Neighbour) bool {
		return !goodName.MatchString(v.Name) || v.ID != "" && !host.ValidID(v.ID)
	})
}
