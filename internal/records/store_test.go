package records

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tren-tui/internal/typing"
)

func sampleBest(cpm float64) Best {
	return Best{
		CPM:      cpm,
		Chars:    420,
		Errors:   11,
		Accuracy: 97.4,
		At:       time.Date(2026, time.December, 16, 12, 30, 0, 0, time.UTC),
	}
}

func TestLoadMissingFile(t *testing.T) {
	t.Parallel()

	store := NewStore(filepath.Join(t.TempDir(), "nested", "records.json"))
	_, ok, err := store.Load()

	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if ok {
		t.Fatal("Load() ok = true, want false for a missing file")
	}
}

func TestSaveLoadOverwrite(t *testing.T) {
	t.Parallel()

	store := NewStore(filepath.Join(t.TempDir(), "nested", "records.json"))

	first := sampleBest(183.6)
	if err := store.Save(first); err != nil {
		t.Fatalf("first Save() error = %v", err)
	}

	loaded, ok, err := store.Load()
	if err != nil || !ok {
		t.Fatalf("Load() = (%+v, %v, %v), want record and nil error", loaded, ok, err)
	}

	if loaded.Chars != first.Chars || loaded.Errors != first.Errors || loaded.CPM != first.CPM || loaded.Accuracy != first.Accuracy {
		t.Fatalf("loaded = %+v, want %+v", loaded, first)
	}

	if !loaded.At.Equal(first.At) {
		t.Fatalf("loaded time = %v, want %v", loaded.At, first.At)
	}

	second := sampleBest(240.25)
	second.Chars = 777
	if err := store.Save(second); err != nil {
		t.Fatalf("second Save() error = %v", err)
	}

	loaded, ok, err = store.Load()
	if err != nil || !ok {
		t.Fatalf("Load() after overwrite = (%+v, %v, %v)", loaded, ok, err)
	}

	if loaded.Chars != 777 || loaded.CPM != 240.25 {
		t.Fatalf("loaded after overwrite = %+v, want updated record", loaded)
	}

	entries, err := os.ReadDir(filepath.Dir(store.Path()))
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}

	if len(entries) != 1 || entries[0].Name() != "records.json" {
		t.Fatalf("unexpected files after atomic save: %v", entries)
	}
}

func TestLoadRejectsCorruptData(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
	}{
		{name: "not json", content: "}{"},
		{name: "wrong version", content: `{"version": 2, "best": {"cpm": 100, "chars": 10, "errors": 0, "accuracy": 100}}`},
		{name: "zero chars", content: `{"version": 1, "best": {"cpm": 100, "chars": 0, "errors": 0, "accuracy": 100}}`},
		{name: "negative errors", content: `{"version": 1, "best": {"cpm": 100, "chars": 10, "errors": -1, "accuracy": 100}}`},
		{name: "accuracy too high", content: `{"version": 1, "best": {"cpm": 100, "chars": 10, "errors": 0, "accuracy": 100.1}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "records.json")
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}

			_, ok, err := NewStore(path).Load()
			if err == nil {
				t.Fatal("Load() error = nil, want validation error")
			}

			if ok {
				t.Fatal("Load() ok = true for corrupt data")
			}
		})
	}
}

func TestSaveRejectsInvalidBest(t *testing.T) {
	t.Parallel()

	store := NewStore(filepath.Join(t.TempDir(), "records.json"))

	invalid := []Best{
		{CPM: 100, Chars: 0, Accuracy: 100},
		{CPM: -1, Chars: 10, Accuracy: 100},
		{CPM: math.NaN(), Chars: 10, Accuracy: 100},
		{CPM: 100, Chars: 10, Errors: -1, Accuracy: 100},
		{CPM: 100, Chars: 10, Accuracy: 101},
	}

	for _, best := range invalid {
		if err := store.Save(best); err == nil {
			t.Errorf("Save(%+v) error = nil, want validation error", best)
		}
	}

	if _, err := os.Stat(store.Path()); !os.IsNotExist(err) {
		t.Fatalf("invalid save created the file, stat error = %v", err)
	}
}

func TestIsBetter(t *testing.T) {
	t.Parallel()

	current := sampleBest(150)

	cases := []struct {
		name       string
		candidate  Best
		current    Best
		hasCurrent bool
		want       bool
	}{
		{name: "first non-empty run", candidate: sampleBest(80), hasCurrent: false, want: true},
		{name: "empty run", candidate: Best{CPM: 300, Chars: 0, Accuracy: 100}, hasCurrent: false, want: false},
		{name: "faster", candidate: sampleBest(150.5), current: current, hasCurrent: true, want: true},
		{name: "slower", candidate: sampleBest(149.9), current: current, hasCurrent: true, want: false},
		{name: "equal", candidate: sampleBest(150), current: current, hasCurrent: true, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := IsBetter(tc.candidate, tc.current, tc.hasCurrent); got != tc.want {
				t.Fatalf("IsBetter() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFromStats(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.December, 16, 13, 0, 0, 0, time.UTC)
	stats := typing.Stats{Chars: 321, Errors: 4, Elapsed: time.Minute, CPM: 321, Accuracy: 98.77}
	best := FromStats(stats, at)

	if best.CPM != stats.CPM || best.Chars != stats.Chars || best.Errors != stats.Errors || math.Abs(best.Accuracy-stats.Accuracy) > 1e-9 {
		t.Fatalf("FromStats() = %+v, stats = %+v", best, stats)
	}

	run := RunFromStats(stats, at)
	if run.Elapsed != stats.Elapsed {
		t.Fatalf("RunFromStats() elapsed = %v, want %v", run.Elapsed, stats.Elapsed)
	}

	if !best.At.Equal(at) {
		t.Fatalf("FromStats() time = %v, want %v", best.At, at)
	}
}

func TestDefaultPath(t *testing.T) {
	t.Parallel()

	path, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath() error = %v", err)
	}

	if filepath.Base(path) != "records.json" || filepath.Base(filepath.Dir(path)) != "tren" {
		t.Fatalf("DefaultPath() = %q, want .../tren/records.json", path)
	}
}
