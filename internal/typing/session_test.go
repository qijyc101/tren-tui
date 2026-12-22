package typing

import (
	"math"
	"strings"
	"testing"
	"time"
)

type testClock struct {
	current time.Time
}

func (c *testClock) Now() time.Time {
	return c.current
}

func (c *testClock) Advance(d time.Duration) {
	c.current = c.current.Add(d)
}

func newTestClock() *testClock {
	return &testClock{current: time.Date(2026, time.December, 16, 10, 0, 0, 0, time.UTC)}
}

func wrongRune(expected rune) rune {
	for _, candidate := range []rune{'1', '2', '3', '@', '#'} {
		if candidate != expected {
			return candidate
		}
	}

	return '?'
}

func TestSessionStrictInput(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(42, clock.Now)

	if session.State() != StateRunning {
		t.Fatalf("new session state = %v, want running", session.State())
	}

	expected := session.Expected()

	if outcome := session.TypeRune(wrongRune(expected)); outcome != OutcomeMistake {
		t.Fatalf("wrong rune outcome = %v, want mistake", outcome)
	}

	if session.Cursor() != 0 {
		t.Fatalf("cursor moved after a mistake: %d", session.Cursor())
	}

	stats := session.Stats()
	if stats.Errors != 1 || stats.Chars != 0 {
		t.Fatalf("stats after mistake = %+v, want 0 chars and 1 error", stats)
	}

	if stats.Accuracy != 0 {
		t.Fatalf("accuracy after only mistakes = %v, want 0", stats.Accuracy)
	}

	if outcome := session.TypeRune(expected); outcome != OutcomeAccepted {
		t.Fatalf("expected rune outcome = %v, want accepted", outcome)
	}

	if session.Cursor() != 1 {
		t.Fatalf("cursor after accepted rune = %d, want 1", session.Cursor())
	}

	if session.Expected() == expected {
		t.Fatalf("expected rune did not advance after typing %q", expected)
	}

	stats = session.Stats()
	if stats.Chars != 1 || stats.Errors != 1 {
		t.Fatalf("stats = %+v, want 1 char and 1 error", stats)
	}

	if math.Abs(stats.Accuracy-50) > 1e-9 {
		t.Fatalf("accuracy = %v, want 50", stats.Accuracy)
	}
}

func TestTypedRunesRecordActiveTimestamps(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(42, clock.Now)

	first := session.Expected()
	if outcome := session.TypeRune(first); outcome != OutcomeAccepted {
		t.Fatalf("first rune outcome = %v", outcome)
	}

	second := session.Expected()
	if outcome := session.TypeRune(second); outcome != OutcomeAccepted {
		t.Fatalf("second rune outcome = %v", outcome)
	}

	clock.Advance(5 * time.Second)
	if outcome := session.TypeRune(wrongRune(session.Expected())); outcome != OutcomeMistake {
		t.Fatalf("mistake outcome = %v", outcome)
	}

	third := session.Expected()
	if outcome := session.TypeRune(third); outcome != OutcomeAccepted {
		t.Fatalf("third rune outcome = %v", outcome)
	}

	if !session.Pause() {
		t.Fatal("Pause() = false")
	}

	clock.Advance(time.Minute)
	if !session.Resume() {
		t.Fatal("Resume() = false")
	}

	fourth := session.Expected()
	if outcome := session.TypeRune(fourth); outcome != OutcomeAccepted {
		t.Fatalf("fourth rune outcome = %v", outcome)
	}

	clock.Advance(2 * time.Second)
	typed := session.TypedRunes()
	wantRunes := []rune{first, second, third, fourth}
	wantAt := []time.Duration{0, 0, 5 * time.Second, 5 * time.Second}
	if len(typed) != len(wantRunes) {
		t.Fatalf("typed runes = %+v, want %d entries", typed, len(wantRunes))
	}

	for i := range wantRunes {
		if typed[i].Rune != wantRunes[i] || typed[i].At != wantAt[i] {
			t.Fatalf("typed[%d] = %+v, want rune %q at %v", i, typed[i], wantRunes[i], wantAt[i])
		}
	}

	typed[0].Rune = '!'
	if session.TypedRunes()[0].Rune != first {
		t.Fatal("TypedRunes returned a mutable internal slice")
	}
}

