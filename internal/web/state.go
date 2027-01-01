package web

import (
	"cmp"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

// What the phones know about the machines and their sessions, and how they learn what changes.

type machineState struct {
	snap     *model.Snapshot
	problem  string
	sessions map[string]session // as the phone knows them
}

// session is what the phone needs to know, with short names because there can be hundreds.
type session struct {
	Key     string    `json:"k"`
	Machine string    `json:"m"`
	CLI     model.CLI `json:"c"`
	ID      string    `json:"i,omitempty"`
	Title   string    `json:"t"`
	Dir     string    `json:"d,omitempty"`
	Project string    `json:"p,omitempty"` // the folder it is listed under, or model.Scratch
	Updated int64     `json:"u"`

	State  model.State `json:"s"`
	Reason string      `json:"r,omitempty"`
	Since  int64       `json:"n,omitempty"`
	Host   string      `json:"h,omitempty"`
	Opened int64       `json:"o,omitempty"`
	Unseen bool        `json:"e,omitempty"`
	Other  bool        `json:"x,omitempty"` // it runs in a terminal that caio has no hold of
	Lost   bool        `json:"l,omitempty"`
	Quiet  bool        `json:"q,omitempty"` // it is open, but has not been used for long
}

type machineInfo struct {
	Name    string      `json:"name"`
	ID      string      `json:"id,omitempty"`
	Label   string      `json:"label"`
	Online  bool        `json:"online"`
	Problem string      `json:"problem,omitempty"`
	Home    string      `json:"home,omitempty"`
	CLIs    []model.CLI `json:"clis"` // null as long as it is not known
	Speech  bool        `json:"speech,omitempty"`
	Watch   bool        `json:"watch,omitempty"`
}

// event is a change of what a phone shows.
type event struct {
	All      bool          `json:"all,omitempty"`     // forget everything before
	Version  string        `json:"version,omitempty"` // of the page: one with another version starts again
	Boot     string        `json:"boot,omitempty"`    // changes when the program starts again, which then forgets what it has done
	Machines []machineInfo `json:"machines,omitempty"`
	Set      []session     `json:"set,omitempty"`
	Delete   []string      `json:"delete,omitempty"`
	Locked   bool          `json:"locked,omitempty"` // the last one: the user has to unlock the page again
	Idle     int           `json:"idle,omitempty"`   // the seconds without use after which that happens
}

func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func short(s model.Session, home string) session {
	title := cmp.Or(s.Title, s.Prompt, s.From)
	return session{Key: s.Key(), Machine: s.Machine, CLI: s.CLI, ID: s.ID, Title: model.Line(title, 120), Dir: shortDir(s.Dir, home), Project: shortDir(cmp.Or(s.Project, s.Dir, model.Scratch), home), Updated: millis(s.Updated),
		State: s.State, Reason: s.Reason, Since: millis(s.Since), Host: s.Host, Opened: millis(s.Opened), Unseen: s.Unseen, Other: s.Elsewhere, Lost: s.Lost, Quiet: s.Open() && !s.Active(time.Now())}
}

func shortDir(dir, home string) string {
	if home != "" && (dir == home || strings.HasPrefix(dir, home+"/")) {
		return "~" + dir[len(home):]
	}
	return dir
}

// setMachines and update are called by the fleet, one at a time.
func (s *server) setMachines(list []remote.Machine) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.machines = list
	known := map[string]bool{}
	for _, m := range list {
		known[m.Name()] = true
		if s.state[m.Name()] == nil {
			s.state[m.Name()] = &machineState{}
		}
	}
	for name := range s.state {
		if !known[name] {
			delete(s.state, name)
		}
	}
	s.changed()
}

func (s *server) update(m remote.Machine, snap *model.Snapshot, problem string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.state[m.Name()]
	if st == nil {
		return
	}
	st.problem = problem
	if snap != nil {
		st.snap = snap
		if snap.ID != "" {
			s.ids[m.Name()] = snap.ID
		}
		st.sessions = make(map[string]session, len(snap.Sessions))
		for _, v := range snap.Sessions {
			w := short(v, snap.Home)
			st.sessions[w.Key] = w
		}
		s.notices.look(m.Name(), snap.Sessions)
	}
	s.changed()
}

