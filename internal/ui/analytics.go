package ui

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tren-tui/internal/records"
	"tren-tui/internal/typing"
)

const (
	heatCellWidth    = 4
	heatColumns      = 12
	heatmapRows      = 3
	heatmapWidth     = heatCellWidth * heatColumns
	heatmapHeight    = 1 + heatmapRows
	heatWarningMin   = 2
	heatErrorMin     = 4
	heatCountDigits  = 2
	heatCountDisplay = "99"

	analyticsMaxWidth        = 104
	analyticsSideBySideWidth = 88
	analyticsColumnGap       = 4

	chartMinRows         = 2
	chartMaxRows         = 7
	chartHeaderLines     = 2
	chartXAxisHeight     = 1
	chartAxisGap         = 2 // space plus the vertical axis glyph
	chartFlatMinPad      = 10
	chartFlatPadRatio    = 0.1
	chartPadRatio        = 0.15
	chartTickDivisions   = 3
	axisIntegerThreshold = 10
	axisFractionDigits   = 1
	xLabelMinGap         = 2
	brailleBase          = rune(0x2800)
	chartMaxVisibleRuns  = 40
	xTickMinSpacing      = 6
	xTickMaxCount        = 6
)

const (
	dotLevelNone uint8 = iota
	dotLevelFill
	dotLevelLine
	dotLevelBest
	dotLevelSelected
)

var heatAlphabetRows = [heatmapRows]string{
	"йцукенгшщзхъ",
	"фывапролджэ",
	"ячсмитьбюё",
}

var brailleDotBits = [4][2]int{
	{0x01, 0x08},
	{0x02, 0x10},
	{0x04, 0x20},
	{0x40, 0x80},
}

type heatCell struct {
	label string
	key   rune
	blank bool
}

type chartPoint struct {
	x int
	y int
}

type brailleCanvas struct {
	rows   int
	cols   int
	levels []uint8
}

type chartViewState struct {
	offset int
	active int
}

type chartGeometry struct {
	width       int
	start       int
	end         int
	offset      int
	capacity    int
	labelW      int
	plotCols    int
	lo          float64
	hi          float64
	topLabel    string
	midLabel    string
	bottomLabel string
}

func heatCells() [heatmapRows][]heatCell {
	var rows [heatmapRows][]heatCell

	for rowIndex, alphabet := range heatAlphabetRows {
		for _, r := range alphabet {
			rows[rowIndex] = append(rows[rowIndex], heatCell{
				label: strings.ToUpper(string(r)),
				key:   r,
			})
		}
	}

	rows[1] = append(rows[1], heatCell{blank: true})
	rows[2] = append(rows[2],
		heatCell{label: "␣", key: ' '},
		heatCell{label: "…", key: typing.OtherSymbol},
	)

	return rows
}

func heatTotal(errors map[rune]int) int {
	total := 0
	for _, count := range errors {
		total += count
	}

	return total
}

func heatColor(p palette, count int) color.Color {
	switch {
	case count >= heatErrorMin:
		return p.error
	case count >= heatWarningMin:
		return p.warning
	case count >= 1:
		return p.accent
	default:
		return nil
	}
}

func heatCellContent(label string, count int) string {
	labelW := lipgloss.Width(label)
	if count <= 0 {
		return " " + label + spaces(heatCellWidth-1-labelW)
	}

	digits := strconv.Itoa(count)
	if len(digits) > heatCountDigits {
		digits = heatCountDisplay
	}

	return " " + label + spaces(heatCellWidth-1-labelW-len(digits)) + digits
}

func renderHeatCell(p palette, cell heatCell, count int) string {
	if cell.blank {
		return spaces(heatCellWidth)
	}

	content := heatCellContent(cell.label, count)
	if bg := heatColor(p, count); bg != nil {
		style := lipgloss.NewStyle().
			Foreground(p.accentInk).
			Background(bg).
			Bold(true)

		return style.Render(content)
	}

	return text(p.faint).Render(content)
}

