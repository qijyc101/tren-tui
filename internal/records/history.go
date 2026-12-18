package records

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"tren-tui/internal/typing"
)

const (
	heatOtherKey        = "*"
	russianLettersOrder = "абвгдеёжзийклмнопрстуфхцчшщъыьэюя"
	maxInferredDuration = time.Duration(1<<63 - 1)
)

// Run is one finished non-empty run kept for global statistics, the
// speed-by-run chart and the aggregate error heatmap.
type Run struct {
	CPM       float64        `json:"cpm"`
	Chars     int            `json:"chars"`
	Errors    int            `json:"errors"`
	Accuracy  float64        `json:"accuracy"`
	Elapsed   time.Duration  `json:"elapsed,omitempty"`
	At        time.Time      `json:"at"`
	ErrorHeat map[string]int `json:"errorHeat,omitempty"`
}

// LetterError is the aggregate mistake count for one lowercase Russian letter.
type LetterError struct {
	Letter rune
	Count  int
}

// Summary aggregates saved runs for the global statistics block.
type Summary struct {
	Runs     int
	Chars    int
	Errors   int
	Accuracy float64
	Elapsed  time.Duration
	AvgCPM   float64
	BestCPM  float64
}

// RunFromStats converts final run stats into a history entry.
func RunFromStats(stats typing.Stats, at time.Time) Run {
	return Run{
		CPM:      stats.CPM,
		Chars:    stats.Chars,
		Errors:   stats.Errors,
		Accuracy: stats.Accuracy,
		Elapsed:  stats.Elapsed,
		At:       at,
	}
}

// Summarize aggregates all runs: total characters, errors and active time,
// overall accuracy across every attempt, and the average speed as total
// characters divided by total active minutes.
func Summarize(runs []Run) Summary {
	summary := Summary{Runs: len(runs)}
	if len(runs) == 0 {
		return summary
	}

	totalCPM := 0.0
	for _, run := range runs {
		summary.Chars += run.Chars
		summary.Errors += run.Errors
		summary.Elapsed += runElapsed(run)
		totalCPM += run.CPM
		if run.CPM > summary.BestCPM {
			summary.BestCPM = run.CPM
		}
	}

	summary.AvgCPM = totalCPM / float64(len(runs))
	if summary.Elapsed > 0 {
		summary.AvgCPM = float64(summary.Chars) / summary.Elapsed.Minutes()
	}

	summary.Accuracy = 100
	if attempts := summary.Chars + summary.Errors; attempts > 0 {
		summary.Accuracy = float64(summary.Chars) / float64(attempts) * 100
	}

	return summary
}

// TopLetterErrors returns up to limit lowercase Russian letters with the most
// mistakes across all runs, ordered by count descending and then alphabetically.
// Space and non-letter symbols are excluded.
func TopLetterErrors(runs []Run, limit int) []LetterError {
	if limit <= 0 {
		return nil
	}

	counts := AggregateHeat(runs)
	entries := make([]LetterError, 0, len(counts))
	for char, count := range counts {
		if count <= 0 || !isRussianLetter(char) {
			continue
		}

		entries = append(entries, LetterError{Letter: char, Count: count})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Count != entries[j].Count {
			return entries[i].Count > entries[j].Count
		}

		return letterIndex(entries[i].Letter) < letterIndex(entries[j].Letter)
	})

	if len(entries) > limit {
		entries = entries[:limit]
	}

	return entries
}

func isRussianLetter(r rune) bool {
	return (r >= 'а' && r <= 'я') || r == 'ё'
}

func letterIndex(r rune) int {
	index := strings.IndexRune(russianLettersOrder, r)
	if index < 0 {
		return len(russianLettersOrder)
	}

	return index
}

// runElapsed returns the active duration of a run. Old history files saved
// before elapsed time was stored derive it from chars and the run's speed.
func runElapsed(run Run) time.Duration {
	if run.Elapsed > 0 {
		return run.Elapsed
	}

	if run.Chars <= 0 || run.CPM <= 0 || math.IsNaN(run.CPM) || math.IsInf(run.CPM, 0) {
		return 0
	}

	nanoseconds := float64(run.Chars) / run.CPM * float64(time.Minute)
	if nanoseconds <= 0 || math.IsNaN(nanoseconds) || math.IsInf(nanoseconds, 0) || nanoseconds > float64(maxInferredDuration) {
		return 0
	}

	return time.Duration(nanoseconds)
}

func normalizeRun(run Run) Run {
	if run.Elapsed <= 0 {
		run.Elapsed = runElapsed(run)
	}

	return run
}

// SymbolHeatFromErrors converts normalized per-symbol mistake counts from a
// typing session into a JSON-friendly map: lowercase Russian letters, " " for
// space and "*" for other symbols.
func SymbolHeatFromErrors(errors map[rune]int) map[string]int {
	out := make(map[string]int, len(errors))
	for key, count := range errors {
		if count <= 0 {
			continue
		}

		out[heatKey(key)] = count
	}

	if len(out) == 0 {
		return nil
	}

	return out
}

// AggregateHeat sums error heat across all saved runs into normalized rune
// keys suitable for rendering the heatmap.
func AggregateHeat(runs []Run) map[rune]int {
	out := make(map[rune]int)
	for _, run := range runs {
		for key, count := range run.ErrorHeat {
			if count <= 0 {
				continue
			}

			r, ok := parseHeatKey(key)
			if !ok {
				continue
			}

			out[r] += count
		}
	}

	return out
}

func heatKey(r rune) string {
	if r == typing.OtherSymbol {
		return heatOtherKey
	}

	return string(r)
}

func parseHeatKey(key string) (rune, bool) {
	if key == heatOtherKey {
		return typing.OtherSymbol, true
	}

	runes := []rune(key)
	if len(runes) != 1 {
		return 0, false
	}

	r := runes[0]
	switch {
	case r == ' ':
		return ' ', true
	case (r >= 'а' && r <= 'я') || r == 'ё':
		return r, true
	default:
		return 0, false
	}
}

func validateHeat(heat map[string]int) error {
	for key, count := range heat {
		if _, ok := parseHeatKey(key); !ok {
			return fmt.Errorf("invalid heat key %q", key)
		}

		if count < 0 {
			return fmt.Errorf("heat count for %q must not be negative", key)
		}
	}

	return nil
}

func runFromBest(best Best) Run {
	return Run{
		CPM:      best.CPM,
		Chars:    best.Chars,
		Errors:   best.Errors,
		Accuracy: best.Accuracy,
		At:       best.At,
	}
}
