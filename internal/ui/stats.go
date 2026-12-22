package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/records"
	"tren-tui/internal/typing"
)

const (
	digitHeight         = 5
	heroColumnGap       = 3
	metricsGap          = 2
	metricsMinCellWidth = 11
	metricsMaxCellWidth = 14
	fullStatsMinWidth   = 68
	recordLabelText     = "личный рекорд"
	emptyRecordNotice   = "рекорд не записан - ни одного знака"
	topErrorLetters     = 5

	compactChartRows       = 4
	stackedDigitsChartRows = 6
	sectionGapCap          = 2
	compactSummaryHeight   = 2
	progressSummaryHeight  = 3
	digitsBaseLines        = 1 + digitHeight + 2 + 1 + 1 // status, digits, metrics, record/top, buttons
)

var digitGlyphs = map[rune][digitHeight]string{
	'0': {"███", "█ █", "█ █", "█ █", "███"},
	'1': {" █ ", "██ ", " █ ", " █ ", "███"},
	'2': {"███", "  █", "███", "█  ", "███"},
	'3': {"███", "  █", "███", "  █", "███"},
	'4': {"█ █", "█ █", "███", "  █", "  █"},
	'5': {"███", "█  ", "███", "  █", "███"},
	'6': {"███", "█  ", "███", "█ █", "███"},
	'7': {"███", "  █", "  █", "  █", "  █"},
	'8': {"███", "█ █", "███", "█ █", "███"},
	'9': {"███", "█ █", "███", "  █", "███"},
}

type statsLayout struct {
	bodyHeight int
	blockWidth int
	sideBySide bool
	digits     bool
	chartRows  int
}

func (m Model) statsScreen() string {
	p := m.p

	header := headerLines(m.width, p, renderWordmark(p), "")

	hints := []keyHint{
		{key: "esc", label: "в меню"},
		{key: "q/ctrl+c", label: "выход"},
	}
	if m.statsFromHome && len(m.history) > 0 {
		hints = []keyHint{
			{key: "esc", label: "в меню"},
			{key: "график", label: "колесо/мышь"},
			{key: "q/ctrl+c", label: "выход"},
		}
	} else if !m.statsFromHome && len(m.runSamples) > 0 {
		hints = []keyHint{
			{key: "esc", label: "в меню"},
			{key: "график", label: "наведение"},
			{key: "q/ctrl+c", label: "выход"},
		}
	}

	footer := footerLines(m.width, p, renderHints(p, hints...), "")

	body := m.statsBody(p)
	if m.statsFromHome {
		body = m.progressBody(p)
	}

	return composeScreen(m.width, m.height, header, footer, body)
}

func (m Model) statsCompact() bool {
	return !m.statsLayout().digits
}

// statsLayout chooses the densest layout that fits the current terminal:
// block digits only appear when the analytics blocks still fit below them, and
// heatmap and chart sit side by side on wide terminals.
func (m Model) statsLayout() statsLayout {
	inner := m.width - 2*sideMargin
	if inner < 1 {
		inner = 1
	}

	bodyHeight := m.height - screenChromeLines
	if bodyHeight < 1 {
		bodyHeight = 1
	}

	blockWidth := inner
	if blockWidth > analyticsMaxWidth {
		blockWidth = analyticsMaxWidth
	}

	sideBySide := blockWidth >= analyticsSideBySideWidth
	noticeLines := 0
	if m.notice != "" {
		noticeLines = 1
	}

	analyticsConst := heatmapHeight + chartHeaderLines + chartXAxisHeight
	if sideBySide {
		analyticsConst = chartHeaderLines + chartXAxisHeight
	}

	digits := false
	if m.width >= fullStatsMinWidth {
		if bodyHeight-(digitsBaseLines+noticeLines)-analyticsConst >= chartMinRows {
			digits = true
		}
	}

	summaryLines := compactSummaryHeight
	if m.statsFromHome {
		summaryLines = progressSummaryHeight
	}

	base := 1 + summaryLines + 1 + noticeLines // head, summary, buttons
	preferredRows := compactChartRows
	if digits {
		base = digitsBaseLines + noticeLines
		preferredRows = stackedDigitsChartRows
	}

	if sideBySide {
		preferredRows = chartMaxRows
	}

	maxRows := bodyHeight - base - analyticsConst
	if maxRows < chartMinRows {
		maxRows = chartMinRows
	}

	rows := preferredRows
	if rows > maxRows {
		rows = maxRows
	}

	if rows < chartMinRows {
		rows = chartMinRows
	}

	return statsLayout{
		bodyHeight: bodyHeight,
		blockWidth: blockWidth,
		sideBySide: sideBySide,
		digits:     digits,
		chartRows:  rows,
	}
}

