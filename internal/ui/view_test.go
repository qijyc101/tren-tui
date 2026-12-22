package ui

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/records"
)

func plainView(m Model) string {
	return ansi.Strip(m.View().Content)
}

func containsAll(s string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(s, part) {
			return false
		}
	}

	return true
}

func assertFrame(t *testing.T, m Model, width, height int) string {
	t.Helper()

	content := plainView(m)
	lines := strings.Split(content, "\n")

	if len(lines) != height {
		t.Fatalf("frame height = %d lines, want %d\n%s", len(lines), height, content)
	}

	for i, line := range lines {
		if w := lipgloss.Width(line); w != width {
			t.Errorf("line %d width = %d, want %d: %q", i, w, width, line)
		}
	}

	return content
}

func TestHomeViewContent(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(100, 32)

	content := assertFrame(t, m, 100, 32)
	if !containsAll(content,
		"трен",
		"слепая печать · йцукен",
		"печатай.",
		"не глядя.",
		"начать забег",
		"enter ↵",
		"статистика",
		"s статистика",
		"предложения",
		"d предложения",
		"выход",
		"ctrl+c выход",
		"сбросить статистику",
		"удалить свои",
		"бесконечный забег · лента",
		"режим: лента",
		"0 / 200",
		"личный рекорд",
		"пока пусто - начни первый забег",
	) {
		t.Fatalf("home view is missing required copy:\n%s", content)
	}

	if strings.Contains(content, "q выйти") || strings.Contains(content, "q выход") {
		t.Fatalf("home view still advertises q as exit:\n%s", content)
	}

	for _, redundant := range []string{
		"Текст едет",
		"Ошибки считаются",
		"backspace отключён",
		"мышь работает везде",
	} {
		if strings.Contains(content, redundant) {
			t.Fatalf("home view still contains redundant copy %q:\n%s", redundant, content)
		}
	}
}

func TestHomeShowsLoadedRecordOnce(t *testing.T) {
	f := newFixture(t)
	f.seedBest(t, recordsBest(214.4, 618, 97.2))

	m := f.newModel(100, 32)
	content := assertFrame(t, m, 100, 32)

	if !containsAll(content, "личный рекорд", "214 зн/мин", "618 знаков", "97,2%") {
		t.Fatalf("home view is missing record details:\n%s", content)
	}

	if count := strings.Count(content, "214 зн/мин"); count != 1 {
		t.Fatalf("home view shows personal best %d times, want once:\n%s", count, content)
	}
}

func TestFramesAtVariousSizes(t *testing.T) {
	sizes := [][2]int{
		{56, 18},
		{60, 20},
		{68, 22},
		{80, 24},
		{100, 32},
		{140, 40},
	}

	for _, size := range sizes {
		width, height := size[0], size[1]

		t.Run(strconv.Itoa(width)+"x"+strconv.Itoa(height), func(t *testing.T) {
			f := newFixture(t)
			m := f.newModel(width, height)

			home := assertFrame(t, m, width, height)
			if !containsAll(home, "начать забег", "статистика", "выход", "сбросить статистику", "удалить свои", "печатай.") {
				t.Fatalf("home frame missing content:\n%s", home)
			}

			if strings.Contains(home, "q выйти") || strings.Contains(home, "q выход") {
				t.Fatalf("home frame still advertises q as exit:\n%s", home)
			}

			m = startRun(t, m)
			runView := assertFrame(t, m, width, height)
			if !containsAll(runView, "пауза", "esc", "esc пауза", "ctrl+c выход", "зн/мин", "ошибки 0") {
				t.Fatalf("run frame missing content:\n%s", runView)
			}

			// A non-Latin mistake and a few accepted chars keep the status line busy.
			expected := m.run.Expected()
			wrong := '1'
			if expected == wrong {
				wrong = '2'
			}

			m, _ = pressRune(t, m, wrong)
			runWithError := assertFrame(t, m, width, height)
			if !containsAll(runWithError, "не та клавиша", "ошибки 1") {
				t.Fatalf("run frame missing mistake feedback:\n%s", runWithError)
			}

			m = typeExpected(t, m, 15)
			f.clock.Advance(time.Minute)
			assertFrame(t, m, width, height)

			m, _ = pressKey(t, m, "esc")
			pauseView := assertFrame(t, m, width, height)
			if !containsAll(pauseView, "● пауза", "продолжить", "завершить забег") {
				t.Fatalf("pause frame missing content:\n%s", pauseView)
			}

			for _, redundant := range []string{"забег остановлен", "клик мышью", "мышь работает везде"} {
				if strings.Contains(pauseView, redundant) {
					t.Fatalf("pause frame still contains redundant copy %q:\n%s", redundant, pauseView)
				}
			}

			m, _ = pressKey(t, m, "f")
			statsView := assertFrame(t, m, width, height)
			if !containsAll(statsView, "забег завершён", "набрано", "ошибки", "точность", "время", "новый рекорд", "ещё забег", "в меню", "выход") {
				t.Fatalf("stats frame missing content:\n%s", statsView)
			}

			if !containsAll(statsView, "ошибки по буквам", "скорость по времени", "15 знаков", "наведи на график") {
				t.Fatalf("stats frame missing analytics:\n%s", statsView)
			}

			if strings.Contains(statsView, "мышь работает везде") {
				t.Fatalf("stats frame still contains redundant copy:\n%s", statsView)
			}

			if m.statsCompact() {
				if !containsAll(statsView, "скорость", "зн/мин") {
					t.Fatalf("compact stats missing hero text:\n%s", statsView)
				}

				if strings.Contains(statsView, "███") {
					t.Fatalf("compact stats should not use block digits:\n%s", statsView)
				}
			} else {
				if !containsAll(statsView, "скорость", "зн/мин", "███") {
					t.Fatalf("full stats missing hero digits or labels:\n%s", statsView)
				}
			}
		})
	}
}

