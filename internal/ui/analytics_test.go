package ui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tren-tui/internal/records"
	"tren-tui/internal/typing"
)

func heatLabelForTest(key rune) string {
	switch key {
	case typing.OtherSymbol:
		return "…"
	case ' ':
		return "␣"
	default:
		return strings.ToUpper(string(key))
	}
}

func containsBraille(s string) bool {
	for _, r := range s {
		if r >= 0x2800 && r <= 0x28FF {
			return true
		}
	}

	return false
}

func assertLinesWidth(t *testing.T, lines []string, width int) {
	t.Helper()

	for i, line := range lines {
		if w := lipgloss.Width(line); w != width {
			t.Errorf("line %d width = %d, want %d: %q", i, w, width, ansi.Strip(line))
		}
	}
}

func TestThemePalettesHaveSemanticColors(t *testing.T) {
	for _, dark := range []bool{true, false} {
		p := newPalette(dark)
		if p.error == nil || p.warning == nil {
			t.Fatalf("palette(dark=%v) is missing error or warning color", dark)
		}

		if p.error == p.warning || p.error == p.accent || p.warning == p.accent {
			t.Fatalf("palette(dark=%v) semantic colors must be distinct: %+v", dark, p)
		}

		dim := p.dim()
		if dim.error != p.faint || dim.warning != p.faint {
			t.Fatalf("dim palette(dark=%v) did not collapse semantic colors to faint", dark)
		}
	}
}

func TestHeatmapColorBuckets(t *testing.T) {
	for _, dark := range []bool{true, false} {
		p := newPalette(dark)
		if heatColor(p, 0) != nil {
			t.Errorf("heatColor(dark=%v, 0) = %v, want nil", dark, heatColor(p, 0))
		}

		if heatColor(p, 1) != p.accent {
			t.Errorf("heatColor(dark=%v, 1) = %v, want accent", dark, heatColor(p, 1))
		}

		if heatColor(p, 2) != p.warning || heatColor(p, 3) != p.warning {
			t.Errorf("heatColor(dark=%v, 2..3) should use warning color", dark)
		}

		if heatColor(p, 4) != p.error || heatColor(p, 99) != p.error {
			t.Errorf("heatColor(dark=%v, 4+) should use error color", dark)
		}
	}
}

func TestRenderHeatmapBlock(t *testing.T) {
	p := newPalette(true)
	errors := map[rune]int{
		'к':                1,
		'о':                3,
		'а':                7,
		' ':                2,
		typing.OtherSymbol: 4,
	}

	for _, width := range []int{heatmapWidth, 60, 76} {
		lines := renderHeatmapBlock(p, errors, width)
		if len(lines) != heatmapHeight {
			t.Fatalf("heatmap height = %d, want %d", len(lines), heatmapHeight)
		}

		assertLinesWidth(t, lines, width)
		plain := ansi.Strip(strings.Join(lines, "\n"))
		if !containsAll(plain, "ошибки по буквам", "К 1", "О 3", "А 7", "␣ 2", "… 4", "2-3", "4+") {
			t.Fatalf("heatmap width %d missing cells or legend:\n%s", width, plain)
		}

		if strings.Contains(plain, "ошибок нет") {
			t.Fatalf("heatmap with errors says there are none:\n%s", plain)
		}
	}

	empty := renderHeatmapBlock(p, nil, heatmapWidth)
	plain := ansi.Strip(strings.Join(empty, "\n"))
	if !containsAll(plain, "ошибки по буквам", "ошибок нет") {
		t.Fatalf("empty heatmap missing state:\n%s", plain)
	}

	if strings.Contains(plain, "2-3") {
		t.Fatalf("empty heatmap should not show error legend:\n%s", plain)
	}
}

