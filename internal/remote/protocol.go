// Package remote lets the UI use a machine without caring whether it is this one, one behind SSH, or one behind several
// others.
//
// A remote machine runs "caio agent", which speaks JSON lines on stdin and stdout: it pushes changes of its session list
// and answers requests. Nothing listens on a network port, so access control is exactly that of the SSH account. A machine
// that cannot be reached, such as a laptop, can join another one instead; see Share.
package remote

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
)

// pollEvery is how often a machine looks at its live sessions.
const pollEvery = time.Second

type request struct {
	ID       int                   `json:"id"`
	Op       string                `json:"op"`
	Open     *host.OpenRequest     `json:"open,omitempty"`
	CLI      model.CLI             `json:"cli,omitempty"`
	SID      string                `json:"sid,omitempty"`
	Name     string                `json:"name,omitempty"`
	Host     string                `json:"host,omitempty"`
	View     string                `json:"view,omitempty"`
	Timeline *host.TimelineRequest `json:"timeline,omitempty"`
	Act      *host.Action          `json:"act,omitempty"`
	Leave    bool                  `json:"leave,omitempty"`
	Speech   *host.Speech          `json:"speech,omitempty"`
	Upload   *host.Upload          `json:"upload,omitempty"`
	File     *host.FileRequest     `json:"file,omitempty"`
	// English is the language of what the machine writes for the user.
	English bool `json:"english,omitempty"`
}

type message struct {
	// A reply.
	ID    int        `json:"id,omitempty"`
	Error string     `json:"error,omitempty"`
	Text  string     `json:"text,omitempty"`
	Dir   string     `json:"dir,omitempty"`
	Bare  bool       `json:"bare,omitempty"`
	List  []string   `json:"list,omitempty"`
	Hits  []host.Hit `json:"hits,omitempty"`

	Timeline *host.Timeline `json:"timeline,omitempty"`
	Screen   *host.Screen   `json:"screen,omitempty"`

	File  *host.FilePiece `json:"file,omitempty"`
	Files []model.File    `json:"files,omitempty"`
	// A change of the session list. Head is the snapshot without its sessions. Sending only what changed matters,
	// because a machine can have hundreds of recorded sessions and one busy session changes every second.
	Head   *model.Snapshot `json:"head,omitempty"`
	Set    []model.Session `json:"set,omitempty"`
	Delete []string        `json:"delete,omitempty"`
}

const (
	aliveEvery = 15 * time.Second
	aliveLimit = 60 * time.Second
)

// serve runs the agent side of the protocol until in is closed, or until a client that has promised to report every
// aliveEvery falls silent. A machine learns only after hours that the computer at the other end has changed its network.
func (n *Node) serve(h header, in io.Reader, out io.Writer) error {
	var mu sync.Mutex
	enc := json.NewEncoder(out)
	send := func(m message) {
		mu.Lock()
		defer mu.Unlock()
		_ = enc.Encode(m)
	}
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		sent := map[string]string{}
		headSent := ""
		n.poll(stop, func(s model.Snapshot) {
			m := message{}
			now := make(map[string]string, len(s.Sessions))
			for _, v := range s.Sessions {
				raw, _ := json.Marshal(v)
				key := v.Key()
				now[key] = string(raw)
				if sent[key] != now[key] {
					m.Set = append(m.Set, v)
				}
			}
			for key := range sent {
				if _, ok := now[key]; !ok {
					m.Delete = append(m.Delete, key)
				}
			}
			sent = now
			s.Sessions, s.Time = nil, time.Time{}
			s.Watch, s.Speech = h.Watch, s.Speech && !h.Watch
			raw, _ := json.Marshal(s)
			if len(m.Set) == 0 && len(m.Delete) == 0 && string(raw) == headSent {
				return
			}
			headSent = string(raw)
			m.Head = &s
			send(m)
		})
	}()
	requests, failed := make(chan request), make(chan error, 1)
	go func() {
		lines := bufio.NewScanner(in)
		lines.Buffer(nil, 4<<20)
		for lines.Scan() {
			var r request
			if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
				failed <- fmt.Errorf("read request: %w", err)
				return
			}
			requests <- r
		}
		failed <- lines.Err()
	}()
	var silent <-chan time.Time // never, until the client has promised to report
	for {
		select {
		case r := <-requests:
			if silent != nil || r.Op == "alive" {
				silent = time.After(aliveLimit)
			}
			if r.Op != "alive" {
				go func() { send(n.handle(h, r)) }()
			}
		case err := <-failed:
			return err
		case <-silent:
			return errors.New("the client is gone")
		}
	}
}