func TestSessionSymbolErrors(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(42, clock.Now)
	expected := session.Expected()
	wrong := wrongRune(expected)

	session.TypeRune(wrong)
	session.TypeRune(wrong)

	errors := session.SymbolErrors()
	key := symbolKey(expected)
	if key != []rune(strings.ToLower(string(expected)))[0] {
		t.Fatalf("symbolKey(%q) = %q, want lowercase letter", expected, key)
	}

	if errors[key] != 2 || len(errors) != 1 {
		t.Fatalf("SymbolErrors() after two mistakes = %v, want {%q: 2}", errors, key)
	}

	// The returned map is a copy: mutating it must not affect the session.
	errors[key] = 100
	if got := session.SymbolErrors()[key]; got != 2 {
		t.Fatalf("session map was mutated through snapshot: got %d, want 2", got)
	}

	session.TypeRune(expected)
	if got := session.SymbolErrors()[key]; got != 2 {
		t.Fatalf("accepted rune changed error heatmap: got %d, want 2", got)
	}

	if symbolKey(' ') != ' ' || symbolKey('7') != OtherSymbol || symbolKey('?') != OtherSymbol {
		t.Fatal("symbolKey did not fold space and non-letter symbols correctly")
	}
}

func TestSessionPauseResumeAndFinish(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(7, clock.Now)

	clock.Advance(10 * time.Second)
	if !session.Pause() {
		t.Fatal("Pause() = false, want true")
	}

	if session.Pause() {
		t.Fatal("second Pause() = true, want false")
	}

	if session.State() != StatePaused {
		t.Fatalf("state = %v, want paused", session.State())
	}

	clock.Advance(30 * time.Second)

	if got := session.Elapsed(); got != 10*time.Second {
		t.Fatalf("elapsed while paused = %v, want 10s", got)
	}

	if outcome := session.TypeRune(session.Expected()); outcome != OutcomeIgnored {
		t.Fatalf("typing while paused outcome = %v, want ignored", outcome)
	}

	if session.Cursor() != 0 || session.Stats().Errors != 0 {
		t.Fatal("typing while paused changed the session counters")
	}

	if !session.Resume() {
		t.Fatal("Resume() = false, want true")
	}

	if session.Resume() {
		t.Fatal("second Resume() = true, want false")
	}

	clock.Advance(5 * time.Second)
	if got := session.Elapsed(); got != 15*time.Second {
		t.Fatalf("elapsed after resume = %v, want 15s", got)
	}

	if outcome := session.TypeRune(session.Expected()); outcome != OutcomeAccepted {
		t.Fatalf("typing after resume outcome = %v, want accepted", outcome)
	}

	clock.Advance(2 * time.Second)
	finished := session.Finish()

	if session.State() != StateFinished {
		t.Fatalf("state after finish = %v, want finished", session.State())
	}

	if finished.Elapsed != 17*time.Second {
		t.Fatalf("finished elapsed = %v, want 17s", finished.Elapsed)
	}

	clock.Advance(time.Minute)
	if got := session.Elapsed(); got != 17*time.Second {
		t.Fatalf("elapsed after finish kept growing: %v", got)
	}

	if outcome := session.TypeRune(session.Expected()); outcome != OutcomeIgnored {
		t.Fatalf("typing after finish outcome = %v, want ignored", outcome)
	}

	if again := session.Finish(); again != finished {
		t.Fatalf("second Finish() = %+v, want %+v", again, finished)
	}
}

