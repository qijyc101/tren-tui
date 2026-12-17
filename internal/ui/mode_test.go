package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tren-tui/internal/settings"
	"tren-tui/internal/typing"
)

func TestHomeModeToggleViaKeyAndPersistence(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(100, 32)

	if m.mode != typing.ModeTape {
		t.Fatalf("initial mode = %v, want tape", m.mode)
	}

	home := assertFrame(t, m, 100, 32)
	if !containsAll(home, "режим: лента", "m", "бесконечный забег · лента") {
		t.Fatalf("home view missing tape mode control:\n%s", home)
	}

	m, _ = pressKey(t, m, "m")
	if m.mode != typing.ModeMultiline {
		t.Fatalf("mode after m = %v, want multiline", m.mode)
	}

	home = assertFrame(t, m, 100, 32)
	if !containsAll(home, "режим: многострочный", "бесконечный забег · многострочный") {
		t.Fatalf("home view missing multiline mode copy:\n%s", home)
	}

	mode, err := f.settings.LoadMode()
	if err != nil || mode != typing.ModeMultiline {
		t.Fatalf("persisted mode after m = (%v, %v), want multiline", mode, err)
	}

	reloaded := f.newModel(100, 32)
	if reloaded.mode != typing.ModeMultiline {
		t.Fatalf("reloaded mode = %v, want multiline", reloaded.mode)
	}

	if view := assertFrame(t, reloaded, 100, 32); !containsAll(view, "режим: многострочный") {
		t.Fatalf("reloaded home view missing multiline mode:\n%s", view)
	}

	// A new model starts runs in the persisted mode and "again" keeps it.
	reloaded = startRun(t, reloaded)
	if reloaded.run.Mode() != typing.ModeMultiline {
		t.Fatalf("run mode after reload = %v, want multiline", reloaded.run.Mode())
	}

	reloaded = finishViaPause(t, reloaded)
	requireScreen(t, reloaded, screenStats)

	reloaded, cmd := pressKey(t, reloaded, "r")
	if cmd == nil {
		t.Fatal("r on stats did not start another run")
	}

	if reloaded.run == nil || reloaded.run.Mode() != typing.ModeMultiline {
		t.Fatalf("next run mode = %v, want multiline", reloaded.run)
	}

	// Cyrillic ь (physical M) switches back and persists tape mode.
	m, _ = pressKey(t, m, "ь")
	if m.mode != typing.ModeTape {
		t.Fatalf("mode after ь = %v, want tape", m.mode)
	}

	mode, err = f.settings.LoadMode()
	if err != nil || mode != typing.ModeTape {
		t.Fatalf("persisted mode after ь = (%v, %v), want tape", mode, err)
	}
}

func TestHomeModeToggleViaMouse(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(80, 24)

	zones := viewWithZones(t, m, zoneHomeMode)
	m, _ = updateMsg(t, m, moveZone(zones[zoneHomeMode]))
	if m.hoverZone != zoneHomeMode {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneHomeMode)
	}

	m, cmd := updateMsg(t, m, clickZone(zones[zoneHomeMode]))
	if cmd != nil {
		t.Fatal("mode click returned non-nil command")
	}

	if m.mode != typing.ModeMultiline {
		t.Fatalf("mode after click = %v, want multiline", m.mode)
	}

	if view := assertFrame(t, m, 80, 24); !containsAll(view, "режим: многострочный") {
		t.Fatalf("home view after mode click missing multiline label:\n%s", view)
	}
}

func TestMultilineFramesCursorStartAndPause(t *testing.T) {
	sizes := [][2]int{
		{56, 18},
		{80, 24},
		{100, 32},
		{140, 40},
	}

	for _, size := range sizes {
		width, height := size[0], size[1]
		f := newFixture(t)
		m := f.newModel(width, height)

		m, _ = pressKey(t, m, "m")
		m = startRun(t, m)
		if m.run.Mode() != typing.ModeMultiline {
			t.Fatalf("%dx%d: run mode = %v, want multiline", width, height, m.run.Mode())
		}

		view := assertFrame(t, m, width, height)
		if !containsAll(view, "пауза", "esc пауза", "ctrl+c выход", "ошибки 0") {
			t.Fatalf("%dx%d: multiline run frame missing chrome:\n%s", width, height, view)
		}

		rowCount := multilineTextRows(height)
		if rowCount < minMultilineRows || rowCount > maxMultilineRows {
			t.Fatalf("%dx%d: text rows = %d, want within [%d, %d]", width, height, rowCount, minMultilineRows, maxMultilineRows)
		}

		blockWidth := multilineTextWidth(width)
		leftMargin := (width - blockWidth) / 2
		bodyHeight := height - screenChromeLines
		bodyTop := (bodyHeight - (rowCount + 2)) / 2
		if bodyTop < 0 {
			bodyTop = 0
		}

		lines := strings.Split(view, "\n")
		textTop := 2 + bodyTop
		expected := m.run.Expected()
		firstRow := []rune(lines[textTop])
		if len(firstRow) <= leftMargin || firstRow[leftMargin] != expected {
			t.Fatalf("%dx%d: cursor does not start at the beginning of the text block: line %q, expected %q at column %d", width, height, lines[textTop], expected, leftMargin)
		}

		if strings.TrimSpace(string(firstRow[:leftMargin])) != "" {
			t.Fatalf("%dx%d: text block starts left of its margin: %q", width, height, lines[textTop])
		}

		for row := 0; row < rowCount; row++ {
			if strings.TrimSpace(lines[textTop+row]) == "" {
				t.Fatalf("%dx%d: text row %d is empty:\n%s", width, height, row, view)
			}
		}

		m, _ = pressKey(t, m, "esc")
		pauseView := assertFrame(t, m, width, height)
		if !containsAll(pauseView, "● пауза", "продолжить", "завершить забег") {
			t.Fatalf("%dx%d: multiline pause frame missing content:\n%s", width, height, pauseView)
		}

		m, _ = pressKey(t, m, "f")
		requireScreen(t, m, screenStats)
		assertFrame(t, m, width, height)
	}
}

