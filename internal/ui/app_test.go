package ui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/records"
	"tren-tui/internal/sentences"
	"tren-tui/internal/settings"
	"tren-tui/internal/typing"
)

func TestMain(m *testing.M) {
	zone.NewGlobal()
	code := m.Run()
	zone.Close()
	os.Exit(code)
}

type fakeClock struct {
	current time.Time
}

func (c *fakeClock) Now() time.Time {
	return c.current
}

func (c *fakeClock) Advance(d time.Duration) {
	c.current = c.current.Add(d)
}

type fixture struct {
	clock    *fakeClock
	store    *records.Store
	settings *settings.Store
	seed     uint64
}

const (
	testDirCleanupAttempts = 20
	testDirCleanupDelay    = 25 * time.Millisecond
)

// testTempDir works like t.TempDir but retries cleanup: on Windows freshly
// written JSON files can briefly stay locked by the filesystem or antivirus,
// making RemoveAll fail with "directory is not empty".
func testTempDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "tren-test-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}

	t.Cleanup(func() {
		for attempt := 0; attempt < testDirCleanupAttempts; attempt++ {
			err := os.RemoveAll(dir)
			if err == nil || os.IsNotExist(err) {
				return
			}

			time.Sleep(testDirCleanupDelay)
		}
	})

	return dir
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	dir := testTempDir(t)

	return &fixture{
		clock:    &fakeClock{current: time.Date(2026, time.December, 16, 10, 0, 0, 0, time.UTC)},
		store:    records.NewStore(filepath.Join(dir, "tren", "records.json")),
		settings: settings.NewStore(filepath.Join(dir, "tren", "settings.json")),
	}
}

func (f *fixture) newModel(width, height int) Model {
	f.seed = 0

	bank := sentences.NewBank(filepath.Dir(f.store.Path()))
	_ = bank.Load()

	return NewModel(Config{
		Store:    f.store,
		Bank:     bank,
		Settings: f.settings,
		Clock:    f.clock.Now,
		NextSeed: func() uint64 {
			f.seed++
			return f.seed*2654435761 + 17
		},
		Width:  width,
		Height: height,
		Dark:   true,
	})
}

func (f *fixture) seedBest(t *testing.T, best records.Best) records.Best {
	t.Helper()

	if best.At.IsZero() {
		best.At = f.clock.Now()
	}

	if err := f.store.Save(best); err != nil {
		t.Fatalf("seed record: %v", err)
	}

	return best
}

func keyMsg(key string) tea.KeyPressMsg {
	switch key {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	default:
		runes := []rune(key)

		return tea.KeyPressMsg{Text: key, Code: runes[0]}
	}
}

func updateMsg(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()

	next, cmd := m.Update(msg)
	model, ok := next.(Model)
	if !ok {
		t.Fatalf("Update returned %T, want ui.Model", next)
	}

	return model, cmd
}

func pressKey(t *testing.T, m Model, key string) (Model, tea.Cmd) {
	t.Helper()

	return updateMsg(t, m, keyMsg(key))
}

func pressRune(t *testing.T, m Model, r rune) (Model, tea.Cmd) {
	t.Helper()

	return updateMsg(t, m, tea.KeyPressMsg{Text: string(r), Code: r})
}

func typeExpected(t *testing.T, m Model, count int) Model {
	t.Helper()

	for i := 0; i < count; i++ {
		if m.run == nil {
			t.Fatalf("typeExpected: run is nil at char %d", i)
		}

		expected := m.run.Expected()
		var cmd tea.Cmd
		m, cmd = pressRune(t, m, expected)
		if cmd != nil {
			t.Fatalf("typeExpected: typing returned a command at char %d", i)
		}
	}

	return m
}

func startRun(t *testing.T, m Model) Model {
	t.Helper()

	m, cmd := pressKey(t, m, "enter")
	if cmd == nil {
		t.Fatal("start run returned nil command, want tick command")
	}

	if m.screen != screenRun || m.run == nil {
		t.Fatalf("after Enter: screen = %v, run = %v, want running session", m.screen, m.run)
	}

	return m
}

func finishViaPause(t *testing.T, m Model) Model {
	t.Helper()

	m, _ = pressKey(t, m, "esc")
	if m.screen != screenPause {
		t.Fatalf("after Esc: screen = %v, want pause", m.screen)
	}

	m, cmd := pressKey(t, m, "f")
	if cmd != nil {
		t.Fatal("finish returned non-nil command")
	}

	if m.screen != screenStats {
		t.Fatalf("after f in pause: screen = %v, want stats", m.screen)
	}

	return m
}

