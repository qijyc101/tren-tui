package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/typing"
)

const (
	maxTrackWidth         = 79
	minTrackWidth         = 21
	pastNearDistance      = 12
	futureNearDistance    = 14
	futureMidDistance     = 26
	runFullHeaderMinWidth = 76
	headerItemGap         = "  "
	headerSeparator       = " · "
)

func (m Model) runScreen(p palette, interactive bool) string {
	header := m.runHeader(p, interactive)

	footer := footerLines(
		m.width,
		p,
		renderHints(p, keyHint{key: "esc", label: "пауза"}, keyHint{key: "ctrl+c", label: "выход"}),
		"",
	)

	body := m.runBody(p, interactive)

	return composeScreen(m.width, m.height, header, footer, body)
}

func (m Model) runHeader(p palette, interactive bool) []string {
	left := renderWordmark(p)
	if m.width >= runFullHeaderMinWidth {
		left += headerItemGap + text(p.muted).Render("забег")
	}

	stats := m.run.Stats()
	sep := text(p.faint).Render(headerSeparator)
	timer := bold(p.ink).Render(formatClock(stats.Elapsed))
	speed := text(p.ink).Render(formatCPM(stats.CPM) + " зн/мин")

	errorStyle := text(p.muted)
	if stats.Errors > 0 {
		errorStyle = bold(p.error)
	}

	errors := errorStyle.Render(fmt.Sprintf("ошибки %d", stats.Errors))

	pause := ""
	if interactive {
		pause = zone.Mark(zonePause, renderButton(p, "пауза", "esc", pauseWidth, buttonGhost, m.hoverZone == zonePause))
	} else {
		// The paused backdrop must not look like an active button.
		pause = text(p.muted).Render("пауза") + headerItemGap + text(p.faint).Render("esc")
	}

	right := timer + sep + speed + sep + errors + headerItemGap + pause
	inner := m.width - 2*sideMargin

	if lipgloss.Width(left)+1+lipgloss.Width(right) > inner {
		right = timer + headerItemGap + pause
	}

	if lipgloss.Width(left)+1+lipgloss.Width(right) > inner {
		left = renderWordmark(p)
	}

	return headerLines(m.width, p, left, right)
}

func (m Model) runBody(p palette, interactive bool) []string {
	if m.run != nil && m.run.Mode() == typing.ModeMultiline {
		return m.multilineRunBody(p, interactive)
	}

	w := trackWidth(m.width)
	cursorX := w / 2

	status, kind := "", statusNone
	if interactive {
		status, kind = m.statusLine(p)
	}

	topTick := "┬"
	topStyle := bold(p.accent)
	switch kind {
	case statusMistake:
		topTick = "×"
		topStyle = bold(p.error)
	case statusLayout:
		topTick = "×"
		topStyle = bold(p.warning)
	}

	topRule := text(p.faint).Render(strings.Repeat(ruleChar, cursorX)) +
		topStyle.Render(topTick) +
		text(p.faint).Render(strings.Repeat(ruleChar, w-cursorX-1))

	bottomRule := text(p.faint).Render(strings.Repeat(ruleChar, cursorX)) +
		bold(p.accent).Render("┴") +
		text(p.faint).Render(strings.Repeat(ruleChar, w-cursorX-1))

	return []string{
		topRule,
		"",
		m.trackLine(p, w),
		centered(w, status),
		"",
		bottomRule,
	}
}

func trackWidth(screenWidth int) int {
	inner := screenWidth - 2*sideMargin
	if inner%2 == 0 {
		inner--
	}

	if inner > maxTrackWidth {
		inner = maxTrackWidth
	}

	if inner < minTrackWidth {
		inner = minTrackWidth
	}

	return inner
}

// trackLine renders the fixed-width moving tape. The cursor column is always in
// the middle and shows the expected rune on the accent block; typed runes flow
// to the left and upcoming runes approach from the right, fading with distance.
func (m Model) trackLine(p palette, width int) string {
	cursorX := width / 2
	pos := m.run.Cursor()

	var out strings.Builder
	out.Grow(width * 16)

	cursorStyle := lipgloss.NewStyle().
		Foreground(p.accentInk).
		Background(p.accent).
		Bold(true)

	for col := 0; col < width; col++ {
		if col == cursorX {
			out.WriteString(cursorStyle.Render(string(m.run.RuneAt(pos))))
			continue
		}

		if col < cursorX {
			distance := cursorX - col
			index := pos - distance
			if index < 0 {
				out.WriteByte(' ')
				continue
			}

			r := m.run.RuneAt(index)
			if r == ' ' {
				out.WriteByte(' ')
				continue
			}

			style := text(p.muted)
			if distance > pastNearDistance {
				style = text(p.faint)
			}

			out.WriteString(style.Render(string(r)))
			continue
		}

		distance := col - cursorX
		r := m.run.RuneAt(pos + distance)
		if r == ' ' {
			out.WriteByte(' ')
			continue
		}

		style := text(p.faint)
		switch {
		case distance <= futureNearDistance:
			style = text(p.ink)
		case distance <= futureMidDistance:
			style = text(p.muted)
		}

		out.WriteString(style.Render(string(r)))
	}

	return out.String()
}

type statusKind uint8

const (
	statusNone statusKind = iota
	statusHint
	statusMistake
	statusLayout
)

func (m Model) statusLine(p palette) (string, statusKind) {
	pendingRune, pending := rune(0), false
	if m.run != nil && m.run.Mode() == typing.ModeMultiline {
		pendingRune, pending = m.run.PendingMistake()
	}

	eraseHint := ""
	if pending {
		eraseHint = " · backspace стереть"
	}

	if m.latinStreak >= 2 {
		return text(p.warning).Render("× раскладка? включи йцукен" + eraseHint), statusLayout
	}

	if m.lastWrong != 0 {
		return text(p.error).Render("× не та клавиша: " + describeWrongRune(m.lastWrong) + eraseHint), statusMistake
	}

	if pending {
		return text(p.error).Render("× не та клавиша: " + describeWrongRune(pendingRune) + eraseHint), statusMistake
	}

	if m.hint != "" {
		return text(p.warning).Render(m.hint), statusHint
	}

	return "", statusNone
}