func TestHeatCellContentWidths(t *testing.T) {
	cases := []struct {
		label string
		count int
		want  string
	}{
		{label: "Й", count: 0, want: " Й  "},
		{label: "Й", count: 1, want: " Й 1"},
		{label: "Й", count: 12, want: " Й12"},
		{label: "Й", count: 150, want: " Й99"},
		{label: "␣", count: 2, want: " ␣ 2"},
		{label: "…", count: 4, want: " … 4"},
	}

	for _, tc := range cases {
		got := heatCellContent(tc.label, tc.count)
		if got != tc.want {
			t.Errorf("heatCellContent(%q, %d) = %q, want %q", tc.label, tc.count, got, tc.want)
		}

		if w := lipgloss.Width(got); w != heatCellWidth {
			t.Errorf("heatCellContent(%q, %d) width = %d, want %d", tc.label, tc.count, w, heatCellWidth)
		}
	}
}

func TestRenderChartBlock(t *testing.T) {
	p := newPalette(true)

	empty := renderChartBlock(p, nil, 52, 3)
	if len(empty) != chartHeaderLines+3+chartXAxisHeight {
		t.Fatalf("empty chart height = %d, want %d", len(empty), chartHeaderLines+3+chartXAxisHeight)
	}

	assertLinesWidth(t, empty, 52)
	if plain := ansi.Strip(strings.Join(empty, "\n")); !containsAll(plain, "скорость по забегам", "пока нет забегов") {
		t.Fatalf("empty chart missing placeholder:\n%s", plain)
	}

	runs := []records.Run{
		{CPM: 120, Chars: 300, Errors: 20, Accuracy: 93.75},
		{CPM: 150, Chars: 260, Errors: 12, Accuracy: 95.6},
		{CPM: 140, Chars: 320, Errors: 10, Accuracy: 97.0},
		{CPM: 180, Chars: 320, Errors: 8, Accuracy: 97.5},
	}

	for _, width := range []int{36, 44, 52, 76} {
		lines := renderChartBlock(p, runs, width, 4)
		if len(lines) != chartHeaderLines+4+chartXAxisHeight {
			t.Fatalf("chart width %d height = %d, want %d", width, len(lines), chartHeaderLines+4+chartXAxisHeight)
		}

		assertLinesWidth(t, lines, width)
		plain := ansi.Strip(strings.Join(lines, "\n"))
		// Average speed is weighted by run duration: 1200 chars / 8.297 active minutes.
		if !containsAll(plain, "скорость по забегам", "средняя 145", "4 забега", "1200 знаков", "50 ошибок") {
			t.Fatalf("chart width %d missing global stats:\n%s", width, plain)
		}

		if width >= 44 && !containsAll(plain, "96,0%", "лучшая 180") {
			t.Fatalf("chart width %d missing overall accuracy or best speed:\n%s", width, plain)
		}

		if !containsBraille(plain) {
			t.Fatalf("chart width %d has no braille line:\n%s", width, plain)
		}

		lastLine := strings.TrimSpace(ansi.Strip(lines[len(lines)-1]))
		if !strings.HasPrefix(lastLine, "1") || !strings.HasSuffix(lastLine, "4") {
			t.Fatalf("chart width %d x labels = %q, want 1..4", width, lastLine)
		}
	}

	single := renderChartBlock(p, runs[:1], 52, 2)
	assertLinesWidth(t, single, 52)
	singlePlain := ansi.Strip(strings.Join(single, "\n"))
	if !containsAll(singlePlain, "1 забег", "300 знаков", "20 ошибок", "93,8%") || !containsBraille(singlePlain) {
		t.Fatalf("single-run chart missing details:\n%s", singlePlain)
	}

	many := make([]records.Run, 200)
	for i := range many {
		many[i] = records.Run{CPM: float64(80 + i%90), Chars: 100, Errors: i % 7, Accuracy: 95}
	}

	wide := renderChartBlock(p, many, 52, 5)
	assertLinesWidth(t, wide, 52)
	if !containsBraille(ansi.Strip(strings.Join(wide, "\n"))) {
		t.Fatal("200-run chart has no braille line")
	}
}

