package ui

import (
	"fmt"

	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/sentences"
	"tren-tui/internal/typing"
)

func (m Model) homeScreen() string {
	return m.homeScreenWith(m.p)
}

func (m Model) homeScreenWith(p palette) string {
	header := headerLines(
		m.width,
		p,
		renderWordmark(p),
		text(p.muted).Render("слепая печать · йцукен"),
	)

	resetStats := zone.Mark(zoneHomeResetStats, renderButton(p, "сбросить статистику", "r", 0, buttonDanger, m.hoverZone == zoneHomeResetStats))
	resetCustom := zone.Mark(zoneHomeResetCustom, renderButton(p, "удалить свои", "u", 0, buttonDanger, m.hoverZone == zoneHomeResetCustom))

	// Reset buttons sit in the bottom-left corner, while sentence progress
	// stays anchored in the bottom-right corner on the penultimate row.
	footer := []string{
		padLine(spreadRow(m.width, resetStats, ""), m.width),
		padLine(spreadRow(m.width, resetCustom, m.homeProgressLine(p)), m.width),
		padLine(spreadRow(
			m.width,
			renderHints(
				p,
				keyHint{key: "s", label: "статистика"},
				keyHint{key: "d", label: "предложения"},
				keyHint{key: "q/ctrl+c", label: "выход"},
			),
			"",
		), m.width),
	}

	start := zone.Mark(zoneStart, renderButton(p, "начать забег", "enter ↵", homeStartWidth, buttonPrimary, m.hoverZone == zoneStart))
	stats := zone.Mark(zoneHomeStats, renderButton(p, "статистика", "s", homeStatsWidth, buttonGhost, m.hoverZone == zoneHomeStats))
	custom := zone.Mark(zoneHomeCustom, renderButton(p, "предложения", "d", homeCustomWidth, buttonGhost, m.hoverZone == zoneHomeCustom))
	quit := zone.Mark(zoneQuit, renderButton(p, "выход", "q/ctrl+c", homeQuitWidth, buttonGhost, m.hoverZone == zoneQuit))
	secondary := stats + spaces(buttonGap) + custom + spaces(buttonGap) + quit

	mode := zone.Mark(zoneHomeMode, renderButton(p, "режим: "+modeLabel(m.mode), "m", homeModeWidth, buttonGhost, m.hoverZone == zoneHomeMode))

	body := []string{
		renderOverline(p, m.homeOverline()),
		"",
		bold(p.ink).Render("печатай."),
		bold(p.accent).Render("не глядя."),
		"",
		"",
		start,
		secondary,
		"",
		mode,
		"",
		m.homeRecordLine(p),
	}

	if m.notice != "" {
		body = append(body, text(p.warning).Render("! "+m.notice))
	}

	return composeScreen(m.width, m.height, header, footer, body)
}

func modeLabel(mode typing.Mode) string {
	if mode == typing.ModeMultiline {
		return "многострочный"
	}

	return "лента"
}

func (m Model) homeOverline() string {
	if m.mode == typing.ModeMultiline {
		return "бесконечный забег · многострочный"
	}

	return "бесконечный забег · лента"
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