func TestFinishWhilePausedFreezesElapsedAtPause(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(99, clock.Now)

	clock.Advance(12 * time.Second)
	if !session.Pause() {
		t.Fatal("Pause() = false, want true")
	}

	clock.Advance(20 * time.Second)
	finished := session.Finish()

	if finished.Elapsed != 12*time.Second {
		t.Fatalf("elapsed = %v, want 12s", finished.Elapsed)
	}

	clock.Advance(time.Hour)
	if got := session.Stats().Elapsed; got != 12*time.Second {
		t.Fatalf("elapsed after finishing from pause = %v, want 12s", got)
	}
}

func TestStatsCalculation(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(12345, clock.Now)

	const (
		correct     = 60
		wrongPerTen = 20
	)

	for i := 0; i < correct; i++ {
		if i%3 == 0 {
			expected := session.Expected()
			if outcome := session.TypeRune(wrongRune(expected)); outcome != OutcomeMistake {
				t.Fatalf("iteration %d: mistake outcome = %v", i, outcome)
			}
		}

		expected := session.Expected()
		if outcome := session.TypeRune(expected); outcome != OutcomeAccepted {
			t.Fatalf("iteration %d: accepted outcome = %v", i, outcome)
		}
	}

	clock.Advance(30 * time.Second)
	stats := session.Finish()

	if stats.Chars != correct {
		t.Errorf("chars = %d, want %d", stats.Chars, correct)
	}

	if stats.Errors != wrongPerTen {
		t.Errorf("errors = %d, want %d", stats.Errors, wrongPerTen)
	}

	if stats.Elapsed != 30*time.Second {
		t.Errorf("elapsed = %v, want 30s", stats.Elapsed)
	}

	if math.Abs(stats.CPM-120) > 1e-9 {
		t.Errorf("cpm = %v, want 120", stats.CPM)
	}

	if math.Abs(stats.Accuracy-75) > 1e-9 {
		t.Errorf("accuracy = %v, want 75", stats.Accuracy)
	}
}

func TestSpeedExcludesPauseTime(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(12345, clock.Now)

	const typed = 120
	for i := 0; i < typed; i++ {
		if outcome := session.TypeRune(session.Expected()); outcome != OutcomeAccepted {
			t.Fatalf("char %d outcome = %v, want accepted", i, outcome)
		}
	}

	clock.Advance(30 * time.Second)
	if !session.Pause() {
		t.Fatal("Pause() = false")
	}

	// Paused time must not count toward speed.
	clock.Advance(5 * time.Minute)
	if !session.Resume() {
		t.Fatal("Resume() = false")
	}

	clock.Advance(30 * time.Second)
	stats := session.Finish()

	if stats.Elapsed != time.Minute {
		t.Fatalf("elapsed = %v, want 1m", stats.Elapsed)
	}

	if math.Abs(stats.CPM-typed) > 1e-9 {
		t.Fatalf("cpm = %v, want %d chars per active minute", stats.CPM, typed)
	}

	// Live stats use the same formula: 30 chars in 15 active seconds = 120 CPM.
	clock2 := newTestClock()
	session2 := NewSession(54321, clock2.Now)
	for i := 0; i < 30; i++ {
		session2.TypeRune(session2.Expected())
	}

	clock2.Advance(15 * time.Second)
	stats2 := session2.Stats()
	if math.Abs(stats2.CPM-120) > 1e-9 {
		t.Fatalf("live cpm = %v, want 120", stats2.CPM)
	}
}

func TestEmptySessionStats(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(1, clock.Now)
	stats := session.Finish()

	if stats.Chars != 0 || stats.Errors != 0 || stats.Elapsed != 0 || stats.CPM != 0 {
		t.Fatalf("empty session stats = %+v", stats)
	}

	if stats.Accuracy != 100 {
		t.Fatalf("empty session accuracy = %v, want 100", stats.Accuracy)
	}
}