func TestBrailleCanvasFillAndBestMarker(t *testing.T) {
	canvas := newBrailleCanvas(4, 4)
	canvas.line(0, 0, canvas.dotWidth()-1, 0)
	canvas.fillBelowLine()

	if got := canvas.levelAt(2, 2); got != dotLevelFill {
		t.Fatalf("level under line at (2,2) = %v, want fill", got)
	}

	if got := canvas.levelAt(3, 2); got != dotLevelNone {
		t.Fatalf("level at checkerboard gap (3,2) = %v, want none", got)
	}

	// The baselinerow is left for the x-axis, so dots there stay unfilled.
	baselineY := (canvas.rows - 1) * 4
	if got := canvas.levelAt(0, baselineY); got != dotLevelNone {
		t.Fatalf("baseline dot level = %v, want none", got)
	}

	canvas.setLevel(0, 1, dotLevelBest)
	glyph, level, ok := canvas.glyph(0, 0)
	if !ok || level != dotLevelBest {
		t.Fatalf("glyph() = (%q, %v, %v), want best level", glyph, level, ok)
	}
}

func TestExtremeValuesStayInsideFrameWidth(t *testing.T) {
	p := newPalette(true)
	huge := []records.Run{{
		CPM:      1234567,
		Chars:    99999999,
		Errors:   1234567,
		Accuracy: 98.76,
	}}

	for _, width := range []int{36, 44, 52} {
		lines := renderChartBlock(p, huge, width, 3)
		assertLinesWidth(t, lines, width)
	}

	heat := renderHeatmapBlock(p, map[rune]int{'к': 12345}, heatmapWidth)
	assertLinesWidth(t, heat, heatmapWidth)

	summary := compactSummaryLines(p, typing.Stats{
		CPM:      1234567,
		Chars:    99999999,
		Errors:   1234567,
		Accuracy: 98.76,
		Elapsed:  99*time.Hour + time.Minute,
	}, 52)
	assertLinesWidth(t, summary, 52)
}

func TestStatusLineKinds(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))
	p := m.p

	if _, kind := m.statusLine(p); kind != statusNone {
		t.Fatalf("initial status kind = %v, want none", kind)
	}

	expected := m.run.Expected()
	wrong := '1'
	if expected == wrong {
		wrong = '2'
	}

	m, _ = pressRune(t, m, wrong)
	if _, kind := m.statusLine(p); kind != statusMistake {
		t.Fatalf("mistake status kind = %v, want mistake", kind)
	}

	m, _ = pressKey(t, m, "backspace")
	if _, kind := m.statusLine(p); kind != statusHint {
		t.Fatalf("backspace status kind = %v, want hint", kind)
	}

	m, _ = pressRune(t, m, 'h')
	m, _ = pressRune(t, m, 'g')
	if _, kind := m.statusLine(p); kind != statusLayout {
		t.Fatalf("two Latin misses status kind = %v, want layout warning", kind)
	}

	m = typeExpected(t, m, 1)
	if _, kind := m.statusLine(p); kind != statusNone {
		t.Fatalf("status kind after recovery = %v, want none", kind)
	}
}

func TestChartBoundsAndAxisFormatting(t *testing.T) {
	lo, hi := chartBounds(120, 140)
	if !(lo <= 120 && hi >= 140 && hi > lo) {
		t.Fatalf("chartBounds(120, 140) = (%v, %v), want enclosing range", lo, hi)
	}

	lo, hi = chartBounds(150, 150)
	if !(lo < 150 && hi > 150 && hi > lo) {
		t.Fatalf("chartBounds(150, 150) = (%v, %v), want padded range", lo, hi)
	}

	lo, hi = chartBounds(-5, 0)
	if lo != 0 || hi <= 0 {
		t.Fatalf("chartBounds(-5, 0) = (%v, %v), want non-negative range", lo, hi)
	}

	if got := formatAxisValue(0.7); got != "0,7" {
		t.Errorf("formatAxisValue(0.7) = %q, want 0,7", got)
	}

	if got := formatAxisValue(140.2); got != "140" {
		t.Errorf("formatAxisValue(140.2) = %q, want 140", got)
	}

	if math.Abs(niceStep(0.13)-0.2) > 1e-9 {
		t.Errorf("niceStep(0.13) = %v, want 0.2", niceStep(0.13))
	}
}