func (m Model) statsBody(p palette) []string {
	layout := m.statsLayout()
	stats := m.result
	width := layout.blockWidth

	var sections [][]string

	if layout.digits {
		recordLines := []string{m.resultRecordLine(p)}
		if m.notice != "" {
			recordLines = append(recordLines, text(p.warning).Render("! "+m.notice))
		}

		sections = append(sections, []string{renderOverline(p, "забег завершён")})
		sections = append(sections, renderHeroDigits(p, formatCPM(stats.CPM), "скорость"))
		sections = append(sections, renderMetrics(p, stats, m.width-2*sideMargin))
		sections = append(sections, recordLines)
	} else {
		head := joinSides(width, renderOverline(p, "забег завершён"), m.compactRecordSummary(p))
		sections = append(sections, []string{head})
		sections = append(sections, compactSummaryLines(p, stats, width))

		if m.notice != "" {
			sections = append(sections, []string{padLine(text(p.warning).Render("! "+m.notice), width)})
		}
	}

	if layout.sideBySide {
		sections = append(sections, m.analyticsSideBySide(p, width, layout.chartRows, m.heat, "ошибок нет"))
	} else {
		sections = append(sections, renderHeatmapBlock(p, m.heat, width))
		sections = append(sections, markChartZone(m.analyticsChartLines(width, layout.chartRows)))
	}

	sections = append(sections, []string{m.statsButtons(p)})

	return joinSections(sections, layout.bodyHeight)
}

func renderHeroDigits(p palette, value, label string) []string {
	digits := renderDigits(value, p)
	labelWidth := max(lipgloss.Width(label), lipgloss.Width("зн/мин"))
	labels := []string{
		centered(labelWidth, bold(p.ink).Render("зн/мин")),
		blank(labelWidth),
		centered(labelWidth, text(p.muted).Render(label)),
	}

	return joinColumns(digits, heroColumnGap, labels)
}

// progressBody is the statistics screen opened from the home screen: it has
// no current run, so the hero shows the personal best and the heatmap sums
// mistakes across every saved run.
func (m Model) progressBody(p palette) []string {
	if len(m.history) == 0 {
		return []string{
			renderOverline(p, "статистика"),
			"",
			text(p.muted).Render("пока нет забегов"),
			"",
			m.statsButtons(p),
		}
	}

	layout := m.statsLayout()
	summary := records.Summarize(m.history)
	heat := records.AggregateHeat(m.history)
	heatNote := "ошибок нет"
	if summary.Errors > 0 && heatTotal(heat) == 0 {
		heatNote = "нет разбивки по буквам"
	}

	width := layout.blockWidth

	var sections [][]string

	if layout.digits {
		best := m.best.CPM
		if !m.hasBest {
			best = summary.BestCPM
		}

		topLine := fitWidth(topErrorsLine(p, m.history, summary, heat), width)
		sections = append(sections, []string{renderOverline(p, "статистика")})
		sections = append(sections, renderHeroDigits(p, formatCPM(best), "лучший рекорд"))
		sections = append(sections, renderProgressMetrics(p, summary, m.width-2*sideMargin))
		sections = append(sections, []string{padLine(topLine, width)})
	} else {
		head := joinSides(width, renderOverline(p, "статистика"), m.progressRecordSummary(p, summary))
		sections = append(sections, []string{head})
		sections = append(sections, progressSummaryLines(p, summary, m.history, heat, width))
	}

	if layout.sideBySide {
		sections = append(sections, m.analyticsSideBySide(p, width, layout.chartRows, heat, heatNote))
	} else {
		sections = append(sections, renderHeatmapBlockWithNote(p, heat, width, heatNote))
		sections = append(sections, markChartZone(m.analyticsChartLines(width, layout.chartRows)))
	}

	sections = append(sections, []string{m.statsButtons(p)})

	return joinSections(sections, layout.bodyHeight)
}

