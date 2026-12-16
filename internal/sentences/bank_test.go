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

func TestBankImportFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bank := NewBank(dir)
	if err := bank.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	builtin := bank.All()[0]
	existing := "Существующее своё предложение."
	if _, err := bank.AddCustom(existing); err != nil {
		t.Fatalf("AddCustom() error = %v", err)
	}

	first := "Импортированное предложение!"
	second := "Ещё одно предложение из файла."
	importPath := filepath.Join(dir, "import-source.txt")
	importContent := append([]byte{}, utf8ByteOrderMark...)
	importContent = append(importContent, []byte("# заголовок\r\n\r\n  Импортированное   предложение! \r\n"+
		builtin+"\r\n"+
		first+"\r\n"+
		second+"\r\n")...)

	if err := os.WriteFile(importPath, importContent, 0o644); err != nil {
		t.Fatalf("WriteFile import source: %v", err)
	}

	result, err := bank.ImportFile(`"` + importPath + `"`)
	if err != nil {
		t.Fatalf("ImportFile() error = %v", err)
	}

	if result.Added != 2 || result.Duplicates != 2 {
		t.Fatalf("ImportFile() result = %+v, want added=2 duplicates=2", result)
	}

	wantCustom := []string{existing, first, second}
	if !slices.Equal(bank.Custom(), wantCustom) {
		t.Fatalf("Custom() after import = %q, want %q", bank.Custom(), wantCustom)
	}

	if got := bank.Progress().Total; got != bank.BuiltinCount()+3 {
		t.Fatalf("active pool after import = %d, want builtin+3", got)
	}

	customData, err := os.ReadFile(filepath.Join(dir, customFileName))
	if err != nil {
		t.Fatalf("ReadFile custom: %v", err)
	}

	for _, want := range []string{existing, first, second} {
		if !strings.Contains(string(customData), want+"\n") {
			t.Fatalf("custom file missing %q:\n%s", want, customData)
		}
	}

	reloaded := NewBank(dir)
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reloaded Load() error = %v", err)
	}

	if !slices.Equal(reloaded.Custom(), wantCustom) {
		t.Fatalf("reloaded Custom() = %q, want %q", reloaded.Custom(), wantCustom)
	}

	again, err := bank.ImportFile(importPath)
	if err != nil {
		t.Fatalf("second ImportFile() error = %v", err)
	}

	if again.Added != 0 || again.Duplicates != 4 {
		t.Fatalf("second ImportFile() result = %+v, want added=0 duplicates=4", again)
	}
}

func TestBankImportFileErrorsAreAtomic(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bank := NewBank(dir)
	if err := bank.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if _, err := bank.AddCustom("Уже есть."); err != nil {
		t.Fatalf("AddCustom() error = %v", err)
	}

	beforeCustom := slices.Clone(bank.Custom())
	beforeTotal := bank.Progress().Total

	if _, err := bank.ImportFile("   "); !errors.Is(err, ErrEmptyImportPath) {
		t.Fatalf("ImportFile(empty) error = %v, want ErrEmptyImportPath", err)
	}

	if _, err := bank.ImportFile(filepath.Join(dir, "missing.txt")); err == nil || !strings.Contains(err.Error(), "не найден") {
		t.Fatalf("ImportFile(missing) error = %v, want not found", err)
	}

	invalidUTF8 := filepath.Join(dir, "bad-utf8.txt")
	if err := os.WriteFile(invalidUTF8, []byte{0xff, 0xfe, 0xfd}, 0o644); err != nil {
		t.Fatalf("WriteFile bad utf8: %v", err)
	}

	if _, err := bank.ImportFile(invalidUTF8); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("ImportFile(bad utf8) error = %v, want UTF-8 error", err)
	}

	emptyImport := filepath.Join(dir, "empty-import.txt")
	if err := os.WriteFile(emptyImport, []byte("# только комментарий\n\n   \n"), 0o644); err != nil {
		t.Fatalf("WriteFile empty import: %v", err)
	}

	if _, err := bank.ImportFile(emptyImport); !errors.Is(err, ErrNoSentencesInFile) {
		t.Fatalf("ImportFile(no sentences) error = %v, want ErrNoSentencesInFile", err)
	}

	tooLong := filepath.Join(dir, "too-long.txt")
	longLine := "Длинная строка " + strings.Repeat("а", MaxCustomRunes)
	content := "Хорошее предложение.\n# комментарий\n" + longLine + "\n"
	if err := os.WriteFile(tooLong, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile too long: %v", err)
	}

	if _, err := bank.ImportFile(tooLong); err == nil || !strings.Contains(err.Error(), "строка 3") {
		t.Fatalf("ImportFile(too long) error = %v, want line 3 error", err)
	}

	if !slices.Equal(bank.Custom(), beforeCustom) || bank.Progress().Total != beforeTotal {
		t.Fatalf("failed imports changed bank: custom=%q total=%d", bank.Custom(), bank.Progress().Total)
	}

	memory := NewBank("")
	if err := memory.Load(); err != nil {
		t.Fatalf("memory Load() error = %v", err)
	}

	validImport := filepath.Join(dir, "valid.txt")
	if err := os.WriteFile(validImport, []byte("Предложение для памяти.\n"), 0o644); err != nil {
		t.Fatalf("WriteFile valid: %v", err)
	}

	result, err := memory.ImportFile(validImport)
	if err != nil || result.Added != 1 {
		t.Fatalf("memory ImportFile() = (%+v, %v), want 1 added", result, err)
	}

	if !slices.Contains(memory.Custom(), "Предложение для памяти.") {
		t.Fatalf("memory custom = %q, missing imported sentence", memory.Custom())
	}
}

