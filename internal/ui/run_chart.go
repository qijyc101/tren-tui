package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/typing"
)

const (
	runChartTargetBuckets = 20
	runChartTitle         = "скорость по времени"
	runChartHoverHint     = "наведи на график"
	timeTickMinSpacing    = 8
)

var runChartBucketSteps = []time.Duration{
	time.Second,
	2 * time.Second,
	5 * time.Second,
	10 * time.Second,
	15 * time.Second,
	30 * time.Second,
	time.Minute,
	2 * time.Minute,
	5 * time.Minute,
	10 * time.Minute,
	15 * time.Minute,
	30 * time.Minute,
	time.Hour,
}

type runSpeedSample struct {
	Start time.Duration
	End   time.Duration
	CPM   float64
	Chars int
	Text  string
}

func buildRunSpeedSamples(events []typing.TypedRune, elapsed time.Duration) []runSpeedSample {
	if elapsed <= 0 {
		return nil
	}

	step := runBucketDuration(elapsed)
	count := int((elapsed + step - 1) / step)
	if count < 1 {
		count = 1
	}

	samples := make([]runSpeedSample, count)
	builders := make([]strings.Builder, count)
	for i := range samples {
		start := time.Duration(i) * step
		end := start + step
		if end > elapsed {
			end = elapsed
		}

		samples[i] = runSpeedSample{Start: start, End: end}
	}

	for _, event := range events {
		index := int(event.At / step)
		if event.At < 0 || index < 0 {
			index = 0
		}

		if index >= count {
			index = count - 1
		}

		builders[index].WriteRune(event.Rune)
		samples[index].Chars++
	}

	minutes := step.Minutes()
	for i := range samples {
		samples[i].Text = builders[i].String()
		if minutes > 0 {
			samples[i].CPM = float64(samples[i].Chars) / minutes
		}
	}

	return samples
}

func runBucketDuration(elapsed time.Duration) time.Duration {
	if elapsed <= 0 {
		return time.Second
	}

	for _, step := range runChartBucketSteps {
		buckets := (elapsed + step - 1) / step
		if buckets <= runChartTargetBuckets {
			return step
		}
	}

	block := time.Duration(runChartTargetBuckets) * time.Hour
	hours := int64((elapsed + block - 1) / block)
	if hours < 1 {
		hours = 1
	}

	return time.Duration(hours) * time.Hour
}