func requireScreen(t *testing.T, m Model, want screen) {
	t.Helper()

	if m.screen != want {
		t.Fatalf("screen = %v, want %v", m.screen, want)
	}
}

func isQuitCmd(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}

	_, ok := cmd().(tea.QuitMsg)

	return ok
}

func TestHomeStartAndQuit(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(100, 32)

	requireScreen(t, m, screenHome)

	if m.Init() == nil {
		t.Fatal("Init() returned nil, want background color request")
	}

	m, cmd := pressKey(t, m, "q")
	if !isQuitCmd(cmd) {
		t.Fatal("q on home did not quit")
	}

	m, cmd = pressKey(t, m, "й")
	if !isQuitCmd(cmd) {
		t.Fatal("Cyrillic й (physical Q) on home did not quit")
	}

	m = startRun(t, m)
	if m.runID == 0 || m.tickID == 0 {
		t.Fatalf("run IDs after start = (%d, %d), want non-zero", m.runID, m.tickID)
	}
}

func TestTypingStrictModeAndBackspace(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))

	expected := m.run.Expected()
	wrong := 'я'
	if wrong == expected {
		wrong = 'ю'
	}

	m, cmd := pressRune(t, m, wrong)
	if cmd != nil {
		t.Fatal("mistake returned non-nil command")
	}

	if m.run.Cursor() != 0 || m.run.Stats().Errors != 1 {
		t.Fatalf("after mistake: cursor = %d, errors = %d, want 0 and 1", m.run.Cursor(), m.run.Stats().Errors)
	}

	if m.lastWrong != wrong {
		t.Fatalf("lastWrong = %q, want %q", m.lastWrong, wrong)
	}

	if view := plainView(m); !containsAll(view, "× не та клавиша: «"+string(wrong)+"»") {
		t.Fatalf("mistake feedback missing from view:\n%s", view)
	}

	m, _ = pressKey(t, m, "backspace")
	if m.run.Cursor() != 0 || m.run.Stats().Errors != 1 {
		t.Fatal("backspace moved cursor or added an error")
	}

	if m.hint != backspaceHint || m.lastWrong != 0 {
		t.Fatalf("after backspace: hint = %q, lastWrong = %q", m.hint, m.lastWrong)
	}

	if view := plainView(m); !containsAll(view, "backspace отключён") {
		t.Fatalf("backspace hint missing from view:\n%s", view)
	}

	m, _ = pressRune(t, m, expected)
	if m.run.Cursor() != 1 {
		t.Fatalf("cursor after correct rune = %d, want 1", m.run.Cursor())
	}

	if m.hint != "" || m.lastWrong != 0 || m.latinStreak != 0 {
		t.Fatalf("accepted rune did not clear feedback: hint=%q lastWrong=%q latin=%d", m.hint, m.lastWrong, m.latinStreak)
	}

	// Enter and Tab are not printable and must be ignored without errors.
	m, _ = pressKey(t, m, "enter")
	m, _ = updateMsg(t, m, tea.KeyPressMsg{Code: tea.KeyTab})

	stats := m.run.Stats()
	if stats.Chars != 1 || stats.Errors != 1 {
		t.Fatalf("special keys changed stats: %+v", stats)
	}

	m = typeExpected(t, m, 1)
	if m.run.Cursor() != 2 || m.lastWrong != 0 {
		t.Fatalf("after recovery: cursor=%d lastWrong=%q", m.run.Cursor(), m.lastWrong)
	}
}

func TestSpaceIsStrict(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))

	// Every sentence starts with an uppercase letter, never with a space.
	if m.run.Expected() == ' ' {
		t.Fatal("first expected rune is a space; test premise is broken")
	}

	m, _ = pressRune(t, m, ' ')
	if m.lastWrong != ' ' || m.run.Stats().Errors != 1 || m.run.Cursor() != 0 {
		t.Fatalf("space mistake: lastWrong=%q stats=%+v cursor=%d", m.lastWrong, m.run.Stats(), m.run.Cursor())
	}

	if view := plainView(m); !containsAll(view, "× не та клавиша: пробел") {
		t.Fatalf("space mistake feedback missing from view:\n%s", view)
	}

	m = typeExpected(t, m, 1)
	if m.run.Cursor() != 1 || m.lastWrong != 0 || m.run.Stats().Errors != 1 {
		t.Fatalf("after recovery: cursor=%d lastWrong=%q stats=%+v", m.run.Cursor(), m.lastWrong, m.run.Stats())
	}
}

