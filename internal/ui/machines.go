package ui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

// The machines the list knows, and under which name each can be reached at the moment.

func (m *sidebar) machine(name string) remote.Machine {
	for _, v := range m.machines {
		if v.Name() == name {
			return v
		}
	}
	return remote.Gone(name) // what was meant for it must not happen on another one
}

// present is the name under which a machine can be used now. It changes when a connection breaks and there is another way.
func (m *sidebar) present(name string) string {
	return remote.Present(name, m.machines, m.ids, func(name string) (time.Time, bool) {
		st := m.at(name)
		if st.snap == nil {
			return time.Time{}, false
		}
		return st.snap.Time, st.problem == ""
	})
}

// presentKey does the same for the key of a session.
func (m *sidebar) presentKey(key string) string {
	if machine, rest, ok := strings.Cut(key, "/"); ok {
		return m.present(machine) + "/" + rest
	}
	return key
}

// follow keeps to the machines the user has to do with when they are reached on another way.
func (m *sidebar) follow() {
	for _, key := range []*string{&m.shown, &m.last, &m.lost, &m.selected, &m.arriving, &m.closed, &m.over, &m.beside} {
		*key = m.presentKey(*key)
	}
	for _, name := range []*string{&m.shownMachine, &m.form.machine, &m.target.Machine, &m.was.Machine} {
		*name = m.present(*name)
	}
}

// label is what the window calls a machine: its own name, and the way to it only if another one has the same name.
func (m *sidebar) label(name string) string {
	short := remote.Label(name)
	for _, v := range m.machines {
		if other := v.Name(); other != name && remote.Label(other) == short && m.present(other) == other && (m.ids[other] == "" || m.ids[other] != m.ids[name]) {
			return name
		}
	}
	return short
}

// asleep tells whether a machine that has joined another one is merely not there, which is no fault.
func (m *sidebar) asleep(name string) bool {
	before := ""
	if i := strings.LastIndex(name, ">"); i >= 0 {
		before = name[:i]
	}
	snap := m.at(before).snap
	return snap != nil && slices.ContainsFunc(snap.Neighbours, func(v model.Neighbour) bool { return v.Away && v.Name == remote.Label(name) })
}

// at is what is known about a machine, which may have left the list.
func (m *sidebar) at(name string) machineState {
	if st := m.state[name]; st != nil {
		return *st
	}
	return machineState{problem: "is not in the list"}
}

// setMachines takes over the machines there are now and forgets the others.
func (m *sidebar) setMachines(list []remote.Machine) {
	m.machines = list
	known := map[string]bool{}
	for _, v := range list {
		known[v.Name()] = true
		if m.state[v.Name()] == nil {
			m.state[v.Name()], m.viewers[v.Name()] = &machineState{}, &viewer{}
		}
	}
	for name := range m.state {
		if !known[name] {
			delete(m.state, name)
			delete(m.viewers, name)
		}
	}
	m.follow()
}

func (m *sidebar) updated(msg updateMsg) tea.Cmd {
	st := m.state[msg.machine]
	if st == nil {
		return nil
	}
	var cmds []tea.Cmd
	if msg.snap == nil {
		st.problem = msg.problem
		if st.snap != nil {
			for i := range st.snap.Sessions {
				if s := &st.snap.Sessions[i]; s.State == model.Working {
					s.State, s.Reason = model.Unknown, ""
				}
			}
		}
	} else {
		// Ring once when a session starts to wait, unless the user is looking at it.
		if st.snap != nil {
			old := map[string]model.State{}
			for _, s := range st.snap.Sessions {
				old[s.Key()] = s.State
			}
			for _, s := range msg.snap.Sessions {
				was, known := old[s.Key()]
				if s.Open() && s.State == model.Waiting && known && was != model.Waiting && !(s.Key() == m.shown && m.win.viewActive) {
					cmds = append(cmds, tea.Raw("\a"))
				}
			}
		}
		st.snap, st.problem = msg.snap, ""
		if msg.snap.ID != "" {
			m.ids[msg.machine] = msg.snap.ID
		}
	}
	m.follow()
	if s, ok := m.find(m.lost); ok && msg.snap != nil && s.Machine == msg.machine && s.Open() {
		// The machine is back, for example after this computer has slept. Continue where the user was.
		m.lost = ""
		if m.preview.on { // it waits until the user has finished reading
			m.preview.back = s.Key()
		} else if !m.attached {
			cmds = append(cmds, m.display(s))
		}
	} else if m.lost != "" && msg.snap != nil && msg.machine == m.shownMachine {
		m.lost = ""
		if !m.attached && !m.preview.on {
			m.welcome(endedText(), true) // it did not survive
		}
	}
	if m.mode == creating && m.form.home == "" && m.form.machine == msg.machine && msg.snap != nil { // the form was quicker
		first := ""
		if len(m.form.recent) > 0 {
			first = m.form.recent[0]
		}
		m.knowMachine(first)
	}
	m.followPane(msg)
	m.refresh()
	m.status()
	return tea.Batch(cmds...)
}

func (m *sidebar) home(machine string) string {
	if snap := m.at(machine).snap; snap != nil {
		return snap.Home
	}
	return ""
}

// paneID is the part of a target that stays when the user renames the tmux session or moves the pane.
func paneID(target string) string { return target[strings.LastIndex(target, ".")+1:] }

// followPane notices that a pane of the user's own tmux shows another conversation now, for example after /clear.
func (m *sidebar) followPane(msg updateMsg) {
	if !m.attached || m.switchable || msg.snap == nil || msg.machine != m.shownMachine {
		return
	}
	if s, ok := m.find(m.shown); ok && paneID(s.Pane) == m.pane {
		return
	}
	for _, s := range m.sessions() {
		if s.Machine == msg.machine && paneID(s.Pane) == m.pane {
			if m.selected == m.shown {
				m.selected = s.Key()
			}
			m.shown, m.last = s.Key(), s.Key()
			return
		}
	}
}
