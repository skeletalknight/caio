package model

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// sequence is a terminal control sequence: a style, another command, or a string such as a link.
var sequence = regexp.MustCompile("\x1b\\[[0-9;:?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|\x1b[()][A-Z0-9]|\x1b.")

// StripStyle removes control sequences.
func StripStyle(s string) string { return sequence.ReplaceAllString(s, "") }

// PlainLines returns the lines of a screen without what is dim or gray, which is how CLIs draw what is only a hint. A
// style lasts until it is changed, also over the end of a line.
func PlainLines(screen string) []string {
	var b strings.Builder
	dim, gray, reverse := false, false, false
	under := "" // the character below a cursor that the CLI draws itself
	write := func(text string) {
		if text == "" {
			return
		}
		hint := dim || gray
		// The cursor stands on the first letter of a hint in an empty box. That letter is a part of the hint.
		if hint && text[0] != '\n' && text[0] != ' ' {
			under = ""
		}
		b.WriteString(under)
		under = ""
		switch {
		case hint:
			b.WriteString(strings.Repeat("\n", strings.Count(text, "\n")))
		case reverse && utf8.RuneCountInString(text) == 1:
			under = text
		default:
			b.WriteString(text)
		}
	}
	at := 0
	for _, m := range sequence.FindAllStringIndex(screen, -1) {
		write(screen[at:m[0]])
		at = m[1]
		code := screen[m[0]:m[1]]
		if !strings.HasPrefix(code, "\x1b[") || !strings.HasSuffix(code, "m") {
			continue
		}
		p := strings.FieldsFunc(code[2:len(code)-1], func(r rune) bool { return r == ';' || r == ':' })
		if len(p) == 0 {
			dim, gray, reverse = false, false, false
		}
		number := func(i int) int {
			if i >= len(p) {
				return 0
			}
			n, _ := strconv.Atoi(p[i])
			return n
		}
		for i := 0; i < len(p); i++ {
			switch n := number(i); {
			case n == 0:
				dim, gray, reverse = false, false, false
			case n == 2:
				dim = true
			case n == 7:
				reverse = true
			case n == 22:
				dim = false
			case n == 27:
				reverse = false
			case n == 90:
				gray = true
			case n == 38 && number(i+1) == 5:
				c := number(i + 2)
				gray = c == 8 || c >= 232 && c <= 250
				i += 2
			case n == 38 && number(i+1) == 2:
				r, g, b := number(i+2), number(i+3), number(i+4)
				gray = max(r, g, b)-min(r, g, b) < 12 && max(r, g, b) < 170
				i += 4
			case n == 48 && number(i+1) == 5:
				i += 2
			case n == 48 && number(i+1) == 2:
				i += 4
			case n >= 30 && n <= 39 || n >= 91 && n <= 97:
				gray = false
			}
		}
	}
	write(screen[at:])
	b.WriteString(under)
	return strings.Split(b.String(), "\n")
}