func TestStatsScreenShowsCurrentHeatmapAndRunHistory(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))

	firstExpected := m.run.Expected()
	firstKey := typing.OtherSymbol
	if unicode.IsLetter(firstExpected) {
		firstKey = unicode.ToLower(firstExpected)
	} else if firstExpected == ' ' {
		firstKey = ' '
	}

	wrong := '1'
	if firstExpected == wrong {
		wrong = '2'
	}

	// Two mistakes on the first expected letter make it an amber cell (2-3).
	for i := 0; i < 2; i++ {
		m, _ = pressRune(t, m, wrong)
	}

	m = typeExpected(t, m, 20)
	f.clock.Advance(time.Minute)
	m = finishViaPause(t, m)

	if m.heat[firstKey] != 2 {
		t.Fatalf("heat[%q] = %d, want 2 (heat=%v)", firstKey, m.heat[firstKey], m.heat)
	}

	if len(m.history) != 1 || m.history[0].Chars != 20 {
		t.Fatalf("history after first run = %+v, want one 20-char run", m.history)
	}

	view := plainView(m)

	// The upper-case letter cell must show the normalized count.
	label := strings.ToUpper(string(firstExpected))
	if !strings.Contains(view, label+" 2") {
		t.Fatalf("stats view missing heat cell %q with count 2:\n%s", label, view)
	}

	if !containsAll(view, "ошибки по буквам", "скорость по времени", "20 знаков", "наведи на график") {
		t.Fatalf("stats view missing analytics for first run:\n%s", view)
	}

	if !containsAll(view, "время", "01:00") {
		t.Fatalf("stats view missing run time:\n%s", view)
	}

	snapshot, err := f.store.LoadSnapshot()
	if err != nil || !snapshot.HasBest || len(snapshot.Runs) != 1 {
		t.Fatalf("stored snapshot = (%+v, %v), want best plus one run", snapshot, err)
	}

	// Second, slower run: history grows and global totals add up.
	m, _ = pressKey(t, m, "r")
	m = typeExpected(t, m, 30)
	f.clock.Advance(time.Minute)
	m = finishViaPause(t, m)

	if len(m.history) != 2 {
		t.Fatalf("history after second run = %d entries, want 2", len(m.history))
	}

	view = plainView(m)
	if !containsAll(view, "скорость по времени", "30 знаков", "01:00") {
		t.Fatalf("stats view missing current run chart after second run:\n%s", view)
	}

	snapshot, err = f.store.LoadSnapshot()
	if err != nil || len(snapshot.Runs) != 2 {
		t.Fatalf("stored snapshot after second run = (%+v, %v), want two runs", snapshot, err)
	}

	// A fresh model restores the same history and global stats.
	restored := f.newModel(100, 32)
	if len(restored.history) != 2 || math.Abs(restored.best.CPM-m.best.CPM) > 1e-9 {
		t.Fatalf("restored model: best=%+v history=%d, want best and 2 runs", restored.best, len(restored.history))
	}

	// Empty runs never enter the history and never overwrite the file.
	restored = startRun(t, restored)
	f.clock.Advance(5 * time.Second)
	restored = finishViaPause(t, restored)
	if len(restored.history) != 2 {
		t.Fatalf("empty run changed history length: %d, want 2", len(restored.history))
	}

	emptyView := plainView(restored)
	if !containsAll(emptyView, "скорость по времени", "0 знаков") {
		t.Fatalf("empty run should show its own timeline chart:\n%s", emptyView)
	}

	restored, _ = pressKey(t, restored, "esc")
	restored, _ = pressKey(t, restored, "s")
	progressView := assertFrame(t, restored, 100, 32)
	if !containsAll(progressView, "2 забега", "50 знаков", "2 ошибки", "скорость по забегам") {
		t.Fatalf("saved history should still be shown in global stats:\n%s", progressView)
	}
}

