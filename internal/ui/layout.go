package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	sideMargin        = 2
	minTerminalWidth  = 56
	minTerminalHeight = 18
	screenChromeLines = 4 // header and footer, two lines each
	ruleChar          = "─"
)

func spaces(n int) string {
	if n <= 0 {
		return ""
	}

	return strings.Repeat(" ", n)
}

func blank(width int) string {
	return spaces(width)
}

// centered pads s with spaces so it occupies exactly width cells. Strings wider
// than width are returned unchanged.
func centered(width int, s string) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}

	left := (width - w) / 2

	return spaces(left) + s + spaces(width-w-left)
}

func padLine(s string, width int) string {
	if w := lipgloss.Width(s); w < width {
		return s + spaces(width-w)
	}

	return s
}

// spreadRow puts left and right at the edges of the inner area (screen width
// minus side margins) and pads the result to the full screen width.
func spreadRow(width int, left, right string) string {
	inner := width - 2*sideMargin
	if inner <= 0 {
		return padLine(left+right, width)
	}

	gap := inner - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 0 {
		gap = 0
	}

	return spaces(sideMargin) + left + spaces(gap) + right + spaces(sideMargin)
}

func headerLines(width int, p palette, left, right string) []string {
	rule := text(p.faint).Render(strings.Repeat(ruleChar, width-2*sideMargin))

	return []string{
		padLine(spreadRow(width, left, right), width),
		spaces(sideMargin) + rule + spaces(sideMargin),
	}
}

func footerLines(width int, p palette, left, right string) []string {
	inner := width - 2*sideMargin
	if lipgloss.Width(left)+lipgloss.Width(right)+2 > inner {
		right = ""
	}

	return []string{
		blank(width),
		padLine(spreadRow(width, left, right), width),
	}
}

// composeScreen builds an exact width x height frame: header on top, footer at
// the bottom, and the body block centered in the space between them. Every line
// is padded to the full width, which also makes the frame safe for overlays.
func composeScreen(width, height int, header, footer, body []string) string {
	headerH := len(header)
	footerH := len(footer)
	if headerH+footerH > height {
		footerH = max(height-headerH, 0)
		footer = footer[:footerH]
	}

	bodyH := height - headerH - footerH
	lines := make([]string, 0, height)
	lines = append(lines, header...)

	top := 0
	if bodyH > len(body) {
		top = (bodyH - len(body)) / 2
	}

	for i := 0; i < bodyH; i++ {
		idx := i - top
		if idx >= 0 && idx < len(body) {
			lines = append(lines, centered(width, body[idx]))
			continue
		}

		lines = append(lines, blank(width))
	}

	lines = append(lines, footer...)

	for len(lines) < height {
		lines = append(lines, blank(width))
	}

	if len(lines) > height {
		lines = lines[:height]
	}

	for i := range lines {
		lines[i] = padLine(lines[i], width)
	}

	return strings.Join(lines, "\n")
}

// overlayCard draws card lines over an already rendered full-screen background.
// Zone markers inside the card survive the composition and are scanned later by
// the root view.
func overlayCard(background string, card []string, width, height int) string {
	cardW := widestLine(card)

	x0 := (width - cardW) / 2
	if x0 < 0 {
		x0 = 0
	}

	y0 := (height - len(card)) / 2
	if y0 < 0 {
		y0 = 0
	}

	return overlayCardAt(background, card, width, height, x0, y0)
}

func overlayCardAt(background string, card []string, width, height, x0, y0 int) string {
	lines := strings.Split(background, "\n")
	for len(lines) < height {
		lines = append(lines, blank(width))
	}

	if len(lines) > height {
		lines = lines[:height]
	}

	if x0 < 0 {
		x0 = 0
	}

	if y0 < 0 {
		y0 = 0
	}

	cardW := widestLine(card)

	for i, cardLine := range card {
		y := y0 + i
		if y >= len(lines) {
			break
		}

		row := padLine(lines[y], width)
		left := ansi.Cut(row, 0, x0)
		right := ansi.Cut(row, x0+cardW, width)
		lines[y] = left + padLine(cardLine, cardW) + right
	}

	for i := range lines {
		lines[i] = padLine(lines[i], width)
	}

	return strings.Join(lines, "\n")
}

func placeCentered(width, height int, lines []string) string {
	out := make([]string, 0, height)
	top := 0
	if height > len(lines) {
		top = (height - len(lines)) / 2
	}

	for i := 0; i < height; i++ {
		idx := i - top
		if idx >= 0 && idx < len(lines) {
			out = append(out, centered(width, lines[idx]))
			continue
		}

		out = append(out, blank(width))
	}

	return strings.Join(out, "\n")
}

func (m Model) tooSmallScreen() string {
	p := m.p
	lines := []string{
		bold(p.ink).Render("окно слишком маленькое"),
		"",
		text(p.muted).Render(fmt.Sprintf("нужно минимум %d × %d", minTerminalWidth, minTerminalHeight)),
		text(p.faint).Render(fmt.Sprintf("сейчас %d × %d", m.width, m.height)),
		"",
		text(p.muted).Render("увеличь окно терминала"),
	}

	return placeCentered(m.width, m.height, lines)
}
