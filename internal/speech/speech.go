// Package speech turns speech into text on this machine with whisper.cpp, and fetches what that needs. Nothing that was
// said leaves the machine.
package speech

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/config"
)

// Command is what the setting "speech" begins with if this package does the work.
const Command = "caio speech"

// sample is the end of a speech in the public domain, in the format of an iPhone.
//
//go:embed sample.m4a
var sample []byte

const said = "what you can do for your country"

// Dir holds the models and, on Linux, the program. All of it can be fetched again.
func Dir() string { return filepath.Join(config.CacheDir(), "speech") }

// Recogniser is a program with its model.
type Recogniser struct {
	Program, Model string
}

// Find returns the recogniser for a model, which is a name from Models or the path of a file.
func Find(model string) (Recogniser, error) {
	r := Recogniser{Program: Program(), Model: modelPath(model)}
	if r.Program == "" {
		return r, errors.New("whisper.cpp is not installed, run caio speech")
	}
	for _, path := range []string{r.Model, voices.path()} {
		if _, err := os.Stat(path); err != nil {
			return r, fmt.Errorf("the model %s is missing, run caio speech", filepath.Base(path))
		}
	}
	return r, nil
}

// Program is the path of whisper.cpp, or empty. Versions that cannot tell voices from noise do not count, because Whisper
// makes up words where nobody speaks.
func Program() string {
	for _, path := range []string{find("whisper-cli"), filepath.Join(release(), "whisper-cli")} {
		if out, err := run(10*time.Second, path, "--help"); err == nil && strings.Contains(out, "--vad-model") {
			return path
		}
	}
	return ""
}

// find looks for a program also where Homebrew puts it, which a process started by ssh or at login does not know.
func find(name string) string {
	for _, dir := range []string{"", "/opt/homebrew/bin/", "/usr/local/bin/", "/home/linuxbrew/.linuxbrew/bin/"} {
		if path, err := exec.LookPath(dir + name); err == nil {
			return path
		}
	}
	return ""
}

// run returns what a program prints, also to standard error, which whisper.cpp uses for its help.
func run(limit time.Duration, program string, args ...string) (string, error) {
	if program == "" {
		return "", exec.ErrNotFound
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	out, err := exec.CommandContext(ctx, program, args...).CombinedOutput()
	return string(out), err
}

// Converts tells whether recordings of every phone can be read. macOS reads those of an iPhone without ffmpeg.
func Converts() bool { return runtime.GOOS == "darwin" || find("ffmpeg") != "" }

// convert writes a recording the way whisper.cpp reads it.
func convert(from, to string) error {
	args := []string{find("ffmpeg"), "-nostdin", "-loglevel", "error", "-i", from, "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", "-f", "wav", to}
	if args[0] == "" {
		if !Converts() {
			return errors.New("ffmpeg is not installed")
		}
		args = []string{"/usr/bin/afconvert", "-f", "WAVE", "-d", "LEI16@16000", "-c", "1", from, to}
	}
	if out, err := run(time.Minute, args[0], args[1:]...); err != nil {
		if find("ffmpeg") == "" {
			return errors.New("this recording needs ffmpeg, which is not installed")
		}
		return fmt.Errorf("the recording cannot be read: %s", last(out, err))
	}
	return nil
}

// Text recognises a recording. The language is found out from the sound: a fixed one would make Whisper translate. words
// are likely to occur; their language also decides how Chinese is written and which marks are used.
func (r Recogniser) Text(file, words string) (string, error) {
	file, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(file); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "caio-speech-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	sound := filepath.Join(dir, "sound.wav")
	if err := convert(file, sound); err != nil {
		return "", err
	}
	// Quiet beginnings and ends of words are kept with a margin around each voice.
	c := exec.Command(r.Program, "-m", r.Model, "-f", sound, "-l", "auto", "-nt", "-np", "-t", strconv.Itoa(min(runtime.NumCPU(), 8)),
		"--vad", "-vm", voices.path(), "-vp", "200", "--prompt", words)
	var problems bytes.Buffer
	c.Stderr = &problems
	out, err := c.Output()
	if err != nil {
		return "", fmt.Errorf("whisper.cpp has failed: %s", last(problems.String(), err))
	}
	return strings.TrimSpace(string(out)), nil
}

// Try recognises the sample and returns how long that took. The first time takes longer, as the graphics card prepares.
func (r Recogniser) Try() (time.Duration, error) {
	dir, err := os.MkdirTemp("", "caio-speech-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "sample")
	if err := os.WriteFile(file, sample, 0o600); err != nil {
		return 0, err
	}
	var took time.Duration
	for range 2 {
		began := time.Now()
		text, err := r.Text(file, "")
		if err != nil {
			return 0, err
		}
		if !strings.Contains(strings.ToLower(text), said) {
			return 0, fmt.Errorf("the sample was not recognised, the result is %q", text)
		}
		took = time.Since(began)
	}
	return took, nil
}

// last is the line of an output that says what went wrong.
func last(out string, err error) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if line := strings.TrimSpace(lines[len(lines)-1]); line != "" {
		return line
	}
	return err.Error()
}

// Setting is the command that makes this machine recognise speech with a model.
func Setting(model string) string {
	if _, ok := Models[model]; !ok {
		model = "'" + strings.ReplaceAll(model, "'", `'\''`) + "'"
	}
	return Command + " --model " + model
}

// Chosen returns the model that a command from the settings uses, if the command is one from Setting.
func Chosen(command string) (model string, ok bool) {
	model, ok = strings.CutPrefix(command, Command+" --model ")
	if !ok {
		return "", false
	}
	return strings.ReplaceAll(strings.Trim(model, "'"), `'\''`, "'"), true
}
