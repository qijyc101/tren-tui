package typing

import (
	"math/rand/v2"
	"time"
	"unicode"
)

const (
	pcgSalt uint64 = 0x9e3779b97f4a7c15

	// OtherSymbol is the key used in SymbolErrors for punctuation, digits and
	// other non-letter, non-space expected characters.
	OtherSymbol rune = 0
)

// State describes the lifecycle of a typing run.
type State uint8

const (
	StateRunning State = iota
	StatePaused
	StateFinished
)

// Outcome describes what happened to a single typed rune.
type Outcome uint8

const (
	OutcomeAccepted Outcome = iota
	OutcomeMistake
	OutcomeIgnored
)

// Stats is the snapshot of a run used both for live counters and final results.
type Stats struct {
	Chars    int
	Errors   int
	Elapsed  time.Duration
	CPM      float64
	Accuracy float64
}

// CompletionEvent reports that a sentence was typed in full. CycleReset is
// true when that completion finished the whole corpus cycle and the completed
// counter has restarted from zero.
type CompletionEvent struct {
	Sentence   string
	CycleReset bool
}

// Session holds a single endless run. Input is strict: a wrong rune counts as an
// error and never advances the cursor; pauses are excluded from elapsed time.
type Session struct {
	source      *stream
	now         func() time.Time
	state       State
	pos         int
	errors      int
	startedAt   time.Time
	pausedAt    time.Time
	pausedTotal time.Duration
	finishedAt  time.Time

	symbolErrors map[rune]int
	events       []CompletionEvent
}

// NewSession creates a running session over the built-in corpus from a
// deterministic seed and clock. A nil clock falls back to time.Now.
func NewSession(seed uint64, now func() time.Time) *Session {
	return NewSessionWithProgress(seed, now, nil, nil)
}

// NewSessionWithProgress creates a session over the given sentence pool,
// skipping sentences marked in completed. The completed set is copied, so
// callers keep ownership of their map.
func NewSessionWithProgress(seed uint64, now func() time.Time, sentences []string, completed map[string]bool) *Session {
	if now == nil {
		now = time.Now
	}

	rng := rand.New(rand.NewPCG(seed, seed^pcgSalt))

	session := &Session{
		source:       newStream(rng, sentences, completed),
		now:          now,
		state:        StateRunning,
		startedAt:    now(),
		symbolErrors: make(map[rune]int),
	}

	return session
}

// State returns the current session state.
func (s *Session) State() State {
	return s.state
}

// Cursor returns the index of the rune that must be typed next.
func (s *Session) Cursor() int {
	return s.pos
}

// Expected returns the rune the user has to type right now.
func (s *Session) Expected() rune {
	return s.source.at(s.pos)
}

// RuneAt returns a rune of the endless stream by absolute index.
// Negative indexes are padded with spaces for convenience.
func (s *Session) RuneAt(index int) rune {
	if index < 0 {
		return ' '
	}

	return s.source.at(index)
}

// TypeRune feeds a single printable rune into the session.
func (s *Session) TypeRune(r rune) Outcome {
	if s.state != StateRunning {
		return OutcomeIgnored
	}

	expected := s.source.at(s.pos)
	if r == expected {
		s.pos++
		if event, ok := s.source.finishAt(s.pos); ok {
			s.events = append(s.events, event)
		}

		return OutcomeAccepted
	}

	s.errors++
	s.symbolErrors[symbolKey(expected)]++

	return OutcomeMistake
}

// DrainEvents returns sentence completion events accumulated since the last
// call and clears the queue.
func (s *Session) DrainEvents() []CompletionEvent {
	events := s.events
	s.events = nil

	return events
}

// SymbolErrors returns mistake counts keyed by the expected character:
// lowercase letters, ' ' for space and OtherSymbol for punctuation, digits and
// other non-letter characters. The returned map is a copy.
func (s *Session) SymbolErrors() map[rune]int {
	out := make(map[rune]int, len(s.symbolErrors))
	for key, count := range s.symbolErrors {
		out[key] = count
	}

	return out
}

func symbolKey(r rune) rune {
	if unicode.IsLetter(r) {
		return unicode.ToLower(r)
	}

	if r == ' ' {
		return ' '
	}

	return OtherSymbol
}

// Pause freezes the run. It reports false unless the session is running.
func (s *Session) Pause() bool {
	if s.state != StateRunning {
		return false
	}

	s.pausedAt = s.now()
	s.state = StatePaused

	return true
}

// Resume continues a paused run. Paused time is excluded from the elapsed time.
func (s *Session) Resume() bool {
	if s.state != StatePaused {
		return false
	}

	if delta := s.now().Sub(s.pausedAt); delta > 0 {
		s.pausedTotal += delta
	}

	s.pausedAt = time.Time{}
	s.state = StateRunning

	return true
}

// Finish ends the run and returns its final stats. Finishing while paused freezes
// the elapsed time at the moment the pause started.
func (s *Session) Finish() Stats {
	switch s.state {
	case StateRunning:
		s.finishedAt = s.now()
	case StatePaused:
		s.finishedAt = s.pausedAt
	case StateFinished:
		return s.Stats()
	}

	s.state = StateFinished

	return s.Stats()
}

// Elapsed returns active typing time without pauses.
func (s *Session) Elapsed() time.Duration {
	var end time.Time

	switch s.state {
	case StateRunning:
		end = s.now()
	case StatePaused:
		end = s.pausedAt
	case StateFinished:
		end = s.finishedAt
	}

	elapsed := end.Sub(s.startedAt) - s.pausedTotal
	if elapsed < 0 {
		return 0
	}

	return elapsed
}

// Stats returns a fresh snapshot of the run.
func (s *Session) Stats() Stats {
	elapsed := s.Elapsed()

	cpm := 0.0
	if minutes := elapsed.Minutes(); minutes > 0 {
		cpm = float64(s.pos) / minutes
	}

	accuracy := 100.0
	if attempts := s.pos + s.errors; attempts > 0 {
		accuracy = float64(s.pos) / float64(attempts) * 100
	}

	return Stats{
		Chars:    s.pos,
		Errors:   s.errors,
		Elapsed:  elapsed,
		CPM:      cpm,
		Accuracy: accuracy,
	}
}
