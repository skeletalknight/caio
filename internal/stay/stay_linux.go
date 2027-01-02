package stay

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/skeletalknight/caio/internal/config"
)

// Sleeps tells whether this is a computer that falls asleep by itself. Servers do not.
const Sleeps = false

// mark ends the line in the table of cron, which starts programs when the computer starts. That works without a login, and on
// every system that has cron.
const mark = "# caio"

// Where tells what has been set up, for the user to look at.
func Where() string { return "crontab -l" }

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// starter is the script that cron runs. The environment is in there, as cron takes no command of more than 1000 characters,
// and PATH alone can be longer: in WSL it names the directories of Windows as well.
func starter() string { return filepath.Join(config.StateDir(), "start.sh") }

// line is the one in the table. A percent sign would end the command.
func line() string {
	return "@reboot sh " + strings.ReplaceAll(quote(starter()), "%", `\%`) + " >/dev/null 2>&1 " + mark
}

func command(program string) string { return " " + quote(program) + " background\n" }

func script(program string) []byte {
	var b strings.Builder
	b.WriteString("# Made by caio, which cron starts with this. To remove it, use the option \"autostart off\" of \"caio phone\".\nexec env")
	for _, e := range environment() {
		b.WriteString(" " + e[0] + "=" + quote(e[1]))
	}
	return []byte(b.String() + command(program))
}

// table returns the lines of the user, and the one of caio if there is one.
func table() (others []string, own string, err error) {
	var errs bytes.Buffer
	c := exec.Command("crontab", "-l")
	c.Stderr = &errs
	out, err := c.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, "", errors.New("cron is not installed, which starts programs with the computer")
	}
	if err != nil {
		if strings.Contains(errs.String(), "no crontab") {
			return nil, "", nil
		}
		return nil, "", errors.New("crontab -l: " + strings.TrimSpace(errs.String()))
	}
	for _, l := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		if strings.HasSuffix(l, mark) && strings.HasPrefix(l, "@reboot ") {
			own = l
		} else {
			others = append(others, l)
		}
	}
	return others, own, nil
}

func write(lines []string) error {
	if len(lines) == 0 {
		return exec.Command("crontab", "-r").Run()
	}
	c := exec.Command("crontab", "-")
	c.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	if out, err := c.CombinedOutput(); err != nil {
		return errors.New("crontab: " + strings.TrimSpace(string(out)))
	}
	return nil
}

func registered(program string) bool {
	_, own, err := table()
	raw, _ := os.ReadFile(starter())
	return err != nil || own == line() && strings.HasSuffix(string(raw), command(program))
}

func register(program string) error {
	others, _, err := table()
	if err != nil {
		return err
	}
	if err := config.WriteFile(starter(), script(program)); err != nil {
		return err
	}
	return write(append(others, line()))
}

func unregister() error {
	others, own, err := table()
	if err != nil {
		return err
	}
	if own != "" {
		if err := write(others); err != nil {
			return err
		}
	}
	if err := os.Remove(starter()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func powered() bool { return false }

func hold() func() { return nil }
