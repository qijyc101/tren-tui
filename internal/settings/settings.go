package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"tren-tui/internal/typing"
)

const (
	appDir      = "tren"
	fileName    = "settings.json"
	fileVersion = 1
)

type file struct {
	Version int    `json:"version"`
	Mode    string `json:"mode"`
}

// Store reads and writes user interface preferences in a local JSON file.
type Store struct {
	path string
}

// NewStore creates a settings store backed by the given file path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// DefaultPath returns the per-user path of the settings file.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("settings: resolve config dir: %w", err)
	}

	return filepath.Join(dir, appDir, fileName), nil
}

// Path returns the file path used by the store.
func (s *Store) Path() string {
	return s.path
}

// LoadMode returns the persisted display mode. A missing file means the
// default tape mode and is not an error.
func (s *Store) LoadMode() (typing.Mode, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return typing.ModeTape, nil
	}

	if err != nil {
		return typing.ModeTape, fmt.Errorf("settings: read %s: %w", s.path, err)
	}

	var payload file
	if err := json.Unmarshal(data, &payload); err != nil {
		return typing.ModeTape, fmt.Errorf("settings: decode %s: %w", s.path, err)
	}

	if payload.Version != fileVersion {
		return typing.ModeTape, fmt.Errorf("settings: unsupported file version %d", payload.Version)
	}

	mode, ok := typing.ParseMode(payload.Mode)
	if !ok {
		return typing.ModeTape, fmt.Errorf("settings: invalid mode %q in %s", payload.Mode, s.path)
	}

	return mode, nil
}

// SaveMode atomically replaces the settings file with the selected mode.
func (s *Store) SaveMode(mode typing.Mode) error {
	name := mode.String()
	if _, ok := typing.ParseMode(name); !ok {
		return fmt.Errorf("settings: invalid mode %d", mode)
	}

	payload, err := json.MarshalIndent(file{Version: fileVersion, Mode: name}, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode: %w", err)
	}

	payload = append(payload, '\n')

	if err := s.writeAtomic(payload); err != nil {
		return err
	}

	return nil
}

func (s *Store) writeAtomic(payload []byte) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("settings: create dir %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("settings: create temp file: %w", err)
	}

	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		cleanup()

		return fmt.Errorf("settings: write temp file: %w", err)
	}

	if err := tmp.Close(); err != nil {
		cleanup()

		return fmt.Errorf("settings: close temp file: %w", err)
	}

	if err := os.Rename(tmpName, s.path); err != nil {
		cleanup()

		return fmt.Errorf("settings: replace %s: %w", s.path, err)
	}

	return nil
}