func TestOpenProgressFromHome(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(56, 18)
	requireScreen(t, m, screenHome)

	m, cmd := pressKey(t, m, "s")
	if cmd != nil {
		t.Fatal("opening statistics returned a non-nil command")
	}

	requireScreen(t, m, screenStats)
	if !m.statsFromHome {
		t.Fatal("statistics opened from home is not marked as progress view")
	}

	view := assertFrame(t, m, 56, 18)
	if !containsAll(view, "● статистика", "пока нет забегов", "начать забег", "в меню", "выход") {
		t.Fatalf("empty progress view missing content:\n%s", view)
	}

	if strings.Contains(view, "забег завершён") {
		t.Fatalf("progress view should not look like a finished run:\n%s", view)
	}

	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenHome)
	if m.statsFromHome {
		t.Fatal("returning home did not reset statsFromHome")
	}

	m, _ = pressKey(t, m, "ы")
	requireScreen(t, m, screenStats)
	if !m.statsFromHome {
		t.Fatal("Cyrillic ы (physical S) on home did not open statistics")
	}

	m, cmd = pressKey(t, m, "enter")
	if cmd == nil {
		t.Fatal("starting a run from progress view returned nil command")
	}

	requireScreen(t, m, screenRun)
	if m.statsFromHome || m.run == nil {
		t.Fatalf("run from progress view: statsFromHome=%v run=%v", m.statsFromHome, m.run)
	}
}

func TestProgressShowsAggregatedHeatmapAndPersists(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))

	m, key1 := pressWrongOnCurrent(t, m, 2)
	m = typeExpected(t, m, 20)
	f.clock.Advance(time.Minute)
	m = finishViaPause(t, m)

	label1 := strings.ToUpper(string(key1))
	cell1 := strings.TrimRight(heatCellContent(label1, 2), " ")
	if view := plainView(m); !strings.Contains(view, cell1) {
		t.Fatalf("post-run heatmap missing current run cell %q:\n%s", cell1, view)
	}

	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenHome)
	m, _ = pressKey(t, m, "s")
	requireScreen(t, m, screenStats)

	view := assertFrame(t, m, 100, 32)
	if !containsAll(view, "● статистика", "лучший рекорд", "1 забег", "20 знаков", "2 ошибки", "скорость по забегам", cell1) {
		t.Fatalf("progress view missing first run stats or heatmap:\n%s", view)
	}

	m, cmd := pressKey(t, m, "enter")
	if cmd == nil {
		t.Fatal("starting second run from progress view returned nil command")
	}

	requireScreen(t, m, screenRun)
	m, key2 := pressWrongOnCurrent(t, m, 3)
	m = typeExpected(t, m, 30)
	f.clock.Advance(time.Minute)
	m = finishViaPause(t, m)

	if key2 != key1 {
		postView := plainView(m)
		if strings.Contains(postView, cell1) {
			t.Fatalf("post-run heatmap leaked previous run heat cell %q:\n%s", cell1, postView)
		}
	}

	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenHome)
	m, _ = pressKey(t, m, "ы")

	view = assertFrame(t, m, 100, 32)
	if !containsAll(view, "● статистика", "2 забега", "50 знаков", "5 ошибок", "скорость по забегам") {
		t.Fatalf("progress view missing global stats after second run:\n%s", view)
	}

	aggregate := map[rune]int{key1: 2}
	aggregate[key2] += 3
	for key, count := range aggregate {
		label := heatLabelForTest(key)
		cell := strings.TrimRight(heatCellContent(label, count), " ")
		if !strings.Contains(view, cell) {
			t.Fatalf("progress heatmap missing aggregate cell %q:\n%s", cell, view)
		}
	}

	snapshot, err := f.store.LoadSnapshot()
	if err != nil || len(snapshot.Runs) != 2 {
		t.Fatalf("stored snapshot = (%+v, %v), want two runs", snapshot, err)
	}

	if len(snapshot.Runs[0].ErrorHeat) == 0 || len(snapshot.Runs[1].ErrorHeat) == 0 {
		t.Fatalf("stored runs missing error heat: %+v", snapshot.Runs)
	}

	restored := f.newModel(100, 32)
	restored, _ = pressKey(t, restored, "s")
	requireScreen(t, restored, screenStats)

	restoredView := assertFrame(t, restored, 100, 32)
	if !containsAll(restoredView, "● статистика", "2 забега", "50 знаков", "5 ошибок", "02:00", "топ 5 ошибок:") {
		t.Fatalf("restored progress view missing global stats:\n%s", restoredView)
	}

	for key, count := range aggregate {
		label := heatLabelForTest(key)
		cell := strings.TrimRight(heatCellContent(label, count), " ")
		if !strings.Contains(restoredView, cell) {
			t.Fatalf("restored progress heatmap missing aggregate cell %q:\n%s", cell, restoredView)
		}
	}
}