func TestLatinLayoutHint(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))

	m, _ = pressRune(t, m, 'h')
	if m.latinStreak != 1 || m.run.Stats().Errors != 1 {
		t.Fatalf("first Latin miss: latinStreak=%d errors=%d", m.latinStreak, m.run.Stats().Errors)
	}

	m, _ = pressRune(t, m, 'g')
	if m.latinStreak != 2 || m.run.Stats().Errors != 2 {
		t.Fatalf("second Latin miss: latinStreak=%d errors=%d", m.latinStreak, m.run.Stats().Errors)
	}

	if view := plainView(m); !containsAll(view, "× раскладка? включи йцукен") {
		t.Fatalf("layout warning missing from view:\n%s", view)
	}

	m = typeExpected(t, m, 1)
	if m.latinStreak != 0 || m.lastWrong != 0 || m.run.Stats().Errors != 2 {
		t.Fatalf("accepted rune did not reset layout hint: streak=%d lastWrong=%q errors=%d", m.latinStreak, m.lastWrong, m.run.Stats().Errors)
	}

	if view := plainView(m); containsAll(view, "раскладка? включи йцукен") {
		t.Fatalf("layout warning still visible after recovery:\n%s", view)
	}
}

func TestPauseFreezesTimeAndFinishFromPause(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))

	m = typeExpected(t, m, 5)
	f.clock.Advance(10 * time.Second)

	m, cmd := pressKey(t, m, "esc")
	if cmd != nil {
		t.Fatal("pause returned non-nil command")
	}

	requireScreen(t, m, screenPause)
	if m.run.State() != typing.StatePaused {
		t.Fatalf("session state = %v, want paused", m.run.State())
	}

	if view := plainView(m); !containsAll(view, "● пауза", "продолжить", "завершить забег") {
		t.Fatalf("pause view is missing required elements:\n%s", view)
	}

	// Time passes and keys are pressed while paused: nothing may change.
	f.clock.Advance(20 * time.Second)
	m, _ = pressRune(t, m, m.run.Expected())
	requireScreen(t, m, screenPause)

	if m.run.Cursor() != 5 || m.run.Stats().Errors != 0 || m.run.Stats().Elapsed != 10*time.Second {
		t.Fatalf("paused session changed: cursor=%d stats=%+v", m.run.Cursor(), m.run.Stats())
	}

	// Resume with Enter, continue typing, then finish with Cyrillic а (physical F).
	m, cmd = pressKey(t, m, "enter")
	if cmd == nil {
		t.Fatal("resume returned nil command, want tick command")
	}

	requireScreen(t, m, screenRun)
	f.clock.Advance(50 * time.Second)
	m = typeExpected(t, m, 3)

	m, _ = pressKey(t, m, "esc")
	f.clock.Advance(7 * time.Second)
	m, cmd = pressKey(t, m, "а")
	if cmd != nil {
		t.Fatal("finish returned non-nil command")
	}

	requireScreen(t, m, screenStats)

	if m.result.Chars != 8 || m.result.Errors != 0 {
		t.Fatalf("result = %+v, want 8 chars and 0 errors", m.result)
	}

	if m.result.Elapsed != time.Minute {
		t.Fatalf("elapsed = %v, want 1m (pause excluded)", m.result.Elapsed)
	}

	if math.Abs(m.result.CPM-8) > 1e-9 {
		t.Fatalf("cpm = %v, want 8", m.result.CPM)
	}

	if !m.newRecord || !m.hasBest {
		t.Fatalf("new record flags = (%v, %v), want true, true", m.newRecord, m.hasBest)
	}

	best, ok, err := f.store.Load()
	if err != nil || !ok {
		t.Fatalf("Load() = (%+v, %v, %v), want saved record", best, ok, err)
	}

	if best.Chars != 8 || best.CPM != m.result.CPM {
		t.Fatalf("stored best = %+v, want chars=8 cpm=%v", best, m.result.CPM)
	}
}

