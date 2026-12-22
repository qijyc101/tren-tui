package ui

import (
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"
	zone "github.com/lrstanley/bubblezone/v2"
)

const (
	chartScrollStep = 5
	chartDragMinDx  = 1
)

func (m Model) chartBlockWidth() int {
	layout := m.statsLayout()
	if !layout.sideBySide {
		return layout.blockWidth
	}

	width := layout.blockWidth - heatmapWidth - analyticsColumnGap
	if width < 1 {
		return 1
	}

	return width
}

func (m Model) chartViewState() chartViewState {
	active := -1
	if m.chartHover >= 0 && m.chartHover < len(m.history) {
		active = m.chartHover
	} else if m.chartSelected >= 0 && m.chartSelected < len(m.history) {
		active = m.chartSelected
	}

	return chartViewState{offset: m.chartOffset, active: active}
}

func (m Model) chartLines(width, rows int) []string {
	return renderChartBlockWithState(m.p, m.history, width, rows, m.chartViewState())
}

func markChartZone(lines []string) []string {
	if len(lines) == 0 {
		return lines
	}

	marked := zone.Mark(zoneStatsChart, strings.Join(lines, "\n"))

	return strings.Split(marked, "\n")
}

func (m *Model) resetChartNavigation() {
	m.chartOffset = -1
	m.chartSelected = -1
	m.chartHover = -1
	m.runChartHover = -1
	m.chartDrag = false
	m.chartDragMoved = false
}

func (m Model) chartRunAt(msg tea.MouseMsg) int {
	if m.screen != screenStats || len(m.history) == 0 {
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

	geo := computeChartGeometry(m.history, m.chartBlockWidth(), m.chartOffset)
	plotX := relX - geo.labelW - chartAxisGap
	if plotX < 0 || plotX >= geo.plotCols {
		return -1
	}

	visible := geo.end - geo.start
	if visible <= 0 {
		return -1
	}

	if visible == 1 {
		return geo.start
	}

	dotW := geo.plotCols * 2
	dotX := plotX*2 + 1
	if dotX < 0 {
		dotX = 0
	}

	if dotX >= dotW {
		dotX = dotW - 1
	}

	rel := int(math.Round(float64(dotX) / float64(dotW-1) * float64(visible-1)))
	if rel < 0 {
		rel = 0
	}

	if rel >= visible {
		rel = visible - 1
	}

	return geo.start + rel
}

func (m *Model) updateChartHover(msg tea.MouseMsg) {
	m.chartHover = m.chartRunAt(msg)
}

func (m *Model) scrollChart(delta int) {
	if len(m.history) == 0 {
		return
	}

	geo := computeChartGeometry(m.history, m.chartBlockWidth(), m.chartOffset)
	maxStart := len(m.history) - geo.capacity
	if maxStart < 0 {
		maxStart = 0
	}

	next := geo.offset + delta
	if next < 0 {
		next = 0
	}

	if next > maxStart {
		next = maxStart
	}

	m.chartOffset = next
	m.chartHover = -1
}

func (m *Model) handleChartClick(msg tea.MouseClickMsg) bool {
	if !m.statsFromHome {
		return false
	}

	index := m.chartRunAt(msg)
	if index < 0 {
		return false
	}

	if m.chartSelected == index {
		m.chartSelected = -1
	} else {
		m.chartSelected = index
	}

	m.chartHover = -1
	m.chartDrag = true
	m.chartDragMoved = false
	m.chartDragStartX = msg.Mouse().X
	m.chartDragStartOffset = computeChartGeometry(m.history, m.chartBlockWidth(), m.chartOffset).offset

	return true
}

func (m *Model) handleChartMotion(msg tea.MouseMotionMsg) {
	if m.screen != screenStats || !m.statsFromHome || !m.chartDrag {
		return
	}

	if msg.Mouse().Button != tea.MouseLeft {
		m.chartDrag = false

		return
	}

	dx := msg.Mouse().X - m.chartDragStartX
	if absInt(dx) < chartDragMinDx {
		return
	}

	geo := computeChartGeometry(m.history, m.chartBlockWidth(), m.chartDragStartOffset)
	visible := geo.end - geo.start
	if visible <= 1 {
		return
	}

	shift := int(math.Round(float64(dx) / float64(max(1, geo.plotCols)) * float64(visible-1)))
	maxStart := len(m.history) - geo.capacity
	if maxStart < 0 {
		maxStart = 0
	}

	next := m.chartDragStartOffset - shift
	if next < 0 {
		next = 0
	}

	if next > maxStart {
		next = maxStart
	}

	if next != m.chartOffset {
		m.chartOffset = next
		m.chartDragMoved = true
		m.chartHover = -1
		m.chartSelected = -1
	}
}

func (m *Model) handleChartRelease() {
	m.chartDrag = false
}

func (m *Model) handleChartWheel(msg tea.MouseWheelMsg) {
	if m.screen != screenStats || !m.statsFromHome || len(m.history) == 0 {
		return
	}

	z := zone.Get(zoneStatsChart)
	if z == nil || z.IsZero() || !z.InBounds(msg) {
		return
	}

	switch msg.Mouse().Button {
	case tea.MouseWheelUp, tea.MouseWheelLeft:
		m.scrollChart(-chartScrollStep)
	case tea.MouseWheelDown, tea.MouseWheelRight:
		m.scrollChart(chartScrollStep)
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}

	return value
}