func TestTrackGeometryErrorsAndMotion(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))

	width := trackWidth(100)
	if width != maxTrackWidth {
		t.Fatalf("track width at 100 cols = %d, want %d", width, maxTrackWidth)
	}

	cursorX := width / 2
	leftPad := (100 - width) / 2
	screenCursor := leftPad + cursorX

	lines := func() []string {
		return strings.Split(plainView(m), "\n")
	}

	bodyTop := 2 + (m.height-4-6)/2
	topRuleIndex := bodyTop
	trackIndex := bodyTop + 2
	statusIndex := bodyTop + 3
	bottomRuleIndex := bodyTop + 5

	frame := lines()
	if len(frame) != 32 {
		t.Fatalf("frame height = %d, want 32", len(frame))
	}

	topRunes := []rune(frame[topRuleIndex])
	bottomRunes := []rune(frame[bottomRuleIndex])
	trackRunes := []rune(frame[trackIndex])

	if len(topRunes) != 100 || len(trackRunes) != 100 {
		t.Fatalf("line rune lengths = (%d, %d), want 100", len(topRunes), len(trackRunes))
	}

	if topRunes[screenCursor] != '┬' || bottomRunes[screenCursor] != '┴' {
		t.Fatalf("guide ticks = (%q, %q) at %d, want ┬ and ┴", topRunes[screenCursor], bottomRunes[screenCursor], screenCursor)
	}

	if trackRunes[screenCursor] != m.run.Expected() {
		t.Fatalf("cursor cell = %q, want expected %q", trackRunes[screenCursor], m.run.Expected())
	}

	if trackRunes[screenCursor-1] != ' ' {
		t.Fatalf("left of cursor at start = %q, want space", trackRunes[screenCursor-1])
	}

	// The first sentence starts at the cursor and runs to the right.
	for offset := 1; offset <= 25; offset++ {
		want := m.run.RuneAt(offset)
		if trackRunes[screenCursor+offset] != want {
			t.Fatalf("future cell +%d = %q, want %q", offset, trackRunes[screenCursor+offset], want)
		}
	}

	before := frame[trackIndex]
	beforeExpected := m.run.Expected()

	// Wrong key: nothing moves, the top guide tick turns into a cross.
	wrong := '1'
	if beforeExpected == wrong {
		wrong = '2'
	}

	m, _ = pressRune(t, m, wrong)
	frame = lines()
	afterMistake := frame[trackIndex]

	for i := range []rune(before) {
		if []rune(before)[i] != []rune(afterMistake)[i] {
			t.Fatalf("track moved after a mistake at column %d: %q -> %q", i, []rune(before)[i], []rune(afterMistake)[i])
		}
	}

	if []rune(frame[topRuleIndex])[screenCursor] != '×' {
		t.Fatalf("top tick after mistake = %q, want ×", []rune(frame[topRuleIndex])[screenCursor])
	}

	if !strings.Contains(frame[statusIndex], "не та клавиша") {
		t.Fatalf("status line = %q, want mistake text", frame[statusIndex])
	}

	// Correct key: tape shifts left by one cell, cursor stays in the centre.
	m = typeExpected(t, m, 1)
	frame = lines()
	trackRunes = []rune(frame[trackIndex])
	oldRunes := []rune(before)

	if trackRunes[screenCursor] != m.run.Expected() {
		t.Fatalf("cursor cell after typing = %q, want next expected %q", trackRunes[screenCursor], m.run.Expected())
	}

	if m.run.Expected() == beforeExpected {
		t.Fatal("expected rune did not change after typing")
	}

	if trackRunes[screenCursor-1] != beforeExpected {
		t.Fatalf("typed rune left of cursor = %q, want %q", trackRunes[screenCursor-1], beforeExpected)
	}

	if []rune(frame[topRuleIndex])[screenCursor] != '┬' {
		t.Fatalf("top tick after recovery = %q, want ┬", []rune(frame[topRuleIndex])[screenCursor])
	}

	// Everything from the cursor up to the second-to-last track cell is the
	// previous tape shifted one cell left: text flows right-to-left under the
	// cursor. The last cell receives the next rune from beyond the visible tape.
	lastShiftedColumn := leftPad + width - 2
	for col := screenCursor; col <= lastShiftedColumn; col++ {
		if trackRunes[col] != oldRunes[col+1] {
			t.Fatalf("tape shift mismatch at column %d: got %q, want old[%d] = %q", col, trackRunes[col], col+1, oldRunes[col+1])
		}
	}

	if trackRunes[screenCursor-1] != oldRunes[screenCursor] {
		t.Fatalf("cursor target did not flow to the left: got %q, want %q", trackRunes[screenCursor-1], oldRunes[screenCursor])
	}

	m = typeExpected(t, m, 1)
	frame = lines()
	if []rune(frame[trackIndex])[screenCursor-1] != oldRunes[screenCursor+1] {
		t.Fatalf("second accepted rune is at the wrong cell: %q", []rune(frame[trackIndex])[screenCursor-1])
	}
}

