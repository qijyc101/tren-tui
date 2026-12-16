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
		if snapshot.Runs[i].CPM != runs[i].CPM || snapshot.Runs[i].Chars != runs[i].Chars || snapshot.Runs[i].Errors != runs[i].Errors {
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

	summary := Summarize([]Run{
		sampleRun(120, 100, 10),
		sampleRun(80, 300, 0),
	})

	if summary.Runs != 2 || summary.Chars != 400 || summary.Errors != 10 {
		t.Fatalf("summary totals = %+v, want 2 runs, 400 chars, 10 errors", summary)
	}

	if math.Abs(summary.AvgCPM-100) > 1e-9 {
		t.Errorf("AvgCPM = %v, want 100", summary.AvgCPM)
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

func TestRunFromStats(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.December, 16, 13, 0, 0, 0, time.UTC)
	stats := typing.Stats{Chars: 321, Errors: 4, Elapsed: time.Minute, CPM: 321, Accuracy: 98.77}
	run := RunFromStats(stats, at)

	if run.CPM != stats.CPM || run.Chars != stats.Chars || run.Errors != stats.Errors || math.Abs(run.Accuracy-stats.Accuracy) > 1e-9 {
		t.Fatalf("RunFromStats() = %+v, stats = %+v", run, stats)
	}

	if !run.At.Equal(at) {
		t.Fatalf("RunFromStats() time = %v, want %v", run.At, at)
	}
}