func TestResumeWithEsc(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))

	f.clock.Advance(4 * time.Second)
	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenPause)
	f.clock.Advance(9 * time.Second)

	m, cmd := pressKey(t, m, "esc")
	if cmd == nil {
		t.Fatal("resume with Esc returned nil command")
	}

	requireScreen(t, m, screenRun)

	f.clock.Advance(2 * time.Second)
	m = finishViaPause(t, m)

	if m.result.Elapsed != 6*time.Second {
		t.Fatalf("elapsed = %v, want 6s", m.result.Elapsed)
	}
}

func TestTickChainGeneration(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))

	if _, cmd := updateMsg(t, m, tickMsg{runID: m.runID, tickID: m.tickID}); cmd == nil {
		t.Fatal("matching tick in run did not reschedule")
	}

	if _, cmd := updateMsg(t, m, tickMsg{runID: m.runID, tickID: m.tickID + 1}); cmd != nil {
		t.Fatal("tick with a stale tick ID was rescheduled")
	}

	if _, cmd := updateMsg(t, m, tickMsg{runID: m.runID + 1, tickID: m.tickID}); cmd != nil {
		t.Fatal("tick with a stale run ID was rescheduled")
	}

	oldRunID, oldTickID := m.runID, m.tickID

	m, cmd := pressKey(t, m, "esc")
	if cmd != nil {
		t.Fatal("pause returned a command")
	}

	if _, cmd := updateMsg(t, m, tickMsg{runID: oldRunID, tickID: oldTickID}); cmd != nil {
		t.Fatal("tick was rescheduled while paused")
	}

	m, cmd = pressKey(t, m, "esc")
	if cmd == nil {
		t.Fatal("resume returned nil command")
	}

	if m.tickID == oldTickID {
		t.Fatal("resume did not advance tick ID")
	}

	if _, cmd := updateMsg(t, m, tickMsg{runID: oldRunID, tickID: oldTickID}); cmd != nil {
		t.Fatal("pre-pause tick was rescheduled after resume")
	}

	if _, cmd := updateMsg(t, m, tickMsg{runID: m.runID, tickID: m.tickID}); cmd == nil {
		t.Fatal("current tick after resume was not rescheduled")
	}

	m, _ = pressKey(t, m, "esc")
	m, _ = pressKey(t, m, "f")
	requireScreen(t, m, screenStats)

	if _, cmd := updateMsg(t, m, tickMsg{runID: m.runID, tickID: m.tickID}); cmd != nil {
		t.Fatal("tick was rescheduled on stats screen")
	}
}

func TestEndlessTypingAndRecords(t *testing.T) {
	f := newFixture(t)
	seed := f.seedBest(t, records.Best{CPM: 100, Chars: 500, Errors: 10, Accuracy: 98.0})

	m := f.newModel(100, 32)
	if !m.hasBest || m.best.CPM != seed.CPM {
		t.Fatalf("model did not load best record: hasBest=%v best=%+v", m.hasBest, m.best)
	}

	// 120 chars in 60 seconds = 120 CPM, faster than the seeded 100 CPM.
	m = startRun(t, m)
	m = typeExpected(t, m, 120)
	f.clock.Advance(time.Minute)
	m = finishViaPause(t, m)

	if m.result.Chars != 120 || m.result.Errors != 0 {
		t.Fatalf("first result = %+v, want 120 chars, 0 errors", m.result)
	}

	if math.Abs(m.result.CPM-120) > 1e-9 {
		t.Fatalf("first CPM = %v, want 120", m.result.CPM)
	}

	if !m.newRecord || !m.hasBest || m.best.CPM != m.result.CPM {
		t.Fatalf("new record not detected: new=%v best=%+v result=%+v", m.newRecord, m.best, m.result)
	}

	if !m.prevHasBest || m.prevBest.CPM != 100 {
		t.Fatalf("previous best snapshot = (%v, %+v), want 100 CPM", m.prevHasBest, m.prevBest)
	}

	statsView := plainView(m)
	if !containsAll(statsView, "забег завершён", "новый рекорд", "+20 зн/мин к прошлому", "набрано", "ошибки", "точность", "время") {
		t.Fatalf("new record summary missing from stats view:\n%s", statsView)
	}

	best, ok, err := f.store.Load()
	if err != nil || !ok || math.Abs(best.CPM-120) > 1e-9 {
		t.Fatalf("stored best after first run = (%+v, %v, %v), want 120 CPM", best, ok, err)
	}

	// Pressing r starts another run. This time 60 chars in 60 seconds = 60 CPM.
	m, cmd := pressKey(t, m, "r")
	if cmd == nil {
		t.Fatal("r on stats did not start a new run")
	}

	requireScreen(t, m, screenRun)

	m = typeExpected(t, m, 60)
	f.clock.Advance(time.Minute)
	m = finishViaPause(t, m)

	if m.newRecord {
		t.Fatalf("slower run was marked as a new record: %+v", m.result)
	}

	if !m.hasBest || math.Abs(m.best.CPM-120) > 1e-9 {
		t.Fatalf("best changed after slower run: %+v", m.best)
	}

	statsView = plainView(m)
	if !containsAll(statsView, "личный рекорд", "120 зн/мин", "до рекорда 60 зн/мин") {
		t.Fatalf("slower run summary missing from stats view:\n%s", statsView)
	}

	if containsAll(statsView, "новый рекорд") {
		t.Fatalf("slower run still shows new record badge:\n%s", statsView)
	}

	best, _, err = f.store.Load()
	if err != nil || math.Abs(best.CPM-120) > 1e-9 {
		t.Fatalf("stored best changed after slower run: (%+v, %v)", best, err)
	}
}