func TestMultilineInsertsWrongRuneAndBackspaceErasesIt(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(100, 32)
	m, _ = pressKey(t, m, "m")
	m = startRun(t, m)

	expected := m.run.Expected()
	wrong := '1'
	if expected == wrong {
		wrong = '2'
	}

	m, cmd := pressRune(t, m, wrong)
	if cmd != nil {
		t.Fatal("mistake returned non-nil command")
	}

	pending, ok := m.run.PendingMistake()
	if !ok || pending != wrong {
		t.Fatalf("PendingMistake() = (%q, %v), want inserted %q", pending, ok, wrong)
	}

	if m.run.Cursor() != 0 || m.run.Stats().Errors != 1 || m.run.Stats().Chars != 0 {
		t.Fatalf("after inserted mistake: cursor=%d stats=%+v", m.run.Cursor(), m.run.Stats())
	}

	body := m.runBody(m.p, true)
	plainBody := ansi.Strip(body[0])
	if !strings.HasPrefix(plainBody, string(wrong)) {
		t.Fatalf("inserted mistake is not visible at the start of the text: %q", plainBody)
	}

	wrongStyle := lipgloss.NewStyle().
		Foreground(m.p.accentInk).
		Background(m.p.error).
		Bold(true).
		Render(string(wrong))
	if !strings.HasPrefix(body[0], wrongStyle) {
		t.Fatalf("inserted mistake is not highlighted with the error color: %q", body[0])
	}

	status := ansi.Strip(body[multilineTextRows(m.height)+1])
	if !containsAll(status, "не та клавиша", "backspace стереть") {
		t.Fatalf("status line = %q, want mistake and backspace instruction", status)
	}

	// The correct key does not advance or clear the inserted mistake.
	m, _ = pressRune(t, m, expected)
	if m.run.Cursor() != 0 || m.run.Stats().Errors != 1 {
		t.Fatalf("typing while mistake pending changed state: cursor=%d stats=%+v", m.run.Cursor(), m.run.Stats())
	}

	if pending, ok := m.run.PendingMistake(); !ok || pending != wrong {
		t.Fatalf("pending mistake after blocked key = (%q, %v), want %q", pending, ok, wrong)
	}

	if m.lastWrong != wrong {
		t.Fatalf("lastWrong = %q, want %q", m.lastWrong, wrong)
	}

	// Backspace erases only the inserted mistake.
	m, _ = pressKey(t, m, "backspace")
	if _, ok := m.run.PendingMistake(); ok {
		t.Fatal("Backspace did not erase the inserted mistake")
	}

	if m.run.Cursor() != 0 || m.run.Stats().Errors != 1 {
		t.Fatalf("Backspace changed counters: cursor=%d stats=%+v", m.run.Cursor(), m.run.Stats())
	}

	if m.lastWrong != 0 || m.hint != "" {
		t.Fatalf("after Backspace: lastWrong=%q hint=%q, want clear", m.lastWrong, m.hint)
	}

	body = m.runBody(m.p, true)
	if status := ansi.Strip(body[multilineTextRows(m.height)+1]); containsAll(status, "не та клавиша", "backspace стереть") {
		t.Fatalf("mistake status still visible after Backspace: %q", status)
	}

	// Backspace without an inserted mistake only shows a hint.
	m, _ = pressKey(t, m, "backspace")
	if m.hint != multilineBackspaceHint {
		t.Fatalf("hint = %q, want %q", m.hint, multilineBackspaceHint)
	}

	if m.run.Cursor() != 0 || m.run.Stats().Errors != 1 {
		t.Fatalf("idle Backspace changed counters: cursor=%d stats=%+v", m.run.Cursor(), m.run.Stats())
	}

	if view := plainView(m); !containsAll(view, multilineBackspaceHint) {
		t.Fatalf("backspace hint missing from view:\n%s", view)
	}

	// Typing the correct rune now advances and colors the typed letter.
	m, _ = pressRune(t, m, expected)
	if m.run.Cursor() != 1 {
		t.Fatalf("cursor after correct rune = %d, want 1", m.run.Cursor())
	}

	stats := m.run.Stats()
	if stats.Chars != 1 || stats.Errors != 1 || stats.Accuracy != 50 {
		t.Fatalf("stats after correction = %+v, want 1 char, 1 error, 50%% accuracy", stats)
	}

	if m.lastWrong != 0 || m.hint != "" {
		t.Fatalf("feedback after accepted rune: lastWrong=%q hint=%q", m.lastWrong, m.hint)
	}

	body = m.runBody(m.p, true)
	typedStyle := text(m.p.accent).Render(string(expected))
	if !strings.HasPrefix(body[0], typedStyle) {
		t.Fatalf("typed rune is not colored with the accent: %q", body[0])
	}

	// The run result keeps the corrected mistake in errors and the heatmap.
	m = finishViaPause(t, m)
	requireScreen(t, m, screenStats)
	if m.result.Chars != 1 || m.result.Errors != 1 {
		t.Fatalf("finished multiline result = %+v, want 1 char, 1 error", m.result)
	}

	if len(m.heat) != 1 {
		t.Fatalf("multiline heat = %v, want one mistake entry", m.heat)
	}
}

