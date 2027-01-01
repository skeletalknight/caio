package web

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

// The requests of the page, once the phone is paired and unlocked.

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, errors.New("bad request"))
		return false
	}
	return true
}

func problem(code int, err error) (int, any) { return code, map[string]string{"error": err.Error()} }

func compressed(w http.ResponseWriter, r *http.Request, v any) {
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		answer(w, v)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Encoding", "gzip")
	z := gzip.NewWriter(w)
	defer z.Close()
	_ = json.NewEncoder(z).Encode(v)
}

func (s *server) timeline(w http.ResponseWriter, r *http.Request, _ Device) {
	q := r.URL.Query()
	m, _, err := s.machine(q.Get("m"))
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	t, err := m.Timeline(host.TimelineRequest{CLI: model.CLI(q.Get("cli")), ID: q.Get("id"), Before: q.Get("before"), After: q.Get("after")})
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	compressed(w, r, t)
}

func (s *server) screen(w http.ResponseWriter, r *http.Request, _ Device) {
	q := r.URL.Query()
	m, _, err := s.machine(q.Get("m"))
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	v, err := m.Screen(q.Get("host"))
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	if q.Get("text") == "" {
		v.Text = ""
	}
	compressed(w, r, v)
}

func (s *server) act(w http.ResponseWriter, r *http.Request, d Device) {
	var in struct {
		Machine string      `json:"m"`
		Once    string      `json:"once"`
		Action  host.Action `json:"action"`
	}
	if !read(w, r, &in) {
		return
	}
	s.onlyOnce(w, in.Once, func() (int, any) {
		m, _, err := s.machine(in.Machine)
		if err != nil {
			return problem(http.StatusBadGateway, err)
		}
		s.note(d, m, "act", in.Action.String())
		v, err := m.Act(in.Action)
		v.Text = ""
		if err != nil {
			return http.StatusConflict, map[string]any{"error": err.Error(), "screen": v}
		}
		return http.StatusOK, map[string]any{"screen": v}
	})
}

// note records what a phone does on this machine. Other machines keep a record of their own.
func (s *server) note(d Device, m remote.Machine, what, about string) {
	if m.Name() == "" {
		s.node.Host.Note("phone "+d.Name, what, about)
	}
}

func (s *server) open(w http.ResponseWriter, r *http.Request, d Device) {
	var in struct {
		Machine string    `json:"m"`
		Once    string    `json:"once"`
		CLI     model.CLI `json:"cli"`
		ID      string    `json:"id"`
		Dir     string    `json:"dir"`
	}
	if !read(w, r, &in) {
		return
	}
	s.onlyOnce(w, in.Once, func() (int, any) {
		m, snap, err := s.machine(in.Machine)
		if err != nil {
			return problem(http.StatusBadGateway, err)
		}
		if in.ID == "" && in.Dir == "" { // a conversation that has no id yet cannot be continued, and nobody wants a new one
			return problem(http.StatusConflict, errors.New("this conversation is gone"))
		}
		o := host.OpenRequest{CLI: in.CLI, ID: in.ID, Dir: in.Dir, Show: true}
		if in.ID != "" { // only what is in the list, and where it belongs
			i := slices.IndexFunc(snap.Sessions, func(v model.Session) bool { return v.CLI == in.CLI && v.ID == in.ID })
			if i < 0 {
				return problem(http.StatusConflict, errors.New("this conversation is gone"))
			}
			o.Dir, o.Job = snap.Sessions[i].Dir, snap.Sessions[i].Job
		}
		s.note(d, m, "open", string(o.CLI)+" "+o.ID+" "+o.Dir)
		opened, err := m.Open(o)
		if err != nil {
			return problem(http.StatusConflict, err)
		}
		return http.StatusOK, map[string]string{"host": opened.Name, "dir": opened.Dir}
	})
}

func (s *server) stop(w http.ResponseWriter, r *http.Request, d Device) {
	var in struct {
		Machine string `json:"m"`
		Host    string `json:"host"`
	}
	if !read(w, r, &in) {
		return
	}
	m, _, err := s.machine(in.Machine)
	if err == nil {
		s.note(d, m, "stop", in.Host)
		err = m.Stop(in.Host)
	}
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	answer(w, map[string]string{})
}

// Requests to these are larger than others.
const (
	speechPath = "/api/speech"
	uploadPath = "/api/upload"
)

// upload passes a piece of a file on to the machine of a session.
func (s *server) upload(w http.ResponseWriter, r *http.Request, d Device) {
	var in struct {
		Machine string `json:"m"`
		host.Upload
	}
	if !read(w, r, &in) {
		return
	}
	m, _, err := s.machine(in.Machine)
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	if in.At == 0 {
		s.note(d, m, "upload", in.Name)
	}
	path, err := m.Upload(in.Upload)
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	answer(w, map[string]string{"path": path})
}

// files lists what a conversation is about.
func (s *server) files(w http.ResponseWriter, r *http.Request, _ Device) {
	q := r.URL.Query()
	m, _, err := s.machine(q.Get("m"))
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	list, err := m.Files(model.CLI(q.Get("cli")), q.Get("id"))
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	compressed(w, r, append([]model.File{}, list...))
}

