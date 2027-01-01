// Package config finds caio's files and loads the user's settings.
package config

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/skeletalknight/caio/internal/model"
)

// Config is ~/.config/caio/config.json. Every field is optional.
type Config struct {
	// Machines are SSH destinations, usually aliases from ~/.ssh/config.
	Machines []string `json:"machines,omitempty"`
	// Commands replaces the program started for a CLI, for example {"agy": "agy-work"}.
	Commands map[model.CLI]string `json:"commands,omitempty"`
	// Args are extra arguments for new conversations, for example {"codex": ["-s", "read-only"]}.
	Args map[model.CLI][]string `json:"args,omitempty"`
	// Width is the number of columns of the session list.
	Width int `json:"width,omitempty"`
	// Language is "zh" or "en". Empty follows the locale.
	Language string `json:"language,omitempty"`
	// Keys overrides shortcuts by action name; see Actions.
	Keys map[string]string `json:"keys,omitempty"`
	// KeepEscape leaves Esc to the shell that the console shows, where it is needed to edit like in vi. By default it hides
	// the console.
	KeepEscape bool `json:"keep_escape,omitempty"`
	// Theme is "dark" or "light". Empty follows the terminal.
	Theme string `json:"theme,omitempty"`
	// Editor opens a directory, for example "code".
	Editor string `json:"editor,omitempty"`
	// Shell starts the CLIs on this machine instead of the login shell. It is for accounts whose login shell cannot be
	// changed and hands over to another one in its start-up files.
	Shell string `json:"shell,omitempty"`
	// Scratch is the directory for quick questions that belong to no other one, by default DefaultScratch.
	Scratch string `json:"scratch,omitempty"`
	// Speech is a command that turns what is said to a phone into text. It gets the name of a sound file as its last argument
	// and prints the text. CAIO_HINT holds words that are likely to occur, CAIO_LANG the language of the phone. "caio speech"
	// sets one up.
	Speech string `json:"speech,omitempty"`
	// ShowFiles is false if the agents shall not get the tool with which they show files on a phone; see the package show.
	ShowFiles *bool `json:"show_files,omitempty"`
	// Share names SSH destinations on which this machine and the ones it knows can be used, with "full" or "watch".
	Share map[string]string `json:"share,omitempty"`
	// Name is what other machines call this one. Empty means its host name.
	Name string `json:"name,omitempty"`
	// Web is the page for phones, which this machine serves if it is set.
	Web *Web `json:"web,omitempty"`
	// Autostart connects phones and the machines in Share again after the computer has started, without a window of caio.
	// Awake keeps the computer from falling asleep meanwhile, as long as it has power. Without an answer the user is asked
	// when a phone is paired; see the package stay.
	Autostart *bool `json:"autostart,omitempty"`
	Awake     *bool `json:"awake,omitempty"`
}

// Web says how phones reach this machine.
type Web struct {
	Listen string `json:"listen,omitempty"` // address and port; by default only programs on this machine can connect
	URL    string `json:"url,omitempty"`    // what the phone opens, https://…
	Cert   string `json:"cert,omitempty"`   // files of a certificate, if no other web server stands in front
	Key    string `json:"key,omitempty"`
	Lock   string `json:"lock,omitempty"` // "off", or how long the page stays open without use, by default 10m

	// Through is the SSH destination of a server through which phones reach this machine. What passes there is sealed, so the
	// server can neither read it nor use the sessions. URL is then the address of the server.
	Through string `json:"through,omitempty"`
	// Page is where phones load the page from in that case, by default DefaultPage. It should not be that server: whoever
	// provides the page could change it.
	Page string `json:"page,omitempty"`
	// Relay means that this machine is such a server, and nothing else for phones.
	Relay bool `json:"relay,omitempty"`
}

// DefaultPage is the page that is built from the published source code, see docs/release.md.
const DefaultPage = "https://skeletalknight.github.io/caio"

// Address is what a phone opens.
func (w Web) Address() string {
	if w.Through == "" {
		return w.URL
	}
	return cmp.Or(w.Page, DefaultPage)
}

// DefaultListen is where the page for phones is served unless the settings say otherwise.
const DefaultListen = "127.0.0.1:7433"

// DefaultScratch is not called tmp, because what is asked there is kept.
const DefaultScratch = "~/scratch"

// How much a machine this one is shared with may do.
const (
	Full  = "full"
	Watch = "watch" // look, but change nothing
)

// Actions are the shortcuts that work while the focus is inside a CLI, in tmux key notation.
//
// There is one rule: Alt speaks to caio, and in the list the same key does the same without it. The CLIs use most Ctrl
// letters, terminals do not pass on Cmd, and macOS keeps Ctrl with arrows for itself. Of the keys with Alt, moving by words
// (left, right, b, f, d) and what agy uses (j, m, s, v, x and brackets) stay with the CLIs. Alt with a digit goes to the
// session with this number.
var Actions = map[string]string{
	"next":     "M-Down",
	"previous": "M-Up",
	"focus":    "M-l",
	"collapse": "M-h",
	"waiting":  "M-w",
	"new":      "M-n",
	"console":  "M-c",
	"files":    "M-e",
	"search":   "M-/",
}