func heatLegendChip(p palette, c color.Color, label string) string {
	style := lipgloss.NewStyle().
		Foreground(p.accentInk).
		Background(c).
		Bold(true)

	return style.Render(" " + label + " ")
}

func renderHeatLegend(p palette) string {
	gap := text(p.faint).Render(" ")

	return heatLegendChip(p, p.accent, "1") + gap +
		heatLegendChip(p, p.warning, "2-3") + gap +
		heatLegendChip(p, p.error, "4+")
}

// renderHeatmapBlock returns the heatmap title and three keyboard-like rows,
// each padded to width. Width must be at least heatmapWidth.
func renderHeatmapBlock(p palette, errors map[rune]int, width int) []string {
	return renderHeatmapBlockWithNote(p, errors, width, "ошибок нет")
}

func renderHeatmapBlockWithNote(p palette, errors map[rune]int, width int, emptyNote string) []string {
	title := text(p.muted).Render("ошибки по буквам")
	right := ""
	if heatTotal(errors) == 0 {
		right = text(p.faint).Render(emptyNote)
	} else {
		right = renderHeatLegend(p)
	}

	lines := []string{joinSides(width, title, right)}
	for _, row := range heatCells() {
		var b strings.Builder
		for _, cell := range row {
			b.WriteString(renderHeatCell(p, cell, errors[cell.key]))
		}

		lines = append(lines, padLine(b.String(), width))
	}

	return lines
}

// renderChartBlock returns the chart header (title plus global totals), the
// line chart itself and its x-axis labels. Height is always
// chartHeaderLines + rows + chartXAxisHeight and every line is padded to width.
func renderChartBlock(p palette, runs []records.Run, width, rows int) []string {
	return renderChartBlockWithState(p, runs, width, rows, chartViewState{offset: 0, active: -1})
}

func renderChartBlockWithState(p palette, runs []records.Run, width, rows int, state chartViewState) []string {
	if rows < chartMinRows {
		rows = chartMinRows
	}

	geo := computeChartGeometry(runs, width, state.offset)
	lines := make([]string, 0, chartHeaderLines+rows+chartXAxisHeight)
	lines = append(lines, renderChartHeader(p, runs, width, state)...)
	plot, xLabels := renderLineChart(p, runs, geo, rows, state.active)
	lines = append(lines, plot...)
	lines = append(lines, xLabels)

	return lines
}

func renderChartHeader(p palette, runs []records.Run, width int, state chartViewState) []string {
	title := text(p.muted).Render("скорость по забегам")
	if len(runs) == 0 {
		return []string{padLine(title, width), blank(width)}
	}

	summary := records.Summarize(runs)
	avgValue := bold(p.ink).Render(formatCPM(summary.AvgCPM))
	bestValue := bold(p.ink).Render(formatCPM(summary.BestCPM))
	avgFull := text(p.muted).Render("средняя ") + avgValue + text(p.muted).Render(" зн/мин")
	avgShort := text(p.muted).Render("средняя ") + avgValue
	bestFull := bold(p.ink).Render("● лучшая ") + bestValue + text(p.muted).Render(" зн/мин")
	bestShort := bold(p.ink).Render("● лучшая ") + bestValue
	bestPlain := bold(p.ink).Render("лучшая ") + bestValue

	sep := text(p.faint).Render(" · ")
	titleWidth := lipgloss.Width(title)
	avgRight := avgShort
	switch {
	case titleWidth+1+lipgloss.Width(avgFull)+3+lipgloss.Width(bestFull) <= width:
		avgRight = avgFull + sep + bestFull
	case titleWidth+1+lipgloss.Width(avgFull)+3+lipgloss.Width(bestShort) <= width:
		avgRight = avgFull + sep + bestShort
	case titleWidth+1+lipgloss.Width(avgShort)+3+lipgloss.Width(bestShort) <= width:
		avgRight = avgShort + sep + bestShort
	case titleWidth+1+lipgloss.Width(avgShort)+3+lipgloss.Width(bestPlain) <= width:
		avgRight = avgShort + sep + bestPlain
	case titleWidth+1+lipgloss.Width(avgFull) <= width:
		avgRight = avgFull
	}

	secondLine := chartTotalsLine(p, summary, width)
	if state.active >= 0 && state.active < len(runs) {
		secondLine = chartRunDetailLine(p, runs[state.active], state.active+1, width)
	}

	return []string{
		joinSides(width, title, avgRight),
		padLine(fitWidth(secondLine, width), width),
	}
}

