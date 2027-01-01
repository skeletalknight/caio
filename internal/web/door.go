package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/remote"
	"github.com/skeletalknight/caio/internal/seal"
	"github.com/skeletalknight/caio/internal/stay"
)

// How phones reach a computer that has no public address, without trusting what is in between:
//
//	phone ──https──> server ──ssh, begun by the computer──> computer
//	      └───────── sealed from end to end ─────────────┘
//
// The server passes on what it cannot read. The phone knows the public key of the computer from the code it has scanned, and
// the computer knows the one of the phone since then. Nor must the page come from that server, which could change it. So
// there is a small page at another place, in the directory door: it makes the connection, and gets everything else through
// it from the computer.

//go:embed door
var doorFiles embed.FS

func doorKey() (seal.Key, error) { return seal.LoadKey(filepath.Join(dir(), "door.key")) }

const (
	// maxPhones at the same time. Each page that is open has one connection, and sometimes an old one for a while.
	maxPhones = 64
	// maxStrangers are those that have not shown yet, or not at all, that they are paired. If there are more, the oldest goes:
	// a phone needs only a moment here, so nobody can keep it out by connecting and waiting.
	maxStrangers = 32
	strangerTime = time.Minute // enough to pair
)

// callers are the connections of phones.
type callers struct {
	mu        sync.Mutex
	strangers []net.Conn
	phones    map[net.Conn]string // and the device each belongs to
}

func (c *callers) arrive(raw net.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.strangers = append(c.strangers, raw); len(c.strangers) > maxStrangers {
		_ = c.strangers[0].Close()
		c.strangers = c.strangers[1:]
	}
}

// known moves a connection to the others that belong to a phone, if there is room.
func (c *callers) known(raw net.Conn, device string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.strangers = slices.DeleteFunc(c.strangers, func(o net.Conn) bool { return o == raw })
	if len(c.phones) >= maxPhones {
		return false
	}
	c.phones[raw] = device
	return true
}

func (c *callers) leave(raw net.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.strangers = slices.DeleteFunc(c.strangers, func(o net.Conn) bool { return o == raw })
	delete(c.phones, raw)
}

// expel ends the connections of phones that are not paired any more, with everything that is on its way.
func (c *callers) expel(paired func(device string) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for raw, device := range c.phones {
		if !paired(device) {
			_ = raw.Close()
		}
	}
}

// behindDoor serves phones that come through a server.
func (s *server) behindDoor(begin func(), ended <-chan struct{}) error {
	key, err := doorKey()
	if err != nil {
		return err
	}
	remote.ForgetDoor(s.config.Through)
	if err := serving(s.config); err != nil {
		return err
	}
	begin()
	go stay.Awake(ended)
	h := s.handler()
	remote.OpenDoor(s.config.Through, key.Name(), s.node.Program, s.node.Host.Version, ended, func(raw net.Conn) {
		defer raw.Close()
		s.callers.arrive(raw)
		defer s.callers.leave(raw)
		c, err := seal.Accept(raw, key)
		if err != nil || c.Confirm() != nil {
			return
		}
		if d, ok := s.devices.known(c.Peer); !ok {
			defer time.AfterFunc(strangerTime, func() { _ = raw.Close() }).Stop()
			_ = c.Serve(h, seal.Limits{Content: 4 << 10, Requests: 2})
		} else if s.callers.known(raw, d.ID) {
			_ = c.Serve(h, seal.Limits{Content: 8 << 20, Requests: 48})
		}
	})
	return nil
}

// whole is everything the page needs at first, in one answer.
func (s *server) whole(w http.ResponseWriter, _ *http.Request, _ Device) {
	files := map[string]string{}
	for _, name := range s.page.parts() {
		raw, err := fs.ReadFile(s.page.files, name)
		if err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
		files[name] = string(raw)
	}
	answer(w, map[string]any{"version": s.page.version, "files": files})
}

// parts are the scripts and styles of the page, without what draws PDFs, which comes when it is needed.
func (p *page) parts() []string {
	var names []string
	for _, kind := range []string{"*.js", "*.css"} {
		found, _ := fs.Glob(p.files, kind)
		names = append(names, found...)
	}
	return slices.DeleteFunc(names, func(n string) bool { return n == "sw.js" })
}

// passPath is where phones connect to a server that passes them on.
const passPath = "/to/"

// passed are the connections that are passed on now. Nobody can make one without knowing the name of a computer.
var passed = make(chan struct{}, 512)

const (
	pingEvery = 25 * time.Second
	pingLimit = 20 * time.Second
)