func TestElapsedNeverNegative(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(5, clock.Now)
	clock.Advance(-time.Minute)

	if got := session.Elapsed(); got != 0 {
		t.Fatalf("elapsed with backwards clock = %v, want 0", got)
	}
}

func TestEndlessStream(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(2026, clock.Now)

	if got := session.RuneAt(-1); got != ' ' {
		t.Fatalf("RuneAt(-1) = %q, want space", got)
	}

	const typed = 5000
	for i := 0; i < typed; i++ {
		if outcome := session.TypeRune(session.Expected()); outcome != OutcomeAccepted {
			t.Fatalf("char %d: outcome = %v", i, outcome)
		}
	}

	if session.Cursor() != typed {
		t.Fatalf("cursor = %d, want %d", session.Cursor(), typed)
	}

	// Completing a full cycle trims the lookahead buffer to the current
	// cursor, so request a rune ahead to verify that the stream keeps growing.
	_ = session.RuneAt(typed + 8)
	if len(session.source.buf) <= typed {
		t.Fatalf("stream buffer did not grow ahead: len = %d", len(session.source.buf))
	}

	if got := session.TypeRune(session.Expected()); got != OutcomeAccepted {
		t.Fatalf("stream stopped after %d chars: next outcome = %v", typed, got)
	}

	far := session.RuneAt(50_000)
	if far == 0 {
		t.Fatal("RuneAt far ahead returned zero rune")
	}

	clock.Advance(time.Minute)
	stats := session.Stats()
	if math.Abs(stats.CPM-float64(typed+1)) > 1e-9 {
		t.Fatalf("cpm after one minute = %v, want %d", stats.CPM, typed+1)
	}
}

func TestSessionSkipsCompletedSentencesAndResetsCycle(t *testing.T) {
	t.Parallel()

	sentences := []string{
		"Первое короткое предложение.",
		"Второе длинное предложение для проверки.",
		"Третье предложение.",
	}

	completed := map[string]bool{sentences[1]: true}
	clock := newTestClock()
	session := NewSessionWithProgress(77, clock.Now, sentences, completed)

	typeUntilEvent := func() CompletionEvent {
		t.Helper()

		for i := 0; i < 1000; i++ {
			expected := session.Expected()
			if outcome := session.TypeRune(expected); outcome != OutcomeAccepted {
				t.Fatalf("char %d: outcome = %v, want accepted", i, outcome)
			}

			events := session.DrainEvents()
			if len(events) == 0 {
				continue
			}

			if len(events) != 1 {
				t.Fatalf("events = %+v, want exactly one completion", events)
			}

			return events[0]
		}

		t.Fatal("sentence was not completed within 1000 keystrokes")

		return CompletionEvent{}
	}

	first := typeUntilEvent()
	if first.Sentence == sentences[1] {
		t.Fatalf("completed sentence %q was shown again", sentences[1])
	}

	if first.CycleReset {
		t.Fatalf("first completion reset the cycle too early: %+v", first)
	}

	second := typeUntilEvent()
	if second.Sentence == sentences[1] || second.Sentence == first.Sentence {
		t.Fatalf("second completion repeated a sentence: first=%q second=%q", first.Sentence, second.Sentence)
	}

	if !second.CycleReset {
		t.Fatalf("second completion did not reset the cycle after all sentences were done: %+v", second)
	}

	// The caller's completed map must remain untouched.
	if len(completed) != 1 || !completed[sentences[1]] {
		t.Fatalf("caller completed map was mutated: %v", completed)
	}

	// After the reset the full pool is available again.
	third := typeUntilEvent()
	if third.Sentence == "" || third.Sentence == second.Sentence {
		t.Fatalf("after reset got sentence %q, previous was %q", third.Sentence, second.Sentence)
	}

	if third.CycleReset {
		t.Fatalf("fresh cycle reset too early: %+v", third)
	}
}