func chartTotalsLine(p palette, summary records.Summary, width int) string {
	runsText := fmt.Sprintf("%d %s", summary.Runs, plural(summary.Runs, "забег", "забега", "забегов"))
	chars := charsLabel(summary.Chars)
	errs := errorsLabel(summary.Errors)
	acc := formatPercent(summary.Accuracy)

	variants := []string{
		fmt.Sprintf("всего %s · %s · %s · точность %s", runsText, chars, errs, acc),
		fmt.Sprintf("%s · %s · %s · точность %s", runsText, chars, errs, acc),
		fmt.Sprintf("%s · %s · %s · %s", runsText, chars, errs, acc),
		fmt.Sprintf("%s · %s · %s", runsText, chars, errs),
		fmt.Sprintf("%s · %s", runsText, chars),
	}

	totals := variants[len(variants)-1]
	for _, variant := range variants {
		if lipgloss.Width(variant) <= width {
			totals = variant
			break
		}
	}

	return text(p.muted).Render(totals)
}

func chartRunDetailLine(p palette, run records.Run, number, width int) string {
	sep := text(p.faint).Render(" · ")
	head := bold(p.accentHover).Render(fmt.Sprintf("● забег %d", number))
	speed := bold(p.ink).Render(formatCPM(run.CPM) + " зн/мин")
	chars := text(p.muted).Render("набрано ") + bold(p.ink).Render(strconv.Itoa(run.Chars))
	acc := text(p.muted).Render("точность ") + bold(p.ink).Render(formatPercent(run.Accuracy))

	full := head + sep + speed + sep + chars + sep + acc
	if run.Elapsed > 0 {
		timePart := text(p.muted).Render("время ") + bold(p.ink).Render(formatClock(run.Elapsed))
		withTime := full + sep + timePart
		if lipgloss.Width(withTime) <= width {
			return withTime
		}
	}

	variants := []string{
		full,
		head + sep + speed + sep + acc,
		head + sep + speed,
	}

	for _, variant := range variants {
		if lipgloss.Width(variant) <= width {
			return variant
		}
	}

	return variants[len(variants)-1]
}

