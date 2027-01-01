// Package web serves the page through which a phone uses this machine and the ones it knows.
//
// Whoever is signed in can use the sessions, which includes running commands. So a phone has to be paired with a code from
// the terminal. A computer without a public address is reached through a server, which only passes on what it cannot read;
// see door.go. A server can also provide the page for itself. It then listens only on this machine, for a web server in
// front, unless the settings say otherwise.
package web

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/remote"
)

type server struct {
	node    *remote.Node
	config  config.Web
	page    *page
	devices *devices
	push    *pusher
	lock    *lock
	callers callers
	started time.Time

	mu       sync.Mutex
	machines []remote.Machine
	state    map[string]*machineState
	ids      map[string]string     // of machines by name, also of those that have left the list
	infos    []machineInfo         // what the phones know now
	sessions map[string]session    // and this
	streams  map[chan event]string // open event streams, and the device each belongs to
	notices  *notices

	onceMu sync.Mutex
	once   map[string]*result // answers to requests that a phone may repeat
	order  []string
}

// Serve runs until the settings no longer ask for it.
func Serve(node *remote.Node, c config.Web) error {
	release, err := remote.Only(filepath.Join(dir(), "lock"))
	if err != nil {
		return err
	}
	defer release()
	_ = os.Remove(servingPath())
	ended := watch(node.Program, c)
	if c.Relay {
		return listen(c, passing(), ended)
	}
	s := &server{node: node, config: c, devices: loadDevices(), lock: newLock(c), started: time.Now(), state: map[string]*machineState{}, ids: map[string]string{}, sessions: map[string]session{}, streams: map[chan event]string{}, once: map[string]*result{}, callers: callers{phones: map[net.Conn]string{}}}
	if s.push, err = newPusher(c.Address()); err != nil {
		return err
	}
	if s.page, err = newPage(); err != nil {
		return err
	}
	s.notices = newNotices(s)
	go s.expel()
	begin := func() {
		node.Guests = true
		remote.NewFleet(node, "phone", s.setMachines, s.update)
	}
	if c.Through != "" {
		return s.behindDoor(begin, ended)
	}
	mux := http.NewServeMux()
	mux.Handle("GET "+passPath+"{name}", http.HandlerFunc(pass)) // this server may pass on what is for others, too
	mux.Handle("/", s.guard(s.handler()))
	begin()
	return listen(c, mux, ended)
}

// expel ends the open pages of devices that have been removed, perhaps from the command line.
func (s *server) expel() {
	for range time.Tick(time.Second) {
		s.callers.expel(s.devices.has)
		s.mu.Lock()
		for ch, id := range s.streams {
			if !s.devices.has(id) {
				delete(s.streams, ch)
				close(ch)
			}
		}
		s.mu.Unlock()
	}
}

// watch looks at the settings. The result is closed when there shall be no page any more.
func watch(program string, c config.Web) <-chan struct{} {
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		restart := remote.Updated(program)
		for range time.Tick(2 * time.Second) {
			now, err := config.Load()
			if err != nil {
				continue
			}
			if now.Web == nil {
				return
			}
			if *now.Web != c { // the simplest way to use the new settings is to start again
				remote.Restart(program)
			}
			restart()
		}
	}()
	return ended
}

// serving tells that this process uses these settings now. Only this tells that it is this page that answers, and not a
// program of somebody else.
func serving(c config.Web) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return config.WriteFile(servingPath(), raw)
}

// listen serves browsers that connect to this machine, or to a web server in front.
func listen(c config.Web, h http.Handler, ended <-chan struct{}) error {
	listener, err := net.Listen("tcp", cmp.Or(c.Listen, config.DefaultListen))
	if err != nil {
		return err
	}
	if err := serving(c); err != nil {
		return err
	}
	if c.Cert != "" {
		// Connections that are passed on begin as HTTP/1.1.
		listener = tls.NewListener(listener, &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}, GetCertificate: certificate(c.Cert, c.Key)})
	}
	web := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10, ErrorLog: log.New(quiet{}, "", log.LstdFlags)}
	go func() {
		<-ended
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = web.Shutdown(ctx)
	}()
	fmt.Println(time.Now().Format("01-02 15:04:05"), "listening on", listener.Addr())
	if err := web.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	paired := func(pattern string, f func(w http.ResponseWriter, r *http.Request, d Device)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			d, ok := s.device(r)
			if !ok {
				fail(w, http.StatusUnauthorized, errors.New("this device is not paired"))
				return
			}
			f(w, r, d)
		})
	}
	signed := func(pattern string, f func(w http.ResponseWriter, r *http.Request, d Device)) {
		paired(pattern, func(w http.ResponseWriter, r *http.Request, d Device) {
			if !s.lock.passes(d.ID, openSecret(r), false) {
				fail(w, http.StatusLocked, errors.New("locked"))
				return
			}
			f(w, r, d)
		})
	}
	if s.config.Through == "" {
		mux.Handle("GET /", s.page)
	} else {
		paired("GET /v/", func(w http.ResponseWriter, r *http.Request, _ Device) { s.page.ServeHTTP(w, r) })
		paired("GET /api/page", s.whole)
	}
	mux.HandleFunc("POST /api/pair", s.pair)
	paired("GET /api/lock", s.lockState)
	paired("POST /api/challenge", s.challenge)
	paired("POST /api/unlock", s.unlock)
	signed("POST /api/used", s.used)
	signed("GET /api/events", s.events)
	signed("GET /api/timeline", s.timeline)
	signed("GET /api/screen", s.screen)
	signed("GET /api/search", s.search)
	signed("GET /api/directories", s.directories)
	signed("GET /api/files", s.files)
	signed("GET /api/file", s.file)
	signed("POST /api/act", s.act)
	signed("POST /api/open", s.open)
	signed("POST /api/stop", s.stop)
	signed("POST "+speechPath, s.speech)
	signed("POST "+uploadPath, s.upload)
	signed("GET /api/settings", s.settings)
	signed("POST /api/push", s.subscribe)
	signed("POST /api/unpair", s.unpair)
	return mux
}
