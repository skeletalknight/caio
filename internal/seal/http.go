package seal

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// Requests and their answers over one sealed connection, many at a time. Each message has a kind, the number of its request,
// and what belongs to it. The phone sends a request, perhaps with pieces of its content before it; the answer comes as a
// head, pieces, and an end. The other end is internal/web/door/channel.js.
const (
	kindRequest = 1 // from the phone: {"method", "path", "open"}, after its content
	kindContent = 2 // in both directions: a piece of the content
	kindPacked  = 3 // to the phone: the same, compressed
	kindHead    = 4 // to the phone: {"status", "headers"}
	kindEnd     = 5 // to the phone: everything has been sent
	kindBroken  = 6 // from the phone: the answer is not needed any more
)

const (
	head  = 1 + 4
	piece = MaxMessage - head
)

// Limits is what one phone may use at the same time.
type Limits struct {
	Content  int // bytes of the content of all requests that have not been answered
	Requests int
}

type request struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Open   string `json:"open,omitempty"`
}

// Serve hands the requests of the phone to a handler until the connection ends. Confirm comes first. The handler finds the connection with From.
func (c *Conn) Serve(h http.Handler, l Limits) error {
	defer c.Close()
	all, done := context.WithCancel(context.Background())
	defer done()
	var mu sync.Mutex
	content, running := map[uint32][]byte{}, map[uint32]context.CancelFunc{}
	size := 0
	for {
		message, err := c.Receive()
		if err != nil {
			return err
		}
		if len(message) < head {
			return errors.New("a message is too short")
		}
		kind, id, rest := message[0], binary.BigEndian.Uint32(message[1:]), message[head:]
		switch kind {
		case kindContent:
			mu.Lock()
			size += len(rest)
			over := size > l.Content || content[id] == nil && len(content) >= l.Requests
			if !over {
				content[id] = append(content[id], rest...)
			}
			mu.Unlock()
			if over {
				return errors.New("the phone sends too much")
			}
		case kindBroken:
			mu.Lock()
			if stop := running[id]; stop != nil {
				stop()
			}
			size -= len(content[id])
			delete(content, id)
			mu.Unlock()
		case kindRequest:
			var in request
			if err := json.Unmarshal(rest, &in); err != nil || !strings.HasPrefix(in.Path, "/") {
				return errors.New("this is no request")
			}
			ctx, stop := context.WithCancel(all)
			mu.Lock()
			body := content[id]
			delete(content, id)
			over := running[id] != nil || len(running) >= l.Requests
			if !over {
				running[id] = stop
			}
			mu.Unlock()
			if over {
				stop()
				return errors.New("the phone asks for too much")
			}
			go func() {
				defer func() {
					stop()
					mu.Lock()
					delete(running, id)
					size -= len(body)
					mu.Unlock()
				}()
				w := &writer{conn: c, id: id, ctx: ctx, header: http.Header{}}
				defer func() { // as in a web server, a mistake in one answer does not end the program
					if problem := recover(); problem != nil {
						fmt.Println("a request has failed:", problem)
						_ = c.Close()
					}
				}()
				r, err := http.NewRequestWithContext(context.WithValue(ctx, from{}, &Sender{Peer: c.Peer, Open: in.Open}), in.Method, "https://caio"+in.Path, bytes.NewReader(body))
				if err != nil {
					w.WriteHeader(http.StatusBadRequest)
				} else {
					r.RequestURI = in.Path
					h.ServeHTTP(w, r)
				}
				w.end()
			}()
		default:
			return errors.New("a message of an unknown kind")
		}
	}
}

type from struct{}

// Sender tells who has sent a request.
type Sender struct {
	Peer []byte // the public key of the phone
	Open string // what it has got when it was unlocked
}

// From returns the sender of a request that has come over a sealed connection, or nil.
func From(r *http.Request) *Sender {
	s, _ := r.Context().Value(from{}).(*Sender)
	return s
}

// writer sends an answer in pieces.
type writer struct {
	conn   *Conn
	id     uint32
	ctx    context.Context
	header http.Header
	status int
	told   bool // the head has been sent
	text   bool // and its content is worth compressing
	buffer []byte
	err    error
}

func (w *writer) Header() http.Header { return w.header }

func (w *writer) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *writer) send(kind byte, rest []byte) {
	if w.err != nil {
		return
	}
	if w.err = w.ctx.Err(); w.err == nil {
		var first [head]byte
		first[0] = kind
		binary.BigEndian.PutUint32(first[1:], w.id)
		w.err = w.conn.Send(first[:], rest)
	}
}

func (w *writer) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 && w.err == nil {
		part := p[:min(len(p), piece-len(w.buffer))]
		if p = p[len(part):]; w.buffer == nil {
			w.buffer = make([]byte, 0, min(piece, max(len(part), 4096)))
		}
		if w.buffer = append(w.buffer, part...); len(w.buffer) == piece {
			w.Flush()
		}
	}
	if w.err != nil {
		return 0, w.err
	}
	return n, nil
}

// Flush sends what there is.
func (w *writer) Flush() {
	if !w.told {
		w.told = true
		w.WriteHeader(http.StatusOK)
		headers := map[string]string{}
		for _, name := range []string{"Content-Type", "Content-Length", "Cache-Control"} {
			if v := w.header.Get(name); v != "" {
				headers[name] = v
			}
		}
		kind := w.header.Get("Content-Type")
		w.text = strings.HasPrefix(kind, "text/") || strings.Contains(kind, "json") || strings.Contains(kind, "javascript")
		raw, _ := json.Marshal(map[string]any{"status": w.status, "headers": headers})
		w.send(kindHead, raw)
	}
	if len(w.buffer) == 0 {
		return
	}
	if small := w.packed(); small != nil {
		w.send(kindPacked, small)
	} else {
		w.send(kindContent, w.buffer)
	}
	w.buffer = w.buffer[:0]
}

var packers = sync.Pool{New: func() any { z, _ := flate.NewWriter(io.Discard, flate.DefaultCompression); return z }}

// packed returns the buffer in a smaller form if there is one.
func (w *writer) packed() []byte {
	if !w.text || len(w.buffer) < 256 {
		return nil
	}
	var b bytes.Buffer
	z := packers.Get().(*flate.Writer)
	defer packers.Put(z)
	z.Reset(&b)
	_, _ = z.Write(w.buffer)
	_ = z.Close()
	if b.Len() >= len(w.buffer) {
		return nil
	}
	return b.Bytes()
}

func (w *writer) end() {
	w.Flush()
	w.send(kindEnd, nil)
}