func computeRunChartGeometry(samples []runSpeedSample, width int) chartGeometry {
	if width < 1 {
		width = 1
	}

	if len(samples) == 0 {
		plotCols := width - chartAxisGap - 1
		if plotCols < 1 {
			plotCols = 1
		}

		return chartGeometry{
			width:       width,
			plotCols:    plotCols,
			topLabel:    "0",
			midLabel:    "0",
			bottomLabel: "0",
		}
	}

	minV, maxV := samples[0].CPM, samples[0].CPM
	for _, sample := range samples[1:] {
		if sample.CPM < minV {
			minV = sample.CPM
		}

		if sample.CPM > maxV {
			maxV = sample.CPM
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

	return chartGeometry{
		width:       width,
		labelW:      labelW,
		plotCols:    plotCols,
		lo:          lo,
		hi:          hi,
		topLabel:    topLabel,
		midLabel:    midLabel,
		bottomLabel: bottomLabel,
	}
}

func (m Model) analyticsChartLines(width, rows int) []string {
	if m.statsFromHome {
		return m.chartLines(width, rows)
	}

	return renderRunChartBlock(m.p, m.runSamples, m.result, m.runChartHover, width, rows)
}

func renderRunChartBlock(p palette, samples []runSpeedSample, stats typing.Stats, active, width, rows int) []string {
	if rows < chartMinRows {
		rows = chartMinRows
	}

	geo := computeRunChartGeometry(samples, width)
	lines := make([]string, 0, chartHeaderLines+rows+chartXAxisHeight)
	lines = append(lines, renderRunChartHeader(p, samples, stats, active, width)...)
	plot, xLabels := renderRunLineChart(p, samples, stats.Elapsed, geo, rows, active)
	lines = append(lines, plot...)
	lines = append(lines, xLabels)

	return lines
}

func renderRunChartHeader(p palette, samples []runSpeedSample, stats typing.Stats, active, width int) []string {
	title := text(p.muted).Render(runChartTitle)
	if len(samples) == 0 {
		return []string{
			padLine(title, width),
			padLine(fitWidth(runChartHintLine(p, stats, width), width), width),
		}
	}

	peak := samples[0].CPM
	for _, sample := range samples[1:] {
		if sample.CPM > peak {
			peak = sample.CPM
		}
	}

	avgValue := bold(p.ink).Render(formatCPM(stats.CPM))
	peakValue := bold(p.ink).Render(formatCPM(peak))
	avgFull := text(p.muted).Render("средняя ") + avgValue + text(p.muted).Render(" зн/мин")
	avgShort := text(p.muted).Render("средняя ") + avgValue
	peakFull := bold(p.ink).Render("● пик ") + peakValue + text(p.muted).Render(" зн/мин")
	peakShort := bold(p.ink).Render("● пик ") + peakValue
	peakPlain := bold(p.ink).Render("пик ") + peakValue

	sep := text(p.faint).Render(" · ")
	titleWidth := lipgloss.Width(title)
	right := avgShort
	switch {
	case titleWidth+1+lipgloss.Width(avgFull)+3+lipgloss.Width(peakFull) <= width:
		right = avgFull + sep + peakFull
	case titleWidth+1+lipgloss.Width(avgFull)+3+lipgloss.Width(peakShort) <= width:
		right = avgFull + sep + peakShort
	case titleWidth+1+lipgloss.Width(avgShort)+3+lipgloss.Width(peakShort) <= width:
		right = avgShort + sep + peakShort
	case titleWidth+1+lipgloss.Width(avgShort)+3+lipgloss.Width(peakPlain) <= width:
		right = avgShort + sep + peakPlain
	case titleWidth+1+lipgloss.Width(avgFull) <= width:
		right = avgFull
	}

	second := runChartHintLine(p, stats, width)
	if active >= 0 && active < len(samples) {
		second = runChartDetailLine(p, samples[active], width)
	}

	return []string{
		joinSides(width, title, right),
		padLine(fitWidth(second, width), width),
	}
}

func runChartHintLine(p palette, stats typing.Stats, width int) string {
	chars := charsLabel(stats.Chars)
	elapsed := formatClock(stats.Elapsed)
	variants := []string{
		fmt.Sprintf("%s · %s · %s, чтобы увидеть текст", chars, elapsed, runChartHoverHint),
		fmt.Sprintf("%s · %s · %s", chars, elapsed, runChartHoverHint),
		fmt.Sprintf("%s · %s", chars, elapsed),
		elapsed,
	}

	for _, variant := range variants {
		if lipgloss.Width(variant) <= width {
			return text(p.muted).Render(variant)
		}
	}

	return text(p.muted).Render(variants[len(variants)-1])
}

func runChartDetailLine(p palette, sample runSpeedSample, width int) string {
	sep := text(p.faint).Render(" · ")
	head := bold(p.accentHover).Render("● " + formatClock(sample.Start) + "–" + formatClock(sample.End))
	speed := bold(p.ink).Render(formatCPM(sample.CPM) + " зн/мин")
	prefix := head + sep + speed + sep

	if sample.Text == "" {
		return fitWidth(prefix+text(p.muted).Render("нет ввода"), width)
	}

	remaining := width - lipgloss.Width(prefix)
	if remaining < 3 {
		return fitWidth(head+sep+speed, width)
	}

	// Keep the time range and speed visible; shorten the typed segment instead
	// of dropping the speed when the line is narrow.
	label := ansi.Truncate(sample.Text, remaining-2, "…")
	segment := bold(p.ink).Render("«" + label + "»")

	return fitWidth(prefix+segment, width)
}

func renderRunLineChart(p palette, samples []runSpeedSample, total time.Duration, geo chartGeometry, rows, active int) ([]string, string) {
	if len(samples) == 0 {
		lines := make([]string, 0, rows)
		middle := rows / 2
		for row := 0; row < rows; row++ {
			if row == middle {
				lines = append(lines, centered(geo.width, text(p.muted).Render("пока нет данных")))
				continue
			}

			lines = append(lines, blank(geo.width))
		}

		return lines, blank(geo.width)
	}

	midRow := -1
	if rows >= 3 {
		midRow = rows / 2
		if midRow <= 0 || midRow >= rows-1 {
			midRow = -1
		}
	}

	canvas := newBrailleCanvas(rows, geo.plotCols)
	dotW := canvas.dotWidth()
	dotH := canvas.dotHeight()

	points := make([]chartPoint, len(samples))
	peakIndex := 0
	for i, sample := range samples {
		points[i] = chartPoint{
			x: runSampleX(sample, total, dotW),
			y: chartValueY(sample.CPM, dotH, geo.lo, geo.hi),
		}

		if sample.CPM > samples[peakIndex].CPM {
			peakIndex = i
		}
	}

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

	if len(points) > 1 {
		markChartPoint(canvas, points[peakIndex].x, points[peakIndex].y, dotLevelBest)
	}

	if active >= 0 && active < len(points) {
		markChartPoint(canvas, points[active].x, points[active].y, dotLevelSelected)
	}

	lines := make([]string, 0, rows)
	for row := 0; row < rows; row++ {
		label, axis := chartRowChrome(row, rows, midRow, geo.topLabel, geo.midLabel, geo.bottomLabel)
		var b strings.Builder
		b.WriteString(text(p.muted).Render(padLeft(label, geo.labelW)))
		b.WriteString(" ")
		b.WriteString(text(p.faint).Render(axis))

		for col := 0; col < geo.plotCols; col++ {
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
		spaces(geo.labelW+chartAxisGap)+text(p.faint).Render(padLine(timeLabelsText(total, geo.plotCols), geo.plotCols)),
		geo.width,
	)

	return lines, xLabels
}

func runSampleX(sample runSpeedSample, total time.Duration, dotW int) int {
	if dotW < 1 {
		return 0
	}

	if total <= 0 {
		return (dotW - 1) / 2
	}

	center := sample.Start + (sample.End-sample.Start)/2
	t := float64(center) / float64(total)
	if t < 0 {
		t = 0
	}

	if t > 1 {
		t = 1
	}

	x := int(math.Round(t * float64(dotW-1)))
	if x < 0 {
		x = 0
	}

	if x >= dotW {
		x = dotW - 1
	}

	return x
}

func timeLabelsText(total time.Duration, plotCols int) string {
	if plotCols <= 0 {
		return ""
	}

	if total < 0 {
		total = 0
	}

	first := formatClock(0)
	last := formatClock(total)
	if total < time.Second || first == last {
		left := (plotCols - lipgloss.Width(last)) / 2
		if left < 0 {
			left = 0
		}

		return padLine(spaces(left)+last, plotCols)
	}

	lastStart := plotCols - lipgloss.Width(last)
	if lastStart < lipgloss.Width(first)+xLabelMinGap {
		left := (plotCols - lipgloss.Width(last)) / 2
		if left < 0 {
			left = 0
		}

		return padLine(spaces(left)+last, plotCols)
	}

	maxTicks := plotCols / timeTickMinSpacing
	if maxTicks > xTickMaxCount {
		maxTicks = xTickMaxCount
	}

	if maxTicks < 2 {
		maxTicks = 2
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

	totalSeconds := int(total / time.Second)
	if totalSeconds < 1 {
		totalSeconds = 1
	}

	ticks := chartTickValues(0, totalSeconds, maxTicks)
	for _, sec := range ticks {
		if sec <= 0 || sec >= totalSeconds {
			continue
		}

		label := formatClock(time.Duration(sec) * time.Second)
		labelW := lipgloss.Width(label)
		pos := int(math.Round(float64(sec) / float64(totalSeconds) * float64(plotCols-1)))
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

func (m Model) runChartSampleAt(msg tea.MouseMsg) int {
	if m.statsFromHome || len(m.runSamples) == 0 || m.result.Elapsed <= 0 {
		return -1
	}

	z := zone.Get(zoneStatsChart)
	if z == nil || z.IsZero() || !z.InBounds(msg) {
		return -1
	}

	relX, relY := z.Pos(msg)
	layout := m.statsLayout()
	plotTop := chartHeaderLines
	plotBottom := chartHeaderLines + layout.chartRows + chartXAxisHeight
	if relY < plotTop || relY >= plotBottom {
		return -1
	}

	geo := computeRunChartGeometry(m.runSamples, m.chartBlockWidth())
	plotX := relX - geo.labelW - chartAxisGap
	if plotX < 0 || plotX >= geo.plotCols {
		return -1
	}

	return runSampleIndexAtX(plotX, geo.plotCols, m.runSamples, m.result.Elapsed)
}

func runSampleIndexAtX(plotX, plotCols int, samples []runSpeedSample, total time.Duration) int {
	if len(samples) == 0 || plotCols <= 0 || total <= 0 {
		return -1
	}

	dotW := plotCols * 2
	dotX := plotX*2 + 1
	if dotX < 0 {
		dotX = 0
	}

	if dotX >= dotW {
		dotX = dotW - 1
	}

	target := time.Duration(float64(total) * float64(dotX) / float64(dotW-1))
	best := 0
	bestDiff := time.Duration(1<<63 - 1)
	for i, sample := range samples {
		center := sample.Start + (sample.End-sample.Start)/2
		diff := center - target
		if diff < 0 {
			diff = -diff
		}

		if diff < bestDiff {
			bestDiff = diff
			best = i
		}
	}

	return best
}