func TestShortRunShowsResultsButIsNotCountedGlobally(t *testing.T) {
	f := newFixture(t)
	f.seedBest(t, records.Best{CPM: 100, Chars: 500, Errors: 10, Accuracy: 98.0})

	m := startRun(t, f.newModel(56, 18))
	m = typeExpected(t, m, 20)

	expected := m.run.Expected()
	wrong := '1'
	if expected == wrong {
		wrong = '2'
	}

	m, _ = pressRune(t, m, wrong)
	f.clock.Advance(59 * time.Second)
	m = finishViaPause(t, m)

	requireScreen(t, m, screenStats)
	if m.result.Chars != 20 || m.result.Errors != 1 || m.result.Elapsed != 59*time.Second {
		t.Fatalf("short run result = %+v, want 20 chars, 1 error, 59s", m.result)
	}

	if m.newRecord || !m.hasBest || m.best.CPM != 100 {
		t.Fatalf("short run changed record: new=%v has=%v best=%+v", m.newRecord, m.hasBest, m.best)
	}

	if len(m.history) != 1 || m.history[0].CPM != 100 {
		t.Fatalf("short run changed history: %+v, want only the seeded run", m.history)
	}

	if m.notice != shortRunNotice {
		t.Fatalf("notice = %q, want %q", m.notice, shortRunNotice)
	}

	if len(m.heat) != 1 {
		t.Fatalf("short run heat = %v, want the run's mistake", m.heat)
	}

	view := assertFrame(t, m, 56, 18)
	if !containsAll(view,
		shortRunNotice,
		"забег завершён",
		"набрано 20",
		"ошибки 1",
		"время 00:59",
		"ошибки по буквам",
		"скорость по времени",
		"20 знаков",
	) {
		t.Fatalf("short run stats view missing content:\n%s", view)
	}

	if strings.Contains(view, "новый рекорд") {
		t.Fatalf("short run was shown as a new record:\n%s", view)
	}

	snapshot, err := f.store.LoadSnapshot()
	if err != nil || !snapshot.HasBest || snapshot.Best.CPM != 100 || len(snapshot.Runs) != 1 {
		t.Fatalf("stored snapshot after short run = (%+v, %v), want untouched seeded run", snapshot, err)
	}

	// The transient notice does not stick to the home screen.
	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenHome)
	if m.notice != "" {
		t.Fatalf("home notice after short run = %q, want empty", m.notice)
	}

	if home := assertFrame(t, m, 56, 18); !containsAll(home, "100 зн/мин", "предложения  0 / 200") {
		t.Fatalf("home view after short run changed:\n%s", home)
	}

	// A run of exactly one minute is counted in the global statistics.
	m = startRun(t, m)
	m = typeExpected(t, m, 10)
	f.clock.Advance(time.Minute)
	m = finishViaPause(t, m)

	requireScreen(t, m, screenStats)
	if m.notice != "" {
		t.Fatalf("one-minute run notice = %q, want empty", m.notice)
	}

	if m.newRecord || !m.hasBest || m.best.CPM != 100 {
		t.Fatalf("slow one-minute run changed record: new=%v has=%v best=%+v", m.newRecord, m.hasBest, m.best)
	}

	if len(m.history) != 2 {
		t.Fatalf("history after one-minute run = %d, want 2 runs", len(m.history))
	}

	snapshot, err = f.store.LoadSnapshot()
	if err != nil || !snapshot.HasBest || snapshot.Best.CPM != 100 || len(snapshot.Runs) != 2 {
		t.Fatalf("stored snapshot after one-minute run = (%+v, %v), want 2 runs", snapshot, err)
	}
}

