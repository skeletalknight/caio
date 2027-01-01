package ui

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/skeletalknight/caio/internal/model"
	"github.com/skeletalknight/caio/internal/remote"
)

func fit2(s string, n int) string { return strings.TrimRight(fit(s, n), " ") }

// fitMiddle2 cuts a name in the middle if it is too long, and fills up the line if it is not.
func fitMiddle2(s string, n int) string { return fit(fitMiddle(s, n), n) }

// fitMachine shortens the name of a machine. The way to it matters less than what it is called itself, but if there is one,
// it is what tells the machine from another one of that name.
func fitMachine(name string, n int) string {
	short := remote.Label(name)
	if width(name) <= n || short == name {
		return fitMiddle(name, n)
	}
	way := fit2(strings.TrimSuffix(name, ">"+short), max(2, n-width(short)-1))
	return way + ">" + fitMiddle(short, n-width(way)-1)
}

var english bool

// SetLanguage chooses the language of the interface. An empty choice follows the locale.
func SetLanguage(choice string) {
	if choice != "" {
		english = choice == "en"
		return
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" {
			if strings.HasPrefix(v, "C") || v == "POSIX" { // it says nothing about the user
				break
			}
			english = !strings.HasPrefix(v, "zh")
			return
		}
	}
	english = !systemChinese()
}

// systemChinese asks macOS for the language of the user, as terminals started from an editor often have no locale.
func systemChinese() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	out, _ := exec.Command("defaults", "read", "-g", "AppleLanguages").Output()
	first, _, _ := strings.Cut(string(out), ",")
	return strings.Contains(first, "zh")
}

func tr(zh, en string) string {
	if english {
		return en
	}
	return zh
}

func width(s string) int { return ansi.StringWidth(s) }

// fit cuts or pads a plain string to exactly n columns. Chinese characters take two.
func fit(s string, n int) string {
	if n <= 0 {
		return ""
	}
	s = ansi.Truncate(s, n, "…")
	return s + strings.Repeat(" ", max(0, n-width(s)))
}

// fitPath cuts a path from the left, because its end tells more than its beginning.
func fitPath(s string, n int) string {
	if width(s) <= n {
		return s
	}
	// Whole names are easier to read than the rest of one, if they fit.
	for rest := s; ; {
		_, after, ok := strings.Cut(strings.TrimPrefix(rest, "/"), "/")
		if !ok {
			return ansi.TruncateLeft(s, width(s)-n+1, "…")
		}
		if rest = "/" + after; width(rest) < n {
			return "…" + rest
		}
	}
}

// fitMiddle keeps the beginning and the end of a name, because either can be what tells it from others.
func fitMiddle(s string, n int) string {
	if width(s) <= n || n < 3 {
		return ansi.Truncate(s, max(0, n), "…")
	}
	tail := (n - 1) / 2
	return ansi.Truncate(s, n-1-tail, "") + ansi.TruncateLeft(s, width(s)-tail, "…")
}

// wrap breaks a plain string into at most lines of n columns.
func wrap(s string, n, lines int) []string {
	var out []string
	current := ""
	for _, piece := range pieces(s) {
		if current != "" && width(current)+width(strings.TrimRight(piece, " ")) > n {
			out, current = append(out, strings.TrimRight(current, " ")), ""
		}
		for width(piece) > n { // longer than a line
			head := ansi.Truncate(piece, n, "")
			if head == "" || head == piece {
				break
			}
			out, piece = append(out, head), piece[len(head):]
		}
		current += piece
	}
	if current = strings.TrimRight(current, " "); current != "" || len(out) == 0 {
		out = append(out, current)
	}
	if len(out) > lines {
		out = out[:lines]
		out[lines-1] = ansi.Truncate(out[lines-1], n-1, "") + "…"
	}
	return out
}

// pieces splits a text where a line may end: after spaces, and between Chinese characters unless punctuation would then
// begin the next line. The usual functions take a whole Chinese sentence for one word.
func pieces(s string) []string {
	var out []string
	start, before := 0, ' '
	for i, r := range s {
		wide := width(string(before)) == 2 || width(string(r)) == 2
		if i > 0 && r != ' ' && (before == ' ' || wide && !strings.ContainsRune("，。、；：？！）”’》」』】…,.;:?!)]}%", r) && !strings.ContainsRune("（“‘《「『【([{", before)) {
			out = append(out, s[start:i])
			start = i
		}
		before = r
	}
	return append(out, s[start:])
}

// age is a compact relative time.
func age(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return tr("刚刚", "now")
	case d < time.Hour:
		return itoa(int(d.Minutes())) + tr("分", "m")
	case d < 24*time.Hour:
		return itoa(int(d.Hours())) + tr("时", "h")
	case d < 100*24*time.Hour:
		return itoa(int(d.Hours()/24)) + tr("天", "d")
	}
	return t.Local().Format("06-01")
}

// date is a moment as people write it, without the year if it is the present one.
func date(t, now time.Time) string {
	if t, now = t.Local(), now.Local(); t.Year() == now.Year() {
		return t.Format("01-02 15:04")
	}
	return t.Format("2006-01-02 15:04")
}

func itoa(n int) string { return strconv.Itoa(n) }

// Translate shows an error in the language of the interface.
func Translate(err error) string { return translate(err) }

// Title is what the list calls a session.
func Title(s model.Session) string { return title(s) }

// UpdateHint follows a change of the machines in the settings.
func UpdateHint() string {
	return tr("已打开的窗口几秒内会自动更新。", "Open windows follow within a few seconds.")
}