func (m Model) progressRecordSummary(p palette, summary records.Summary) string {
	best := m.best.CPM
	if !m.hasBest {
		best = summary.BestCPM
	}

	return bold(p.accent).Render("● лучший рекорд") + text(p.faint).Render(" · ") +
		bold(p.ink).Render(formatCPM(best)+" зн/мин")
}

func progressSummaryLines(p palette, summary records.Summary, runs []records.Run, heat map[rune]int, width int) []string {
	errStyle := bold(p.ink)
	if summary.Errors > 0 {
		errStyle = bold(p.error)
	}

	sep := text(p.faint).Render(" · ")

	line1 := text(p.muted).Render("забегов ") + bold(p.ink).Render(strconv.Itoa(summary.Runs)) + sep +
		text(p.muted).Render("набрано ") + bold(p.ink).Render(strconv.Itoa(summary.Chars)) + sep +
		text(p.muted).Render("ошибки ") + errStyle.Render(strconv.Itoa(summary.Errors))

	buildLine2 := func(withUnit bool) string {
		speed := text(p.muted).Render("средняя ") + bold(p.ink).Render(formatCPM(summary.AvgCPM))
		if withUnit {
			speed += " " + bold(p.ink).Render("зн/мин")
		}

		return text(p.muted).Render("точность ") + bold(p.ink).Render(formatPercent(summary.Accuracy)) + sep +
			text(p.muted).Render("время ") + bold(p.ink).Render(formatClock(summary.Elapsed)) + sep +
			speed
	}

	line2 := buildLine2(true)
	if lipgloss.Width(line2) > width {
		line2 = buildLine2(false)
	}

	line3 := topErrorsLine(p, runs, summary, heat)

	return []string{
		padLine(fitWidth(line1, width), width),
		padLine(fitWidth(line2, width), width),
		padLine(fitWidth(line3, width), width),
	}
}

func topErrorsLine(p palette, runs []records.Run, summary records.Summary, heat map[rune]int) string {
	prefix := text(p.muted).Render("топ 5 ошибок: ")
	top := records.TopLetterErrors(runs, topErrorLetters)
	if len(top) == 0 {
		note := "нет ошибок по буквам"
		if summary.Errors > 0 && heatTotal(heat) == 0 {
			note = "нет разбивки по буквам"
		}

		return prefix + text(p.faint).Render(note)
	}

	parts := make([]string, 0, len(top))
	for _, entry := range top {
		label := strings.ToUpper(string(entry.Letter))
		parts = append(parts, bold(p.ink).Render(label)+" "+bold(p.error).Render(strconv.Itoa(entry.Count)))
	}

	return prefix + strings.Join(parts, text(p.faint).Render(" · "))
}

func renderProgressMetrics(p palette, summary records.Summary, innerWidth int) []string {
	values := []string{
		strconv.Itoa(summary.Runs),
		strconv.Itoa(summary.Chars),
		strconv.Itoa(summary.Errors),
		formatPercent(summary.Accuracy),
		formatClock(summary.Elapsed),
	}

	labels := []string{"забегов", "набрано", "ошибки", "точность", "время"}

	return renderMetricsGrid(p, values, labels, 2, innerWidth)
}

func compactSummaryLines(p palette, stats typing.Stats, width int) []string {
	errStyle := bold(p.ink)
	if stats.Errors > 0 {
		errStyle = bold(p.error)
	}

	sep := text(p.faint).Render(" · ")

	buildLine1 := func(withUnit bool) string {
		speed := text(p.muted).Render("скорость ") + bold(p.accent).Render(formatCPM(stats.CPM))
		if withUnit {
			speed += " " + bold(p.ink).Render("зн/мин")
		}

		return speed + sep +
			text(p.muted).Render("набрано ") + bold(p.ink).Render(strconv.Itoa(stats.Chars)) + sep +
			text(p.muted).Render("ошибки ") + errStyle.Render(strconv.Itoa(stats.Errors))
	}

	line1 := buildLine1(true)
	if lipgloss.Width(line1) > width {
		line1 = buildLine1(false)
	}

	line2 := text(p.muted).Render("точность ") + bold(p.ink).Render(formatPercent(stats.Accuracy)) + sep +
		text(p.muted).Render("время ") + bold(p.ink).Render(formatClock(stats.Elapsed))

	return []string{
		padLine(fitWidth(line1, width), width),
		padLine(fitWidth(line2, width), width),
	}
}

