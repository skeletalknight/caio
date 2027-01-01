package remote

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/host"
)

// A door is how phones reach a computer without a public address through a server that is not trusted. The computer connects
// to the server, as for sharing, but all it gets from there are connections of phones, and it speaks with them over the
// sealed protocol of the package seal and nothing else. The server can neither use the sessions nor read along.

var goodDoor = regexp.MustCompile(`^[0-9a-f]{20}$`)

func doorDir(name string) string {
	return filepath.Join(config.StateDir(), "doors", host.Socket(), name)
}

// OpenDoor keeps a door open on a server until stop is closed, and gives what comes through it to handle. How it goes can be
// seen with Door.
func OpenDoor(to, name, program, version string, stop <-chan struct{}, handle func(net.Conn)) {
	defer ForgetDoor(to)
	keep(to, program, shareFile(to, ".door"), version, "door "+name, stop, handle)
}

// ForgetDoor removes what Door knows, which a process that was killed has left behind.
func ForgetDoor(to string) { _ = os.Remove(shareFile(to, ".door")) }

// Door reports how it goes with the door on a server. The process that keeps it open is known to the caller.
func Door(to string) (s ShareStatus, ok bool) {
	raw, err := os.ReadFile(shareFile(to, ".door"))
	return s, err == nil && json.Unmarshal(raw, &s) == nil
}

// KeepDoor is the side of the server. The computer starts it there through ssh.
func KeepDoor(name string, in io.Reader, out io.WriteCloser) error {
	if !goodDoor.MatchString(name) {
		err := fmt.Errorf("%q is no door", name)
		reply(out, err)
		return err
	}
	defer os.Remove(doorDir(name)) // unless there is a newer connection
	return receive(doorDir(name), in, out)
}

// ErrNobody means that the computer is not connected to this server.
var ErrNobody = errors.New("the computer is not connected")

// HasDoor tells whether a computer is connected.
func HasDoor(name string) bool { return goodDoor.MatchString(name) && latest(doorDir(name)) != "" }

// Knock connects to the computer behind a door.
func Knock(name string) (net.Conn, error) {
	if !goodDoor.MatchString(name) {
		return nil, ErrNobody
	}
	socket := latest(doorDir(name))
	if socket == "" {
		return nil, ErrNobody
	}
	c, err := net.Dial("unix", socket)
	if err != nil {
		return nil, ErrNobody
	}
	return c, nil
}