// what says in a few words what a request is about.
func (r request) what() string {
	switch {
	case r.Open != nil:
		return strings.TrimSpace(string(r.Open.CLI) + " " + r.Open.ID + " " + r.Open.Dir)
	case r.Act != nil:
		return r.Act.String()
	case r.Upload != nil:
		return r.Upload.Name
	case r.File != nil:
		return r.File.Path
	}
	return strings.TrimSpace(r.Host + " " + r.SID + " " + r.Name)
}

// harmless are the requests that change nothing.
var harmless = []string{"view", "search", "directories", "timeline", "screen"}

func (n *Node) handle(from header, r request) message {
	m, h := message{ID: r.ID}, n.Host
	var err error
	if from.Watch && !slices.Contains(harmless, r.Op) {
		m.Error = "this machine only lets you watch"
		return m
	}
	if from.Guest && !slices.Contains(harmless, r.Op) && (r.Upload == nil || r.Upload.At == 0) && (r.File == nil || r.File.At == 0 && r.File.Small == 0) {
		h.Note(from.Origin, r.Op, r.what())
	}
	switch r.Op {
	case "open":
		if r.Open == nil {
			err = fmt.Errorf("open needs a target")
			break
		}
		r.Open.Guest = from.Guest
		var o host.Opened
		o, err = h.Open(*r.Open)
		m.Text, m.Dir, m.Bare = o.Name, o.Dir, o.Bare
	case "stop":
		err = h.Stop(r.Name)
	case "console":
		m.Text, err = h.Console(r.Name, r.Leave)
	case "rename":
		err = h.Rename(r.CLI, r.SID, r.Host, r.Name)
	case "forget":
		err = h.Forget(r.CLI, r.SID)
	case "view":
		err = h.View(from.view(r.View), r.Name)
	case "directories":
		m.List = host.Directories(r.Name)
	case "search":
		m.Hits, err = h.Search(r.Name)
	case "handover":
		m.Text, err = h.Handover(r.CLI, r.SID, r.English)
	case "timeline":
		if r.Timeline == nil {
			err = errors.New("timeline needs a conversation")
			break
		}
		var t host.Timeline
		t, err = h.Timeline(*r.Timeline)
		if from.Watch { // it may not fetch them
			for i := range t.Entries {
				t.Entries[i].Files = nil
			}
		}
		m.Timeline = &t
	case "file":
		if r.File == nil {
			err = errors.New("file needs a path")
			break
		}
		var p host.FilePiece
		p, err = h.File(*r.File)
		m.File = &p
	case "files":
		m.Files, err = h.Files(r.CLI, r.SID)
	case "speech":
		if r.Speech == nil {
			err = errors.New("speech needs a sound")
			break
		}
		m.Text, err = h.Recognise(*r.Speech)
	case "upload":
		if r.Upload == nil {
			err = errors.New("upload needs a file")
			break
		}
		m.Text, err = h.Upload(*r.Upload)
	case "screen":
		var s host.Screen
		s, err = h.Screen(r.Name)
		m.Screen = &s
	case "act":
		if r.Act == nil {
			err = errors.New("act needs an action")
			break
		}
		var s host.Screen
		s, err = h.Act(*r.Act) // with an error, too, the screen tells more
		m.Screen = &s
	default:
		err = fmt.Errorf("unknown request %q", r.Op)
	}
	if err != nil {
		m.Error = err.Error()
	}
	return m
}