func TestMultilinePauseKeepsInsertedMistakeFeedback(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(80, 24)
	m, _ = pressKey(t, m, "m")
	m = startRun(t, m)

	expected := m.run.Expected()
	wrong := '1'
	if expected == wrong {
		wrong = '2'
	}

	m, _ = pressRune(t, m, wrong)
	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenPause)
	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenRun)

	if view := plainView(m); !containsAll(view, "не та клавиша", "backspace стереть") {
		t.Fatalf("mistake feedback missing after resume:\n%s", view)
	}

	m, _ = pressKey(t, m, "backspace")
	if _, ok := m.run.PendingMistake(); ok {
		t.Fatal("pending mistake was not erased after resume")
	}

	m = typeExpected(t, m, 1)
	if m.run.Cursor() != 1 {
		t.Fatalf("cursor after resumed typing = %d, want 1", m.run.Cursor())
	}
}

func TestWrapRunesWrapsAtSpacesAndKeepsContiguity(t *testing.T) {
	sourceText := "Привет мир это тест переноса строк для проверки"
	through := len([]rune(sourceText)) - 1
	padded := []rune(sourceText + strings.Repeat(" ", 64))
	at := func(index int) rune {
		return padded[index]
	}

	const width = 12
	rows := wrapRunes(at, width, through)
	if len(rows) < 2 {
		t.Fatalf("wrapRunes produced %d rows, want multiple", len(rows))
	}

	if rows[0].start != 0 || rows[0].end != 11 {
		t.Fatalf("first row = %+v, want [0,11) breaking after a space", rows[0])
	}

	if got := string(padded[rows[0].start:rows[0].end]); got != "Привет мир " {
		t.Fatalf("first row text = %q, want %q", got, "Привет мир ")
	}

	if got := padded[rows[1].start]; got == ' ' {
		t.Fatal("second row starts with a space after word wrap")
	}

	previousEnd := 0
	for i, row := range rows {
		if row.start != previousEnd {
			t.Fatalf("row %d starts at %d, want contiguous %d", i, row.start, previousEnd)
		}

		if row.end <= row.start || row.end-row.start > width {
			t.Fatalf("row %d = %+v, want length within [1,%d]", i, row, width)
		}

		previousEnd = row.end
	}

	if rows[len(rows)-1].end <= through {
		t.Fatalf("rows do not cover through index %d: last row %+v", through, rows[len(rows)-1])
	}

	longWord := "супердлинноеслово"
	longThrough := len([]rune(longWord)) - 1
	longPadded := []rune(longWord + strings.Repeat(" ", 16))
	longAt := func(index int) rune {
		return longPadded[index]
	}

	hardRows := wrapRunes(longAt, 5, longThrough)
	if len(hardRows) == 0 {
		t.Fatal("wrapRunes produced no rows for a long word")
	}

	covered := 0
	for i, row := range hardRows {
		if row.end-row.start != 5 {
			t.Fatalf("hard-wrap row %d = %+v, want length 5", i, row)
		}

		covered = row.end
	}

	if got := string(longPadded[:covered])[:len(longWord)]; got != longWord {
		t.Fatalf("hard-wrap changed the word: got %q, want %q", got, longWord)
	}

	if covered <= longThrough {
		t.Fatalf("hard-wrap rows cover %d runes, want more than %d", covered, longThrough)
	}

	single := wrapRunes(at, width, 0)
	if len(single) != 1 || single[0].start != 0 || single[0].end <= 0 {
		t.Fatalf("wrapRunes through index 0 = %+v, want one covering row", single)
	}
}