func TestTrackWidthIsOddAndResponsive(t *testing.T) {
	cases := []struct {
		screen int
		want   int
	}{
		{screen: 56, want: 51},
		{screen: 80, want: 75},
		{screen: 81, want: 77},
		{screen: 100, want: 79},
		{screen: 140, want: 79},
	}

	for _, tc := range cases {
		if got := trackWidth(tc.screen); got != tc.want {
			t.Errorf("trackWidth(%d) = %d, want %d", tc.screen, got, tc.want)
		}
	}
}

func TestTooSmallScreen(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(55, 18)
	content := assertFrame(t, m, 55, 18)

	if !containsAll(content, "окно слишком маленькое", "нужно минимум 56 × 18", "сейчас 55 × 18") {
		t.Fatalf("too-small screen missing copy:\n%s", content)
	}

	m = f.newModel(56, 17)
	content = assertFrame(t, m, 56, 17)
	if !containsAll(content, "окно слишком маленькое", "сейчас 56 × 17") {
		t.Fatalf("too-small screen at low height missing copy:\n%s", content)
	}

	// Once the window grows, the home screen returns.
	m, _ = updateMsg(t, m, tea.WindowSizeMsg{Width: 56, Height: 18})
	content = assertFrame(t, m, 56, 18)
	if !containsAll(content, "начать забег", "выход") {
		t.Fatalf("home screen did not render after growing:\n%s", content)
	}
}

func TestRenderDigits(t *testing.T) {
	p := newPalette(true)
	lines := renderDigits("159", p)

	if len(lines) != digitHeight {
		t.Fatalf("digit lines = %d, want %d", len(lines), digitHeight)
	}

	for i, line := range lines {
		if w := lipgloss.Width(line); w != 11 {
			t.Errorf("digit line %d width = %d, want 11", i, w)
		}
	}

	if got := ansi.Strip(lines[0]); got != " █  ███ ███" {
		t.Errorf("top row of 159 = %q, want %q", got, " █  ███ ███")
	}

	if got := ansi.Strip(lines[4]); got != "███ ███ ███" {
		t.Errorf("bottom row of 159 = %q, want %q", got, "███ ███ ███")
	}

	fallback := renderDigits("n/a", p)
	if got := ansi.Strip(fallback[0]); got != "███" {
		t.Errorf("non-digit input fallback = %q, want zero glyph", got)
	}
}