func renderLineChart(p palette, runs []records.Run, geo chartGeometry, rows, active int) ([]string, string) {
	if len(runs) == 0 || geo.end <= geo.start {
		lines := make([]string, 0, rows)
		middle := rows / 2
		for row := 0; row < rows; row++ {
			if row == middle {
				lines = append(lines, centered(geo.width, text(p.muted).Render("пока нет забегов")))
				continue
			}

			lines = append(lines, blank(geo.width))
		}

		return lines, blank(geo.width)
	}

	window := runs[geo.start:geo.end]
	values := make([]float64, len(window))
	bestIndex := 0
	maxV := window[0].CPM
	for i, run := range window {
		values[i] = run.CPM
		if run.CPM > maxV {
			maxV = run.CPM
			bestIndex = i
		}
	}

	lo, hi := geo.lo, geo.hi
	topLabel, midLabel, bottomLabel := geo.topLabel, geo.midLabel, geo.bottomLabel

	midRow := -1
	if rows >= 3 {
		midRow = rows / 2
		if midRow <= 0 || midRow >= rows-1 {
			midRow = -1
		}
	}

	labelW := geo.labelW
	plotCols := geo.plotCols

	canvas := newBrailleCanvas(rows, plotCols)
	points := chartPoints(values, canvas.dotWidth(), canvas.dotHeight(), lo, hi)
	if len(points) == 1 {
		point := points[0]
		for dy := 0; dy <= 1; dy++ {
			for dx := 0; dx <= 1; dx++ {
				canvas.set(point.x+dx, point.y+dy)
			}
		}
	} else {
		for i := 1; i < len(points); i++ {
			canvas.line(points[i-1].x, points[i-1].y, points[i].x, points[i].y)
		}
	}

	canvas.fillBelowLine()

	if len(values) > 1 {
		bestX := chartPointX(bestIndex, len(values), canvas.dotWidth())
		bestY := chartValueY(maxV, canvas.dotHeight(), lo, hi)
		markChartPoint(canvas, bestX, bestY, dotLevelBest)
	}

	activeRel := active - geo.start
	if activeRel >= 0 && activeRel < len(window) {
		activeX := chartPointX(activeRel, len(values), canvas.dotWidth())
		activeY := chartValueY(window[activeRel].CPM, canvas.dotHeight(), lo, hi)
		markChartPoint(canvas, activeX, activeY, dotLevelSelected)
	}

	lines := make([]string, 0, rows)
	for row := 0; row < rows; row++ {
		label, axis := chartRowChrome(row, rows, midRow, topLabel, midLabel, bottomLabel)
		var b strings.Builder
		b.WriteString(text(p.muted).Render(padLeft(label, labelW)))
		b.WriteString(" ")
		b.WriteString(text(p.faint).Render(axis))

		for col := 0; col < plotCols; col++ {
			if glyph, level, ok := canvas.glyph(row, col); ok {
				b.WriteString(renderChartGlyph(p, glyph, level))
				continue
			}

			if row == rows-1 {
				b.WriteString(text(p.faint).Render("─"))
				continue
			}

			b.WriteByte(' ')
		}

		lines = append(lines, padLine(b.String(), geo.width))
	}

	xLabels := padLine(
		spaces(labelW+chartAxisGap)+text(p.faint).Render(padLine(xLabelsText(geo.start+1, geo.end, plotCols), plotCols)),
		geo.width,
	)

	return lines, xLabels
}

func markChartPoint(canvas *brailleCanvas, x, y int, level uint8) {
	// Draw a 2x2 marker centered inside the point's character cell so it stands
	// out from the line itself.
	cellX := (x / 2) * 2
	cellY := (y/4)*4 + 1
	for dy := 0; dy <= 1; dy++ {
		for dx := 0; dx <= 1; dx++ {
			canvas.setLevel(cellX+dx, cellY+dy, level)
		}
	}
}

func renderChartGlyph(p palette, glyph rune, level uint8) string {
	switch level {
	case dotLevelSelected:
		return bold(p.accentHover).Render(string(glyph))
	case dotLevelBest:
		return bold(p.ink).Render(string(glyph))
	case dotLevelLine:
		return bold(p.accent).Render(string(glyph))
	case dotLevelFill:
		return text(p.faint).Render(string(glyph))
	default:
		return text(p.muted).Render(string(glyph))
	}
}

func chartRowChrome(row, rows, midRow int, topLabel, midLabel, bottomLabel string) (string, string) {
	switch {
	case row == 0:
		return topLabel, "┤"
	case row == rows-1:
		return bottomLabel, "└"
	case row == midRow:
		return midLabel, "┤"
	default:
		return "", "│"
	}
}

