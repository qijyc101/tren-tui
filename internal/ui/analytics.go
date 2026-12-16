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
	rows int
	cols int
	dots []bool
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
	if rows < chartMinRows {
		rows = chartMinRows
	}

	lines := make([]string, 0, chartHeaderLines+rows+chartXAxisHeight)
	lines = append(lines, renderChartHeader(p, runs, width)...)
	plot, xLabels := renderLineChart(p, runs, width, rows)
	lines = append(lines, plot...)
	lines = append(lines, xLabels)

	return lines
}

func renderChartHeader(p palette, runs []records.Run, width int) []string {
	title := text(p.muted).Render("скорость по забегам")
	if len(runs) == 0 {
		return []string{padLine(title, width), blank(width)}
	}

	summary := records.Summarize(runs)
	avgValue := bold(p.ink).Render(formatCPM(summary.AvgCPM))
	avgFull := text(p.muted).Render("средняя ") + avgValue + text(p.muted).Render(" зн/мин")
	avgShort := text(p.muted).Render("средняя ") + avgValue

	avg := avgFull
	if lipgloss.Width(title)+1+lipgloss.Width(avgFull) > width {
		avg = avgShort
	}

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

	return []string{
		joinSides(width, title, avg),
		padLine(fitWidth(text(p.muted).Render(totals), width), width),
	}
}

func renderLineChart(p palette, runs []records.Run, width, rows int) ([]string, string) {
	if len(runs) == 0 {
		lines := make([]string, 0, rows)
		middle := rows / 2
		for row := 0; row < rows; row++ {
			if row == middle {
				lines = append(lines, centered(width, text(p.muted).Render("пока нет забегов")))
				continue
			}

			lines = append(lines, blank(width))
		}

		return lines, blank(width)
	}

	values := make([]float64, len(runs))
	minV, maxV := runs[0].CPM, runs[0].CPM
	for i, run := range runs {
		values[i] = run.CPM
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

	midRow := -1
	if rows >= 3 {
		midRow = rows / 2
		if midRow <= 0 || midRow >= rows-1 {
			midRow = -1
		}
	}

	labelW := lipgloss.Width(topLabel)
	if w := lipgloss.Width(bottomLabel); w > labelW {
		labelW = w
	}

	if midRow >= 0 {
		if w := lipgloss.Width(midLabel); w > labelW {
			labelW = w
		}
	}

	plotCols := width - labelW - chartAxisGap
	if plotCols < 1 {
		plotCols = 1
	}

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

	lines := make([]string, 0, rows)
	for row := 0; row < rows; row++ {
		label, axis := chartRowChrome(row, rows, midRow, topLabel, midLabel, bottomLabel)
		var b strings.Builder
		b.WriteString(text(p.muted).Render(padLeft(label, labelW)))
		b.WriteString(" ")
		b.WriteString(text(p.faint).Render(axis))

		for col := 0; col < plotCols; col++ {
			if glyph, ok := canvas.glyph(row, col); ok {
				b.WriteString(text(p.accent).Render(string(glyph)))
				continue
			}

			if row == rows-1 {
				b.WriteString(text(p.faint).Render("─"))
				continue
			}

			b.WriteByte(' ')
		}

		lines = append(lines, padLine(b.String(), width))
	}

	xLabels := padLine(
		spaces(labelW+chartAxisGap)+text(p.faint).Render(padLine(xLabelsText(len(runs), plotCols), plotCols)),
		width,
	)

	return lines, xLabels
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

func xLabelsText(count, plotCols int) string {
	last := strconv.Itoa(count)
	if count <= 1 || lipgloss.Width(last)+xLabelMinGap > plotCols {
		label := "1"
		if count > 1 {
			label = last
		}

		left := (plotCols - lipgloss.Width(label)) / 2
		if left < 0 {
			left = 0
		}

		return padLine(spaces(left)+label, plotCols)
	}

	return "1" + spaces(plotCols-1-lipgloss.Width(last)) + last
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

func chartPoints(values []float64, dotW, dotH int, lo, hi float64) []chartPoint {
	if len(values) == 0 || dotW < 1 || dotH < 1 {
		return nil
	}

	valueY := func(v float64) int {
		if hi <= lo {
			return dotH / 2
		}

		t := (hi - v) / (hi - lo)
		y := int(math.Round(t * float64(dotH-1)))
		if y < 0 {
			y = 0
		}

		if y >= dotH {
			y = dotH - 1
		}

		return y
	}

	n := len(values)
	if n == 1 {
		return []chartPoint{{x: (dotW - 1) / 2, y: valueY(values[0])}}
	}

	if n <= dotW {
		points := make([]chartPoint, n)
		for i, v := range values {
			x := int(math.Round(float64(i) * float64(dotW-1) / float64(n-1)))
			points[i] = chartPoint{x: x, y: valueY(v)}
		}

		return points
	}

	sums := make([]float64, dotW)
	counts := make([]int, dotW)
	for i, v := range values {
		x := int(math.Round(float64(i) * float64(dotW-1) / float64(n-1)))
		if x < 0 {
			x = 0
		}

		if x >= dotW {
			x = dotW - 1
		}

		sums[x] += v
		counts[x]++
	}

	points := make([]chartPoint, 0, dotW)
	for x := 0; x < dotW; x++ {
		if counts[x] == 0 {
			continue
		}

		points = append(points, chartPoint{x: x, y: valueY(sums[x] / float64(counts[x]))})
	}

	return points
}

func newBrailleCanvas(rows, cols int) *brailleCanvas {
	return &brailleCanvas{
		rows: rows,
		cols: cols,
		dots: make([]bool, rows*4*cols*2),
	}
}

func (c *brailleCanvas) dotWidth() int {
	return c.cols * 2
}

func (c *brailleCanvas) dotHeight() int {
	return c.rows * 4
}

func (c *brailleCanvas) set(x, y int) {
	if x < 0 || y < 0 || x >= c.dotWidth() || y >= c.dotHeight() {
		return
	}

	c.dots[y*c.dotWidth()+x] = true
}

func (c *brailleCanvas) at(x, y int) bool {
	if x < 0 || y < 0 || x >= c.dotWidth() || y >= c.dotHeight() {
		return false
	}

	return c.dots[y*c.dotWidth()+x]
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

func (c *brailleCanvas) glyph(row, col int) (rune, bool) {
	mask := 0
	baseX := col * 2
	baseY := row * 4
	for dy := 0; dy < 4; dy++ {
		for dx := 0; dx < 2; dx++ {
			if c.at(baseX+dx, baseY+dy) {
				mask |= brailleDotBits[dy][dx]
			}
		}
	}

	if mask == 0 {
		return 0, false
	}

	return brailleBase + rune(mask), true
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