func TestFormattingHelpers(t *testing.T) {
	clockCases := []struct {
		d    time.Duration
		want string
	}{
		{d: -time.Second, want: "00:00"},
		{d: 0, want: "00:00"},
		{d: 59 * time.Second, want: "00:59"},
		{d: 61 * time.Second, want: "01:01"},
		{d: 59*time.Minute + 59*time.Second, want: "59:59"},
		{d: time.Hour + time.Minute + time.Second, want: "1:01:01"},
	}

	for _, tc := range clockCases {
		if got := formatClock(tc.d); got != tc.want {
			t.Errorf("formatClock(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}

	cpmCases := []struct {
		v    float64
		want string
	}{
		{v: 0, want: "0"},
		{v: 119.4, want: "119"},
		{v: 119.5, want: "120"},
		{v: 120.4, want: "120"},
		{v: -5, want: "0"},
		{v: math.NaN(), want: "0"},
		{v: math.Inf(1), want: "0"},
	}

	for _, tc := range cpmCases {
		if got := formatCPM(tc.v); got != tc.want {
			t.Errorf("formatCPM(%v) = %q, want %q", tc.v, got, tc.want)
		}
	}

	percentCases := []struct {
		v    float64
		want string
	}{
		{v: 0, want: "0,0%"},
		{v: 100, want: "100,0%"},
		{v: 97.26, want: "97,3%"},
		{v: 50, want: "50,0%"},
		{v: math.NaN(), want: "0,0%"},
	}

	for _, tc := range percentCases {
		if got := formatPercent(tc.v); got != tc.want {
			t.Errorf("formatPercent(%v) = %q, want %q", tc.v, got, tc.want)
		}
	}
}

func TestPluralAndWrongRuneHelpers(t *testing.T) {
	charsCases := map[int]string{
		0:   "0 знаков",
		1:   "1 знак",
		2:   "2 знака",
		4:   "4 знака",
		5:   "5 знаков",
		11:  "11 знаков",
		12:  "12 знаков",
		14:  "14 знаков",
		21:  "21 знак",
		22:  "22 знака",
		101: "101 знак",
		111: "111 знаков",
	}

	for n, want := range charsCases {
		if got := charsLabel(n); got != want {
			t.Errorf("charsLabel(%d) = %q, want %q", n, got, want)
		}
	}

	if got := errorsLabel(1); got != "1 ошибка" {
		t.Errorf("errorsLabel(1) = %q", got)
	}

	if got := errorsLabel(2); got != "2 ошибки" {
		t.Errorf("errorsLabel(2) = %q", got)
	}

	if got := errorsLabel(5); got != "5 ошибок" {
		t.Errorf("errorsLabel(5) = %q", got)
	}

	if got := errorsLabel(21); got != "21 ошибка" {
		t.Errorf("errorsLabel(21) = %q", got)
	}

	if got := describeWrongRune(' '); got != "пробел" {
		t.Errorf("describeWrongRune(space) = %q", got)
	}

	if got := describeWrongRune(0); got != "" {
		t.Errorf("describeWrongRune(0) = %q, want empty", got)
	}

	if got := describeWrongRune('a'); got != "«a»" {
		t.Errorf("describeWrongRune(a) = %q", got)
	}

	if !isLatinLetter('h') || !isLatinLetter('G') || isLatinLetter('а') {
		t.Error("isLatinLetter misclassified a rune")
	}
}

func TestKeyHelpers(t *testing.T) {
	if name := keyName(tea.KeyPressMsg{Code: 'F', Text: "F"}); name != "f" {
		t.Errorf("keyName(F) = %q, want f", name)
	}

	if name := keyName(tea.KeyPressMsg{Code: 'А', Text: "А"}); name != "а" {
		t.Errorf("keyName(А) = %q, want а", name)
	}

	if name := keyName(tea.KeyPressMsg{Code: tea.KeyEscape}); name != "esc" {
		t.Errorf("keyName(Escape) = %q, want esc", name)
	}

	if name := keyName(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}); name != "ctrl+c" {
		t.Errorf("keyName(ctrl+c) = %q", name)
	}

	if r, ok := singleRune(tea.KeyPressMsg{Text: "ё", Code: 'ё'}); !ok || r != 'ё' {
		t.Errorf("singleRune(ё) = (%q, %v), want (ё, true)", r, ok)
	}

	if r, ok := singleRune(tea.KeyPressMsg{Code: tea.KeySpace}); !ok || r != ' ' {
		t.Errorf("singleRune(KeySpace) = (%q, %v), want space", r, ok)
	}

	if r, ok := singleRune(tea.KeyPressMsg{Text: " ", Code: tea.KeySpace}); !ok || r != ' ' {
		t.Errorf("singleRune(space text) = (%q, %v), want space", r, ok)
	}

	// Windows VT input delivers a bare Shift press as NUL, which Bubble Tea
	// decodes as Ctrl+Space with empty Text; it must not type a space.
	if _, ok := singleRune(tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}); ok {
		t.Error("singleRune accepted Ctrl+Space modifier event as printable text")
	}

	if _, ok := singleRune(tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModShift}); ok {
		t.Error("singleRune accepted Shift+Space without text as printable text")
	}

	if r, ok := singleRune(tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCapsLock}); !ok || r != ' ' {
		t.Errorf("singleRune(space with lock modifier) = (%q, %v), want space", r, ok)
	}

	if _, ok := singleRune(tea.KeyPressMsg{Text: "аб", Code: 'а'}); ok {
		t.Error("singleRune accepted multi-rune text")
	}

	if _, ok := singleRune(tea.KeyPressMsg{Code: tea.KeyEnter}); ok {
		t.Error("singleRune accepted Enter")
	}
}