func computeChartGeometry(runs []records.Run, width, desiredOffset int) chartGeometry {
	if width < 1 {
		width = 1
	}

	if len(runs) == 0 {
		plotCols := width - chartAxisGap - 1
		if plotCols < 1 {
			plotCols = 1
		}

		return chartGeometry{width: width, plotCols: plotCols}
	}

	minV, maxV := runs[0].CPM, runs[0].CPM
	for _, run := range runs[1:] {
		if run.CPM < minV {
			minV = run.CPM
		}

		if run.CPM > maxV {
			maxV = run.CPM
		}
	}

	lo, hi := chartBounds(minV, maxV)
	topLabel := formatAxisValue(hi)
	midLabel := formatAxisValue((lo + hi) / 2)
	bottomLabel := formatAxisValue(lo)

	labelW := lipgloss.Width(topLabel)
	if w := lipgloss.Width(bottomLabel); w > labelW {
		labelW = w
	}

	if w := lipgloss.Width(midLabel); w > labelW {
		labelW = w
	}

	plotCols := width - labelW - chartAxisGap
	if plotCols < 1 {
		plotCols = 1
	}

	capacity := plotCols * 2
	if capacity > chartMaxVisibleRuns {
		capacity = chartMaxVisibleRuns
	}

	if capacity < 1 {
		capacity = 1
	}

	n := len(runs)
	start := 0
	if n > capacity {
		if desiredOffset < 0 {
			start = n - capacity
		} else {
			start = desiredOffset
			if start < 0 {
				start = 0
			}

			if start > n-capacity {
				start = n - capacity
			}
		}
	}

	end := start + capacity
	if end > n {
		end = n
	}

	return chartGeometry{
		width:       width,
		start:       start,
		end:         end,
		offset:      start,
		capacity:    capacity,
		labelW:      labelW,
		plotCols:    plotCols,
		lo:          lo,
		hi:          hi,
		topLabel:    topLabel,
		midLabel:    midLabel,
		bottomLabel: bottomLabel,
	}
}

func xLabelsText(startRun, endRun, plotCols int) string {
	if plotCols <= 0 {
		return ""
	}

	if startRun > endRun {
		startRun, endRun = endRun, startRun
	}

	if startRun == endRun {
		label := strconv.Itoa(startRun)
		left := (plotCols - lipgloss.Width(label)) / 2
		if left < 0 {
			left = 0
		}

		return padLine(spaces(left)+label, plotCols)
	}

	first := strconv.Itoa(startRun)
	last := strconv.Itoa(endRun)
	lastStart := plotCols - lipgloss.Width(last)
	if lastStart < lipgloss.Width(first)+xLabelMinGap {
		left := (plotCols - lipgloss.Width(last)) / 2
		if left < 0 {
			left = 0
		}

		return padLine(spaces(left)+last, plotCols)
	}

	buf := []rune(spaces(plotCols))
	write := func(label string, col int) {
		for i, r := range label {
			if col+i >= 0 && col+i < len(buf) {
				buf[col+i] = r
			}
		}
	}

	write(first, 0)
	lastEnd := lipgloss.Width(first) - 1

	maxTicks := plotCols / xTickMinSpacing
	if maxTicks > xTickMaxCount {
		maxTicks = xTickMaxCount
	}

	if maxTicks < 2 {
		maxTicks = 2
	}

	ticks := chartTickValues(startRun, endRun, maxTicks)
	span := float64(endRun - startRun)
	for _, tick := range ticks {
		if tick <= startRun || tick >= endRun {
			continue
		}

		label := strconv.Itoa(tick)
		labelW := lipgloss.Width(label)
		pos := int(math.Round(float64(tick-startRun) / span * float64(plotCols-1)))
		col := pos - labelW/2
		if col < lastEnd+xLabelMinGap {
			col = lastEnd + xLabelMinGap
		}

		if col+labelW > lastStart-1 {
			continue
		}

		write(label, col)
		lastEnd = col + labelW - 1
	}

	write(last, lastStart)

	return string(buf)
}

func chartTickValues(startRun, endRun, maxTicks int) []int {
	if startRun >= endRun {
		return []int{startRun}
	}

	if maxTicks < 2 {
		maxTicks = 2
	}

	span := endRun - startRun
	raw := span / (maxTicks - 1)
	if raw < 1 {
		raw = 1
	}

	step := niceRunStep(raw)
	values := []int{startRun}
	for tick := ((startRun + step - 1) / step) * step; tick <= endRun; tick += step {
		if tick <= startRun {
			continue
		}

		if tick >= endRun {
			break
		}

		values = append(values, tick)
	}

	if values[len(values)-1] != endRun {
		values = append(values, endRun)
	}

	return values
}