func TestSessionAllCompletedStartsFreshCycle(t *testing.T) {
	t.Parallel()

	sentences := []string{"Первое предложение.", "Второе предложение."}
	completed := map[string]bool{sentences[0]: true, sentences[1]: true}

	session := NewSessionWithProgress(5, newTestClock().Now, sentences, completed)
	first := session.Expected()
	if first == 0 {
		t.Fatal("session with fully completed input produced no rune")
	}

	if outcome := session.TypeRune(' '); outcome != OutcomeMistake {
		t.Fatalf("space on first expected letter outcome = %v, want mistake", outcome)
	}

	if events := session.DrainEvents(); len(events) != 0 {
		t.Fatalf("mistake produced completion events: %+v", events)
	}

	typed := 0
	for typed < 1000 {
		if outcome := session.TypeRune(session.Expected()); outcome != OutcomeAccepted {
			t.Fatalf("typing failed at %d", typed)
		}

		typed++
		if events := session.DrainEvents(); len(events) > 0 {
			if events[0].Sentence != sentences[0] && events[0].Sentence != sentences[1] {
				t.Fatalf("unexpected sentence completed: %+v", events[0])
			}

			return
		}
	}

	t.Fatal("fresh cycle never completed a sentence")
}

func TestPartialSentenceDoesNotComplete(t *testing.T) {
	t.Parallel()

	sentences := []string{"Достаточно длинное предложение для проверки.", "Второе предложение."}
	session := NewSessionWithProgress(9, newTestClock().Now, sentences, nil)

	for i := 0; i < 5; i++ {
		if outcome := session.TypeRune(session.Expected()); outcome != OutcomeAccepted {
			t.Fatalf("typing char %d failed", i)
		}
	}

	if events := session.DrainEvents(); len(events) != 0 {
		t.Fatalf("partial sentence produced completion events: %+v", events)
	}
}

func TestModeNamesRoundTrip(t *testing.T) {
	t.Parallel()

	cases := []struct {
		mode Mode
		name string
	}{
		{mode: ModeTape, name: "tape"},
		{mode: ModeMultiline, name: "multiline"},
	}

	for _, tc := range cases {
		if got := tc.mode.String(); got != tc.name {
			t.Errorf("Mode(%d).String() = %q, want %q", tc.mode, got, tc.name)
		}

		parsed, ok := ParseMode(tc.name)
		if !ok || parsed != tc.mode {
			t.Errorf("ParseMode(%q) = (%v, %v), want (%v, true)", tc.name, parsed, ok, tc.mode)
		}
	}

	if _, ok := ParseMode("columns"); ok {
		t.Error("ParseMode accepted an unknown mode")
	}

	if got := Mode(99).String(); got != "unknown" {
		t.Errorf("unknown Mode.String() = %q, want unknown", got)
	}
}

func TestTapeModeBackspaceAndPendingAreInactive(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSessionWithMode(42, clock.Now, nil, nil, ModeTape)
	if session.Mode() != ModeTape {
		t.Fatalf("Mode() = %v, want tape", session.Mode())
	}

	expected := session.Expected()
	if outcome := session.TypeRune(wrongRune(expected)); outcome != OutcomeMistake {
		t.Fatalf("wrong rune outcome = %v, want mistake", outcome)
	}

	if _, pending := session.PendingMistake(); pending {
		t.Fatal("tape mode reported a pending mistake")
	}

	if session.Backspace() {
		t.Fatal("tape mode erased a mistake with Backspace")
	}

	if session.Cursor() != 0 || session.Stats().Errors != 1 {
		t.Fatalf("tape mode mistake state changed: cursor=%d stats=%+v", session.Cursor(), session.Stats())
	}

	if outcome := session.TypeRune(expected); outcome != OutcomeAccepted {
		t.Fatalf("typing expected rune after mistake = %v, want accepted", outcome)
	}
}