func TestShortRunWithoutRecordDoesNotCreateOne(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))
	m = typeExpected(t, m, 5)
	f.clock.Advance(30 * time.Second)
	m = finishViaPause(t, m)

	requireScreen(t, m, screenStats)
	if m.newRecord || m.hasBest || len(m.history) != 0 {
		t.Fatalf("short first run created global stats: new=%v has=%v history=%d", m.newRecord, m.hasBest, len(m.history))
	}

	if m.notice != shortRunNotice {
		t.Fatalf("notice = %q, want %q", m.notice, shortRunNotice)
	}

	view := plainView(m)
	if !containsAll(view, "забег завершён", shortRunNotice, "рекорд не записан - забег короче минуты", "ошибки по буквам") {
		t.Fatalf("short run without record view missing content:\n%s", view)
	}

	if _, ok, err := f.store.Load(); err != nil || ok {
		t.Fatalf("store.Load() after short run = (ok=%v, err=%v), want missing record", ok, err)
	}
}

func TestZeroCharRunDoesNotReplaceRecord(t *testing.T) {
	f := newFixture(t)
	f.seedBest(t, records.Best{CPM: 100, Chars: 200, Errors: 1, Accuracy: 99.5})

	m := f.newModel(100, 32)
	requireScreen(t, m, screenHome)

	if view := plainView(m); !containsAll(view, "личный рекорд", "100 зн/мин", "200 знаков", "99,5%") {
		t.Fatalf("home view missing loaded record:\n%s", view)
	}

	m = startRun(t, m)
	f.clock.Advance(10 * time.Second)
	m = finishViaPause(t, m)

	if m.newRecord {
		t.Fatal("empty run was marked as a new record")
	}

	if m.result.Chars != 0 || m.result.Errors != 0 || m.result.CPM != 0 || m.result.Elapsed != 10*time.Second {
		t.Fatalf("empty run result = %+v", m.result)
	}

	if !m.hasBest || m.best.CPM != 100 {
		t.Fatalf("best changed by empty run: %+v", m.best)
	}

	if view := plainView(m); !containsAll(view, "личный рекорд", "100 зн/мин", "забег без знаков") {
		t.Fatalf("empty run summary missing from view:\n%s", view)
	}

	best, ok, err := f.store.Load()
	if err != nil || !ok || best.CPM != 100 || best.Chars != 200 {
		t.Fatalf("stored best changed by empty run: (%+v, %v, %v)", best, ok, err)
	}
}

func TestFirstEmptyRunHasNoRecord(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))
	m = finishViaPause(t, m)

	if m.newRecord || m.hasBest {
		t.Fatalf("first empty run created a record: new=%v has=%v", m.newRecord, m.hasBest)
	}

	if view := plainView(m); !containsAll(view, "рекорд не записан - ни одного знака") {
		t.Fatalf("empty record notice missing from view:\n%s", view)
	}

	_, ok, err := f.store.Load()
	if err != nil || ok {
		t.Fatalf("store.Load() after empty run = (ok=%v, err=%v), want missing record", ok, err)
	}

	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenHome)

	if view := plainView(m); !containsAll(view, "пока пусто - начни первый забег") {
		t.Fatalf("empty home record line missing:\n%s", view)
	}
}

