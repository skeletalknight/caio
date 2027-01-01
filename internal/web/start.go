package web

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

// Invitation is what a phone needs to pair.
type Invitation struct {
	Code   string `json:"code"`
	URL    string `json:"url,omitempty"` // without it, the page can only be reached from the machine itself
	Listen string `json:"listen,omitempty"`

	// For a phone that comes through a server: which one, where it loads the page, and the public key of this computer.
	Through string `json:"through,omitempty"`
	Page    string `json:"page,omitempty"`
	Key     string `json:"key,omitempty"`
	Problem string `json:"problem,omitempty"` // what keeps a phone from coming that way, as far as it can be seen from here
}

// Link is the address that pairs the phone that opens it. Browsers do not send what follows the "#", so neither the server
// nor the place the page comes from gets to know it.
func (i Invitation) Link(base string) string {
	if i.Through != "" {
		return strings.TrimSuffix(i.Page, "/") + "/#pair=" + i.Code + "." + i.Key + "." + strings.TrimPrefix(i.URL, "https://")
	}
	return strings.TrimSuffix(base, "/") + "/#pair=" + i.Code
}

// Start makes sure that the page is being served, and invites a phone.
func Start(c config.Web, program string) (Invitation, error) {
	i, err := Ready(c, program)
	if err == nil {
		i.Code, err = Invite()
	}
	if err == nil && c.Through != "" {
		if err := TryDoor(c); err != nil {
			i.Problem = model.Line(err.Error(), 300)
		}
	}
	return i, err
}

// Ready makes sure that the page is being served, or that this server passes phones on.
func Ready(c config.Web, program string) (Invitation, error) {
	i := Invitation{URL: c.URL, Listen: cmp.Or(c.Listen, config.DefaultListen)}
	if c.Through != "" {
		if err := errors.Join(CheckURL(c.URL), CheckPage(c.Address())); err != nil {
			return i, err
		}
		key, err := doorKey()
		if err != nil {
			return i, err
		}
		i = Invitation{URL: c.URL, Through: c.Through, Page: c.Address(), Key: b64.EncodeToString(key.Short())}
	}
	if err := Ensure(program); err != nil {
		return i, err
	}
	want, err := json.Marshal(c)
	if err != nil {
		return i, err
	}
	for n := 0; ; n++ { // a process that has just noticed new settings starts again
		time.Sleep(100 * time.Millisecond)
		if raw, err := os.ReadFile(servingPath()); err == nil && bytes.Equal(raw, want) && running() {
			break
		}
		if n == 60 {
			raw, _ := os.ReadFile(logPath())
			lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
			return i, errors.New(cmp.Or(model.Line(lines[len(lines)-1], 200), "the page for phones does not start"))
		}
	}
	if c.Through != "" {
		return i, doorOpen(c.Through)
	}
	return i, nil
}

// doorOpen waits until this computer is connected to the server.
func doorOpen(to string) error {
	problem := "the page for phones does not start"
	for n := 0; n < 300; n++ {
		if s, ok := remote.Door(to); ok {
			if s.Problem == "" {
				return nil
			}
			if problem = s.Problem; n > 50 { // it has had a second chance
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("%s: %s", to, problem)
}

// servingPath holds the settings of the page that is being served.
func servingPath() string { return filepath.Join(dir(), "serving.json") }

// running tells whether a process of ours serves the page.
func running() bool {
	lock, err := os.Open(filepath.Join(dir(), "lock"))
	if err != nil {
		return false
	}
	defer lock.Close()
	return syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) != nil
}

var goodCode = regexp.MustCompile(`^[0-9a-f]{32}$`)
var goodListen = regexp.MustCompile(`^[0-9A-Za-z.:\[\]-]+$`)

// Check looks at an invitation that comes from another machine, because it is printed as a part of a command.
func (i Invitation) Check() error {
	_, port, err := net.SplitHostPort(i.Listen)
	if err != nil || port == "" || !goodListen.MatchString(i.Listen) || i.Code != "" && !goodCode.MatchString(i.Code) {
		return errors.New("bad invitation")
	}
	if i.URL != "" {
		return CheckURL(i.URL)
	}
	return nil
}

// CheckPage accepts where phones may load the page from, which can be a directory.
func CheckPage(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "https" || strings.ContainsAny(address, "?#") || u.User != nil || !goodListen.MatchString(u.Host) {
		return errors.New("the page must look like https://name or https://name/directory")
	}
	return nil
}

// CheckURL accepts only the name of a server and nothing else. An address can come from that server, which must not be able
// to add something to the link that pairs a phone.
func CheckURL(address string) error {
	u, err := url.Parse(address)
	if err != nil || !goodListen.MatchString(u.Host) || strings.TrimSuffix(address, "/") != "https://"+u.Host {
		return errors.New("the url must look like https://name or https://name:port")
	}
	return nil
}

func logPath() string { return filepath.Join(dir(), "log") }

// Ensure starts the page in the background unless it is running.
func Ensure(program string) error {
	if running() {
		return nil
	}
	return remote.Background(program, logPath(), "web")
}