func TestMultilineInsertsMistakeAndRequiresBackspace(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSessionWithMode(42, clock.Now, []string{"Первое предложение.", "Второе предложение."}, nil, ModeMultiline)
	if session.Mode() != ModeMultiline {
		t.Fatalf("Mode() = %v, want multiline", session.Mode())
	}

	expected := session.Expected()
	wrong := wrongRune(expected)
	if outcome := session.TypeRune(wrong); outcome != OutcomeMistake {
		t.Fatalf("wrong rune outcome = %v, want mistake", outcome)
	}

	pending, ok := session.PendingMistake()
	if !ok || pending != wrong {
		t.Fatalf("PendingMistake() = (%q, %v), want (%q, true)", pending, ok, wrong)
	}

	if session.Cursor() != 0 {
		t.Fatalf("cursor moved after inserted mistake: %d", session.Cursor())
	}

	stats := session.Stats()
	if stats.Chars != 0 || stats.Errors != 1 || stats.Accuracy != 0 {
		t.Fatalf("stats after inserted mistake = %+v, want 0 chars, 1 error, 0%% accuracy", stats)
	}

	// Nothing advances until the inserted rune is erased, even the expected rune.
	if outcome := session.TypeRune(expected); outcome != OutcomeIgnored {
		t.Fatalf("expected rune while mistake is pending outcome = %v, want ignored", outcome)
	}

	if outcome := session.TypeRune('?'); outcome != OutcomeIgnored {
		t.Fatalf("second printable rune while mistake is pending outcome = %v, want ignored", outcome)
	}

	if session.Cursor() != 0 || session.Stats().Errors != 1 {
		t.Fatalf("blocked input changed state: cursor=%d stats=%+v", session.Cursor(), session.Stats())
	}

	if pending, ok := session.PendingMistake(); !ok || pending != wrong {
		t.Fatalf("pending mistake changed after blocked input: (%q, %v)", pending, ok)
	}

	if !session.Backspace() {
		t.Fatal("Backspace() = false, want pending mistake erased")
	}

	if _, ok := session.PendingMistake(); ok {
		t.Fatal("pending mistake still present after Backspace")
	}

	if session.Backspace() {
		t.Fatal("second Backspace() erased something")
	}

	if session.Cursor() != 0 || session.Stats().Errors != 1 || session.Stats().Chars != 0 {
		t.Fatalf("Backspace changed counters: cursor=%d stats=%+v", session.Cursor(), session.Stats())
	}

	if outcome := session.TypeRune(expected); outcome != OutcomeAccepted {
		t.Fatalf("expected rune after Backspace outcome = %v, want accepted", outcome)
	}

	stats = session.Stats()
	if session.Cursor() != 1 || stats.Chars != 1 || stats.Errors != 1 {
		t.Fatalf("after correction: cursor=%d stats=%+v, want cursor 1, 1 char, 1 error", session.Cursor(), stats)
	}

	if math.Abs(stats.Accuracy-50) > 1e-9 {
		t.Fatalf("accuracy after correction = %v, want 50", stats.Accuracy)
	}

	errors := session.SymbolErrors()
	if got := errors[symbolKey(expected)]; got != 1 || len(errors) != 1 {
		t.Fatalf("SymbolErrors() = %v, want one error for expected symbol", errors)
	}
}

func TestMultilineSpaceMistakeCanBeErased(t *testing.T) {
	t.Parallel()

	session := NewSessionWithMode(7, newTestClock().Now, []string{"Абв."}, nil, ModeMultiline)
	expected := session.Expected()
	if expected == ' ' {
		t.Fatal("test premise broken: first rune is a space")
	}

	if outcome := session.TypeRune(' '); outcome != OutcomeMistake {
		t.Fatalf("space mistake outcome = %v, want mistake", outcome)
	}

	pending, ok := session.PendingMistake()
	if !ok || pending != ' ' {
		t.Fatalf("PendingMistake() = (%q, %v), want space pending", pending, ok)
	}

	if !session.Backspace() {
		t.Fatal("Backspace() did not erase the inserted space")
	}

	if outcome := session.TypeRune(expected); outcome != OutcomeAccepted {
		t.Fatalf("expected rune after erasing space outcome = %v, want accepted", outcome)
	}
}