func TestCorruptRecordIsIgnored(t *testing.T) {
	f := newFixture(t)
	if err := os.MkdirAll(filepath.Dir(f.store.Path()), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	if err := os.WriteFile(f.store.Path(), []byte("{not json"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	m := f.newModel(100, 32)
	if m.hasBest {
		t.Fatal("model loaded a corrupt record")
	}

	if view := plainView(m); !containsAll(view, "пока пусто - начни первый забег") {
		t.Fatalf("home view should show empty record for corrupt file:\n%s", view)
	}

	m = startRun(t, m)
	m = typeExpected(t, m, 5)
	f.clock.Advance(time.Minute)
	m = finishViaPause(t, m)

	if !m.newRecord || !m.hasBest {
		t.Fatal("new run did not create a fresh record over corrupt file")
	}

	if _, ok, err := f.store.Load(); err != nil || !ok {
		t.Fatalf("new record was not saved over corrupt file: ok=%v err=%v", ok, err)
	}
}

func TestSaveFailureIsShown(t *testing.T) {
	f := newFixture(t)
	blockingFile := filepath.Join(testTempDir(t), "blocked")
	if err := os.WriteFile(blockingFile, []byte("file, not dir"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	f.store = records.NewStore(filepath.Join(blockingFile, "records.json"))

	m := startRun(t, f.newModel(100, 32))
	m = typeExpected(t, m, 5)
	f.clock.Advance(time.Minute)
	m = finishViaPause(t, m)

	if !m.newRecord || !m.hasBest {
		t.Fatal("record should still be kept in memory when saving fails")
	}

	if m.notice != saveFailedNotice {
		t.Fatalf("notice = %q, want %q", m.notice, saveFailedNotice)
	}

	if view := plainView(m); !containsAll(view, saveFailedNotice, "новый рекорд") {
		t.Fatalf("save failure notice missing from stats view:\n%s", view)
	}
}

func TestStatsKeyNavigation(t *testing.T) {
	f := newFixture(t)
	m := startRun(t, f.newModel(100, 32))
	m = finishViaPause(t, m)
	requireScreen(t, m, screenStats)

	m, cmd := pressKey(t, m, "к") // Cyrillic к, physical R
	if cmd == nil {
		t.Fatal("Cyrillic к on stats did not start a run")
	}

	requireScreen(t, m, screenRun)
	m = finishViaPause(t, m)

	m, _ = pressKey(t, m, "m")
	requireScreen(t, m, screenStats)

	m, _ = pressKey(t, m, "ь")
	requireScreen(t, m, screenStats)

	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenHome)

	m = startRun(t, m)
	m = finishViaPause(t, m)

	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenHome)

	m, cmd = pressKey(t, m, "й")
	if !isQuitCmd(cmd) {
		t.Fatal("Cyrillic й on home did not quit")
	}

	m = startRun(t, m)
	m = finishViaPause(t, m)

	m, cmd = pressKey(t, m, "q")
	if !isQuitCmd(cmd) {
		t.Fatal("q on stats did not quit")
	}
}

func TestCtrlCQuitsFromEveryScreen(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(100, 32)

	m, cmd := pressKey(t, m, "ctrl+c")
	if !isQuitCmd(cmd) {
		t.Fatal("ctrl+c on home did not quit")
	}

	m = startRun(t, m)
	m, cmd = pressKey(t, m, "ctrl+c")
	if !isQuitCmd(cmd) {
		t.Fatal("ctrl+c in run did not quit")
	}

	m, _ = pressKey(t, m, "esc")
	m, cmd = pressKey(t, m, "ctrl+c")
	if !isQuitCmd(cmd) {
		t.Fatal("ctrl+c in pause did not quit")
	}

	m, _ = pressKey(t, m, "f")
	m, cmd = pressKey(t, m, "ctrl+c")
	if !isQuitCmd(cmd) {
		t.Fatal("ctrl+c on stats did not quit")
	}
}

func TestBackgroundColorMessageUpdatesPalette(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(100, 32)

	if !m.dark {
		t.Fatal("fixture model should start dark")
	}

	m, _ = updateMsg(t, m, tea.BackgroundColorMsg{Color: colorStub{white: true}})
	if m.dark {
		t.Fatal("white terminal background should switch to the light palette")
	}

	if m.p.ink == nil || m.p.accent == nil {
		t.Fatal("light palette was not applied")
	}

	m, _ = updateMsg(t, m, tea.BackgroundColorMsg{Color: colorStub{white: false}})
	if !m.dark {
		t.Fatal("black terminal background should switch back to the dark palette")
	}

	if view := plainView(m); !containsAll(view, "печатай.", "не глядя.") {
		t.Fatalf("view broken after background color change:\n%s", view)
	}
}

// colorStub lets the test build BackgroundColorMsg values without importing an
// image color implementation directly into assertions.
type colorStub struct {
	white bool
}

func (c colorStub) RGBA() (r, g, b, a uint32) {
	if c.white {
		return 0xffff, 0xffff, 0xffff, 0xffff
	}

	return 0, 0, 0, 0xffff
}
