package remote

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
)

// maxHops ends the search for machines behind machines.
const maxHops = 4

// maxBehind machines are used behind one next to this one, as each of them costs a process.
const maxBehind = 40

// Fleet finds and watches all machines: this one, the ones next to it, the ones next to those, and so on. A machine that
// can be reached on several ways appears once, on the shortest that works.
type Fleet struct {
	node   *Node
	origin string
	watcher

	mu      sync.Mutex
	members map[string]*member
	ids     map[string]string // the last known ids, by name
	stopped bool
}

// watcher is told about changes, one at a time. It must not call the fleet from there.
type watcher struct {
	// Machines gets the list whenever it changes: this machine first, the others in the order of the settings.
	Machines func([]Machine)
	// Update gets what Machine.Watch reports.
	Update func(m Machine, snap *model.Snapshot, problem string)
}

type member struct {
	machine Machine
	hops    int
	order   int // among the neighbours of the machine before it
	online  bool
	id      string // what the machine before it says
	away    bool   // and this, too
	next    []model.Neighbour
	stop    chan struct{}
}

// separator stands between the machines of a way in a name, as in "server>laptop". A name of its own cannot contain it.
const separator = ">"

// Label is the part of a name that says which machine it is, without the way to it.
func Label(name string) string { return name[strings.LastIndex(name, separator)+1:] }

// NewFleet starts watching. origin says to other machines who asks.
func NewFleet(n *Node, origin string, machines func([]Machine), update func(Machine, *model.Snapshot, string)) *Fleet {
	f := &Fleet{node: n, origin: origin, watcher: watcher{machines, update}, members: map[string]*member{}, ids: map[string]string{}}
	f.mu.Lock()
	defer f.mu.Unlock()
	local := &member{machine: Local{Host: n.Host, Node: n}, next: n.Neighbours()}
	f.members[""] = local
	f.announce()
	f.arrange() // the neighbours are known without waiting for the first snapshot
	f.watch(local)
	return f
}

// Stop ends all connections.
func (f *Fleet) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = true
	for _, m := range f.members {
		close(m.stop)
	}
	f.members = nil
}

func (f *Fleet) sorted() []*member {
	var list []*member
	for _, m := range f.members {
		list = append(list, m)
	}
	slices.SortFunc(list, func(a, b *member) int {
		return cmp.Or(cmp.Compare(a.hops, b.hops), cmp.Compare(a.order, b.order), cmp.Compare(a.machine.Name(), b.machine.Name()))
	})
	return list
}

func (f *Fleet) watch(m *member) {
	m.stop = make(chan struct{})
	stop := m.stop
	go m.machine.Watch(stop, func(snap *model.Snapshot, problem string) {
		f.mu.Lock()
		defer f.mu.Unlock()
		name := m.machine.Name()
		if f.stopped || f.members[name] != m || m.stop != stop {
			return
		}
		if m.online = snap != nil; m.online {
			m.next = snap.Neighbours
			if snap.ID != "" {
				f.ids[name] = snap.ID
			}
		}
		// First the news and then the list, or a machine that is reached better now would seem to be gone for a moment.
		if id := f.ids[name]; m.hops == 0 || id == "" || !f.better(name, m, id) {
			f.Update(m.machine, snap, problem)
		}
		f.arrange()
	})
}

// arrange starts watching machines that are new, and stops watching those that have left or are reached better otherwise.
func (f *Fleet) arrange() {
	type candidate struct {
		*member
		id string
	}
	wanted := map[string]candidate{}
	behind := map[string]int{} // by the first machine on the way
	for _, before := range f.sorted() {
		if before.hops >= maxHops {
			continue
		}
		for i, v := range before.next {
			name, route, by := v.Name, []string(nil), way(nil)
			if before.hops > 0 {
				far := before.machine.(*Far)
				name, route, by = far.name+separator+v.Name, append(slices.Clone(far.route), v.Name), far.way
				first, _, _ := strings.Cut(name, separator)
				if behind[first]++; behind[first] > maxBehind {
					continue
				}
			} else if by, _ = f.node.way(v.Name); by == nil {
				continue
			}
			m := f.members[name]
			if m != nil && m.id != v.ID { // another machine has this name now
				m = nil
				delete(f.ids, name)
			}
			if m == nil {
				m = &member{id: v.ID, machine: &Far{name: name, way: by, route: route, program: f.node.Program, origin: f.origin, guest: f.node.Guests}, hops: before.hops + 1}
			}
			m.order = i
			if v.ID != "" {
				f.ids[name] = v.ID
			}
			if m.stop != nil && m.away && !v.Away && !m.online { // it is back, so there is no need to wait for the next attempt
				close(m.stop)
				f.watch(m)
			}
			m.away = v.Away
			wanted[name] = candidate{m, f.ids[name]}
		}
	}
	for name, c := range wanted {
		if c.id != "" && f.better(name, c.member, c.id) {
			delete(wanted, name)
		}
	}
	changed := false
	for name, m := range f.members {
		if wanted[name].member != m && m.hops > 0 {
			close(m.stop)
			delete(f.members, name)
			changed = true
		}
	}
	for name, c := range wanted {
		if f.members[name] == nil {
			f.members[name] = c.member
			f.watch(c.member)
			changed = true
		}
	}
	if changed {
		f.announce()
	}
}

func (f *Fleet) announce() {
	var list []Machine
	for _, m := range f.sorted() {
		list = append(list, m.machine)
	}
	f.Machines(list)
}

// better reports whether the machine with this id is also connected on a shorter way.
func (f *Fleet) better(name string, m *member, id string) bool {
	if id == host.ID() {
		return true
	}
	_, direct := Direct(m.machine)
	for other, o := range f.members {
		if other == name || f.ids[other] != id || !o.online {
			continue
		}
		// An id is only what a machine says about itself. It must not displace one that is in the user's own settings.
		if _, too := Direct(o.machine); direct && !too {
			continue
		}
		if o.hops < m.hops || o.hops == m.hops && (!m.online || o.order < m.order || o.order == m.order && other < name) {
			return true
		}
	}
	return false
}

// Present is the name under which a machine can be used now: its own as long as it is online, or that of another way to it,
// or if there is none, that of the way it was seen last. ids are the last known ones by name.
func Present(name string, list []Machine, ids map[string]string, state func(name string) (seen time.Time, online bool)) string {
	if _, online := state(name); online || ids[name] == "" {
		return name
	}
	best, last := name, time.Time{}
	for _, m := range list {
		if ids[m.Name()] != ids[name] {
			continue
		}
		seen, online := state(m.Name())
		if online {
			return m.Name()
		}
		if seen.After(last) {
			best, last = m.Name(), seen
		}
	}
	return best
}

// Direct returns the SSH destination of a machine, if there is no other machine on the way.
func Direct(m Machine) (string, bool) {
	if f, ok := m.(*Far); ok && len(f.route) == 0 {
		if s, ok := f.way.(*SSH); ok {
			return s.Destination, true
		}
	}
	return "", false
}

// NewNode describes this machine.
func NewNode(h *host.Host, program string) *Node { return &Node{Host: h, Program: program} }
