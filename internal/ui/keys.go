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

// singleRune extracts exactly one printable rune from a key press. Multi-rune
// input (paste, IME compositions) and special keys are rejected.
func singleRune(msg tea.KeyPressMsg) (rune, bool) {
	key := msg.Key()
	if key.Text != "" {
		runes := []rune(key.Text)
		if len(runes) != 1 {
			return 0, false
		}

		return runes[0], true
	}

	if key.Code == tea.KeySpace {
		return ' ', true
	}

	return 0, false
}
