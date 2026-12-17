package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tren-tui/internal/typing"
)

func TestLoadModeDefaultsToTapeWhenMissing(t *testing.T) {
	t.Parallel()

	store := NewStore(filepath.Join(t.TempDir(), "tren", "settings.json"))
	mode, err := store.LoadMode()
	if err != nil {
		t.Fatalf("LoadMode() error = %v, want nil for missing file", err)
	}

	if mode != typing.ModeTape {
		t.Fatalf("mode = %v, want tape", mode)
	}
}

func TestSaveAndLoadMode(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "tren", "settings.json")
	store := NewStore(path)

	if err := store.SaveMode(typing.ModeMultiline); err != nil {
		t.Fatalf("SaveMode(multiline) error = %v", err)
	}

	mode, err := store.LoadMode()
	if err != nil {
		t.Fatalf("LoadMode() error = %v", err)
	}

	if mode != typing.ModeMultiline {
		t.Fatalf("mode = %v, want multiline", mode)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	if !strings.Contains(string(data), `"mode": "multiline"`) {
		t.Fatalf("settings file does not contain multiline mode:\n%s", data)
	}

	if err := store.SaveMode(typing.ModeTape); err != nil {
		t.Fatalf("SaveMode(tape) error = %v", err)
	}

	mode, err = store.LoadMode()
	if err != nil || mode != typing.ModeTape {
		t.Fatalf("LoadMode() after tape save = (%v, %v), want tape", mode, err)
	}
}

func TestCorruptOrUnsupportedSettingsFallBackToTape(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"corrupt":          "{not json",
		"bad version":      `{"version": 99, "mode": "multiline"}`,
		"unknown mode":     `{"version": 1, "mode": "columns"}`,
		"missing mode":     `{"version": 1}`,
		"empty object":     `{}`,
		"trailing garbage": `{"version": 1, "mode": "multiline"} extra`,
	}

	for name, payload := range cases {
		path := filepath.Join(t.TempDir(), "tren", "settings.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("%s: MkdirAll: %v", name, err)
		}

		if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
			t.Fatalf("%s: WriteFile: %v", name, err)
		}

		store := NewStore(path)
		mode, err := store.LoadMode()
		if err == nil {
			t.Fatalf("%s: LoadMode() error = nil, want error", name)
		}

		if mode != typing.ModeTape {
			t.Fatalf("%s: fallback mode = %v, want tape", name, mode)
		}
	}
}

func TestSaveModeRejectsUnknownMode(t *testing.T) {
	t.Parallel()

	store := NewStore(filepath.Join(t.TempDir(), "tren", "settings.json"))
	if err := store.SaveMode(typing.Mode(99)); err == nil {
		t.Fatal("SaveMode(unknown) error = nil, want error")
	}
}