func pressWrongOnCurrent(t *testing.T, m Model, count int) (Model, rune) {
	t.Helper()

	expected := m.run.Expected()
	wrong := '1'
	if expected == wrong {
		wrong = '2'
	}

	for i := 0; i < count; i++ {
		m, _ = pressRune(t, m, wrong)
	}

	if !unicode.IsLetter(expected) {
		t.Fatalf("expected rune %q is not a letter; test assumes sentence start", expected)
	}

	return m, unicode.ToLower(expected)
}

func TestProgressFramesAndEmptyState(t *testing.T) {
	sizes := [][2]int{
		{56, 18},
		{60, 20},
		{68, 22},
		{80, 24},
		{92, 30},
		{100, 32},
		{140, 40},
	}

	seeded := newFixture(t)
	snapshot := records.Snapshot{
		Best:    records.Best{CPM: 214, Chars: 600, Errors: 10, Accuracy: 98.36, At: seeded.clock.Now()},
		HasBest: true,
		Runs: []records.Run{
			{CPM: 120, Chars: 300, Errors: 20, Accuracy: 93.75, At: seeded.clock.Now(), ErrorHeat: map[string]int{"к": 1}},
			{CPM: 160, Chars: 500, Errors: 20, Accuracy: 96.15, At: seeded.clock.Now(), ErrorHeat: map[string]int{"к": 2, "о": 4}},
			{CPM: 214, Chars: 600, Errors: 10, Accuracy: 98.36, At: seeded.clock.Now(), ErrorHeat: map[string]int{"о": 1, "*": 2}},
		},
	}
	if err := seeded.store.SaveSnapshot(snapshot); err != nil {
		t.Fatalf("seed snapshot: %v", err)
	}

	aggregate := records.AggregateHeat(snapshot.Runs)

	for _, size := range sizes {
		width, height := size[0], size[1]

		m := seeded.newModel(width, height)
		m, _ = pressKey(t, m, "s")
		requireScreen(t, m, screenStats)

		view := assertFrame(t, m, width, height)
		if !containsAll(view, "● статистика", "лучший рекорд", "ошибки по буквам", "скорость по забегам", "3 забега", "начать забег", "в меню", "выход", "топ 5 ошибок:", "время") {
			t.Fatalf("%dx%d progress view missing content:\n%s", width, height, view)
		}

		if strings.Contains(view, "забег завершён") {
			t.Fatalf("%dx%d progress view looks like finished-run stats:\n%s", width, height, view)
		}

		for key, count := range aggregate {
			label := heatLabelForTest(key)
			cell := strings.TrimRight(heatCellContent(label, count), " ")
			if !strings.Contains(view, cell) {
				t.Fatalf("%dx%d progress heatmap missing aggregate cell %q:\n%s", width, height, cell, view)
			}
		}

		empty := newFixture(t).newModel(width, height)
		empty, _ = pressKey(t, empty, "s")
		requireScreen(t, empty, screenStats)

		emptyView := assertFrame(t, empty, width, height)
		if !containsAll(emptyView, "● статистика", "пока нет забегов", "начать забег", "в меню", "выход") {
			t.Fatalf("%dx%d empty progress view missing content:\n%s", width, height, emptyView)
		}
	}
}

