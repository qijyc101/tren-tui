package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	zone "github.com/lrstanley/bubblezone/v2"
)

const (
	pauseCardMaxWidth = 58
	pauseCardInset    = 4
	pauseCardChrome   = 6
)

func (m Model) pauseScreen() string {
	background := m.runScreen(m.p.dim(), false)
	card := m.pauseCardLines()

	return overlayCard(background, card, m.width, m.height)
}

func (m Model) pauseCardLines() []string {
	p := m.p
	cardWidth := pauseCardMaxWidth
	if maxWidth := m.width - pauseCardInset; cardWidth > maxWidth {
		cardWidth = maxWidth
	}

	inner := cardWidth - pauseCardChrome
	stats := m.run.Stats()
	sep := text(p.faint).Render(" · ")

	errorStyle := text(p.muted)
	if stats.Errors > 0 {
		errorStyle = bold(p.error)
	}

	summary := bold(p.ink).Render(formatClock(stats.Elapsed)) + sep +
		text(p.ink).Render(formatCPM(stats.CPM)+" зн/мин") + sep +
		text(p.muted).Render(charsLabel(stats.Chars)) + sep +
		errorStyle.Render(errorsLabel(stats.Errors))

	resume := zone.Mark(zoneResume, renderButton(p, "продолжить", "esc", inner, buttonPrimary, m.hoverZone == zoneResume))
	finish := zone.Mark(zoneFinish, renderButton(p, "завершить забег", "f", inner, buttonGhost, m.hoverZone == zoneFinish))

	content := []string{
		centered(inner, text(p.accent).Render("●")+" "+bold(p.ink).Render("пауза")),
		"",
		centered(inner, summary),
		"",
		resume,
		"",
		finish,
	}

	style := lipgloss.NewStyle().
		Width(cardWidth).
		Border(lipgloss.NormalBorder()).
		BorderForeground(p.faint).
		Padding(1, 2)

	card := style.Render(strings.Join(content, "\n"))

	return strings.Split(card, "\n")
}
