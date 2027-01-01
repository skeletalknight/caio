package web

import (
	"cmp"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/seal"
)

// Who may use the page: requests come from the page itself, and from a phone that has been paired.

// The cookie of a device. Over https it has the name that no other site under the same domain can set.
const (
	cookieName = "caio"
	safeCookie = "__Host-caio"
)

// guard turns away what does not come from the page itself.
func (s *server) guard(next http.Handler) http.Handler {
	own := ""
	if u, err := url.Parse(s.config.URL); err == nil {
		own = strings.TrimSuffix(strings.ToLower(u.Host), ":443") // the way browsers write it
	}
	refuse := func(w http.ResponseWriter, code int, text string) { fail(w, code, errors.New(text)) }
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; connect-src 'self'; manifest-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		// Another site can make a browser send requests here under a name of its own.
		name, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			name = r.Host
		}
		if !strings.EqualFold(r.Host, own) && name != "localhost" && net.ParseIP(strings.Trim(name, "[]")) == nil {
			refuse(w, http.StatusMisdirectedRequest, "unknown host name, set it with caio phone --url")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			// A web server in front can pass on a host name of its own, but browsers always tell the truth about the origin.
			origin, err := url.Parse(r.Header.Get("Origin"))
			if err != nil || origin.Host == "" || origin.Host != r.Host && origin.Host != own || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				refuse(w, http.StatusForbidden, "the request does not come from this page, check the address in caio phone --url")
				return
			}
			limit := int64(256 << 10)
			if r.URL.Path == speechPath || r.URL.Path == uploadPath {
				limit = 1 << 20                                                                    // about as much as web servers in front let through
				_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(2 * time.Minute)) // phones can be slow
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

// secure tells whether the browser has come over https, be it to a web server in front.
func (s *server) secure(r *http.Request) bool {
	return r.TLS != nil || strings.HasPrefix(r.Header.Get("Origin"), "https://")
}

// device finds out which phone a request comes from.
func (s *server) device(r *http.Request) (Device, bool) {
	if from := seal.From(r); from != nil {
		return s.devices.known(from.Peer)
	}
	token := ""
	for _, name := range []string{cookieName, safeCookie} {
		if c, err := r.Cookie(name); err == nil {
			token = c.Value
		}
	}
	return s.devices.find(token)
}

func (s *server) pair(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code, Name string
		passkey
	}
	if !read(w, r, &in) {
		return
	}
	var peer []byte
	if from := seal.From(r); from != nil {
		peer = from.Peer
	}
	var first Device
	if err := accept(in.Code); err != nil {
		if first = s.again(w, in.Code, peer, in.passkey, err); first.Key == "" {
			return
		}
	}
	d, token, err := s.devices.add(cmp.Or(in.Name, "phone"), in.Code, peer, first)
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	fmt.Println(time.Now().Format("01-02 15:04:05"), "paired", d.Name)
	said := map[string]string{"name": d.Name}
	if first.Key != "" { // it has just recognised its owner
		s.opened(w, r, d.ID, said)
	}
	if peer != nil {
		answer(w, said)
		return
	}
	cookie := http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: 400 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteStrictMode}
	if s.secure(r) {
		old := cookie // of an earlier pairing
		old.Value, old.MaxAge = "", -1
		http.SetCookie(w, &old)
		cookie.Name, cookie.Secure = safeCookie, true
	}
	http.SetCookie(w, &cookie)
	answer(w, said)
}

// again lets a phone in that comes with a code which has been used. On an iPhone the app on the home screen and Safari keep
// their data apart, so both have to be paired, but what the user has is one link. The passkey from the first time is known to
// both. So whoever has the link and also the passkey that belongs to it does not need another code.
//
// It returns the device of the first time, or has answered itself.
func (s *server) again(w http.ResponseWriter, code string, peer []byte, p passkey, used error) Device {
	first, ok := s.devices.paired(code)
	if !ok || !s.lock.on() {
		time.Sleep(time.Second)
		fail(w, http.StatusForbidden, used)
		return Device{}
	}
	who := "again " + usedCode(code) + hex.EncodeToString(peer) // the question counts only for the phone that was asked
	if p.ID == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": used.Error(), "again": map[string]string{"challenge": b64.EncodeToString(s.lock.ask(who, false)), "rp": s.lock.host, "cred": first.Cred}})
		return Device{}
	}
	if status, err := s.lock.check(who, first, p); err != nil {
		time.Sleep(time.Second)
		fail(w, status, err)
		return Device{}
	}
	return first
}

func (s *server) unpair(w http.ResponseWriter, r *http.Request, d Device) {
	var in struct{ ID string }
	if !read(w, r, &in) {
		return
	}
	id := cmp.Or(in.ID, d.ID)
	if err := s.devices.remove(id); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	s.lock.drop(id)
	s.mu.Lock()
	for ch, owner := range s.streams {
		if owner == id {
			delete(s.streams, ch)
			close(ch)
		}
	}
	s.mu.Unlock()
	answer(w, map[string]string{})
}
