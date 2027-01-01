package ui

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/speech"
)

// Words are likely to occur when somebody speaks to a CLI. Whisper follows their language: Chinese ones keep it from
// writing traditional characters. lang is the language of the speaker; if it is empty, that of the interface counts.
func Words(lang string) string {
	if strings.HasPrefix(lang, "zh") || lang == "" && !english {
		return "Claude Code、Codex、agy、README、GitHub、pull request、分支、提交、报错、会话。"
	}
	return "Claude Code, Codex, agy, README, GitHub, pull request, branch, commit. "
}

// tooLong is when typing would be faster than speaking.
const tooLong = 10 * time.Second

// SetUpSpeech makes this machine recognise what is said to a phone: it installs what is missing, tries it and writes the
// setting. An empty model leaves the choice as it is, or to caio. yes answers all questions.
func SetUpSpeech(model string, yes bool) error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	now, own := speech.Chosen(c.Speech)
	model = cmp.Or(model, now, speech.Suited())
	if _, ok := speech.Models[model]; !ok {
		if model, err = filepath.Abs(model); err != nil {
			return err
		}
		if _, err := os.Stat(model); err != nil {
			return err
		}
	}
	if !speech.Converts() {
		return errors.New(tr("需要 ffmpeg 来读取手机的录音，先安装它：", "ffmpeg is needed to read the recordings of phones, install it first: ") + installs("ffmpeg"))
	}

	program, missing := speech.Program(), speech.Missing(model)
	build, built := speech.Build()
	var plan []string
	if program == "" {
		switch {
		case built:
			plan = append(plan, fmt.Sprintf(tr("whisper.cpp，官方的 Linux 版本，下载 %s", "whisper.cpp, the official build for Linux, a download of %s"), megabytes(build.Size)))
		case speech.Homebrew() != "":
			plan = append(plan, tr("whisper.cpp，用 Homebrew 安装（brew install whisper-cpp）", "whisper.cpp, with Homebrew (brew install whisper-cpp)"))
		default:
			return errors.New(tr("没有找到 whisper.cpp 和 Homebrew。先安装 whisper.cpp 1.9 或更新的版本，让 whisper-cli 能直接运行", "neither whisper.cpp nor Homebrew was found. Install whisper.cpp 1.9 or newer first, so that whisper-cli can be run"))
		}
	}
	if len(missing) > 0 {
		size := int64(0)
		for _, f := range missing {
			size += f.Size
		}
		plan = append(plan, fmt.Sprintf(tr("识别用的模型，下载 %s 到 %s", "the model, a download of %s to %s"), megabytes(size), speechDir()))
	}
	replaces := c.Speech != "" && !own
	if len(plan) > 0 {
		fmt.Println(tr("手机上说的话，将由这台电脑上的 whisper.cpp 识别，录音不会传给别的服务。需要安装：", "This computer will recognise what you say to your phone with whisper.cpp. No other service gets the sound. To install:"))
		fmt.Println("  - " + strings.Join(plan, "\n  - "))
	}
	if replaces {
		fmt.Println(tr("设置里现在的识别命令会被换掉：", "This replaces the command in the settings:"))
		fmt.Println("  " + c.Speech)
	}
	if (len(plan) > 0 || replaces) && !yes {
		if ok, err := confirm(!replaces); !ok || err != nil {
			return err
		}
	}

	if program == "" {
		if built {
			err = speech.Install(progress(build))
		} else {
			err = speech.Brew()
		}
		if err != nil {
			return failed(err)
		}
	}
	for _, f := range missing {
		if err := f.Fetch(progress(f)); err != nil {
			return failed(err)
		}
	}
	r, err := speech.Find(model)
	if err != nil {
		return err
	}
	fmt.Println(tr("正在试着识别一句话…", "Trying it with a sentence…"))
	took, err := r.Try()
	if err != nil {
		return err
	}
	if err := config.EditSpeech(speech.Setting(model)); err != nil {
		return err
	}
	lipgloss.Printf("%s %s\n", success.Render("✓"), fmt.Sprintf(tr("可以用了，识别一句话约 %.1f 秒。手机网页的输入框旁会出现麦克风。", "It works. A sentence takes about %.1f s. The page on your phone now has a microphone."), took.Seconds()))
	if took > tooLong {
		if model == "turbo" {
			fmt.Println(tr("这样比较慢，可以换小一点的模型：", "That is slow. A smaller model is faster:") + " caio speech --model small")
		} else {
			fmt.Println(tr("这台电脑识别得太慢。如果有更快的电脑，在那台上运行 caio speech，再在这里用 caio speech --off 关闭。", "This computer is slow at it. If you have a faster one, run caio speech there, and caio speech --off here."))
		}
	}
	return nil
}

