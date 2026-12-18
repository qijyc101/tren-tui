package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"tren-tui/internal/records"
)

func seedChartRuns(t *testing.T, f *fixture, count int) {
	t.Helper()

	at := f.clock.Now()
	runs := make([]records.Run, count)
	best := records.Best{CPM: 100, Chars: 100, Errors: 1, Accuracy: 99, At: at}

	for i := range runs {
		cpm := 100 + (i%10)*10
		chars := 200 + i*3
		runs[i] = records.Run{
			CPM:      float64(cpm),
			Chars:    chars,
			Errors:   i % 4,
			Accuracy: 96.5,
			Elapsed:  time.Minute,
			At:       at.Add(time.Duration(i) * time.Minute),
		}

		if float64(cpm) > best.CPM {
			best.CPM = float64(cpm)
		}
	}

	if err := f.store.SaveSnapshot(records.Snapshot{Best: best, HasBest: true, Runs: runs}); err != nil {
		t.Fatalf("seed snapshot: %v", err)
	}
}

func TestChartAxisShowsRunNumbersAndIntermediateTicks(t *testing.T) {
	line := xLabelsText(1, 20, 47)
	if got := len([]rune(line)); got != 47 {
		t.Fatalf("xLabelsText width = %d, want 47", got)
	}

	for _, want := range []string{"1", "5", "10", "15", "20"} {
		if !strings.Contains(line, want) {
			t.Fatalf("x labels %q missing tick %q", line, want)
		}
	}

	window := xLabelsText(161, 200, 47)
	if got := len([]rune(window)); got != 47 {
		t.Fatalf("window xLabelsText width = %d, want 47", got)
	}

	for _, want := range []string{"161", "170", "180", "190", "200"} {
		if !strings.Contains(window, want) {
			t.Fatalf("window x labels %q missing tick %q", window, want)
		}
	}

	single := xLabelsText(7, 7, 20)
	if strings.TrimSpace(single) != "7" {
		t.Fatalf("single x label = %q, want centered 7", single)
	}
}

func TestChartWindowKeepsLatestRunsAndClampsOffset(t *testing.T) {
	runs := make([]records.Run, 60)
	for i := range runs {
		runs[i] = records.Run{CPM: float64(100 + i), Chars: 100, Accuracy: 100, Elapsed: time.Minute}
	}

	latest := computeChartGeometry(runs, 52, -1)
	if latest.capacity != chartMaxVisibleRuns {
		t.Fatalf("capacity = %d, want %d", latest.capacity, chartMaxVisibleRuns)
	}

	if latest.start != 20 || latest.end != 60 {
		t.Fatalf("latest window = [%d, %d), want [20, 60)", latest.start, latest.end)
	}

	early := computeChartGeometry(runs, 52, 5)
	if early.start != 5 || early.end != 45 {
		t.Fatalf("offset window = [%d, %d), want [5, 45)", early.start, early.end)
	}

	clamped := computeChartGeometry(runs, 52, 100)
	if clamped.start != 20 || clamped.end != 60 {
		t.Fatalf("clamped window = [%d, %d), want [20, 60)", clamped.start, clamped.end)
	}
}