// file passes a file of a conversation on. Its machine has signed the path, so nothing else can be fetched.
func (s *server) file(w http.ResponseWriter, r *http.Request, d Device) {
	q := r.URL.Query()
	m, _, err := s.machine(q.Get("m"))
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	small, _ := strconv.Atoi(q.Get("small"))
	want := host.FileRequest{Path: q.Get("path"), Key: q.Get("key"), Small: small}
	p, err := m.File(want)
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	if small == 0 {
		s.note(d, m, "file", want.Path)
	}
	h := w.Header()
	h.Set("Content-Type", fileType(p.Type))
	h.Set("Content-Length", strconv.FormatInt(p.Size, 10))
	h.Set("Cache-Control", "no-store") // the page can be locked, and a browser keeps what it may
	// Should a browser open it by itself, nothing in it runs or belongs to this page.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(want.Path)}))
	for {
		if _, err := w.Write(p.Data); err != nil {
			return
		}
		want.At += int64(len(p.Data))
		if want.At >= p.Size || len(p.Data) == 0 || !s.devices.has(d.ID) || !s.lock.passes(d.ID, openSecret(r), false) {
			return // if something is missing, the browser sees it from the length
		}
		size := p.Size
		if p, err = m.File(want); err != nil || p.Size != size { // it has been changed meanwhile
			return
		}
	}
}

// fileType does not rely on other machines to name only types a browser does not run.
func fileType(t string) string {
	for _, known := range []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/avif", "image/heic", "image/bmp", "application/pdf", "text/plain; charset=utf-8"} {
		if t == known {
			return t
		}
	}
	return "application/octet-stream"
}

// speech turns what has been said to a phone into text, on a machine of the user and nowhere else.
func (s *server) speech(w http.ResponseWriter, r *http.Request, d Device) {
	var in struct {
		Machine string `json:"m"`
		host.Speech
	}
	if !read(w, r, &in) {
		return
	}
	m, _, err := s.machine(in.Machine)
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	s.note(d, m, "speech", fmt.Sprint(len(in.Audio), " bytes"))
	text, err := m.Recognise(in.Speech)
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	answer(w, map[string]string{"text": text})
}

func (s *server) directories(w http.ResponseWriter, r *http.Request, _ Device) {
	q := r.URL.Query()
	m, _, err := s.machine(q.Get("m"))
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	list, err := m.Directories(q.Get("q"))
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	answer(w, append([]string{}, list...))
}

// search looks into the messages of all conversations on all machines.
func (s *server) search(w http.ResponseWriter, r *http.Request, _ Device) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(query)) < 2 || len(query) > 200 {
		answer(w, []string{})
		return
	}
	s.mu.Lock()
	machines := slices.Clone(s.machines)
	s.mu.Unlock()
	type hit struct {
		Machine string    `json:"m"`
		CLI     model.CLI `json:"c"`
		ID      string    `json:"i"`
		Text    string    `json:"text"`
	}
	hits := []hit{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, m := range machines {
		if _, _, err := s.machine(m.Name()); err != nil {
			continue
		}
		wg.Go(func() {
			found, _ := m.Search(query)
			mu.Lock()
			defer mu.Unlock()
			for _, h := range found {
				hits = append(hits, hit{m.Name(), h.CLI, h.ID, h.Text})
			}
		})
	}
	wg.Wait()
	compressed(w, r, hits)
}

func (s *server) settings(w http.ResponseWriter, _ *http.Request, d Device) {
	type device struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Added int64  `json:"added"`
		Seen  int64  `json:"seen"`
		Own   bool   `json:"own,omitempty"`
		Push  bool   `json:"push,omitempty"`
	}
	list := []device{}
	for _, v := range s.devices.all() {
		list = append(list, device{v.ID, v.Name, millis(v.Added), millis(v.Seen), v.ID == d.ID, v.Push != nil})
	}
	answer(w, map[string]any{"devices": list, "key": s.push.public, "version": s.node.Host.Version})
}

func (s *server) subscribe(w http.ResponseWriter, r *http.Request, d Device) {
	var in struct {
		Subscription *subscription `json:"subscription"`
		Test         bool          `json:"test"`
		English      bool          `json:"english"`
	}
	if !read(w, r, &in) {
		return
	}
	if in.Test {
		if d.Push == nil {
			fail(w, http.StatusConflict, errors.New("this device has not allowed notifications"))
			return
		}
		if err := s.notices.deliver(d, notice{Title: "caio", Body: [2]string{"✓", "✓"}}); err != nil {
			fail(w, http.StatusBadGateway, err)
			return
		}
		answer(w, map[string]string{})
		return
	}
	if in.Subscription != nil {
		if err := in.Subscription.check(); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
	}
	if err := s.devices.change(d.ID, func(v *Device) error { v.Push, v.English = in.Subscription, in.English; return nil }); err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	answer(w, map[string]string{})
}