func TestMultilineLayoutHelpers(t *testing.T) {
	rowCases := map[int]int{
		18: 6,
		20: 7,
		22: 8,
		24: 8,
		32: 8,
		40: 8,
	}

	for height, want := range rowCases {
		if got := multilineTextRows(height); got != want {
			t.Errorf("multilineTextRows(%d) = %d, want %d", height, got, want)
		}
	}

	for height := 18; height <= 40; height++ {
		if rows := multilineTextRows(height); rows < minMultilineRows || rows > maxMultilineRows {
			t.Errorf("multilineTextRows(%d) = %d, want within [%d,%d]", height, rows, minMultilineRows, maxMultilineRows)
		}
	}

	widthCases := map[int]int{
		56:  52,
		80:  76,
		100: 84,
		140: 84,
	}

	for width, want := range widthCases {
		if got := multilineTextWidth(width); got != want {
			t.Errorf("multilineTextWidth(%d) = %d, want %d", width, got, want)
		}
	}

	windowCases := map[int]int{
		0: 0,
		1: 0,
		2: 1,
		3: 2,
		7: 6,
	}

	for cursorRow, want := range windowCases {
		if got := multilineWindowStart(cursorRow); got != want {
			t.Errorf("multilineWindowStart(%d) = %d, want %d", cursorRow, got, want)
		}
	}
}

func TestModifierKeyEventDoesNotTypeSpaceInEitherMode(t *testing.T) {
	// On Windows VT input a bare Shift press (needed for the first uppercase
	// letter) arrives as NUL, which Bubble Tea decodes as Ctrl+Space with empty
	// Text. It must be ignored instead of typed as a space.
	shiftPress := tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}

	for _, mode := range []typing.Mode{typing.ModeTape, typing.ModeMultiline} {
		f := newFixture(t)
		m := f.newModel(100, 32)
		if mode == typing.ModeMultiline {
			m, _ = pressKey(t, m, "m")
		}

		m = startRun(t, m)
		expected := m.run.Expected()

		m, _ = updateMsg(t, m, shiftPress)
		if m.run.Stats().Errors != 0 || m.run.Cursor() != 0 {
			t.Fatalf("mode %v: modifier event changed run: cursor=%d stats=%+v", mode, m.run.Cursor(), m.run.Stats())
		}

		if pending, ok := m.run.PendingMistake(); ok {
			t.Fatalf("mode %v: modifier event inserted pending mistake %q", mode, pending)
		}

		if m.lastWrong != 0 || m.hint != "" {
			t.Fatalf("mode %v: modifier event showed feedback: lastWrong=%q hint=%q", mode, m.lastWrong, m.hint)
		}

		if view := plainView(m); containsAll(view, "не та клавиша") {
			t.Fatalf("mode %v: modifier event triggered mistake status:\n%s", mode, view)
		}

		m, _ = pressRune(t, m, expected)
		if m.run.Cursor() != 1 || m.run.Stats().Chars != 1 || m.run.Stats().Errors != 0 {
			t.Fatalf("mode %v: first rune after modifier event was not accepted: cursor=%d stats=%+v", mode, m.run.Cursor(), m.run.Stats())
		}
	}
}

func TestModeSaveFailureShowsNotice(t *testing.T) {
	f := newFixture(t)
	blockingFile := filepath.Join(testTempDir(t), "blocked")
	if err := os.WriteFile(blockingFile, []byte("file, not dir"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	f.settings = settings.NewStore(filepath.Join(blockingFile, "settings.json"))
	m := f.newModel(80, 24)
	m, _ = pressKey(t, m, "m")

	if m.mode != typing.ModeMultiline {
		t.Fatalf("mode in memory = %v, want multiline even when save fails", m.mode)
	}

	if m.notice != modeSaveFailedNotice {
		t.Fatalf("notice = %q, want %q", m.notice, modeSaveFailedNotice)
	}

	if view := plainView(m); !containsAll(view, modeSaveFailedNotice) {
		t.Fatalf("mode save failure notice missing from view:\n%s", view)
	}

	// A successful toggle clears the transient save notice.
	f.settings = settings.NewStore(filepath.Join(testTempDir(t), "tren", "settings.json"))
	m.settings = f.settings
	m, _ = pressKey(t, m, "m")
	if m.notice != "" {
		t.Fatalf("notice after successful save = %q, want empty", m.notice)
	}
}
