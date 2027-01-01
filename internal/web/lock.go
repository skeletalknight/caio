package web

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/seal"
)

// Whoever holds a paired phone could run commands. So the page is locked until the phone has recognised its owner, and
// again after a while without use. The phone does that with a passkey (Web Authentication): it asks for the face, a finger
// or the code of the phone, and then signs what this program has made up. Neither the face nor the key ever leave the phone.
//
// A passkey belongs to the name of a site and needs https. With an IP address, as for a try in the local network, or on this
// computer itself there is no lock.

const (
	lockIdle       = 10 * time.Minute // without use
	lockLongest    = 12 * time.Hour   // whatever is done
	challengeLasts = 2 * time.Minute
)

type lock struct {
	idle         time.Duration // 0 if the page is never locked
	host, origin string        // as the phone knows the page

	mu    sync.Mutex
	asked map[string]challenge // by device
	open  map[string]*opening  // by the hash of the secret that the unlocked page has got
}

type challenge struct {
	value  []byte
	create bool // the device has no passkey yet and makes one
	until  time.Time
}

// opening is one page that has been unlocked. It is not a property of the device: a stolen cookie must not become useful
// whenever the owner looks at the page.
type opening struct {
	device      string
	since, used time.Time
}

// CheckLock looks at the setting: "off", or how long the page stays open without use, like "30m".
func CheckLock(value string) error {
	if value == "" || value == "off" {
		return nil
	}
	if d, err := time.ParseDuration(value); err != nil || d < time.Minute || d > lockLongest {
		return errors.New(`the lock must be "off", or a time from 1m to 12h`)
	}
	return nil
}

func newLock(c config.Web) *lock {
	l := &lock{asked: map[string]challenge{}, open: map[string]*opening{}}
	u, err := url.Parse(strings.ToLower(c.Address()))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.Hostname() == "localhost" || net.ParseIP(u.Hostname()) != nil || c.Lock == "off" {
		return l
	}
	l.idle, l.host, l.origin = lockIdle, u.Hostname(), "https://"+strings.TrimSuffix(u.Host, ":443")
	if d, err := time.ParseDuration(c.Lock); err == nil && d > 0 {
		l.idle = d
	}
	return l
}

func (l *lock) on() bool { return l.idle > 0 }

// ask makes up what the device has to sign.
func (l *lock) ask(device string, create bool) []byte {
	value := make([]byte, 32)
	_, _ = rand.Read(value)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	maps.DeleteFunc(l.asked, func(_ string, c challenge) bool { return now.After(c.until) })
	l.asked[device] = challenge{value, create, now.Add(challengeLasts)}
	return value
}

// take returns what the device was asked last. It can be answered only once.
func (l *lock) take(device string) (challenge, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.asked[device]
	delete(l.asked, device)
	return c, ok && time.Now().Before(c.until)
}

// unlock returns the secret that keeps a page open.
func (l *lock) unlock(device string) string {
	s, now := secret(), time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, o := range l.open {
		if l.over(o, now) {
			delete(l.open, key)
		}
	}
	l.open[hash(s)] = &opening{device, now, now}
	return s
}

func (l *lock) over(o *opening, now time.Time) bool {
	return now.Sub(o.used) > l.idle || now.Sub(o.since) > lockLongest
}

// passes tells whether a page is open. used says that the user is there: the page also asks for news by itself, and sends
// messages that are still on their way.
func (l *lock) passes(device, secret string, used bool) bool {
	if !l.on() {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	o, now := l.open[hash(secret)], time.Now()
	if o == nil || o.device != device || l.over(o, now) {
		return false
	}
	if used {
		o.used = now
	}
	return true
}

// drop locks all pages of a device.
func (l *lock) drop(device string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.asked, device)
	for key, o := range l.open {
		if o.device == device {
			delete(l.open, key)
		}
	}
}

// Cookies whose names begin with __Host- cannot be set by another site under the same domain.
const openCookie = "__Host-caio-open"

func openSecret(r *http.Request) string {
	if from := seal.From(r); from != nil {
		return from.Open
	}
	if c, err := r.Cookie(openCookie); err == nil {
		return c.Value
	}
	return ""
}

// lockState tells the page whether it is open.
func (s *server) lockState(w http.ResponseWriter, r *http.Request, d Device) {
	answer(w, map[string]bool{"locked": !s.lock.passes(d.ID, openSecret(r), false)})
}

// used is what the page says now and then while the user touches it.
func (s *server) used(w http.ResponseWriter, r *http.Request, d Device) {
	s.lock.passes(d.ID, openSecret(r), true)
	answer(w, map[string]string{})
}

func (s *server) challenge(w http.ResponseWriter, _ *http.Request, d Device) {
	if !s.lock.on() {
		fail(w, http.StatusConflict, errors.New("there is no lock"))
		return
	}
	user := make([]byte, 16)
	_, _ = rand.Read(user)
	answer(w, map[string]any{"challenge": b64.EncodeToString(s.lock.ask(d.ID, d.Key == "")), "create": d.Key == "", "rp": s.lock.host, "user": b64.EncodeToString(user), "name": d.Name, "cred": d.Cred})
}

var errPasskey = errors.New("the passkey was not accepted")

// passkey is what the phone says once it has recognised its owner.
type passkey struct{ ID, Client, Auth, Signature, Key string }

