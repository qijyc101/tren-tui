package ui

import (
	"fmt"

	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/sentences"
)

func (m Model) homeScreen() string {
	p := m.p

	header := headerLines(
		m.width,
		p,
		renderWordmark(p),
		text(p.muted).Render("слепая печать · йцукен"),
	)

	footer := footerLines(
		m.width,
		p,
		renderHints(
			p,
			keyHint{key: "s", label: "статистика"},
			keyHint{key: "d", label: "предложения"},
			keyHint{key: "q", label: "выйти"},
		),
		"",
	)

	start := zone.Mark(zoneStart, renderButton(p, "начать забег", "enter ↵", homeStartWidth, buttonPrimary, m.hoverZone == zoneStart))
	stats := zone.Mark(zoneHomeStats, renderButton(p, "статистика", "s", homeStatsWidth, buttonGhost, m.hoverZone == zoneHomeStats))
	custom := zone.Mark(zoneHomeCustom, renderButton(p, "предложения", "d", homeCustomWidth, buttonGhost, m.hoverZone == zoneHomeCustom))
	quit := zone.Mark(zoneQuit, renderButton(p, "выйти", "q", homeQuitWidth, buttonGhost, m.hoverZone == zoneQuit))
	secondary := stats + spaces(buttonGap) + custom + spaces(buttonGap) + quit

	body := []string{
		renderOverline(p, "бесконечный забег · строгий режим"),
		"",
		bold(p.ink).Render("печатай."),
		bold(p.accent).Render("не глядя."),
		"",
		"",
		start,
		secondary,
		"",
		"",
		m.homeProgressLine(p),
		m.homeRecordLine(p),
	}

	return composeScreen(m.width, m.height, header, footer, body)
}

func (m Model) homeProgressLine(p palette) string {
	progress := sentences.Progress{}
	if m.bank != nil {
		progress = m.bank.Progress()
	}

	return text(p.muted).Render("предложения") + "  " +
		bold(p.ink).Render(fmt.Sprintf("%d / %d", progress.Completed, progress.Total))
}

func (m Model) homeRecordLine(p palette) string {
	if !m.hasBest {
		return text(p.muted).Render("личный рекорд") + "  " + text(p.muted).Render("пока пусто - начни первый забег")
	}

	summary := fmt.Sprintf("%s  ·  %s", charsLabel(m.best.Chars), formatPercent(m.best.Accuracy))

	return text(p.muted).Render("личный рекорд") + "  " +
		bold(p.ink).Render(formatCPM(m.best.CPM)+" зн/мин") +
		text(p.muted).Render("  ·  "+summary)
}