func TestBankClearCustomAndResetProgress(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bank := NewBank(dir)
	if err := bank.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	custom := "Своё предложение для очистки."
	if _, err := bank.AddCustom(custom); err != nil {
		t.Fatalf("AddCustom() error = %v", err)
	}

	builtin := bank.All()[0]
	bank.Complete(builtin)
	bank.Complete(custom)
	if err := bank.SaveProgress(); err != nil {
		t.Fatalf("SaveProgress() error = %v", err)
	}

	if err := bank.ClearCustom(); err != nil {
		t.Fatalf("ClearCustom() error = %v", err)
	}

	if len(bank.Custom()) != 0 {
		t.Fatalf("Custom() after ClearCustom() = %q, want empty", bank.Custom())
	}

	if bank.Progress().Total != bank.BuiltinCount() {
		t.Fatalf("total after ClearCustom() = %d, want %d", bank.Progress().Total, bank.BuiltinCount())
	}

	if !bank.IsCompleted(builtin) {
		t.Fatal("ClearCustom() dropped completion of a built-in sentence")
	}

	if bank.IsCompleted(custom) {
		t.Fatal("ClearCustom() kept completion of a removed custom sentence")
	}

	afterClear := NewBank(dir)
	if err := afterClear.Load(); err != nil {
		t.Fatalf("Load() after ClearCustom() error = %v", err)
	}

	if afterClear.Progress().Completed != 1 || afterClear.Progress().Total != afterClear.BuiltinCount() || len(afterClear.Custom()) != 0 {
		t.Fatalf("persisted state after ClearCustom() = (progress=%+v custom=%q), want built-in completion only", afterClear.Progress(), afterClear.Custom())
	}

	if afterClear.IsCompleted(custom) {
		t.Fatal("persisted progress still marks removed custom sentence completed")
	}

	fileData, err := os.ReadFile(filepath.Join(dir, customFileName))
	if err != nil {
		t.Fatalf("ReadFile custom after clear: %v", err)
	}

	if string(fileData) != customFileHeader {
		t.Fatalf("sentences.txt after ClearCustom() = %q, want header", fileData)
	}

	if err := bank.ResetProgress(); err != nil {
		t.Fatalf("ResetProgress() error = %v", err)
	}

	if progress := bank.Progress(); progress.Completed != 0 {
		t.Fatalf("progress after ResetProgress() = %+v, want 0 completed", progress)
	}

	reloaded := NewBank(dir)
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reloaded Load() error = %v", err)
	}

	if len(reloaded.Custom()) != 0 || reloaded.Progress().Completed != 0 {
		t.Fatalf("reloaded state after reset = (custom=%q progress=%+v), want clean", reloaded.Custom(), reloaded.Progress())
	}

	memory := NewBank("")
	if err := memory.Load(); err != nil {
		t.Fatalf("memory Load() error = %v", err)
	}

	if _, err := memory.AddCustom("В памяти."); err != nil {
		t.Fatalf("memory AddCustom() error = %v", err)
	}

	memory.Complete("В памяти.")
	if err := memory.ClearCustom(); err != nil {
		t.Fatalf("memory ClearCustom() error = %v", err)
	}

	if err := memory.ResetProgress(); err != nil {
		t.Fatalf("memory ResetProgress() error = %v", err)
	}

	if len(memory.Custom()) != 0 || memory.Progress().Completed != 0 {
		t.Fatalf("memory state after reset = (%q, %+v), want clean", memory.Custom(), memory.Progress())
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