func (p passkey) parts() (id, client, auth, signature, key []byte, err error) {
	for _, v := range []struct {
		to   *[]byte
		text string
	}{{&id, p.ID}, {&client, p.Client}, {&auth, p.Auth}, {&signature, p.Signature}, {&key, p.Key}} {
		if *v.to, err = b64.DecodeString(strings.TrimRight(v.text, "=")); err != nil {
			return
		}
	}
	return
}

var errLate = errors.New("this took too long, try again")

// check tells whether p answers the last question to who with the passkey of d.
func (l *lock) check(who string, d Device, p passkey) (status int, err error) {
	c, ok := l.take(who)
	if !ok {
		return http.StatusConflict, errLate
	}
	id, client, auth, signature, _, err := p.parts()
	if err != nil {
		return http.StatusBadRequest, errPasskey
	}
	if c.create || !l.vouched(client, auth, c) || !signedBy(d, id, client, auth, signature) {
		return http.StatusForbidden, errPasskey
	}
	return 0, nil
}

func (s *server) unlock(w http.ResponseWriter, r *http.Request, d Device) {
	var in passkey
	if !read(w, r, &in) {
		return
	}
	var status int
	var err error
	if d.Key == "" {
		status, err = s.setUp(d, in)
	} else {
		status, err = s.lock.check(d.ID, d, in)
	}
	if err != nil {
		fail(w, status, err)
		return
	}
	said := map[string]string{}
	s.opened(w, r, d.ID, said)
	answer(w, said)
}

// setUp takes the first passkey of a device.
func (s *server) setUp(d Device, in passkey) (status int, err error) {
	c, ok := s.lock.take(d.ID)
	if !ok {
		return http.StatusConflict, errLate
	}
	id, client, auth, _, key, err := in.parts()
	if err != nil {
		return http.StatusBadRequest, errPasskey
	}
	if !c.create || !s.lock.vouched(client, auth, c) || !madeHere(auth, id, key) {
		return http.StatusForbidden, errPasskey
	}
	return http.StatusForbidden, s.devices.change(d.ID, func(v *Device) error {
		if v.Key != "" { // another page was faster; a passkey is never replaced from the phone
			return errPasskey
		}
		v.Cred, v.Key = b64.EncodeToString(id), b64.EncodeToString(key)
		return nil
	})
}

// opened gives a page the secret that keeps it open.
func (s *server) opened(w http.ResponseWriter, r *http.Request, device string, said map[string]string) {
	open := s.lock.unlock(device)
	if seal.From(r) != nil { // there are no cookies, and the secret is of no use without the key of the phone
		said["open"] = open
		return
	}
	http.SetCookie(w, &http.Cookie{Name: openCookie, Value: open, Path: "/", MaxAge: int(lockLongest.Seconds()), HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: true})
}

// vouched checks what the browser and the phone say about the question: that it is ours, was asked by this page, and that
// the phone has recognised its owner.
func (l *lock) vouched(client, auth []byte, c challenge) bool {
	var said struct {
		Type, Challenge, Origin string
		CrossOrigin             bool
	}
	if json.Unmarshal(client, &said) != nil {
		return false
	}
	what := "webauthn.get"
	if c.create {
		what = "webauthn.create"
	}
	value, err := b64.DecodeString(strings.TrimRight(said.Challenge, "="))
	if err != nil || subtle.ConstantTimeCompare(value, c.value) != 1 || said.Type != what || said.Origin != l.origin || said.CrossOrigin {
		return false
	}
	const present, verified = 1, 4
	site := sha256.Sum256([]byte(l.host))
	return len(auth) >= 37 && bytes.Equal(auth[:32], site[:]) && auth[32]&present != 0 && auth[32]&verified != 0
}

// publicKey accepts the only kind of key that is asked for, which all phones have.
func publicKey(der []byte) *ecdsa.PublicKey {
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil
	}
	if key, ok := parsed.(*ecdsa.PublicKey); ok && key.Curve == elliptic.P256() {
		return key
	}
	return nil
}

// madeHere checks that a new passkey is the one the phone speaks of. Who has made it is not proved, and need not be: the
// device has just been paired with a code from the terminal.
func madeHere(auth, id, key []byte) bool {
	const attested = 0x40
	const at = 37 + 16 + 2 // the hash, flags and counter, the model of the phone, and the length of the id
	if len(auth) < at || auth[32]&attested == 0 || len(id) == 0 || len(id) != int(binary.BigEndian.Uint16(auth[at-2:])) || len(auth) < at+len(id) || !bytes.Equal(auth[at:at+len(id)], id) {
		return false
	}
	k := publicKey(key)
	if k == nil {
		return false
	}
	point, err := k.Bytes()
	if err != nil {
		return false
	}
	rest := auth[at+len(id):]
	return bytes.Contains(rest, point[1:33]) && bytes.Contains(rest, point[33:])
}

func signedBy(d Device, id, client, auth, signature []byte) bool {
	der, err := b64.DecodeString(d.Key)
	if err != nil || d.Cred == "" || b64.EncodeToString(id) != d.Cred {
		return false
	}
	key := publicKey(der)
	if key == nil {
		return false
	}
	said := sha256.Sum256(client)
	all := sha256.Sum256(append(bytes.Clone(auth), said[:]...))
	return ecdsa.VerifyASN1(key, all[:], signature)
}