func niceRunStep(raw int) int {
	if raw <= 1 {
		return 1
	}

	mag := 1
	for mag*10 <= raw {
		mag *= 10
	}

	switch {
	case raw <= mag:
		return mag
	case raw <= 2*mag:
		return 2 * mag
	case raw <= (5*mag)/2:
		return (5 * mag) / 2
	case raw <= 5*mag:
		return 5 * mag
	default:
		return 10 * mag
	}
}

func chartBounds(minV, maxV float64) (float64, float64) {
	if math.IsNaN(minV) || minV < 0 {
		minV = 0
	}

	if math.IsNaN(maxV) || maxV < minV {
		maxV = minV
	}

	if maxV-minV < 1e-9 {
		pad := math.Max(chartFlatMinPad, maxV*chartFlatPadRatio)
		lo := math.Max(0, minV-pad)
		hi := maxV + pad
		step := niceStep((hi - lo) / 2)
		lo = math.Floor(lo/step) * step
		hi = math.Ceil(hi/step) * step
		if hi <= lo {
			hi = lo + step
		}

		return lo, hi
	}

	span := maxV - minV
	pad := span * chartPadRatio
	lo := math.Max(0, minV-pad)
	hi := maxV + pad
	step := niceStep((hi - lo) / chartTickDivisions)
	lo = math.Floor(lo/step) * step
	hi = math.Ceil(hi/step) * step
	if hi <= lo {
		hi = lo + step
	}

	return lo, hi
}

func niceStep(raw float64) float64 {
	if raw <= 0 || math.IsNaN(raw) || math.IsInf(raw, 0) {
		return 1
	}

	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	norm := raw / mag
	switch {
	case norm <= 1:
		return mag
	case norm <= 2:
		return 2 * mag
	case norm <= 5:
		return 5 * mag
	default:
		return 10 * mag
	}
}

func formatAxisValue(v float64) string {
	if v >= axisIntegerThreshold || v == math.Trunc(v) {
		return formatCPM(v)
	}

	return strings.Replace(strconv.FormatFloat(v, 'f', axisFractionDigits, 64), ".", ",", 1)
}

func chartValueY(value float64, dotH int, lo, hi float64) int {
	if dotH < 1 {
		return 0
	}

	if hi <= lo {
		return dotH / 2
	}

	t := (hi - value) / (hi - lo)
	y := int(math.Round(t * float64(dotH-1)))
	if y < 0 {
		y = 0
	}

	if y >= dotH {
		y = dotH - 1
	}

	return y
}

func chartPointX(index, count, dotW int) int {
	if dotW < 1 {
		return 0
	}

	if count <= 1 {
		return (dotW - 1) / 2
	}

	x := int(math.Round(float64(index) * float64(dotW-1) / float64(count-1)))
	if x < 0 {
		x = 0
	}

	if x >= dotW {
		x = dotW - 1
	}

	return x
}

func chartPoints(values []float64, dotW, dotH int, lo, hi float64) []chartPoint {
	if len(values) == 0 || dotW < 1 || dotH < 1 {
		return nil
	}

	n := len(values)
	if n == 1 {
		return []chartPoint{{x: chartPointX(0, 1, dotW), y: chartValueY(values[0], dotH, lo, hi)}}
	}

	if n <= dotW {
		points := make([]chartPoint, n)
		for i, v := range values {
			points[i] = chartPoint{x: chartPointX(i, n, dotW), y: chartValueY(v, dotH, lo, hi)}
		}

		return points
	}

	sums := make([]float64, dotW)
	counts := make([]int, dotW)
	for i, v := range values {
		x := chartPointX(i, n, dotW)
		sums[x] += v
		counts[x]++
	}

	points := make([]chartPoint, 0, dotW)
	for x := 0; x < dotW; x++ {
		if counts[x] == 0 {
			continue
		}

		points = append(points, chartPoint{x: x, y: chartValueY(sums[x]/float64(counts[x]), dotH, lo, hi)})
	}

	return points
}

