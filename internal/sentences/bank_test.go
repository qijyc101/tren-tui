package sentences

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBankCompleteResetsAfterWholeCycle(t *testing.T) {
	t.Parallel()

	bank := NewBank(t.TempDir())
	if err := bank.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	all := bank.All()
	if len(all) < 200 {
		t.Fatalf("active pool = %d sentences, want at least 200", len(all))
	}

	progress := bank.Progress()
	if progress.Completed != 0 || progress.Total != len(all) {
		t.Fatalf("initial progress = %+v, want 0/%d", progress, len(all))
	}

	for i, sentence := range all {
		reset := bank.Complete(sentence)
		wantReset := i == len(all)-1
		if reset != wantReset {
			t.Fatalf("Complete(%d) reset = %v, want %v", i, reset, wantReset)
		}
	}

	progress = bank.Progress()
	if progress.Completed != 0 || progress.Total != len(all) {
		t.Fatalf("progress after full cycle = %+v, want 0/%d", progress, len(all))
	}

	if bank.Complete("неизвестное предложение") {
		t.Fatal("Complete accepted a sentence outside the pool")
	}
}

func TestBankCustomFileAndAddCustom(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bank := NewBank(dir)

	builtin := bank.All()[0]
	content := "# комментарий\n\n  Моё   первое предложение.  \n" +
		builtin + "\n" +
		"Моё второе предложение!\n" +
		"Моё первое предложение.\n"
	if err := os.WriteFile(filepath.Join(dir, customFileName), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if err := bank.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	custom := bank.Custom()
	wantCustom := []string{"Моё первое предложение.", "Моё второе предложение!"}
	if !slices.Equal(custom, wantCustom) {
		t.Fatalf("Custom() = %q, want %q", custom, wantCustom)
	}

	if got := bank.Progress().Total; got != bank.BuiltinCount()+2 {
		t.Fatalf("total after custom load = %d, want builtin+2", got)
	}

	added, err := bank.AddCustom("  Новое   предложение пользователя. ")
	if err != nil {
		t.Fatalf("AddCustom() error = %v", err)
	}

	if added != "Новое предложение пользователя." {
		t.Fatalf("AddCustom() = %q", added)
	}

	all := bank.All()
	if all[len(all)-1] != added {
		t.Fatalf("added sentence is not at the end of the pool: last=%q", all[len(all)-1])
	}

	fileData, err := os.ReadFile(filepath.Join(dir, customFileName))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	if !strings.Contains(string(fileData), "\n"+added+"\n") || !strings.Contains(string(fileData), "# комментарий") {
		t.Fatalf("custom file was not appended correctly:\n%s", fileData)
	}

	if _, err := bank.AddCustom("Новое предложение пользователя."); !errors.Is(err, ErrDuplicateSentence) {
		t.Fatalf("duplicate AddCustom error = %v, want ErrDuplicateSentence", err)
	}

	if _, err := bank.AddCustom(builtin); !errors.Is(err, ErrDuplicateSentence) {
		t.Fatalf("built-in duplicate AddCustom error = %v, want ErrDuplicateSentence", err)
	}

	if _, err := bank.AddCustom("   \n\t "); !errors.Is(err, ErrEmptySentence) {
		t.Fatalf("empty AddCustom error = %v, want ErrEmptySentence", err)
	}

	if _, err := bank.AddCustom(strings.Repeat("а", MaxCustomRunes+1)); !errors.Is(err, ErrSentenceTooLong) {
		t.Fatalf("long AddCustom error = %v, want ErrSentenceTooLong", err)
	}

	// A fresh bank sees the added sentence from disk.
	reloaded := NewBank(dir)
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reloaded Load() error = %v", err)
	}

	if !slices.Contains(reloaded.Custom(), added) {
		t.Fatalf("reloaded custom sentences = %q, missing %q", reloaded.Custom(), added)
	}
}