func TestHomeStatsMouseFlow(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(100, 32)

	zones := viewWithZones(t, m, zoneStart, zoneHomeStats, zoneQuit)
	before := m.View().Content

	m, _ = updateMsg(t, m, moveZone(zones[zoneHomeStats]))
	if m.hoverZone != zoneHomeStats {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneHomeStats)
	}

	if after := m.View().Content; after == before {
		t.Fatal("hovering the statistics button did not change rendered output")
	}

	m, cmd := updateMsg(t, m, clickZone(zones[zoneHomeStats]))
	if cmd != nil {
		t.Fatal("clicking statistics returned non-nil command")
	}

	requireScreen(t, m, screenStats)
	if !m.statsFromHome {
		t.Fatal("statistics click did not open progress view")
	}

	zones = viewWithZones(t, m, zoneAgain, zoneMenu, zoneExit)
	m, cmd = updateMsg(t, m, clickZone(zones[zoneMenu]))
	if cmd != nil {
		t.Fatal("menu click from progress returned non-nil command")
	}

	requireScreen(t, m, screenHome)

	m, _ = pressKey(t, m, "s")
	zones = viewWithZones(t, m, zoneAgain, zoneMenu, zoneExit)
	m, cmd = updateMsg(t, m, clickZone(zones[zoneAgain]))
	if cmd == nil {
		t.Fatal("clicking start from progress view returned nil command")
	}

	requireScreen(t, m, screenRun)
}

func TestLegacyBestAppearsInHistory(t *testing.T) {
	f := newFixture(t)
	f.seedBest(t, records.Best{CPM: 100, Chars: 200, Errors: 4, Accuracy: 98.0})

	m := f.newModel(100, 32)
	if len(m.history) != 1 || m.history[0].CPM != 100 {
		t.Fatalf("model history from legacy record = %+v, want one migrated run", m.history)
	}

	m = startRun(t, m)
	m = typeExpected(t, m, 60)
	f.clock.Advance(time.Minute)
	m = finishViaPause(t, m)

	if len(m.history) != 2 {
		t.Fatalf("history after new run = %d, want migrated best plus new run", len(m.history))
	}

	view := plainView(m)
	if !containsAll(view, "скорость по времени", "60 знаков", "наведи на график") {
		t.Fatalf("post-run stats missing current run timeline:\n%s", view)
	}

	m, _ = pressKey(t, m, "esc")
	m, _ = pressKey(t, m, "s")
	requireScreen(t, m, screenStats)

	progress := plainView(m)
	if !containsAll(progress, "● статистика", "нет разбивки по буквам", "2 забега", "4 ошибки", "03:00") {
		t.Fatalf("progress view should explain missing legacy heat breakdown and total time:\n%s", progress)
	}
}

