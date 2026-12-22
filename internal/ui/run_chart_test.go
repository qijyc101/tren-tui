package ui

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tren-tui/internal/typing"
)

func TestBuildRunSpeedSamples(t *testing.T) {
	events := []typing.TypedRune{
		{At: 0, Rune: 'а'},
		{At: 0, Rune: 'б'},
		{At: 1100 * time.Millisecond, Rune: 'в'},
		{At: 2500 * time.Millisecond, Rune: 'г'},
	}

	samples := buildRunSpeedSamples(events, 3*time.Second)
	if len(samples) != 3 {
		t.Fatalf("samples = %d, want 3 one-second buckets", len(samples))
	}

	if samples[0].Text != "аб" || samples[0].Chars != 2 || samples[0].CPM != 120 {
		t.Fatalf("sample 0 = %+v, want text аб, 2 chars, 120 cpm", samples[0])
	}

	if samples[1].Text != "в" || samples[1].Chars != 1 || samples[1].CPM != 60 {
		t.Fatalf("sample 1 = %+v, want text в, 1 char, 60 cpm", samples[1])
	}

	if samples[2].Text != "г" || samples[2].Chars != 1 || samples[2].CPM != 60 {
		t.Fatalf("sample 2 = %+v, want text г, 1 char, 60 cpm", samples[2])
	}

	if samples[2].Start != 2*time.Second || samples[2].End != 3*time.Second {
		t.Fatalf("sample 2 range = %v..%v, want 2s..3s", samples[2].Start, samples[2].End)
	}

	if got := buildRunSpeedSamples(events, 0); got != nil {
		t.Fatalf("zero-duration samples = %+v, want nil", got)
	}
}

func TestRunTimeAxisLabels(t *testing.T) {
	line := timeLabelsText(18*time.Second, 47)
	if got := len([]rune(line)); got != 47 {
		t.Fatalf("time labels width = %d, want 47", got)
	}

	if !containsAll(line, "00:00", "00:18") {
		t.Fatalf("time labels = %q, want start and end", line)
	}

	zero := timeLabelsText(0, 20)
	if strings.TrimSpace(zero) != "00:00" {
		t.Fatalf("zero time label = %q, want centered 00:00", zero)
	}
}

func typeExpectedSegment(t *testing.T, m Model, count int) (Model, []rune) {
	t.Helper()

	segment := make([]rune, 0, count)
	for i := 0; i < count; i++ {
		expected := m.run.Expected()
		m, _ = pressRune(t, m, expected)
		segment = append(segment, expected)
	}

	return m, segment
}

func TestRunChartDetailKeepsSpeedAndTruncatesLongSegment(t *testing.T) {
	p := newPalette(true)
	sample := runSpeedSample{
		Start: 45 * time.Second,
		End:   50 * time.Second,
		CPM:   276,
		Text:  "Пятеро друзей собрались",
	}

	line := runChartDetailLine(p, sample, 44)
	plain := ansi.Strip(line)
	if !containsAll(plain, "● 00:45–00:50", "276 зн/мин", "«", "…»") {
		t.Fatalf("detail line = %q, want time, speed and truncated segment", plain)
	}

	if w := lipgloss.Width(line); w > 44 {
		t.Fatalf("detail line width = %d, want <= 44: %q", w, plain)
	}
}

func TestPostRunChartShowsTimelineAndHoverSegment(t *testing.T) {
	sizes := [][2]int{{56, 18}, {100, 32}}

	for _, size := range sizes {
		width, height := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", width, height), func(t *testing.T) {
			f := newFixture(t)
			m := startRun(t, f.newModel(width, height))

			m, _ = typeExpectedSegment(t, m, 5)
			f.clock.Advance(time.Second)
			var middle []rune
			m, middle = typeExpectedSegment(t, m, 2)
			f.clock.Advance(time.Second)
			m, _ = typeExpectedSegment(t, m, 6)
			f.clock.Advance(time.Second)
			m = finishViaPause(t, m)

			requireScreen(t, m, screenStats)

			if len(m.runSamples) != 3 {
				t.Fatalf("run samples = %d, want 3 buckets", len(m.runSamples))
			}

			wantMiddle := string(middle)
			if m.runSamples[1].Text != wantMiddle || m.runSamples[1].CPM != 120 {
				t.Fatalf("middle bucket = %+v, want text %q and 120 cpm", m.runSamples[1], wantMiddle)
			}

			view := assertFrame(t, m, width, height)
			if !containsAll(view, "скорость по времени", "13 знаков", "наведи на график") {
				t.Fatalf("post-run view missing current run speed chart:\n%s", view)
			}

			if strings.Contains(view, "скорость по забегам") {
				t.Fatalf("post-run view still shows global runs chart:\n%s", view)
			}

			zones := viewWithZones(t, m, zoneStatsChart)
			z := zones[zoneStatsChart]
			geo := computeRunChartGeometry(m.runSamples, m.chartBlockWidth())
			layout := m.statsLayout()

			// Hover the middle bucket's center (1.5s of the 3s run).
			dotW := geo.plotCols * 2
			dotX := int(math.Round(0.5 * float64(dotW-1)))
			plotX := dotX / 2
			screenX := z.StartX + geo.labelW + chartAxisGap + plotX
			screenY := z.StartY + chartHeaderLines + layout.chartRows/2
			m, _ = updateMsg(t, m, tea.MouseMotionMsg{X: screenX, Y: screenY})

			if m.runChartHover != 1 {
				t.Fatalf("runChartHover = %d, want middle bucket 1", m.runChartHover)
			}

			hoverView := assertFrame(t, m, width, height)
			const wantDetail = "● 00:01–00:02"
			wantSegment := "«" + wantMiddle + "»"
			if !containsAll(hoverView, wantDetail, "120 зн/мин", wantSegment) {
				t.Fatalf("hover view missing bucket details %q / %q:\n%s", wantDetail, wantSegment, hoverView)
			}

			m, _ = updateMsg(t, m, tea.MouseMotionMsg{X: 0, Y: 0})
			if m.runChartHover != -1 {
				t.Fatalf("runChartHover after leaving chart = %d, want -1", m.runChartHover)
			}

			leaveView := plainView(m)
			if !strings.Contains(leaveView, "наведи на график") || strings.Contains(leaveView, wantDetail) {
				t.Fatalf("leaving chart did not restore default hint:\n%s", leaveView)
			}
		})
	}
}
