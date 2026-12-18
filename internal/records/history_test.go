package records

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tren-tui/internal/typing"
)

func sampleRun(cpm float64, chars, errors int) Run {
	return Run{
		CPM:      cpm,
		Chars:    chars,
		Errors:   errors,
		Accuracy: float64(chars) / float64(chars+errors) * 100,
		Elapsed:  time.Duration(float64(chars) / cpm * float64(time.Minute)),
		At:       time.Date(2026, time.December, 16, 12, 0, 0, 0, time.UTC),
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	t.Parallel()

	store := NewStore(filepath.Join(t.TempDir(), "nested", "records.json"))
	best := sampleBest(214.5)
	runs := []Run{sampleRun(120, 300, 4), sampleRun(214.5, 640, 12)}

	if err := store.SaveSnapshot(Snapshot{Best: best, HasBest: true, Runs: runs}); err != nil {
		t.Fatalf("SaveSnapshot() error = %v", err)
	}

	snapshot, err := store.LoadSnapshot()
	if err != nil {
		t.Fatalf("LoadSnapshot() error = %v", err)
	}

	if !snapshot.HasBest || snapshot.Best.CPM != best.CPM || snapshot.Best.Chars != best.Chars {
		t.Fatalf("snapshot best = %+v, want %+v", snapshot.Best, best)
	}

	if len(snapshot.Runs) != len(runs) {
		t.Fatalf("snapshot runs = %d, want %d", len(snapshot.Runs), len(runs))
	}

	for i := range runs {
		if snapshot.Runs[i].CPM != runs[i].CPM || snapshot.Runs[i].Chars != runs[i].Chars || snapshot.Runs[i].Errors != runs[i].Errors ||
			snapshot.Runs[i].Elapsed != runs[i].Elapsed {
			t.Fatalf("run %d = %+v, want %+v", i, snapshot.Runs[i], runs[i])
		}
	}

	loaded, ok, err := store.Load()
	if err != nil || !ok || loaded.CPM != best.CPM {
		t.Fatalf("Load() = (%+v, %v, %v), want best %+v", loaded, ok, err, best)
	}
}

func TestLegacyRecordMigratesToSingleRun(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "records.json")
	legacy := `{
  "version": 1,
  "best": {
    "cpm": 191.5,
    "chars": 543,
    "errors": 91,
    "accuracy": 85.65,
    "at": "2026-12-16T12:29:55+07:00"
  }
}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	snapshot, err := NewStore(path).LoadSnapshot()
	if err != nil {
		t.Fatalf("LoadSnapshot() error = %v", err)
	}

	if !snapshot.HasBest || snapshot.Best.Chars != 543 {
		t.Fatalf("legacy best not loaded: %+v", snapshot)
	}

	if len(snapshot.Runs) != 1 {
		t.Fatalf("legacy runs = %d, want 1 synthesized run", len(snapshot.Runs))
	}

	run := snapshot.Runs[0]
	if run.CPM != snapshot.Best.CPM || run.Chars != snapshot.Best.Chars || run.Errors != snapshot.Best.Errors || run.Accuracy != snapshot.Best.Accuracy {
		t.Fatalf("synthesized run = %+v, want best fields %+v", run, snapshot.Best)
	}
}

func TestSnapshotRejectsInvalidRuns(t *testing.T) {
	t.Parallel()

	store := NewStore(filepath.Join(t.TempDir(), "records.json"))
	best := sampleBest(150)

	invalid := []Run{
		{CPM: 100, Chars: 0, Accuracy: 100},
		{CPM: -1, Chars: 10, Accuracy: 100},
		{CPM: 100, Chars: 10, Errors: -1, Accuracy: 100},
		{CPM: 100, Chars: 10, Accuracy: 101},
		{CPM: math.NaN(), Chars: 10, Accuracy: 100},
		{CPM: 100, Chars: 10, Accuracy: 100, Elapsed: -time.Second},
	}

	for _, run := range invalid {
		if err := store.SaveSnapshot(Snapshot{Best: best, HasBest: true, Runs: []Run{run}}); err == nil {
			t.Errorf("SaveSnapshot(run=%+v) error = nil, want validation error", run)
		}
	}

	if _, err := os.Stat(store.Path()); !os.IsNotExist(err) {
		t.Fatalf("invalid snapshot created the file, stat error = %v", err)
	}

	if err := store.SaveSnapshot(Snapshot{Best: best, HasBest: false}); err == nil {
		t.Error("SaveSnapshot without a best record succeeded, want error")
	}

	path := filepath.Join(t.TempDir(), "records.json")
	payload := `{"version": 1, "best": {"cpm": 100, "chars": 10, "errors": 0, "accuracy": 100}, "runs": [{"cpm": 90, "chars": 0, "errors": 1, "accuracy": 83.3}]}`
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if _, err := NewStore(path).LoadSnapshot(); err == nil {
		t.Error("LoadSnapshot() accepted a run with zero chars")
	}
}

func TestSymbolHeatRoundTripAndAggregate(t *testing.T) {
	t.Parallel()

	heat := SymbolHeatFromErrors(map[rune]int{'к': 2, ' ': 1, typing.OtherSymbol: 3})
	if heat["к"] != 2 || heat[" "] != 1 || heat["*"] != 3 || len(heat) != 3 {
		t.Fatalf("SymbolHeatFromErrors() = %v, want {к:2, space:1, *:3}", heat)
	}

	if SymbolHeatFromErrors(map[rune]int{'к': 0}) != nil {
		t.Fatal("SymbolHeatFromErrors() with only zero counts should return nil")
	}

	store := NewStore(filepath.Join(t.TempDir(), "records.json"))
	first := sampleRun(100, 200, 3)
	first.ErrorHeat = heat
	second := sampleRun(110, 300, 2)
	second.ErrorHeat = map[string]int{"к": 1, "ё": 2}

	if err := store.SaveSnapshot(Snapshot{Best: sampleBest(110), HasBest: true, Runs: []Run{first, second}}); err != nil {
		t.Fatalf("SaveSnapshot() error = %v", err)
	}

	snapshot, err := store.LoadSnapshot()
	if err != nil {
		t.Fatalf("LoadSnapshot() error = %v", err)
	}

	if len(snapshot.Runs) != 2 || snapshot.Runs[0].ErrorHeat["*"] != 3 {
		t.Fatalf("loaded heat = %+v, want saved heat", snapshot.Runs)
	}

	aggregate := AggregateHeat(snapshot.Runs)
	want := map[rune]int{'к': 3, ' ': 1, typing.OtherSymbol: 3, 'ё': 2}
	if len(aggregate) != len(want) {
		t.Fatalf("AggregateHeat() = %v, want %v", aggregate, want)
	}

	for key, count := range want {
		if aggregate[key] != count {
			t.Fatalf("AggregateHeat()[%q] = %d, want %d (all: %v)", key, aggregate[key], count, aggregate)
		}
	}
}

func TestSnapshotRejectsInvalidHeat(t *testing.T) {
	t.Parallel()

	store := NewStore(filepath.Join(t.TempDir(), "records.json"))
	best := sampleBest(150)

	invalid := []map[string]int{
		{"К": 1},
		{"ab": 1},
		{"к": -1},
		{"?": 2},
	}

	for _, heat := range invalid {
		run := sampleRun(100, 10, 1)
		run.ErrorHeat = heat
		if err := store.SaveSnapshot(Snapshot{Best: best, HasBest: true, Runs: []Run{run}}); err == nil {
			t.Errorf("SaveSnapshot(heat=%v) error = nil, want validation error", heat)
		}
	}

	path := filepath.Join(t.TempDir(), "records.json")
	payload := `{"version": 1, "best": {"cpm": 100, "chars": 10, "errors": 0, "accuracy": 100}, "runs": [{"cpm": 90, "chars": 10, "errors": 1, "accuracy": 90, "errorHeat": {"К": 1}}]}`
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if _, err := NewStore(path).LoadSnapshot(); err == nil {
		t.Error("LoadSnapshot() accepted an invalid heat key")
	}
}

func TestStoreReset(t *testing.T) {
	t.Parallel()

	store := NewStore(filepath.Join(t.TempDir(), "nested", "records.json"))
	if err := store.Reset(); err != nil {
		t.Fatalf("Reset() on missing file error = %v", err)
	}

	if err := store.SaveSnapshot(Snapshot{
		Best:    sampleBest(150),
		HasBest: true,
		Runs:    []Run{sampleRun(100, 100, 2)},
	}); err != nil {
		t.Fatalf("SaveSnapshot() error = %v", err)
	}

	if err := store.Reset(); err != nil {
		t.Fatalf("Reset() error = %v", err)
	}

	snapshot, err := store.LoadSnapshot()
	if err != nil {
		t.Fatalf("LoadSnapshot() after Reset() error = %v", err)
	}

	if snapshot.HasBest || len(snapshot.Runs) != 0 {
		t.Fatalf("snapshot after Reset() = %+v, want empty", snapshot)
	}

	if _, ok, err := store.Load(); err != nil || ok {
		t.Fatalf("Load() after Reset() = (ok=%v, err=%v), want missing record", ok, err)
	}
}

func TestSummarize(t *testing.T) {
	t.Parallel()

	// 100 chars at 120 CPM take 50s; 300 chars at 80 CPM take 225s.
	// The overall average must be weighted by active time: 400 chars / 275s.
	summary := Summarize([]Run{
		sampleRun(120, 100, 10),
		sampleRun(80, 300, 0),
	})

	if summary.Runs != 2 || summary.Chars != 400 || summary.Errors != 10 {
		t.Fatalf("summary totals = %+v, want 2 runs, 400 chars, 10 errors", summary)
	}

	if summary.Elapsed != 275*time.Second {
		t.Fatalf("summary elapsed = %v, want 4m35s", summary.Elapsed)
	}

	wantAvg := 400.0 / (275.0 / 60.0)
	if math.Abs(summary.AvgCPM-wantAvg) > 1e-9 {
		t.Errorf("AvgCPM = %v, want %v", summary.AvgCPM, wantAvg)
	}

	if math.Abs(summary.BestCPM-120) > 1e-9 {
		t.Errorf("BestCPM = %v, want 120", summary.BestCPM)
	}

	wantAccuracy := 400.0 / 410.0 * 100
	if math.Abs(summary.Accuracy-wantAccuracy) > 1e-9 {
		t.Errorf("Accuracy = %v, want %v", summary.Accuracy, wantAccuracy)
	}

	empty := Summarize(nil)
	if empty != (Summary{}) {
		t.Fatalf("Summarize(nil) = %+v, want zero summary", empty)
	}
}

func TestSummarizeFallsBackWhenElapsedIsMissing(t *testing.T) {
	t.Parallel()

	summary := Summarize([]Run{
		{CPM: 120, Chars: 120, Errors: 0, Accuracy: 100},
		{CPM: 60, Chars: 60, Errors: 0, Accuracy: 100},
	})

	if summary.Elapsed != 2*time.Minute {
		t.Fatalf("inferred elapsed = %v, want 2m", summary.Elapsed)
	}

	if math.Abs(summary.AvgCPM-90) > 1e-9 {
		t.Errorf("AvgCPM = %v, want 90", summary.AvgCPM)
	}
}

func TestTopLetterErrors(t *testing.T) {
	t.Parallel()

	runs := []Run{
		{CPM: 100, Chars: 100, Errors: 15, Accuracy: 87, Elapsed: time.Minute, ErrorHeat: map[string]int{
			"о": 4,
			"к": 2,
			" ": 8,
			"*": 3,
		}},
		{CPM: 100, Chars: 100, Errors: 12, Accuracy: 89, Elapsed: time.Minute, ErrorHeat: map[string]int{
			"о": 1,
			"к": 2,
			"а": 2,
			"ё": 3,
		}},
	}

	top := TopLetterErrors(runs, 5)
	want := []LetterError{
		{Letter: 'о', Count: 5},
		{Letter: 'к', Count: 4},
		{Letter: 'ё', Count: 3},
		{Letter: 'а', Count: 2},
	}

	if len(top) != len(want) {
		t.Fatalf("TopLetterErrors() = %+v, want %+v", top, want)
	}

	for i := range want {
		if top[i] != want[i] {
			t.Fatalf("TopLetterErrors()[%d] = %+v, want %+v (all: %+v)", i, top[i], want[i], top)
		}
	}

	limited := TopLetterErrors(runs, 2)
	if len(limited) != 2 || limited[0].Letter != 'о' || limited[1].Letter != 'к' {
		t.Fatalf("TopLetterErrors(limit=2) = %+v, want о and к", limited)
	}

	if got := TopLetterErrors(runs, 0); got != nil {
		t.Fatalf("TopLetterErrors(limit=0) = %+v, want nil", got)
	}
}

func TestLegacyRunDerivesElapsedOnLoad(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "records.json")
	payload := `{"version": 1, "best": {"cpm": 100, "chars": 200, "errors": 4, "accuracy": 98}, "runs": [{"cpm": 120, "chars": 300, "errors": 3, "accuracy": 99, "at": "2026-12-16T12:00:00Z"}]}`
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	snapshot, err := NewStore(path).LoadSnapshot()
	if err != nil {
		t.Fatalf("LoadSnapshot() error = %v", err)
	}

	if len(snapshot.Runs) != 1 || snapshot.Runs[0].Elapsed != 150*time.Second {
		t.Fatalf("legacy run elapsed = %+v, want 2m30s", snapshot.Runs)
	}
}

func TestRunFromStats(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.December, 16, 13, 0, 0, 0, time.UTC)
	stats := typing.Stats{Chars: 321, Errors: 4, Elapsed: time.Minute, CPM: 321, Accuracy: 98.77}
	run := RunFromStats(stats, at)

	if run.CPM != stats.CPM || run.Chars != stats.Chars || run.Errors != stats.Errors || math.Abs(run.Accuracy-stats.Accuracy) > 1e-9 {
		t.Fatalf("RunFromStats() = %+v, stats = %+v", run, stats)
	}

	if run.Elapsed != stats.Elapsed {
		t.Fatalf("RunFromStats() elapsed = %v, want %v", run.Elapsed, stats.Elapsed)
	}

	if !run.At.Equal(at) {
		t.Fatalf("RunFromStats() time = %v, want %v", run.At, at)
	}
}
