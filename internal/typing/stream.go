package typing

import (
	"math/rand/v2"

	"tren-tui/internal/corpus"
)

type sentenceEnd struct {
	end      int
	sentence string
}

// stream is an endless sequence of Russian sentences separated by single
// spaces. In each cycle it shuffles only the sentences that are not completed
// yet, so a sentence never repeats inside a cycle. Completing every sentence
// of the pool starts a fresh full cycle.
type stream struct {
	sentences    []string
	rng          *rand.Rand
	order        []int
	orderPos     int
	lastSentence int
	buf          []rune

	completed map[string]bool
	ends      []sentenceEnd
	nextEnd   int
}

func newStream(rng *rand.Rand, sentences []string, completed map[string]bool) *stream {
	pool := append([]string(nil), sentences...)
	if len(pool) == 0 {
		pool = corpus.Sentences()
	}

	done := make(map[string]bool, len(completed))
	for sentence, ok := range completed {
		if ok {
			done[sentence] = true
		}
	}

	allDone := len(pool) > 0
	for _, sentence := range pool {
		if !done[sentence] {
			allDone = false
			break
		}
	}

	if allDone {
		done = make(map[string]bool)
	}

	return &stream{
		sentences:    pool,
		rng:          rng,
		lastSentence: -1,
		completed:    done,
	}
}

func (s *stream) at(index int) rune {
	s.ensure(index)
	return s.buf[index]
}

func (s *stream) ensure(index int) {
	for len(s.buf) <= index {
		sentence := s.nextSentence()
		start := len(s.buf)
		runes := []rune(sentence)
		s.buf = append(s.buf, runes...)
		s.ends = append(s.ends, sentenceEnd{end: start + len(runes), sentence: sentence})
		s.buf = append(s.buf, ' ')
	}
}

func (s *stream) nextSentence() string {
	if s.orderPos >= len(s.order) {
		available := s.availableIndices()
		if len(available) == 0 {
			// Defensive fallback: without a completion signal the pool is
			// exhausted; start a fresh cycle over all sentences.
			s.completed = make(map[string]bool)
			available = s.availableIndices()
		}

		perm := s.rng.Perm(len(available))
		s.order = make([]int, len(available))
		for i, index := range perm {
			s.order[i] = available[index]
		}

		if len(s.order) > 1 && s.order[0] == s.lastSentence {
			s.order[0], s.order[1] = s.order[1], s.order[0]
		}

		s.orderPos = 0
	}

	index := s.order[s.orderPos]
	s.orderPos++
	s.lastSentence = index

	return s.sentences[index]
}

func (s *stream) availableIndices() []int {
	out := make([]int, 0, len(s.sentences))
	for i, sentence := range s.sentences {
		if !s.completed[sentence] {
			out = append(out, i)
		}
	}

	return out
}

// finishAt reports a sentence completion when cursor has just moved past the
// last rune of a generated sentence.
func (s *stream) finishAt(cursor int) (CompletionEvent, bool) {
	if s.nextEnd >= len(s.ends) {
		return CompletionEvent{}, false
	}

	current := s.ends[s.nextEnd]
	if current.end != cursor {
		return CompletionEvent{}, false
	}

	s.nextEnd++
	reset := s.markCompleted(current.sentence)
	if reset {
		s.startFreshCycle(current.sentence, cursor)
	}

	return CompletionEvent{Sentence: current.sentence, CycleReset: reset}, true
}

func (s *stream) markCompleted(sentence string) bool {
	s.completed[sentence] = true

	done := 0
	for _, candidate := range s.sentences {
		if s.completed[candidate] {
			done++
		}
	}

	if done >= len(s.sentences) {
		s.completed = make(map[string]bool)
		return true
	}

	return false
}

// startFreshCycle drops lookahead generated for the finished cycle and leaves
// the separator space right after the completed sentence in place, so the next
// sentence is drawn from the reshuffled full pool.
func (s *stream) startFreshCycle(completedSentence string, cursor int) {
	s.buf = s.buf[:cursor]
	s.buf = append(s.buf, ' ')
	s.ends = nil
	s.nextEnd = 0
	s.order = nil
	s.orderPos = 0
	s.lastSentence = s.indexOf(completedSentence)
}

func (s *stream) indexOf(sentence string) int {
	for i, candidate := range s.sentences {
		if candidate == sentence {
			return i
		}
	}

	return -1
}
