package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
	"github.com/skeletalknight/caio/internal/model"
)

// Device is a phone that has been paired. Only a hash of its token is stored. One that comes through a door has no token but a
// key of its own, and this is the public half.
type Device struct {
	ID    string        `json:"id"`
	Name  string        `json:"name"`
	Added time.Time     `json:"added"`
	Seen  time.Time     `json:"seen"`
	Hash  string        `json:"hash,omitempty"`
	Peer  string        `json:"peer,omitempty"`
	Push  *subscription `json:"push,omitempty"`
	// English is the language of its notifications, otherwise Chinese.
	English bool `json:"english,omitempty"`
	// The passkey that unlocks the page on it; see lock.
	Cred string `json:"cred,omitempty"`
	Key  string `json:"key,omitempty"`
	// Code is the hash of the code it was paired with; see again.
	Code string `json:"code,omitempty"`
}

// devices is the list in a file, which the page and the command line both change.
type devices struct {
	mu   sync.Mutex
	list []Device
	at   time.Time // of the file that was read
	size int64
}

func dir() string { return filepath.Join(config.StateDir(), "web-"+host.Socket()) }

func devicesPath() string { return filepath.Join(dir(), "devices.json") }

func loadDevices() *devices {
	d := &devices{}
	d.read()
	return d
}

// read looks at the file again if somebody else has changed it.
func (d *devices) read() {
	info, err := os.Stat(devicesPath())
	if errors.Is(err, os.ErrNotExist) {
		d.list, d.at, d.size = nil, time.Time{}, 0
		return
	}
	if err != nil || info.ModTime().Equal(d.at) && info.Size() == d.size {
		return
	}
	var list []Device
	if raw, err := os.ReadFile(devicesPath()); err == nil && json.Unmarshal(raw, &list) == nil {
		d.list, d.at, d.size = list, info.ModTime(), info.Size()
	}
}

// edit changes the latest state of the file.
func (d *devices) edit(change func() error) error {
	if err := os.MkdirAll(dir(), 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir(), "devices.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	d.read()
	if err := change(); err != nil {
		return err
	}
	d.at = time.Time{} // if it cannot be written, what the file says counts
	raw, err := json.MarshalIndent(d.list, "", "  ")
	if err != nil {
		return err
	}
	if err := config.WriteFile(devicesPath(), append(raw, '\n')); err != nil {
		return err
	}
	if info, err := os.Stat(devicesPath()); err == nil {
		d.at, d.size = info.ModTime(), info.Size()
	}
	return nil
}

func hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func secret() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// find returns the device a token belongs to.
func (d *devices) find(token string) (Device, bool) {
	if token == "" {
		return Device{}, false
	}
	want := []byte(hash(token))
	return d.look(func(v Device) bool { return subtle.ConstantTimeCompare([]byte(v.Hash), want) == 1 })
}

// known returns the device with a key, which has proved that it has the other half.
func (d *devices) known(peer []byte) (Device, bool) {
	want := b64.EncodeToString(peer)
	return d.look(func(v Device) bool { return v.Peer != "" && v.Peer == want })
}

// paired returns a device that has used this code and has a passkey.
func (d *devices) paired(code string) (Device, bool) {
	want := []byte(usedCode(code))
	for _, v := range d.all() {
		if v.Key != "" && subtle.ConstantTimeCompare([]byte(v.Code), want) == 1 {
			return v, true
		}
	}
	return Device{}, false
}

func (d *devices) look(right func(Device) bool) (Device, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.read()
	for _, v := range d.list {
		if right(v) {
			if time.Since(v.Seen) > time.Hour {
				_ = d.edit(func() error {
					if i := d.index(v.ID); i >= 0 {
						d.list[i].Seen = time.Now()
					}
					return nil
				})
			}
			return v, true
		}
	}
	return Device{}, false
}

func (d *devices) index(id string) int {
	return slices.IndexFunc(d.list, func(v Device) bool { return v.ID == id })
}

var errNotPaired = errors.New("this device is not paired")

// change edits one device.
func (d *devices) change(id string, edit func(*Device) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.edit(func() error {
		i := d.index(id)
		if i < 0 {
			return errNotPaired
		}
		return edit(&d.list[i])
	})
}

// remove takes a device from the list, and with it the other ones that have come in with its passkey: they are on the same
// phone, and somebody who has lost that must not have to think of it.
func (d *devices) remove(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.edit(func() error {
		i := d.index(id)
		if i < 0 {
			return errNotPaired
		}
		gone := d.list[i]
		d.list = slices.DeleteFunc(d.list, func(v Device) bool { return v.ID == id || gone.Key != "" && v.Key == gone.Key })
		return nil
	})
}

func (d *devices) has(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.read()
	return d.index(id) >= 0
}

func (d *devices) all() []Device {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.read()
	return slices.Clone(d.list)
}

// Paired lists the devices for the command line, without what they prove themselves with.
func Paired() []Device {
	list := append([]Device{}, loadDevices().all()...)
	for i := range list {
		list[i].Hash, list[i].Peer, list[i].Push, list[i].Cred, list[i].Code = "", "", nil, "", ""
		if list[i].Key != "" {
			list[i].Key = "yes"
		}
	}
	return list
}

// Remove takes the access from a device. A page that is being served notices it within seconds.
func Remove(id string) error { return loadDevices().remove(id) }

// add pairs a new device and returns its token, which is not stored. One with a key needs none. If it has come in with the
// passkey of another one, it goes on with that.
func (d *devices) add(name, code string, peer []byte, first Device) (v Device, token string, err error) {
	v = Device{ID: secret()[:12], Name: model.Line(name, 60), Added: time.Now(), Seen: time.Now(), Cred: first.Cred, Key: first.Key, Code: usedCode(code)}
	if peer != nil {
		v.Peer = b64.EncodeToString(peer)
	} else {
		token = secret()
		v.Hash = hash(token)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return v, token, d.edit(func() error {
		// The same phone again, perhaps because the answer has not arrived. Its passkey is a new one.
		d.list = slices.DeleteFunc(d.list, func(o Device) bool { return v.Peer != "" && o.Peer == v.Peer })
		d.list = append(d.list, v)
		return nil
	})
}

// invitation lets one device pair within a short time.
type invitation struct {
	Hash  string    `json:"hash"`
	Until time.Time `json:"until"`
}

const invitationLasts = 10 * time.Minute

func invitationPath() string { return filepath.Join(dir(), "invitation.json") }

// Invite creates the code that pairs one device. An earlier code stops working.
func Invite() (string, error) {
	code := secret()[:32]
	raw, err := json.Marshal(invitation{hash(code), time.Now().Add(invitationLasts)})
	if err != nil {
		return "", err
	}
	return code, config.WriteFile(invitationPath(), raw)
}

func usedCode(code string) string { return hash(strings.TrimSpace(code)) }

var inviting sync.Mutex

// accept uses up an invitation if the code is right.
func accept(code string) error {
	inviting.Lock()
	defer inviting.Unlock()
	var v invitation
	raw, err := os.ReadFile(invitationPath())
	if err == nil {
		err = json.Unmarshal(raw, &v)
	}
	if err != nil || time.Now().After(v.Until) || subtle.ConstantTimeCompare([]byte(v.Hash), []byte(usedCode(code))) != 1 {
		return errors.New("the pairing code is wrong or has expired")
	}
	return os.Remove(invitationPath())
}
