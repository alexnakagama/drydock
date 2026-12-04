package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// namedKeys maps the names drydock binds for non-printable keys to their
// key codes. The names are those bubbletea reports from KeyPressMsg.String.
var namedKeys = map[string]rune{
	"enter":  tea.KeyEnter,
	"esc":    tea.KeyEscape,
	"tab":    tea.KeyTab,
	"space":  tea.KeySpace,
	"up":     tea.KeyUp,
	"down":   tea.KeyDown,
	"left":   tea.KeyLeft,
	"right":  tea.KeyRight,
	"home":   tea.KeyHome,
	"end":    tea.KeyEnd,
	"pgup":   tea.KeyPgUp,
	"pgdown": tea.KeyPgDown,
}

// keyModifiers lists the modifier prefixes keyPress accepts, in the order
// bubbletea prints them, so that a parsed key reports the same string.
var keyModifiers = []struct {
	prefix string
	mod    tea.KeyMod
}{
	{"ctrl+", tea.ModCtrl},
	{"alt+", tea.ModAlt},
	{"shift+", tea.ModShift},
}

// keyPress returns the key press that bubbletea reports as s, so that
// key.Matches(keyPress(s), b) holds for any binding b with the key s. It is
// how a click on a footer hint becomes the press of that hint's key.
//
// s is a key string as bindings list them: a single printable rune ("d",
// "G", "?"), a named key ("enter", "esc", "tab", "space", "up", "down",
// "left", "right", "home", "end", "pgup", "pgdown"), or either of these
// after modifier prefixes in bubbletea's order ("ctrl+b", "shift+tab",
// "ctrl+alt+x"). A printable rune with no modifier carries its text, so a
// focused input types it, as it would from the keyboard; space carries " "
// for the same reason. An uppercase rune is built as its own code ("G" is
// Code 'G'), where a terminal may report Code 'g' with the shift modifier;
// both report "G", and drydock matches keys only by that string.
//
// Any other string yields the zero KeyPressMsg, which matches no binding.
// The keypress tests walk every keymap, so a binding with a key outside this
// set fails there rather than leave a footer hint that does nothing.
func keyPress(s string) tea.KeyPressMsg {
	// A lone rune is the key itself, even one that looks like a modifier
	// separator ("+").
	if r, n := utf8.DecodeRuneInString(s); n == len(s) && r != utf8.RuneError && unicode.IsPrint(r) && r != ' ' {
		return tea.KeyPressMsg{Code: r, Text: s}
	}
	var mod tea.KeyMod
	rest := s
	for _, m := range keyModifiers {
		if after, ok := strings.CutPrefix(rest, m.prefix); ok {
			mod |= m.mod
			rest = after
		}
	}
	if code, ok := namedKeys[rest]; ok {
		k := tea.KeyPressMsg{Code: code, Mod: mod}
		if code == tea.KeySpace && mod == 0 {
			k.Text = " "
		}
		return k
	}
	// A modified printable rune carries no text: ctrl+b is not typed.
	if r, n := utf8.DecodeRuneInString(rest); mod != 0 && n == len(rest) && r != utf8.RuneError && unicode.IsPrint(r) && r != ' ' {
		return tea.KeyPressMsg{Code: r, Mod: mod}
	}
	return tea.KeyPressMsg{}
}
