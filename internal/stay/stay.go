// Package stay keeps a computer within reach of phones and of the machines it is shared with: caio starts again after the
// computer has, and the computer does not fall asleep while it has power. Both change how the computer behaves, so they are
// off until the user wants them.
package stay

import (
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/config"
)

// Starts tells whether caio connects by itself after the computer has started, and keeps what is needed for that up to date.
// The program may have moved since.
func Starts(c config.Config, program string) error {
	if c.Autostart == nil || !*c.Autostart || registered(program) {
		return nil
	}
	return register(program)
}

// SetStart lets caio connect by itself from now on, or no longer.
func SetStart(on bool, program string) error {
	if on {
		if err := register(program); err != nil {
			return err
		}
	} else if err := unregister(); err != nil {
		return err
	}
	return config.EditSwitch("autostart", on)
}

var cellar = regexp.MustCompile(`/Cellar/([^/]+)/[^/]+/`)

// Lasting is the path under which a program stays after an update. Homebrew puts each version into a directory of its own.
func Lasting(program string) string {
	path := cellar.ReplaceAllString(program, "/opt/$1/")
	if _, err := os.Stat(path); err != nil {
		return program
	}
	return path
}

// environment is what a program needs that is not started from a terminal. What starts it then knows only the directories of
// the system, where tmux, for example, mostly is not.
func environment() [][2]string {
	var list [][2]string
	for _, name := range []string{"PATH", "LANG", "TMUX_TMPDIR", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "CAIO_SOCKET"} {
		if v := os.Getenv(name); v != "" && !strings.ContainsAny(v, "\n\r") {
			list = append(list, [2]string{name, v})
		}
	}
	return list
}

// Awake keeps the computer from falling asleep for as long as the settings ask for it and it has power. Closing the lid is
// something the user does, and still works. It returns when stop is closed.
func Awake(stop <-chan struct{}) {
	var end func()
	defer func() {
		if end != nil {
			end()
		}
	}()
	t := time.NewTicker(awakeEvery)
	defer t.Stop()
	for {
		c, err := config.Load()
		want := err == nil && c.Awake != nil && *c.Awake && powered()
		switch {
		case want && end == nil:
			end = hold()
		case !want && end != nil:
			end()
			end = nil
		}
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

const awakeEvery = 10 * time.Second
