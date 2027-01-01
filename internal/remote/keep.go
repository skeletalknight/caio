package remote

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/skeletalknight/caio/internal/config"
)

// Strict is the way to a server that gets nothing from this computer but what caio sends. The user's settings may forward the
// ssh agent, tickets or ports to it, which are meant for the time they are logged in there. Such a connection is not shared with
// others, which may have these, and can last as long as the computer runs.
func Strict(to, program string) *SSH {
	return &SSH{Destination: to, Program: program, first: []string{"-a", "-k", "-x", "-o", "ClearAllForwardings=yes", "-o", "ControlMaster=no", "-o", "ControlPath=none"}}
}

// keep holds a connection to another machine and makes it again after every break, until stop is closed. There it runs a
// command of caio, which passes on what connects to it; each of these connections is given to handle. How it goes is
// written to a file.
func keep(to, program, status, version, command string, stop <-chan struct{}, handle func(net.Conn)) {
	way := Strict(to, program)
	report := func(problem string) {
		raw, _ := json.Marshal(ShareStatus{PID: os.Getpid(), Version: version, Since: time.Now(), Problem: problem})
		_ = config.WriteFile(status, raw)
	}
	wait := time.Second
	for {
		began := time.Now()
		err := way.attach(command, stop, func() { report("") }, handle)
		select {
		case <-stop:
			return
		default:
		}
		if err == nil {
			err = errors.New("the connection was closed")
		}
		report(err.Error())
		fmt.Println(time.Now().Format("01-02 15:04:05"), err)
		if time.Since(began) > time.Minute {
			wait = time.Second
		}
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
		wait = min(2*wait, 30*time.Second)
	}
}

// attach is one connection of keep.
func (s *SSH) attach(command string, stop <-chan struct{}, connected func(), handle func(net.Conn)) error {
	program := s.installed // after a break one attempt is enough
	if program == "" {
		var err error
		if program, err = s.install(nil); err != nil {
			return err
		}
	}
	s.installed = ""
	st, err := s.start(fmt.Sprintf(`exec "%s" %s`, program, command))
	if err != nil {
		return err
	}
	if err := st.ready(nil); err != nil {
		return err
	}
	session, err := yamux.Server(pipe{st, st}, multiplex())
	if err != nil {
		st.stop()
		return err
	}
	connected()
	s.installed = program
	go func() {
		select {
		case <-stop:
		case <-session.CloseChan():
		}
		_ = session.Close()
		st.stop()
	}()
	for {
		c, err := session.AcceptStream()
		if err != nil {
			return st.reason()
		}
		go handle(c)
	}
}