// changed tells the phones what is different now. A machine that is offline is left out while there is another way to it.
func (s *server) changed() {
	var shown []remote.Machine
	labels := map[string]int{}
	for _, m := range s.machines {
		if m.Name() == remote.Present(m.Name(), s.machines, s.ids, func(name string) (time.Time, bool) {
			if st := s.state[name]; st != nil && st.snap != nil {
				return st.snap.Time, st.problem == ""
			}
			return time.Time{}, false
		}) {
			shown = append(shown, m)
			labels[remote.Label(m.Name())]++
		}
	}
	e, infos, sessions := event{}, []machineInfo{}, map[string]session{}
	for _, m := range shown {
		st := s.state[m.Name()]
		label := remote.Label(m.Name())
		if labels[label] > 1 {
			label = m.Name() // with the way to it
		}
		info := machineInfo{Name: m.Name(), ID: s.ids[m.Name()], Label: label, Online: st.snap != nil && st.problem == "", Problem: st.problem}
		if info.Label == "" {
			info.Label = remote.ShareName()
		}
		if st.snap != nil {
			info.Home, info.CLIs, info.Speech, info.Watch = st.snap.Home, st.snap.CLIs, st.snap.Speech, st.snap.Watch
		}
		infos = append(infos, info)
		for key, v := range st.sessions {
			sessions[key] = v
			if old, ok := s.sessions[key]; !ok || old != v {
				e.Set = append(e.Set, v)
			}
		}
	}
	for key := range s.sessions {
		if _, ok := sessions[key]; !ok {
			e.Delete = append(e.Delete, key)
		}
	}
	if !reflect.DeepEqual(infos, s.infos) {
		e.Machines = infos
	}
	s.infos, s.sessions = infos, sessions
	if e.Machines != nil || e.Set != nil || e.Delete != nil {
		s.publish(e)
	}
}

func (s *server) publish(e event) {
	for ch := range s.streams {
		select {
		case ch <- e:
		default: // this phone does not keep up; it gets everything when it connects again
			delete(s.streams, ch)
			close(ch)
		}
	}
}

// events keeps a phone up to date for as long as it is looking.
func (s *server) events(w http.ResponseWriter, r *http.Request, d Device) {
	control := http.NewResponseController(w)
	_ = control.SetReadDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx would hold it back
	var out io.Writer = w
	flush := func() { _ = control.Flush() }
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		z := gzip.NewWriter(w)
		defer z.Close()
		out, flush = z, func() { _ = z.Flush(); _ = control.Flush() }
	}
	ch := make(chan event, 32)
	s.mu.Lock()
	all := event{All: true, Version: s.page.version, Boot: s.boot(), Machines: s.infos, Idle: int(s.lock.idle.Seconds())}
	for _, v := range s.sessions {
		all.Set = append(all.Set, v)
	}
	s.streams[ch] = d.ID
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.streams, ch)
		s.mu.Unlock()
	}()
	open := openSecret(r)
	send := func(e event) bool {
		if !s.devices.has(d.ID) {
			return false
		}
		if e.Locked = !s.lock.passes(d.ID, open, false); e.Locked {
			e = event{Locked: true}
		}
		raw, err := json.Marshal(e)
		if err != nil {
			return false
		}
		_ = control.SetWriteDeadline(time.Now().Add(20 * time.Second))
		_, err = fmt.Fprintf(out, "data: %s\n\n", raw)
		flush()
		return err == nil && !e.Locked
	}
	if !send(all) {
		return
	}
	beat := time.NewTicker(10 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, ok := <-ch:
			if !ok || !send(e) {
				return
			}
		case <-beat.C: // the page notices from this that the connection is alive
			if !send(event{}) {
				return
			}
		}
	}
}

var errMachine = errors.New("this machine is not connected")

func (s *server) machine(name string) (remote.Machine, *model.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.machines {
		if st := s.state[m.Name()]; m.Name() == name && st != nil && st.snap != nil && st.problem == "" {
			return m, st.snap, nil
		}
	}
	return nil, nil, errMachine
}
