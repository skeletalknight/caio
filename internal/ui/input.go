package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// input is a one-line text field.
type input struct {
	text []rune
	at   int
}

func (i *input) set(s string) { i.text = []rune(s); i.at = len(i.text) }

func (i input) String() string { return string(i.text) }

func (i *input) insert(s string) {
	// A pasted text can span lines, the field cannot.
	r := []rune(strings.Map(func(c rune) rune {
		if c < ' ' {
			return ' '
		}
		return c
	}, strings.TrimRight(s, "\r\n")))
	i.text = append(i.text[:i.at:i.at], append(r, i.text[i.at:]...)...)
	i.at += len(r)
}

// key handles editing keys and reports whether it used the key.
func (i *input) key(k tea.KeyPressMsg) bool {
	switch k.String() {
	case "left", "ctrl+b":
		i.at = max(0, i.at-1)
	case "right", "ctrl+f":
		i.at = min(len(i.text), i.at+1)
	case "home", "ctrl+a":
		i.at = 0
	case "end", "ctrl+e":
		i.at = len(i.text)
	case "backspace", "ctrl+h":
		if i.at > 0 {
			i.text = append(i.text[:i.at-1:i.at-1], i.text[i.at:]...)
			i.at--
		}
	case "delete", "ctrl+d":
		if i.at < len(i.text) {
			i.text = append(i.text[:i.at:i.at], i.text[i.at+1:]...)
		}
	case "ctrl+u":
		i.text, i.at = i.text[i.at:], 0
	case "ctrl+w", "alt+backspace":
		j := i.at
		for j > 0 && i.text[j-1] == ' ' {
			j--
		}
		for j > 0 && i.text[j-1] != ' ' && i.text[j-1] != '/' {
			j--
		}
		if j == i.at && j > 0 {
			j--
		}
		i.text, i.at = append(i.text[:j:j], i.text[i.at:]...), j
	default:
		if k.Text == "" {
			return false
		}
		i.insert(k.Text)
	}
	return true
}

// view returns the visible part of the text in n columns, and the column of the cursor in it. The terminal draws input
// method candidates at the cursor, so its position must be exact.
func (i input) view(n int) (string, int) {
	start := 0
	for width(string(i.text[start:i.at])) > n-1 {
		start++
	}
	return fit(string(i.text[start:]), n), width(string(i.text[start:i.at]))
}