// spares do the same where a terminal changes the key above on its way. VS Code sends Ctrl with an arrow key for Alt with
// one, and many terminals on macOS turn Alt with a letter into a special character unless they are told not to.
var spares = map[string]string{
	"next":     "C-Down",
	"previous": "C-Up",
	"focus":    `C-\`,
}

// Phone tells whether somebody may look at the sessions on a phone: this machine has the page for it, or is shared with others.
func (c Config) Phone() bool { return c.Web != nil && !c.Web.Relay || len(c.Share) > 0 }

// Key returns the shortcut for an action.
func (c Config) Key(action string) string {
	if k := c.Keys[action]; k != "" {
		return k
	}
	return Actions[action]
}

// Bound returns all keys that do something: the shortcut, and the spare one if there is any. The user's own choice for an
// action replaces both, and a spare key makes way for what the user has put on it.
func (c Config) Bound(action string) []string {
	keys := []string{c.Key(action)}
	if spare := spares[action]; spare != "" && c.Keys[action] == "" && !slices.Contains(slices.Collect(maps.Values(c.Keys)), spare) {
		keys = append(keys, spare)
	}
	return keys
}

// Path is the settings file.
func Path() string { return filepath.Join(dir("XDG_CONFIG_HOME", ".config"), "config.json") }

// StateDir holds generated tmux configuration, sockets and names.
func StateDir() string { return dir("XDG_STATE_HOME", ".local/state") }

// CacheDir holds data that can be rebuilt.
func CacheDir() string { return dir("XDG_CACHE_HOME", ".cache") }

func dir(env, fallback string) string {
	if d := os.Getenv(env); filepath.IsAbs(d) {
		return filepath.Join(d, "caio")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, fallback, "caio")
}

// FitWidth keeps the list wide enough to be read.
func FitWidth(columns int) int { return min(max(columns, 24), 80) }

// Load reads the settings. A missing file means defaults.
func Load() (Config, error) {
	c := Config{Width: 36}
	raw, err := os.ReadFile(Path())
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("read %s: %w", Path(), err)
	}
	c.Width = FitWidth(c.Width)
	for action, key := range c.Keys {
		if Actions[action] == "" {
			return c, fmt.Errorf("read %s: unknown shortcut %q", Path(), action)
		}
		if key != "" && !ValidKey(key) {
			return c, fmt.Errorf("read %s: unknown key %q for %q, write it like M-Down or C-\\", Path(), key, action)
		}
	}
	if c.Theme != "" && c.Theme != "dark" && c.Theme != "light" {
		return c, fmt.Errorf("read %s: theme must be %q or %q", Path(), "dark", "light")
	}
	for to, mode := range c.Share {
		if mode != Full && mode != Watch {
			return c, fmt.Errorf("read %s: share %q must be %q or %q", Path(), to, Full, Watch)
		}
	}
	return c, nil
}

var keyNames = strings.Fields(`up down left right home end pageup pgup ppage pagedown pgdn npage insert ic delete dc
	tab btab space bspace enter escape f1 f2 f3 f4 f5 f6 f7 f8 f9 f10 f11 f12`)

// ValidKey checks a key in tmux notation. tmux itself would cover the list with an error message at every start.
func ValidKey(k string) bool {
	for len(k) > 2 && k[1] == '-' && strings.ContainsRune("CMScms", rune(k[0])) {
		k = k[2:]
	}
	if len(k) == 2 && k[0] == '^' {
		return true
	}
	return utf8.RuneCountInString(k) == 1 || slices.Contains(keyNames, strings.ToLower(k))
}

// EditMachines changes the list of machines in the settings file and leaves everything else in it as it is.
func EditMachines(edit func([]string) []string) error {
	return editSetting("machines", func(m []string) []string { return append([]string{}, edit(m)...) })
}

// EditShare changes with whom this machine is shared.
func EditShare(edit func(map[string]string)) error {
	return editSetting("share", func(m map[string]string) map[string]string {
		if m == nil {
			m = map[string]string{}
		}
		edit(m)
		return m
	})
}

// EditWeb changes how phones reach this machine.
func EditWeb(edit func(*Web)) error {
	return editSetting("web", func(w *Web) *Web {
		if w == nil {
			w = &Web{}
		}
		edit(w)
		return w
	})
}

// EditSpeech changes the command that recognises speech. Empty means none.
func EditSpeech(command string) error {
	return editSetting("speech", func(string) string { return command })
}

// EditSwitch turns something on or off.
func EditSwitch(name string, on bool) error {
	return editSetting(name, func(bool) bool { return on })
}

// RemoveWeb ends the page for phones.
func RemoveWeb() error { return editSetting("web", func(*Web) *Web { return nil }) }

func editSetting[T any](name string, edit func(T) T) error {
	path := Path()
	// The file can be a link into a repository of settings.
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	settings := map[string]json.RawMessage{}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err == nil {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
	}
	var value T
	if old := settings[name]; old != nil {
		if err := json.Unmarshal(old, &value); err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
	}
	if settings[name], err = json.Marshal(edit(value)); err != nil {
		return err
	}
	if raw, err = json.MarshalIndent(settings, "", "  "); err != nil {
		return err
	}
	return WriteFile(path, append(raw, '\n'))
}

// WriteFile replaces a private file in one step, creating its directory if needed. A file that already has this content
// is left alone, so that a full disk does not keep the user from sessions that are running.
func WriteFile(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}
