package model

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// StartsWithTag reports whether a text begins with one of the given tags. The CLIs put notes of their own into user
// messages and mark them this way. A tag that is not listed belongs to the user, who may well write about HTML.
func StartsWithTag(s string, tags ...string) bool {
	rest, ok := strings.CutPrefix(s, "<")
	if !ok {
		return false
	}
	for _, tag := range tags {
		if after, ok := strings.CutPrefix(rest, tag); ok && (after == "" || strings.ContainsRune("> \n", rune(after[0]))) {
			return true
		}
	}
	return false
}

// Clean removes control characters. Titles, prompts and directory names come from models, pasted text, cloned
// repositories and other machines; an escape sequence among them would be carried out by the terminal that shows it. A
// character that turns the direction of writing would also turn what is shown after the text.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError || turns(r) {
			return -1
		}
		return r
	}, s)
}

// turns reports whether a character changes the direction of the text around it.
func turns(r rune) bool { return r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 }

// Reveal writes out characters that cannot be seen, such as ⟨U+202E⟩. With them a command can look like another one: they
// turn the direction of writing or hide between letters. Those that hold an emoji together stay.
func Reveal(s string) string {
	if !strings.ContainsFunc(s, unseen) {
		return s
	}
	var b strings.Builder
	r := []rune(s)
	at := func(i int) rune {
		if i < 0 || i >= len(r) {
			return 0
		}
		return r[i]
	}
	const joiner, keycap, pictures = 0x200d, 0x20e3, 0x2190 // where arrows and other pictures begin
	for i, c := range r {
		switch {
		case !unseen(c),
			c == joiner && at(i-1) >= pictures && at(i+1) >= pictures,
			unicode.Is(unicode.Variation_Selector, c) && (at(i-1) >= 0x80 && !unseen(at(i-1)) || at(i+1) == keycap):
			b.WriteRune(c)
		default:
			fmt.Fprintf(&b, "⟨U+%04X⟩", c)
		}
	}
	return b.String()
}

// unseen reports whether a character takes no room, or only looks like a space.
func unseen(r rune) bool {
	switch r {
	case 0x034f, 0x115f, 0x1160, 0x2028, 0x2029, 0x2800, 0x3164, 0xffa0:
		return true
	}
	return unicode.Is(unicode.Cf, r) && !unicode.Is(unicode.Prepended_Concatenation_Mark, r) || unicode.Is(unicode.Variation_Selector, r)
}

// Line collapses a prompt or title to one line without control characters and shortens it to at most n runes.
func Line(s string, n int) string {
	s = Clean(strings.Join(strings.Fields(s), " "))
	r := []rune(s)
	if len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return s
}