// SpeechOff ends recognising speech and deletes what was downloaded for it.
func SpeechOff() error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	if _, own := speech.Chosen(c.Speech); !own && c.Speech != "" {
		return errors.New(tr("识别语音的是你自己设置的命令，请在设置文件里删除：", "speech is recognised by a command of your own, remove it from the settings: ") + config.Path())
	}
	if err := config.EditSpeech(""); err != nil {
		return err
	}
	if err := os.RemoveAll(speech.Dir()); err != nil {
		return err
	}
	fmt.Println(tr("语音识别已关闭，下载的模型已删除。", "Speech is no longer recognised, and the model is deleted."))
	if speech.Program() != "" {
		fmt.Println(tr("whisper.cpp 还在，不需要时用安装它的工具卸载。", "whisper.cpp is still installed. Remove it the way it was installed if you do not need it."))
	}
	return nil
}

// speechDir is where the models are, as people write it.
func speechDir() string {
	home, _ := os.UserHomeDir()
	if rest, ok := strings.CutPrefix(speech.Dir(), home+"/"); ok {
		return "~/" + rest
	}
	return speech.Dir()
}

// failed adds what the user can do about it.
func failed(err error) error {
	switch text := err.Error(); {
	case strings.HasPrefix(text, "cannot download "):
		return fmt.Errorf("%w\n%s", err, tr(
			"再运行一次会接着下载。网络需要代理时，先设置 HTTPS_PROXY；模型也可以从镜像下载，用 HF_ENDPOINT 指定；或者自己下载这个文件，放到 ",
			"Run it again to go on with the download. If you need a proxy, set HTTPS_PROXY. HF_ENDPOINT names a mirror for the models. Or download the file yourself and put it into ")+speechDir())
	case strings.Contains(text, "libgomp.so"):
		return errors.New(tr("whisper.cpp 需要 libgomp，先安装它：", "whisper.cpp needs libgomp, install it first: ") + installs("libgomp1"))
	case strings.Contains(text, "does not run on this system"):
		return fmt.Errorf("%w\n%s", err, tr("请自己安装 whisper.cpp 1.9 或更新的版本，让 whisper-cli 能直接运行，再试一次。", "Install whisper.cpp 1.9 or newer yourself, so that whisper-cli can be run, and try again."))
	}
	return err
}

// progress shows how far a download is, if somebody is watching.
func progress(f speech.File) func(int64) {
	if !term.IsTerminal(os.Stdout.Fd()) {
		return func(int64) {}
	}
	var shown time.Time
	return func(done int64) {
		if done < f.Size && time.Since(shown) < 200*time.Millisecond {
			return
		}
		shown = time.Now()
		fmt.Printf("\r  %s  %s / %s  %d%% ", f.Name, megabytes(done), megabytes(f.Size), done*100/f.Size)
		if done == f.Size {
			fmt.Println()
		}
	}
}

func megabytes(n int64) string {
	if n < 10e6 {
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%d MB", n/1e6)
}

// confirm asks whether to go on.
func confirm(usual bool) (bool, error) {
	if !term.IsTerminal(os.Stdin.Fd()) {
		return false, errors.New(tr("要继续，加上 --yes", "add --yes to go on"))
	}
	fmt.Print(tr("继续？", "Go on?"), map[bool]string{true: " [Y/n] ", false: " [y/N] "}[usual])
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		fmt.Println()
		return false, nil
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "":
		return usual, nil
	case "y", "yes", "是", "好":
		return true, nil
	}
	return false, nil
}

// installers are the package managers of Linux, each with the names that differ from those of Debian.
var installers = []struct {
	program, command string
	names            map[string]string
}{
	{"apt-get", "sudo apt install ", nil},
	{"dnf", "sudo dnf install ", map[string]string{"ffmpeg": "ffmpeg-free", "libgomp1": "libgomp"}},
	{"pacman", "sudo pacman -S ", map[string]string{"libgomp1": "gcc-libs"}},
	{"zypper", "sudo zypper install ", nil},
	{"apk", "sudo apk add ", map[string]string{"libgomp1": "libgomp"}},
}

// installs is the command that installs a package on this system.
func installs(name string) string {
	for _, i := range installers {
		if _, err := exec.LookPath(i.program); err == nil {
			return i.command + cmp.Or(i.names[name], name)
		}
	}
	return name
}
