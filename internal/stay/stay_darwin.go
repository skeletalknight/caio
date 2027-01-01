package stay

import (
	"bytes"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/skeletalknight/caio/internal/config"
)

// Sleeps tells whether this is a computer that falls asleep by itself.
const Sleeps = true

const label = "io.github.skeletalknight.caio"

// agent is the file from which macOS starts programs when the user has logged in.
func agent() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist")
}

// Where tells what has been set up, for the user to look at.
func Where() string { return agent() }

func plist(program string) []byte {
	text := func(s string) string {
		var b bytes.Buffer
		_ = xml.EscapeText(&b, []byte(s))
		return "<string>" + b.String() + "</string>"
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!-- Made by caio. To remove it, use the option "autostart off" of "caio phone". -->
<plist version="1.0">
<dict>
	<key>Label</key>` + text(label) + `
	<key>ProgramArguments</key><array>` + text(program) + text("background") + `</array>
	<key>RunAtLoad</key><true/>
	<key>AbandonProcessGroup</key><true/>
	<key>EnvironmentVariables</key><dict>
`)
	for _, e := range environment() {
		b.WriteString("\t\t<key>" + e[0] + "</key>" + text(e[1]) + "\n")
	}
	b.WriteString("\t</dict>\n</dict>\n</plist>\n")
	return []byte(b.String())
}

// registered tells whether the program that would be started is this one. The environment may differ: it is the one of the
// terminal in which the user has decided.
func registered(program string) bool {
	raw, err := os.ReadFile(agent())
	return err == nil && bytes.Contains(raw, []byte("<string>"+program+"</string>"))
}

// register takes effect with the next login. What is needed until then runs already.
func register(program string) error {
	if err := os.MkdirAll(filepath.Dir(agent()), 0o755); err != nil {
		return err
	}
	return config.WriteFile(agent(), plist(program))
}

func unregister() error {
	if err := os.Remove(agent()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// powered tells whether the computer runs from the mains.
func powered() bool {
	out, err := exec.Command("pmset", "-g", "ps").Output()
	return err == nil && strings.Contains(string(out), "'AC Power'")
}

// hold keeps the computer awake until the result is called, or this process ends. The screen turns off as always.
func hold() (end func()) {
	c := exec.Command("caffeinate", "-i", "-w", strconv.Itoa(os.Getpid()))
	if c.Start() != nil {
		return nil
	}
	return func() {
		_ = c.Process.Kill()
		_ = c.Wait()
	}
}
