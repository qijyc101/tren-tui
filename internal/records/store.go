package records

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"time"

	"tren-tui/internal/typing"
)

const (
	appDir      = "tren"
	fileName    = "records.json"
	fileVersion = 1
)

// Best is the personal speed record together with the run it was set in.
type Best struct {
	CPM      float64   `json:"cpm"`
	Chars    int       `json:"chars"`
	Errors   int       `json:"errors"`
	Accuracy float64   `json:"accuracy"`
	At       time.Time `json:"at"`
}

// Snapshot is the full persisted state: the personal best and every saved run.
type Snapshot struct {
	Best    Best
	HasBest bool
	Runs    []Run
}

type file struct {
	Version int   `json:"version"`
	Best    Best  `json:"best"`
	Runs    []Run `json:"runs,omitempty"`
}

// Store reads and writes the personal record and run history in a local JSON
// file.
type Store struct {
	path string
}

// NewStore creates a store backed by the given file path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// DefaultPath returns the per-user path of the records file.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("records: resolve config dir: %w", err)
	}

	return filepath.Join(dir, appDir, fileName), nil
}

// Path returns the file path used by the store.
func (s *Store) Path() string {
	return s.path
}

// FromStats converts final run stats into a record candidate.
func FromStats(stats typing.Stats, at time.Time) Best {
	return Best{
		CPM:      stats.CPM,
		Chars:    stats.Chars,
		Errors:   stats.Errors,
		Accuracy: stats.Accuracy,
		At:       at,
	}
}

// IsBetter reports whether candidate sets a new speed record. An empty run or a
// non-finite value never counts; ties do not replace the existing record.
func IsBetter(candidate Best, current Best, hasCurrent bool) bool {
	if candidate.Chars <= 0 {
		return false
	}

	if math.IsNaN(candidate.CPM) || math.IsInf(candidate.CPM, 0) || candidate.CPM < 0 {
		return false
	}

	if !hasCurrent {
		return true
	}

	return candidate.CPM > current.CPM
}

// Load reads only the record. A missing file is not an error: it returns
// ok=false.
func (s *Store) Load() (Best, bool, error) {
	snapshot, err := s.LoadSnapshot()
	if err != nil {
		return Best{}, false, err
	}

	return snapshot.Best, snapshot.HasBest, nil
}

// LoadSnapshot reads the record and the full run history. A missing file is
// not an error and returns a zero snapshot. Record files written before history
// existed are upgraded in memory: their best run becomes the first history
// entry.
func (s *Store) LoadSnapshot() (Snapshot, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Snapshot{}, nil
	}

	if err != nil {
		return Snapshot{}, fmt.Errorf("records: read %s: %w", s.path, err)
	}

	var payload file
	if err := json.Unmarshal(data, &payload); err != nil {
		return Snapshot{}, fmt.Errorf("records: decode %s: %w", s.path, err)
	}

	if payload.Version != fileVersion {
		return Snapshot{}, fmt.Errorf("records: unsupported file version %d", payload.Version)
	}

	if err := validate(payload.Best); err != nil {
		return Snapshot{}, fmt.Errorf("records: invalid data in %s: %w", s.path, err)
	}

	runs := make([]Run, 0, len(payload.Runs))
	for i, run := range payload.Runs {
		if err := validateRun(run); err != nil {
			return Snapshot{}, fmt.Errorf("records: invalid run %d in %s: %w", i, s.path, err)
		}

		runs = append(runs, normalizeRun(run))
	}

	if len(runs) == 0 {
		runs = append(runs, normalizeRun(runFromBest(payload.Best)))
	}

	return Snapshot{Best: payload.Best, HasBest: true, Runs: runs}, nil
}

// Save atomically replaces the record file with a single best record.
func (s *Store) Save(best Best) error {
	return s.SaveSnapshot(Snapshot{Best: best, HasBest: true})
}

// SaveSnapshot atomically replaces the record file with the best record and
// run history. The snapshot must contain a valid best record; every run is
// validated before anything touches disk.
func (s *Store) SaveSnapshot(snapshot Snapshot) error {
	if !snapshot.HasBest {
		return errors.New("records: snapshot has no best record")
	}

	if err := validate(snapshot.Best); err != nil {
		return fmt.Errorf("records: invalid best: %w", err)
	}

	for i, run := range snapshot.Runs {
		if err := validateRun(run); err != nil {
			return fmt.Errorf("records: invalid run %d: %w", i, err)
		}
	}

	payload, err := json.MarshalIndent(file{Version: fileVersion, Best: snapshot.Best, Runs: snapshot.Runs}, "", "  ")
	if err != nil {
		return fmt.Errorf("records: encode: %w", err)
	}

	payload = append(payload, '\n')

	if err := s.writeAtomic(payload); err != nil {
		return err
	}

	return nil
}

// Reset deletes the record file, clearing the personal best and run history.
// A missing file is not an error.
func (s *Store) Reset() error {
	err := os.Remove(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("records: remove %s: %w", s.path, err)
	}

	return nil
}

func (s *Store) writeAtomic(payload []byte) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("records: create dir %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".records-*.tmp")
	if err != nil {
		return fmt.Errorf("records: create temp file: %w", err)
	}

	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		cleanup()

		return fmt.Errorf("records: write temp file: %w", err)
	}

	if err := tmp.Close(); err != nil {
		cleanup()

		return fmt.Errorf("records: close temp file: %w", err)
	}

	if err := os.Rename(tmpName, s.path); err != nil {
		cleanup()

		return fmt.Errorf("records: replace %s: %w", s.path, err)
	}

	return nil
}

func validate(best Best) error {
	if best.Chars <= 0 {
		return errors.New("chars must be positive")
	}

	if best.Errors < 0 {
		return errors.New("errors must not be negative")
	}

	if math.IsNaN(best.CPM) || math.IsInf(best.CPM, 0) || best.CPM < 0 {
		return errors.New("cpm must be a finite non-negative number")
	}

	if math.IsNaN(best.Accuracy) || math.IsInf(best.Accuracy, 0) || best.Accuracy < 0 || best.Accuracy > 100 {
		return errors.New("accuracy must be within [0, 100]")
	}

	return nil
}

func validateRun(run Run) error {
	if run.Elapsed < 0 {
		return errors.New("elapsed must not be negative")
	}

	if err := validate(Best{
		CPM:      run.CPM,
		Chars:    run.Chars,
		Errors:   run.Errors,
		Accuracy: run.Accuracy,
		At:       run.At,
	}); err != nil {
		return err
	}

	return validateHeat(run.ErrorHeat)
}