func (m Model) compactRecordSummary(p palette) string {
	sep := text(p.faint).Render(" · ")

	switch {
	case m.newRecord:
		line := bold(p.accent).Render("● новый рекорд")
		if m.prevHasBest {
			diff := int(math.Round(m.result.CPM)) - int(math.Round(m.prevBest.CPM))
			if diff < 1 {
				diff = 1
			}

			line += sep + text(p.muted).Render(fmt.Sprintf("+%d зн/мин", diff))
		}

		return line
	case m.hasBest:
		return text(p.muted).Render("рекорд ") + bold(p.ink).Render(formatCPM(m.best.CPM)+" зн/мин")
	default:
		return text(p.muted).Render("рекорд не записан")
	}
}

func (m Model) analyticsSideBySide(p palette, width, rows int, heatErrors map[rune]int, heatNote string) []string {
	heat := renderHeatmapBlockWithNote(p, heatErrors, heatmapWidth, heatNote)
	chartWidth := width - heatmapWidth - analyticsColumnGap
	if chartWidth < 1 {
		chartWidth = 1
	}

	chart := markChartZone(m.analyticsChartLines(chartWidth, rows))
	height := max(len(heat), len(chart))
	lines := make([]string, height)
	for i := 0; i < height; i++ {
		left := blank(heatmapWidth)
		if i < len(heat) {
			left = padLine(heat[i], heatmapWidth)
		}

		right := blank(chartWidth)
		if i < len(chart) {
			right = chart[i]
		}

		lines[i] = left + spaces(analyticsColumnGap) + right
	}

	return lines
}

func joinSections(sections [][]string, bodyHeight int) []string {
	total := 0
	for _, section := range sections {
		total += len(section)
	}

	spare := bodyHeight - total
	if spare < 0 {
		spare = 0
	}

	gaps := make([]int, 0, max(len(sections)-1, 0))
	for i := 0; i < len(sections)-1; i++ {
		gaps = append(gaps, 0)
	}

	for spare > 0 {
		placed := false
		for i := range gaps {
			if spare == 0 {
				break
			}

			if gaps[i] < sectionGapCap {
				gaps[i]++
				spare--
				placed = true
			}
		}

		if !placed {
			break
		}
	}

	out := make([]string, 0, total+len(gaps))
	for i, section := range sections {
		out = append(out, section...)
		if i < len(gaps) {
			for j := 0; j < gaps[i]; j++ {
				out = append(out, "")
			}
		}
	}

	return out
}

func renderDigits(value string, p palette) []string {
	lines := make([]string, digitHeight)
	hasGlyph := false

	for _, r := range value {
		glyph, ok := digitGlyphs[r]
		if !ok {
			continue
		}

		for row := 0; row < digitHeight; row++ {
			if hasGlyph {
				lines[row] += " "
			}

			lines[row] += glyph[row]
		}

		hasGlyph = true
	}

	if !hasGlyph {
		return renderDigits("0", p)
	}

	for i := range lines {
		lines[i] = text(p.accent).Render(lines[i])
	}

	return lines
}

func joinColumns(left []string, gap int, right []string) []string {
	height := max(len(left), len(right))
	leftWidth := widestLine(left)
	rightWidth := widestLine(right)

	leftTop := (height - len(left)) / 2
	rightTop := (height - len(right)) / 2

	out := make([]string, height)
	for row := 0; row < height; row++ {
		leftPart := blank(leftWidth)
		if idx := row - leftTop; idx >= 0 && idx < len(left) {
			leftPart = padLine(left[idx], leftWidth)
		}

		rightPart := blank(rightWidth)
		if idx := row - rightTop; idx >= 0 && idx < len(right) {
			rightPart = padLine(right[idx], rightWidth)
		}

		out[row] = leftPart + spaces(gap) + rightPart
	}

	return out
}

func widestLine(lines []string) int {
	width := 0
	for _, line := range lines {
		if w := lipgloss.Width(line); w > width {
			width = w
		}
	}

	return width
}

func renderMetrics(p palette, stats typing.Stats, innerWidth int) []string {
	values := []string{
		strconv.Itoa(stats.Chars),
		strconv.Itoa(stats.Errors),
		formatPercent(stats.Accuracy),
		formatClock(stats.Elapsed),
	}

	labels := []string{"набрано", "ошибки", "точность", "время"}

	return renderMetricsGrid(p, values, labels, 1, innerWidth)
}