func newBrailleCanvas(rows, cols int) *brailleCanvas {
	return &brailleCanvas{
		rows:   rows,
		cols:   cols,
		levels: make([]uint8, rows*4*cols*2),
	}
}

func (c *brailleCanvas) dotWidth() int {
	return c.cols * 2
}

func (c *brailleCanvas) dotHeight() int {
	return c.rows * 4
}

func (c *brailleCanvas) set(x, y int) {
	c.setLevel(x, y, dotLevelLine)
}

func (c *brailleCanvas) setLevel(x, y int, level uint8) {
	if x < 0 || y < 0 || x >= c.dotWidth() || y >= c.dotHeight() {
		return
	}

	index := y*c.dotWidth() + x
	if level > c.levels[index] {
		c.levels[index] = level
	}
}

func (c *brailleCanvas) levelAt(x, y int) uint8 {
	if x < 0 || y < 0 || x >= c.dotWidth() || y >= c.dotHeight() {
		return dotLevelNone
	}

	return c.levels[y*c.dotWidth()+x]
}

func (c *brailleCanvas) line(x0, y0, x1, y1 int) {
	dx := intAbs(x1 - x0)
	dy := intAbs(y1 - y0)
	sx := 1
	if x0 > x1 {
		sx = -1
	}

	sy := 1
	if y0 > y1 {
		sy = -1
	}

	err := dx - dy
	for {
		c.set(x0, y0)
		if x0 == x1 && y0 == y1 {
			return
		}

		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}

		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// fillBelowLine shades the area under the plotted curve with faint dots while
// keeping the bottom text row free for the x-axis baseline.
func (c *brailleCanvas) fillBelowLine() {
	baselineDotY := (c.rows - 1) * 4
	for x := 0; x < c.dotWidth(); x++ {
		top := -1
		for y := 0; y < c.dotHeight(); y++ {
			if c.levelAt(x, y) >= dotLevelLine {
				top = y
				break
			}
		}

		if top < 0 {
			continue
		}

		for y := top + 1; y < c.dotHeight() && y < baselineDotY; y++ {
			if (x+y)%2 == 0 {
				c.setLevel(x, y, dotLevelFill)
			}
		}
	}
}

func (c *brailleCanvas) glyph(row, col int) (rune, uint8, bool) {
	mask := 0
	level := dotLevelNone
	baseX := col * 2
	baseY := row * 4
	for dy := 0; dy < 4; dy++ {
		for dx := 0; dx < 2; dx++ {
			dotLevel := c.levelAt(baseX+dx, baseY+dy)
			if dotLevel == dotLevelNone {
				continue
			}

			mask |= brailleDotBits[dy][dx]
			if dotLevel > level {
				level = dotLevel
			}
		}
	}

	if mask == 0 {
		return 0, dotLevelNone, false
	}

	return brailleBase + rune(mask), level, true
}

func intAbs(v int) int {
	if v < 0 {
		return -v
	}

	return v
}

func padLeft(s string, width int) string {
	if w := lipgloss.Width(s); w < width {
		return spaces(width-w) + s
	}

	return s
}

func fitWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}

	if lipgloss.Width(s) > width {
		return ansi.Truncate(s, width, "…")
	}

	return s
}

func joinSides(width int, left, right string) string {
	left = fitWidth(left, width)
	if right == "" {
		return padLine(left, width)
	}

	leftW := lipgloss.Width(left)
	rightW := lipgloss.Width(right)
	if leftW+1+rightW > width {
		return padLine(left, width)
	}

	return padLine(left+spaces(width-leftW-rightW)+right, width)
}