// pass connects a phone with a computer. All it sees are records that it cannot read.
func pass(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	w.Header().Set("Access-Control-Allow-Origin", "*") // the page comes from another place
	w.Header().Set("Cache-Control", "no-store")
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") { // the page wants to know what is missing
		answer(w, map[string]bool{"connected": remote.HasDoor(name)})
		return
	}
	select {
	case passed <- struct{}{}:
		defer func() { <-passed }()
	default:
		fail(w, http.StatusServiceUnavailable, errors.New("too many connections"))
		return
	}
	computer, err := remote.Knock(name)
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	defer computer.Close()
	// Any page may connect. Only one that has the key of a paired phone gets anything from the computer.
	phone, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer phone.CloseNow()
	phone.SetReadLimit(1 << 16)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go func() {
		defer stop()
		for {
			kind, record, err := phone.Read(ctx)
			if err != nil || kind != websocket.MessageBinary || len(record) > 1<<16-1 {
				return
			}
			if _, err := computer.Write(append(binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(record)), uint16(len(record))), record...)); err != nil {
				return
			}
		}
	}()
	go func() { // a phone that has gone does not say so
		defer stop()
		t := time.NewTicker(pingEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			limited, done := context.WithTimeout(ctx, pingLimit)
			err := phone.Ping(limited)
			done()
			if err != nil {
				return
			}
		}
	}()
	go func() { <-ctx.Done(); _ = computer.Close() }()
	buffer := make([]byte, 1<<16)
	for {
		if _, err := io.ReadFull(computer, buffer[:2]); err != nil {
			break
		}
		record := buffer[:binary.BigEndian.Uint16(buffer[:2])]
		if _, err := io.ReadFull(computer, record); err != nil {
			break
		}
		if err := phone.Write(ctx, websocket.MessageBinary, record); err != nil {
			break
		}
	}
	_ = phone.Close(websocket.StatusNormalClosure, "")
}

// passing is all that a server does that is only there to pass phones on. It also has the small page, for those who would
// rather trust the server than load it from elsewhere.
func passing() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+passPath+"{name}", pass)
	files, err := doorPage()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		raw, ok := files[name]
		if err != nil || !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(raw))
	})
	return mux
}

// doorPage returns the files of the small page by name.
func doorPage() (map[string][]byte, error) {
	files, sum := map[string][]byte{}, sha256.New()
	for _, name := range []string{"index.html", "door.css", "door.js", "channel.js", "noise.js", "manifest.webmanifest", "sw.js"} {
		raw, err := fs.ReadFile(doorFiles, path.Join("door", name))
		if err != nil {
			return nil, err
		}
		files[name] = raw
	}
	for _, name := range []string{"icon-180.png", "icon-192.png", "icon-512.png"} {
		raw, err := fs.ReadFile(app, path.Join("app", name))
		if err != nil {
			return nil, err
		}
		files[name] = raw
	}
	shows, err := fs.ReadFile(app, "app/sw.js")
	if err != nil {
		return nil, err
	}
	files["sw.js"] = append(append(shows, '\n'), files["sw.js"]...)
	names := slices.Sorted(maps.Keys(files))
	for _, name := range names {
		one := sha256.Sum256(files[name])
		sum.Write([]byte(name))
		sum.Write(one[:])
	}
	// The browser looks whether this file has changed, and then fetches the others anew. It is the only one that a browser
	// always gets from the public place, so it says what the others have to be.
	sums := map[string]string{}
	for _, name := range names {
		if one := sha256.Sum256(files[name]); name != "sw.js" {
			sums[name] = hex.EncodeToString(one[:])
		}
	}
	list, err := json.Marshal(sums)
	if err != nil {
		return nil, err
	}
	files["sw.js"] = []byte(strings.NewReplacer("'VERSION'", "'"+hex.EncodeToString(sum.Sum(nil))[:12]+"'", "{ FILES: '' }", string(list)).Replace(string(files["sw.js"])))
	return files, nil
}

// WriteDoor writes the small page into a directory, from where any web server can provide it.
func WriteDoor(to string) error {
	files, err := doorPage()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	for name, raw := range files {
		if err := os.WriteFile(filepath.Join(to, name), raw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// doorAddress is where a phone connects to reach the computer with this key. door.js makes it up in the same way.
func doorAddress(c config.Web, key seal.Key) string {
	return "wss://" + strings.TrimPrefix(c.URL, "https://") + passPath + key.Name()
}

// TryDoor does what a phone does first: it goes to the public address of the server and through it to this computer.
func TryDoor(c config.Web) error {
	key, err := doorKey()
	if err != nil {
		return err
	}
	ctx, done := context.WithTimeout(context.Background(), 15*time.Second)
	defer done()
	ws, _, err := websocket.Dial(ctx, doorAddress(c, key), nil)
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	own, err := seal.NewKey()
	if err != nil {
		return err
	}
	here, there := net.Pipe()
	defer here.Close()
	go func() {
		answered := false
		defer func() {
			if !answered { // Call goes on using a connection that has brought the answer
				_ = there.Close()
			}
		}()
		var size [2]byte
		if _, err := io.ReadFull(there, size[:]); err != nil {
			return
		}
		record := make([]byte, binary.BigEndian.Uint16(size[:]))
		if _, err := io.ReadFull(there, record); err != nil || ws.Write(ctx, websocket.MessageBinary, record) != nil {
			return
		}
		if _, record, err := ws.Read(ctx); err == nil {
			_, err = there.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(record))), record...))
			answered = err == nil
		}
	}()
	if _, err = seal.Call(here, own, key.Public()); err != nil {
		return fmt.Errorf("%s does not lead to this computer", c.URL)
	}
	return nil
}