func TestChartNavigationWithWheelHoverClickAndDrag(t *testing.T) {
	sizes := [][2]int{{56, 18}, {100, 32}}

	for _, size := range sizes {
		width, height := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", width, height), func(t *testing.T) {
			f := newFixture(t)
			seedChartRuns(t, f, 60)

			m := f.newModel(width, height)
			m, _ = pressKey(t, m, "s")
			requireScreen(t, m, screenStats)

			zones := viewWithZones(t, m, zoneStatsChart)
			z := zones[zoneStatsChart]
			initial := computeChartGeometry(m.history, m.chartBlockWidth(), m.chartOffset)
			if initial.start != 20 || initial.end != 60 {
				t.Fatalf("initial chart window = [%d, %d), want [20, 60)", initial.start, initial.end)
			}

			centerX := z.StartX + (z.EndX-z.StartX)/2
			centerY := z.StartY + (z.EndY-z.StartY)/2

			// Wheel up scrolls to earlier runs; wheel down scrolls back to the end.
			m, _ = updateMsg(t, m, tea.MouseWheelMsg{X: centerX, Y: centerY, Button: tea.MouseWheelUp})
			afterUp := computeChartGeometry(m.history, m.chartBlockWidth(), m.chartOffset)
			if afterUp.start != 15 || afterUp.end != 55 {
				t.Fatalf("after wheel up window = [%d, %d), want [15, 55)", afterUp.start, afterUp.end)
			}

			m, _ = updateMsg(t, m, tea.MouseWheelMsg{X: centerX, Y: centerY, Button: tea.MouseWheelDown})
			afterDown := computeChartGeometry(m.history, m.chartBlockWidth(), m.chartOffset)
			if afterDown.start != 20 || afterDown.end != 60 {
				t.Fatalf("after wheel down window = [%d, %d), want [20, 60)", afterDown.start, afterDown.end)
			}

			// Hover over a plot column shows that run's details.
			geo := computeChartGeometry(m.history, m.chartBlockWidth(), m.chartOffset)
			layout := m.statsLayout()
			plotX := z.StartX + geo.labelW + chartAxisGap + geo.plotCols/2
			plotY := z.StartY + chartHeaderLines + layout.chartRows/2
			hoverMsg := tea.MouseMotionMsg{X: plotX, Y: plotY}
			m, _ = updateMsg(t, m, hoverMsg)

			if m.chartHover < geo.start || m.chartHover >= geo.end {
				t.Fatalf("chartHover = %d, want within visible [%d, %d)", m.chartHover, geo.start, geo.end)
			}

			hoverView := plainView(m)
			if !strings.Contains(hoverView, fmt.Sprintf("● забег %d", m.chartHover+1)) {
				t.Fatalf("hover view missing run detail:\n%s", hoverView)
			}

			// Leaving the chart clears hover.
			m, _ = updateMsg(t, m, tea.MouseMotionMsg{X: 0, Y: 0})
			if m.chartHover != -1 {
				t.Fatalf("chartHover after leaving chart = %d, want -1", m.chartHover)
			}

			// Clicking a point pins its details; clicking it again unpins.
			click := tea.MouseClickMsg{X: plotX, Y: plotY, Button: tea.MouseLeft}
			m, _ = updateMsg(t, m, click)

			selected := m.chartSelected
			if selected < geo.start || selected >= geo.end {
				t.Fatalf("chartSelected = %d, want within [%d, %d)", selected, geo.start, geo.end)
			}

			pinnedView := plainView(m)
			if !strings.Contains(pinnedView, fmt.Sprintf("● забег %d", selected+1)) || !strings.Contains(pinnedView, "зн/мин") {
				t.Fatalf("pinned view missing selected run detail:\n%s", pinnedView)
			}

			m, _ = updateMsg(t, m, tea.MouseMotionMsg{X: 0, Y: 0})
			if !strings.Contains(plainView(m), fmt.Sprintf("● забег %d", selected+1)) {
				t.Fatalf("pinned detail disappeared after leaving chart:\n%s", plainView(m))
			}

			m, _ = updateMsg(t, m, tea.MouseClickMsg{X: plotX, Y: plotY, Button: tea.MouseLeft})
			if m.chartSelected != -1 {
				t.Fatalf("second click did not unpin: chartSelected = %d", m.chartSelected)
			}

			// Dragging to the right pans to earlier runs.
			m, _ = updateMsg(t, m, tea.MouseClickMsg{X: plotX, Y: plotY, Button: tea.MouseLeft})
			beforeDrag := computeChartGeometry(m.history, m.chartBlockWidth(), m.chartOffset)
			m, _ = updateMsg(t, m, tea.MouseMotionMsg{X: plotX + 20, Y: plotY, Button: tea.MouseLeft})
			afterDrag := computeChartGeometry(m.history, m.chartBlockWidth(), m.chartOffset)
			if afterDrag.start >= beforeDrag.start {
				t.Fatalf("drag right start = %d, want less than %d", afterDrag.start, beforeDrag.start)
			}

			if m.chartSelected != -1 {
				t.Fatalf("drag did not clear selection: %d", m.chartSelected)
			}

			m, _ = updateMsg(t, m, tea.MouseReleaseMsg{X: plotX + 20, Y: plotY, Button: tea.MouseLeft})
			if m.chartDrag {
				t.Fatal("mouse release did not finish chart drag")
			}
		})
	}
}