func TestMultilinePauseKeepsPendingMistake(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSessionWithMode(9, clock.Now, []string{"Проверка паузы."}, nil, ModeMultiline)
	expected := session.Expected()
	wrong := wrongRune(expected)

	if outcome := session.TypeRune(wrong); outcome != OutcomeMistake {
		t.Fatalf("wrong rune outcome = %v, want mistake", outcome)
	}

	if !session.Pause() {
		t.Fatal("Pause() = false")
	}

	if session.Backspace() {
		t.Fatal("Backspace() worked while paused")
	}

	if pending, ok := session.PendingMistake(); !ok || pending != wrong {
		t.Fatalf("pending mistake after pause = (%q, %v), want (%q, true)", pending, ok, wrong)
	}

	if !session.Resume() {
		t.Fatal("Resume() = false")
	}

	if !session.Backspace() {
		t.Fatal("Backspace() did not work after resume")
	}

	if outcome := session.TypeRune(expected); outcome != OutcomeAccepted {
		t.Fatalf("expected rune after resume outcome = %v, want accepted", outcome)
	}
}

func TestMultilineCompletesSentenceAfterCorrection(t *testing.T) {
	t.Parallel()

	sentence := "Абв."
	session := NewSessionWithMode(11, newTestClock().Now, []string{sentence}, nil, ModeMultiline)
	runes := []rune(sentence)

	for i, r := range runes {
		if i == 1 {
			wrong := wrongRune(r)
			if outcome := session.TypeRune(wrong); outcome != OutcomeMistake {
				t.Fatalf("char %d: wrong outcome = %v, want mistake", i, outcome)
			}

			if events := session.DrainEvents(); len(events) != 0 {
				t.Fatalf("inserted mistake produced completion events: %+v", events)
			}

			if !session.Backspace() {
				t.Fatalf("char %d: Backspace did not erase mistake", i)
			}
		}

		if outcome := session.TypeRune(r); outcome != OutcomeAccepted {
			t.Fatalf("char %d (%q): outcome = %v, want accepted", i, r, outcome)
		}

		events := session.DrainEvents()
		if i < len(runes)-1 {
			if len(events) != 0 {
				t.Fatalf("char %d completed the sentence too early: %+v", i, events)
			}

			continue
		}

		if len(events) != 1 || events[0].Sentence != sentence || !events[0].CycleReset {
			t.Fatalf("final events = %+v, want single cycle-reset completion for %q", events, sentence)
		}
	}

	stats := session.Stats()
	if stats.Chars != len(runes) || stats.Errors != 1 {
		t.Fatalf("stats = %+v, want %d chars and 1 error", stats, len(runes))
	}
}

func TestStreamShufflesWithoutImmediateRepeats(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	session := NewSession(314159, clock.Now)
	source := session.source

	count := len(source.sentences)
	firstCycle := make(map[string]struct{}, count)
	seenInCycle := make(map[string]struct{}, count)
	previous := ""

	for i := 0; i < 3*count+5; i++ {
		if i > 0 && i%count == 0 {
			clear(seenInCycle)
		}

		sentence := source.nextSentence()
		if sentence == previous {
			t.Fatalf("sentence repeated back to back at step %d: %q", i, sentence)
		}

		if _, duplicate := seenInCycle[sentence]; duplicate && i < count {
			t.Fatalf("sentence repeated inside one cycle at step %d: %q", i, sentence)
		}

		seenInCycle[sentence] = struct{}{}
		if i < count {
			firstCycle[sentence] = struct{}{}
		}

		previous = sentence
	}

	if len(firstCycle) != count {
		t.Fatalf("first cycle used %d unique sentences, want %d", len(firstCycle), count)
	}
}
