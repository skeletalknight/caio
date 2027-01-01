package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/tmux"
)

// Speech is what somebody has said to a phone, as the browser there has recorded it.
type Speech struct {
	Audio []byte `json:"audio"`
	// Hint are words that are likely to occur, such as the title of the session it is meant for.
	Hint string `json:"hint,omitempty"`
	// Lang is the language of the phone, such as "zh". What is said can be in another one.
	Lang string `json:"lang,omitempty"`
}

// SpeechLimit is the time recognition may take.
const SpeechLimit = 100 * time.Second

var recognising sync.Mutex // one at a time, because a model fills the memory of a graphics card

// speech is the command that recognises it. The setting counts at once, although this process may run for weeks.
func (h *Host) speech() string {
	if c, err := config.Load(); err == nil {
		return c.Speech
	}
	return h.Config.Speech
}

// Recognise turns speech into text with the command from the settings, which gets the name of a file and prints the text.
func (h *Host) Recognise(s Speech) (string, error) {
	command := h.speech()
	if command == "" {
		return "", errors.New("this machine does not recognise speech")
	}
	if len(s.Audio) == 0 {
		return "", errors.New("nothing was recorded")
	}
	recognising.Lock()
	defer recognising.Unlock()
	left, _ := filepath.Glob(filepath.Join(config.StateDir(), "speech-*")) // by a process that was ended in the middle of it
	for _, dir := range left {
		if info, err := os.Stat(dir); err == nil && time.Since(info.ModTime()) > 2*SpeechLimit {
			_ = os.RemoveAll(dir)
		}
	}
	dir, err := os.MkdirTemp(config.StateDir(), "speech-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir) // what was said is not kept
	file := filepath.Join(dir, "speech")
	if err := os.WriteFile(file, s.Audio, 0o600); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), SpeechLimit)
	defer cancel()
	c := exec.CommandContext(ctx, "sh", "-c", command+` "$1"`, "caio", file)
	// The command can be caio itself, which not every PATH contains. What it puts into files for a while goes with the sound.
	c.Env = append(tmux.CleanEnv(), "CAIO_HINT="+model.Line(s.Hint, 200), "CAIO_LANG="+model.Line(s.Lang, 20),
		"PATH="+filepath.Dir(h.Program)+":"+os.Getenv("PATH"), "TMPDIR="+dir)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = time.Second
	out, err := c.Output()
	if ctx.Err() != nil {
		return "", errors.New("recognising speech took too long")
	}
	if err != nil {
		why := err.Error()
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			lines := strings.Split(strings.TrimSpace(string(exit.Stderr)), "\n")
			why = strings.TrimSpace(lines[len(lines)-1] + " (" + why + ")")
		}
		return "", fmt.Errorf("the command that recognises speech has failed: %s", model.Line(why, 200))
	}
	return punctuate(model.Line(string(out), 4000)), nil
}

// punctuate writes the marks after Chinese characters the way Chinese does. Models mix them up.
func punctuate(text string) string {
	r := []rune(text)
	for i := 1; i < len(r); i++ {
		if wide := map[rune]rune{',': '，', '?': '？', '!': '！', ':': '：', ';': '；'}[r[i]]; wide != 0 && unicode.Is(unicode.Han, r[i-1]) {
			r[i] = wide
		}
	}
	return string(r)
}