func TestBankProgressPersistenceAndResetOnLoad(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bank := NewBank(dir)
	if err := bank.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	custom := "Пользовательское предложение для прогресса."
	if _, err := bank.AddCustom(custom); err != nil {
		t.Fatalf("AddCustom() error = %v", err)
	}

	first := bank.All()[0]
	if bank.Complete(first) {
		t.Fatal("first completion unexpectedly reset the cycle")
	}

	if bank.Complete(custom) {
		t.Fatal("custom completion unexpectedly reset the cycle")
	}

	if err := bank.SaveProgress(); err != nil {
		t.Fatalf("SaveProgress() error = %v", err)
	}

	reloaded := NewBank(dir)
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reloaded Load() error = %v", err)
	}

	if !reloaded.IsCompleted(first) || !reloaded.IsCompleted(custom) {
		t.Fatalf("completed set was not restored: %v", reloaded.CompletedCopy())
	}

	if progress := reloaded.Progress(); progress.Completed != 2 || progress.Total != bank.BuiltinCount()+1 {
		t.Fatalf("restored progress = %+v, want 2/%d", progress, bank.BuiltinCount()+1)
	}

	// A progress file that lists every active sentence resets on load.
	all := reloaded.All()
	payload, err := json.Marshal(progressFile{Version: progressVersion, Completed: all})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	if err := os.WriteFile(filepath.Join(dir, progressFileName), payload, 0o644); err != nil {
		t.Fatalf("WriteFile progress: %v", err)
	}

	reset := NewBank(dir)
	if err := reset.Load(); err != nil {
		t.Fatalf("load with full progress error = %v", err)
	}

	if progress := reset.Progress(); progress.Completed != 0 {
		t.Fatalf("full progress was not reset on load: %+v", progress)
	}
}

func TestBankCorruptProgressAndReloadCustom(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, progressFileName), []byte("{not json"), 0o644); err != nil {
		t.Fatalf("WriteFile progress: %v", err)
	}

	custom := "Своё предложение остаётся доступным."
	if err := os.WriteFile(filepath.Join(dir, customFileName), []byte(custom+"\n"), 0o644); err != nil {
		t.Fatalf("WriteFile custom: %v", err)
	}

	bank := NewBank(dir)
	if err := bank.Load(); err == nil {
		t.Fatal("Load() error = nil for corrupt progress, want error")
	}

	if !slices.Equal(bank.Custom(), []string{custom}) {
		t.Fatalf("custom sentences not loaded alongside corrupt progress: %q", bank.Custom())
	}

	if bank.Progress().Completed != 0 {
		t.Fatalf("corrupt progress produced completed count: %+v", bank.Progress())
	}

	if bank.Complete(custom) {
		t.Fatal("completing one sentence reset the cycle")
	}

	if err := bank.SaveProgress(); err != nil {
		t.Fatalf("SaveProgress() over corrupt file error = %v", err)
	}

	// External edit: replace the custom file and reload.
	replacement := "Новое внешнее предложение."
	if err := os.WriteFile(filepath.Join(dir, customFileName), []byte(replacement+"\n"), 0o644); err != nil {
		t.Fatalf("WriteFile replacement: %v", err)
	}

	if err := bank.ReloadCustom(); err != nil {
		t.Fatalf("ReloadCustom() error = %v", err)
	}

	if !slices.Equal(bank.Custom(), []string{replacement}) {
		t.Fatalf("custom after reload = %q, want %q", bank.Custom(), replacement)
	}

	if bank.IsCompleted(custom) {
		t.Fatal("completion of removed custom sentence was not pruned")
	}
}

func TestBankEnsureCustomFileAndMemoryBank(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "nested")
	bank := NewBank(dir)

	if err := bank.EnsureCustomFile(); err != nil {
		t.Fatalf("EnsureCustomFile() error = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, customFileName))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	if !strings.HasPrefix(string(data), "#") {
		t.Fatalf("created custom file missing comment header: %q", data)
	}

	if err := bank.EnsureCustomFile(); err != nil {
		t.Fatalf("second EnsureCustomFile() error = %v", err)
	}

	memory := NewBank("")
	if err := memory.Load(); err != nil {
		t.Fatalf("memory Load() error = %v", err)
	}

	if _, err := memory.AddCustom("Предложение в памяти."); err != nil {
		t.Fatalf("memory AddCustom() error = %v", err)
	}

	if memory.Progress().Total != memory.BuiltinCount()+1 {
		t.Fatalf("memory bank total = %d, want builtin+1", memory.Progress().Total)
	}
}

func TestNormalize(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"  Привет   мир!  ": "Привет мир!",
		"\tРаз\tдва\n":      "Раз два",
		"   ":               "",
	}

	for input, want := range cases {
		if got := Normalize(input); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}
