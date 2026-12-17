package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	homeStartWidth  = 46
	homeStatsWidth  = 16
	homeCustomWidth = 16
	homeModeWidth   = 26
	homeQuitWidth   = 16
	pauseWidth      = 13

	statsAgainWidth     = 22
	statsMenuWidth      = 12
	statsExitWidth      = 16
	customAddWidth      = 20
	customImportWidth   = 14
	customImportGoWidth = 28
	customBackWidth     = 14
	resetConfirmWidth   = 24
	resetCancelWidth    = 14
	buttonPadding       = 2
	buttonGap           = 2
)

type buttonKind uint8

const (
	buttonPrimary buttonKind = iota
	buttonGhost
	buttonDanger
)

type keyHint struct {
	key   string
	label string
}

// renderButton draws a single-line clickable button. Every call passes an
// explicit width so rows of buttons align and hit areas are predictable.
func renderButton(p palette, label, key string, width int, kind buttonKind, hovered bool) string {
	labelW := lipgloss.Width(label)
	keyW := lipgloss.Width(key)
	if width < labelW+keyW+buttonPadding+1 {
		width = labelW + keyW + buttonPadding + 1
	}

	gap := width - buttonPadding - labelW - keyW
	content := " " + label + spaces(gap) + key + " "

	var style lipgloss.Style

	switch kind {
	case buttonPrimary:
		bg := p.accent
		if hovered {
			bg = p.accentHover
		}

		style = lipgloss.NewStyle().
			Foreground(p.accentInk).
			Background(bg).
			Bold(true)
	case buttonGhost:
		fg := p.muted
		if hovered {
			fg = p.accent
		}

		style = lipgloss.NewStyle().
			Foreground(fg).
			Background(p.ghost).
			Bold(hovered)
	case buttonDanger:
		style = lipgloss.NewStyle().
			Foreground(p.accentInk).
			Background(p.error).
			Bold(true).
			Underline(hovered)
	}

	return style.Render(content)
}

func renderWordmark(p palette) string {
	return bold(p.ink).Render("трен") + text(p.accent).Render("▌")
}

func renderOverline(p palette, label string) string {
	return text(p.accent).Render("●") + " " + text(p.muted).Render(label)
}

func renderHints(p palette, hints ...keyHint) string {
	parts := make([]string, 0, len(hints))
	for _, hint := range hints {
		parts = append(parts, bold(p.ink).Render(hint.key)+" "+text(p.muted).Render(hint.label))
	}

	return strings.Join(parts, text(p.faint).Render("  ·  "))
}