func renderMetricsGrid(p palette, values, labels []string, errorIndex, innerWidth int) []string {
	columns := len(values)
	if columns < 1 {
		columns = 1
	}

	cellWidth := (innerWidth - (columns-1)*metricsGap) / columns
	if cellWidth > metricsMaxCellWidth {
		cellWidth = metricsMaxCellWidth
	}

	if cellWidth < metricsMinCellWidth {
		cellWidth = metricsMinCellWidth
	}

	valueStyles := make([]lipgloss.Style, len(values))
	for i := range valueStyles {
		valueStyles[i] = bold(p.ink)
	}

	if errorIndex >= 0 && errorIndex < len(values) && values[errorIndex] != "0" {
		valueStyles[errorIndex] = bold(p.error)
	}

	labelStyles := make([]lipgloss.Style, len(labels))
	for i := range labelStyles {
		labelStyles[i] = text(p.muted)
	}

	return []string{
		renderStyledMetricCells(values, valueStyles, cellWidth),
		renderStyledMetricCells(labels, labelStyles, cellWidth),
	}
}

func renderStyledMetricCells(cells []string, styles []lipgloss.Style, cellWidth int) string {
	parts := make([]string, 0, len(cells))
	for i, cell := range cells {
		style := lipgloss.NewStyle()
		if i < len(styles) {
			style = styles[i]
		}

		parts = append(parts, centered(cellWidth, style.Render(cell)))
	}

	return joinWithSpaces(parts, metricsGap)
}

func joinWithSpaces(parts []string, gap int) string {
	out := ""
	for i, part := range parts {
		if i > 0 {
			out += spaces(gap)
		}

		out += part
	}

	return out
}

func (m Model) resultRecordLine(p palette) string {
	stats := m.result
	sep := text(p.faint).Render("  ·  ")

	if stats.Chars > 0 && stats.Elapsed < minRankedRunDuration {
		if m.hasBest {
			return text(p.muted).Render(recordLabelText) + "  " +
				bold(p.ink).Render(formatCPM(m.best.CPM)+" зн/мин")
		}

		return text(p.muted).Render("рекорд не записан - забег короче минуты")
	}

	switch {
	case m.newRecord:
		detail := "первый забег в копилке"
		if m.prevHasBest {
			diff := int(math.Round(stats.CPM)) - int(math.Round(m.prevBest.CPM))
			if diff < 1 {
				diff = 1
			}

			detail = fmt.Sprintf("+%d зн/мин к прошлому", diff)
		}

		return bold(p.accent).Render("● новый рекорд") + sep + text(p.muted).Render(detail)

	case m.hasBest:
		line := text(p.muted).Render(recordLabelText) + "  " +
			bold(p.ink).Render(formatCPM(m.best.CPM)+" зн/мин")

		detail := ""
		if stats.Chars == 0 {
			detail = "забег без знаков"
		} else {
			diff := int(math.Round(m.best.CPM)) - int(math.Round(stats.CPM))
			if diff > 0 {
				detail = fmt.Sprintf("до рекорда %d зн/мин", diff)
			} else {
				detail = "вплотную к рекорду"
			}
		}

		return line + sep + text(p.muted).Render(detail)

	default:
		return text(p.muted).Render(emptyRecordNotice)
	}
}

func (m Model) statsButtons(p palette) string {
	againLabel := "ещё забег"
	if m.statsFromHome {
		againLabel = "начать забег"
	}

	again := zone.Mark(zoneAgain, renderButton(p, againLabel, "enter ↵", statsAgainWidth, buttonPrimary, m.hoverZone == zoneAgain))
	menu := zone.Mark(zoneMenu, renderButton(p, "в меню", "esc", statsMenuWidth, buttonGhost, m.hoverZone == zoneMenu))
	exit := zone.Mark(zoneExit, renderButton(p, "выход", "q/ctrl+c", statsExitWidth, buttonGhost, m.hoverZone == zoneExit))

	gap := spaces(buttonGap)
	minWidth := lipgloss.Width(again) + lipgloss.Width(menu) + lipgloss.Width(exit) + 2*buttonGap
	if inner := m.width - 2*sideMargin; minWidth > inner {
		gap = spaces(1)
	}

	return again + gap + menu + gap + exit
}