func TestPauseOverlayPreservesBackgroundAndShowsFrozenState(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))
	m = typeExpected(t, m, 7)
	f.clock.Advance(42 * time.Second)

	m, _ = pressKey(t, m, "esc")
	f.clock.Advance(time.Hour)

	content := assertFrame(t, m, 100, 32)
	if !containsAll(content,
		"● пауза",
		"00:42",
		"7 знаков",
		"0 ошибок",
		"продолжить",
		"завершить забег",
		"трен",
	) {
		t.Fatalf("pause view missing frozen state or backdrop:\n%s", content)
	}

	if !strings.Contains(content, "┌") || !strings.Contains(content, "┘") {
		t.Fatalf("pause dialog border missing:\n%s", content)
	}
}

func recordsBest(cpm float64, chars int, accuracy float64) records.Best {
	return records.Best{CPM: cpm, Chars: chars, Errors: 12, Accuracy: accuracy}
}

func viewWithZones(t *testing.T, m Model, ids ...string) map[string]*zone.ZoneInfo {
	t.Helper()

	// Drop zones from the previous frame so the polling below waits for the
	// asynchronous scan of this View call instead of accepting stale bounds.
	for _, id := range ids {
		zone.Clear(id)
	}

	view := m.View()
	if view.Content == "" {
		t.Fatal("View returned empty content")
	}

	zones := make(map[string]*zone.ZoneInfo, len(ids))
	for _, id := range ids {
		deadline := time.Now().Add(3 * time.Second)
		for {
			z := zone.Get(id)
			if z != nil && !z.IsZero() {
				zones[id] = z
				break
			}

			if time.Now().After(deadline) {
				t.Fatalf("zone %q was not registered for screen %v", id, m.screen)
			}

			time.Sleep(time.Millisecond)
		}
	}

	return zones
}

func clickZone(z *zone.ZoneInfo) tea.MouseClickMsg {
	return tea.MouseClickMsg{
		X:      z.StartX + (z.EndX-z.StartX)/2,
		Y:      z.StartY + (z.EndY-z.StartY)/2,
		Button: tea.MouseLeft,
	}
}

func moveZone(z *zone.ZoneInfo) tea.MouseMotionMsg {
	return tea.MouseMotionMsg{
		X: z.StartX + (z.EndX-z.StartX)/2,
		Y: z.StartY + (z.EndY-z.StartY)/2,
	}
}