func TestProgressShowsTotalTimeAndTopFiveLetterErrors(t *testing.T) {
	f := newFixture(t)
	at := f.clock.Now()

	snapshot := records.Snapshot{
		Best:    records.Best{CPM: 200, Chars: 200, Errors: 20, Accuracy: 90.9, At: at},
		HasBest: true,
		Runs: []records.Run{
			{
				CPM: 120, Chars: 120, Errors: 112, Accuracy: 51.7, Elapsed: time.Minute, At: at,
				ErrorHeat: map[string]int{"о": 6, "к": 3, " ": 40, "*": 20},
			},
			{
				CPM: 150, Chars: 225, Errors: 89, Accuracy: 71.7, Elapsed: 90 * time.Second, At: at,
				ErrorHeat: map[string]int{"о": 6, "к": 4, "а": 5, "е": 4, "и": 3, "я": 1, " ": 10, "*": 5},
			},
		},
	}
	if err := f.store.SaveSnapshot(snapshot); err != nil {
		t.Fatalf("seed snapshot: %v", err)
	}

	// Total active time: 1m + 1m30s = 2m30s.
	const wantTotal = "02:30"
	const wantTop = "топ 5 ошибок: О 12 · К 7 · А 5 · Е 4 · И 3"

	for _, size := range [][2]int{{56, 18}, {100, 32}} {
		m := f.newModel(size[0], size[1])
		m, _ = pressKey(t, m, "s")
		requireScreen(t, m, screenStats)

		view := assertFrame(t, m, size[0], size[1])
		if !containsAll(view, wantTotal, "время") {
			t.Fatalf("%dx%d progress view missing total time %s:\n%s", size[0], size[1], wantTotal, view)
		}

		topLine := ""
		for _, line := range strings.Split(view, "\n") {
			if strings.Contains(line, "топ 5 ошибок:") {
				topLine = line
				break
			}
		}

		if !strings.Contains(topLine, wantTop) {
			t.Fatalf("%dx%d top errors line = %q, want %q", size[0], size[1], topLine, wantTop)
		}

		if strings.Contains(topLine, "Я") || strings.Contains(topLine, "␣") || strings.Contains(topLine, "…") {
			t.Fatalf("%dx%d top errors line includes non-top or non-letter entries: %q", size[0], size[1], topLine)
		}
	}
}

func TestSaveFailureNoticeFitsAllSizesAndKeepsHistoryInMemory(t *testing.T) {
	sizes := [][2]int{
		{56, 18},
		{60, 20},
		{68, 22},
		{80, 24},
		{92, 30},
		{100, 32},
	}

	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			f := newFixture(t)
			blockingFile := filepath.Join(testTempDir(t), "blocked")
			if err := os.WriteFile(blockingFile, []byte("file, not dir"), 0o644); err != nil {
				t.Fatalf("blocking file: %v", err)
			}

			f.store = records.NewStore(filepath.Join(blockingFile, "records.json"))
			m := startRun(t, f.newModel(size[0], size[1]))
			m = typeExpected(t, m, 5)
			f.clock.Advance(time.Minute)
			m = finishViaPause(t, m)

			if m.notice != saveFailedNotice {
				t.Fatalf("notice = %q, want %q", m.notice, saveFailedNotice)
			}

			if len(m.history) != 1 {
				t.Fatalf("history in memory = %d, want 1 after failed save", len(m.history))
			}

			view := assertFrame(t, m, size[0], size[1])
			if !containsAll(view, saveFailedNotice, "ошибки по буквам", "скорость по времени") {
				t.Fatalf("stats frame missing notice or analytics:\n%s", view)
			}
		})
	}
}

func TestStatsLayoutModes(t *testing.T) {
	cases := []struct {
		width, height int
		side, digits  bool
	}{
		{width: 56, height: 18, side: false, digits: false},
		{width: 68, height: 22, side: false, digits: false},
		{width: 80, height: 24, side: false, digits: true},
		{width: 92, height: 30, side: true, digits: true},
		{width: 100, height: 32, side: true, digits: true},
		{width: 140, height: 40, side: true, digits: true},
	}

	for _, tc := range cases {
		f := newFixture(t)
		m := f.newModel(tc.width, tc.height)
		m = startRun(t, m)
		m = finishViaPause(t, m)

		layout := m.statsLayout()
		if layout.sideBySide != tc.side || layout.digits != tc.digits {
			t.Errorf("%dx%d layout = {side=%v digits=%v rows=%d}, want side=%v digits=%v",
				tc.width, tc.height, layout.sideBySide, layout.digits, layout.chartRows, tc.side, tc.digits)
		}

		view := assertFrame(t, m, tc.width, tc.height)
		if !containsAll(view, "ошибки по буквам", "скорость по времени") {
			t.Errorf("%dx%d stats view missing analytics:\n%s", tc.width, tc.height, view)
		}
	}
}
