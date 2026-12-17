package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// keyName normalizes a key press so letter shortcuts work in both Latin and
// Russian layouts: the caller matches the physical key in either alphabet.
func keyName(msg tea.KeyPressMsg) string {
	return strings.ToLower(msg.String())
}

// lockModifiers do not change the printed character, so they are ignored when
// deciding whether a key event is printable.
const lockModifiers = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// singleRune extracts exactly one printable rune from a key press. Multi-rune
// input (paste, IME compositions), key combinations and special keys are
// rejected. On Windows VT input a bare Shift press arrives as Ctrl+Space with
// empty Text, so the KeySpace fallback must ignore modifier combos.
func singleRune(msg tea.KeyPressMsg) (rune, bool) {
	key := msg.Key()
	if key.Text != "" {
		runes := []rune(key.Text)
		if len(runes) != 1 {
			return 0, false
		}

		return runes[0], true
	}

	if key.Code == tea.KeySpace && key.Mod&^lockModifiers == 0 {
		return ' ', true
	}

	return 0, false
}