func TestMouseHoverAndClickFlow(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(100, 32)

	// Home: hover feedback and start click.
	zones := viewWithZones(t, m, zoneStart, zoneQuit)
	beforeHover := m.View().Content

	m, _ = updateMsg(t, m, moveZone(zones[zoneStart]))
	if m.hoverZone != zoneStart {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneStart)
	}

	afterHover := m.View().Content
	if beforeHover == afterHover {
		t.Fatal("hovering the primary button did not change rendered output")
	}

	m, _ = updateMsg(t, m, tea.MouseMotionMsg{X: 0, Y: 0})
	if m.hoverZone != "" {
		t.Fatalf("hoverZone outside buttons = %q, want empty", m.hoverZone)
	}

	m, cmd := updateMsg(t, m, clickZone(zones[zoneStart]))
	if cmd == nil {
		t.Fatal("clicking start returned nil command")
	}

	requireScreen(t, m, screenRun)
	if m.hoverZone != "" {
		t.Fatalf("hoverZone leaked into run screen: %q", m.hoverZone)
	}

	// Run: pause button hover, right click ignored, left click pauses.
	zones = viewWithZones(t, m, zonePause)
	m, _ = updateMsg(t, m, moveZone(zones[zonePause]))
	if m.hoverZone != zonePause {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zonePause)
	}

	rightClick := clickZone(zones[zonePause])
	rightClick.Button = tea.MouseRight
	m, _ = updateMsg(t, m, rightClick)
	requireScreen(t, m, screenRun)

	m, cmd = updateMsg(t, m, clickZone(zones[zonePause]))
	if cmd != nil {
		t.Fatal("pause click returned non-nil command")
	}

	requireScreen(t, m, screenPause)

	// Pause: hover resume, click it to continue.
	zones = viewWithZones(t, m, zoneResume, zoneFinish)
	m, _ = updateMsg(t, m, moveZone(zones[zoneResume]))
	if m.hoverZone != zoneResume {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneResume)
	}

	m, cmd = updateMsg(t, m, clickZone(zones[zoneResume]))
	if cmd == nil {
		t.Fatal("clicking resume returned nil command")
	}

	requireScreen(t, m, screenRun)

	// Pause again and click finish.
	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenPause)

	zones = viewWithZones(t, m, zoneResume, zoneFinish)
	m, _ = updateMsg(t, m, moveZone(zones[zoneFinish]))
	if m.hoverZone != zoneFinish {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneFinish)
	}

	m, cmd = updateMsg(t, m, clickZone(zones[zoneFinish]))
	if cmd != nil {
		t.Fatal("finish click returned non-nil command")
	}

	requireScreen(t, m, screenStats)

	// Stats: click "ещё забег".
	zones = viewWithZones(t, m, zoneAgain, zoneMenu, zoneExit)
	m, cmd = updateMsg(t, m, clickZone(zones[zoneAgain]))
	if cmd == nil {
		t.Fatal("clicking again returned nil command")
	}

	requireScreen(t, m, screenRun)

	// Finish another empty run and click "в меню".
	m, _ = pressKey(t, m, "esc")
	m, _ = pressKey(t, m, "f")
	requireScreen(t, m, screenStats)

	zones = viewWithZones(t, m, zoneAgain, zoneMenu, zoneExit)
	m, _ = updateMsg(t, m, moveZone(zones[zoneMenu]))
	if m.hoverZone != zoneMenu {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneMenu)
	}

	m, cmd = updateMsg(t, m, clickZone(zones[zoneMenu]))
	if cmd != nil {
		t.Fatal("menu click returned non-nil command")
	}

	requireScreen(t, m, screenHome)

	// Home: click quit.
	zones = viewWithZones(t, m, zoneStart, zoneQuit)
	m, cmd = updateMsg(t, m, clickZone(zones[zoneQuit]))
	if !isQuitCmd(cmd) {
		t.Fatal("clicking quit did not return a quit command")
	}
}

func TestMouseExitFromStats(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))
	m = finishViaPause(t, m)

	zones := viewWithZones(t, m, zoneAgain, zoneMenu, zoneExit)
	m, cmd := updateMsg(t, m, clickZone(zones[zoneExit]))
	if !isQuitCmd(cmd) {
		t.Fatal("clicking exit on stats did not quit")
	}

	if m.screen != screenStats {
		t.Fatalf("exit click changed screen to %v", m.screen)
	}
}
