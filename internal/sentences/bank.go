package sentences

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"tren-tui/internal/corpus"
)

const (
	customFileName   = "sentences.txt"
	progressFileName = "progress.json"
	progressVersion  = 1
	scannerBufSize   = 64 * 1024
	commentPrefix    = "#"

	// MaxCustomRunes limits the length of a custom or imported sentence.
	MaxCustomRunes = 400

	customFileHeader = "# Свои предложения для тренажёра «трен».\n" +
		"# Одна строка — одно предложение. Строки, начинающиеся с #, игнорируются.\n"
)

var (
	ErrEmptySentence     = errors.New("предложение пустое")
	ErrSentenceTooLong   = errors.New("предложение слишком длинное")
	ErrDuplicateSentence = errors.New("такое предложение уже есть")
	ErrEmptyImportPath   = errors.New("укажи путь к файлу")
	ErrNoSentencesInFile = errors.New("в файле нет предложений")
	utf8ByteOrderMark    = []byte{0xEF, 0xBB, 0xBF}
)

// Progress is the number of completed sentences in the current corpus cycle.
type Progress struct {
	Completed int
	Total     int
}

// ImportResult describes a completed import operation.
type ImportResult struct {
	Added      int
	Duplicates int
}

type progressFile struct {
	Version   int      `json:"version"`
	Completed []string `json:"completed"`
}

// Bank owns the active sentence pool: built-in sentences, user sentences from
// sentences.txt and the set of sentences already completed in the current
// cycle.
type Bank struct {
	dir          string
	customPath   string
	progressPath string

	builtin   []string
	custom    []string
	sentences []string
	completed map[string]bool
}

// NewBank creates a sentence bank rooted at dir. An empty dir creates an
// in-memory bank without file persistence.
func NewBank(dir string) *Bank {
	bank := &Bank{
		dir:       dir,
		builtin:   corpus.Sentences(),
		completed: make(map[string]bool),
	}

	if dir != "" {
		bank.customPath = filepath.Join(dir, customFileName)
		bank.progressPath = filepath.Join(dir, progressFileName)
	}

	bank.rebuild()

	return bank
}

// Load reads custom sentences and completion progress. Missing files are not
// an error. Valid parts are applied even when the other file is corrupted; the
// first encountered error is returned.
func (b *Bank) Load() error {
	customErr := b.loadCustom()
	progressErr := b.loadProgress()
	b.rebuild()
	b.normalize()

	if customErr != nil {
		return customErr
	}

	return progressErr
}

// ReloadCustom re-reads sentences.txt so external edits apply without
// restarting the application.
func (b *Bank) ReloadCustom() error {
	err := b.loadCustom()
	b.rebuild()
	b.normalize()

	return err
}

// EnsureCustomFile creates sentences.txt with a short comment header if it does
// not exist yet.
func (b *Bank) EnsureCustomFile() error {
	if b.customPath == "" {
		return nil
	}

	_, err := os.Stat(b.customPath)
	if err == nil {
		return nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("sentences: stat %s: %w", b.customPath, err)
	}

	if err := os.MkdirAll(b.dir, 0o755); err != nil {
		return fmt.Errorf("sentences: create dir %s: %w", b.dir, err)
	}

	if err := os.WriteFile(b.customPath, []byte(customFileHeader), 0o644); err != nil {
		return fmt.Errorf("sentences: create %s: %w", b.customPath, err)
	}

	return nil
}

// All returns a copy of the active sentence pool: built-ins followed by unique
// custom sentences.
func (b *Bank) All() []string {
	out := make([]string, len(b.sentences))
	copy(out, b.sentences)

	return out
}

// Custom returns a copy of the unique custom sentences.
func (b *Bank) Custom() []string {
	out := make([]string, len(b.custom))
	copy(out, b.custom)

	return out
}

// BuiltinCount returns the number of built-in sentences.
func (b *Bank) BuiltinCount() int {
	return len(b.builtin)
}

// Progress reports how many active sentences are completed in the current
// cycle.
func (b *Bank) Progress() Progress {
	return Progress{Completed: b.completedCount(), Total: len(b.sentences)}
}

// CompletedCopy returns a copy of the completed sentence set.
func (b *Bank) CompletedCopy() map[string]bool {
	out := make(map[string]bool, len(b.completed))
	for sentence, done := range b.completed {
		if done {
			out[sentence] = true
		}
	}

	return out
}

// IsCompleted reports whether sentence is marked as fully typed.
func (b *Bank) IsCompleted(sentence string) bool {
	return b.completed[sentence]
}

// Complete marks a sentence as fully typed. When every active sentence is
// completed, the counter resets and Complete reports true.
func (b *Bank) Complete(sentence string) bool {
	active := false
	for _, candidate := range b.sentences {
		if candidate == sentence {
			active = true
			break
		}
	}

	if !active {
		return false
	}

	b.completed[sentence] = true
	if b.completedCount() >= len(b.sentences) {
		b.completed = make(map[string]bool)
		return true
	}

	return false
}

// AddCustom validates, persists and adds a user sentence to the active pool.
// It returns the normalized sentence text.
func (b *Bank) AddCustom(raw string) (string, error) {
	sentence := Normalize(raw)
	if sentence == "" {
		return "", ErrEmptySentence
	}

	if !utf8.ValidString(sentence) {
		return "", ErrEmptySentence
	}

	if utf8.RuneCountInString(sentence) > MaxCustomRunes {
		return "", ErrSentenceTooLong
	}

	if b.contains(sentence) {
		return "", ErrDuplicateSentence
	}

	if err := b.appendCustomFile(sentence); err != nil {
		return "", err
	}

	b.custom = append(b.custom, sentence)
	b.rebuild()

	return sentence, nil
}

// ImportFile reads a UTF-8 text file with one sentence per line and appends
// every new unique sentence to the custom sentence file. Blank lines and lines
// starting with "#" are ignored; internal whitespace is collapsed. A line
// longer than MaxCustomRunes rejects the whole file before anything is added;
// duplicates (built-in, existing custom or repeated inside the file) are
// skipped and counted.
func (b *Bank) ImportFile(rawPath string) (ImportResult, error) {
	path := resolveImportPath(rawPath)
	if path == "" {
		return ImportResult{}, ErrEmptyImportPath
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return ImportResult{}, errors.New("файл не найден")
		}

		return ImportResult{}, fmt.Errorf("не удалось прочитать файл: %w", err)
	}

	if !utf8.Valid(data) {
		return ImportResult{}, errors.New("файл должен быть в кодировке UTF-8")
	}

	data = bytes.TrimPrefix(data, utf8ByteOrderMark)

	parsed, err := parseImportSentences(data)
	if err != nil {
		return ImportResult{}, err
	}

	seen := make(map[string]bool, len(b.sentences)+len(parsed))
	for _, sentence := range b.sentences {
		seen[sentence] = true
	}

	added := make([]string, 0, len(parsed))
	result := ImportResult{}

	for _, sentence := range parsed {
		if seen[sentence] {
			result.Duplicates++
			continue
		}

		seen[sentence] = true
		added = append(added, sentence)
	}

	if len(added) > 0 {
		if err := b.appendCustomBatch(added); err != nil {
			return ImportResult{}, err
		}

		b.custom = append(b.custom, added...)
		b.rebuild()
	}

	result.Added = len(added)

	return result, nil
}

// ClearCustom removes every user-added sentence and resets sentences.txt to
// the comment header. Built-in sentences and completion progress of built-ins
// stay untouched; progress marks of removed sentences are dropped and saved.
func (b *Bank) ClearCustom() error {
	if b.customPath != "" {
		if err := os.MkdirAll(b.dir, 0o755); err != nil {
			return fmt.Errorf("sentences: create dir %s: %w", b.dir, err)
		}

		if err := writeAtomicFile(b.customPath, []byte(customFileHeader)); err != nil {
			return err
		}
	}

	b.custom = nil
	b.rebuild()
	b.normalize()

	return b.SaveProgress()
}

// ResetProgress clears all completion marks and persists the empty progress.
func (b *Bank) ResetProgress() error {
	b.completed = make(map[string]bool)

	return b.SaveProgress()
}

// SaveProgress atomically writes the completed sentence set.
func (b *Bank) SaveProgress() error {
	if b.progressPath == "" {
		return nil
	}

	completed := make([]string, 0, len(b.completed))
	for sentence, done := range b.completed {
		if done {
			completed = append(completed, sentence)
		}
	}

	sort.Strings(completed)

	payload, err := json.MarshalIndent(progressFile{Version: progressVersion, Completed: completed}, "", "  ")
	if err != nil {
		return fmt.Errorf("sentences: encode progress: %w", err)
	}

	payload = append(payload, '\n')

	if err := writeAtomicFile(b.progressPath, payload); err != nil {
		return err
	}

	return nil
}

// CustomPath returns the path of sentences.txt, or an empty string for an
// in-memory bank.
func (b *Bank) CustomPath() string {
	return b.customPath
}

// ProgressPath returns the path of progress.json, or an empty string for an
// in-memory bank.
func (b *Bank) ProgressPath() string {
	return b.progressPath
}

// Normalize trims a custom sentence line and collapses internal whitespace.
func Normalize(raw string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
}

func (b *Bank) loadCustom() error {
	if b.customPath == "" {
		b.custom = nil
		return nil
	}

	data, err := os.ReadFile(b.customPath)
	if errors.Is(err, fs.ErrNotExist) {
		b.custom = nil
		return nil
	}

	if err != nil {
		return fmt.Errorf("sentences: read %s: %w", b.customPath, err)
	}

	parsed := parseCustomLines(bytes.TrimPrefix(data, utf8ByteOrderMark))
	seen := make(map[string]bool, len(b.builtin)+len(parsed))
	for _, sentence := range b.builtin {
		seen[sentence] = true
	}

	unique := make([]string, 0, len(parsed))
	for _, sentence := range parsed {
		if seen[sentence] {
			continue
		}

		seen[sentence] = true
		unique = append(unique, sentence)
	}

	b.custom = unique

	return nil
}

func parseCustomLines(data []byte) []string {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, scannerBufSize), scannerBufSize)

	lines := make([]string, 0)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, commentPrefix) {
			continue
		}

		if !utf8.ValidString(line) {
			continue
		}

		normalized := Normalize(line)
		if normalized == "" {
			continue
		}

		lines = append(lines, normalized)
	}

	return lines
}

func (b *Bank) loadProgress() error {
	b.completed = make(map[string]bool)
	if b.progressPath == "" {
		return nil
	}

	data, err := os.ReadFile(b.progressPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("sentences: read %s: %w", b.progressPath, err)
	}

	var payload progressFile
	if err := json.Unmarshal(data, &payload); err != nil {
		return fmt.Errorf("sentences: decode %s: %w", b.progressPath, err)
	}

	if payload.Version != progressVersion {
		return fmt.Errorf("sentences: unsupported progress version %d", payload.Version)
	}

	for _, sentence := range payload.Completed {
		if sentence != "" {
			b.completed[sentence] = true
		}
	}

	return nil
}

func parseImportSentences(data []byte) ([]string, error) {
	lines := strings.Split(string(data), "\n")
	parsed := make([]string, 0, len(lines))

	for i, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, commentPrefix) {
			continue
		}

		normalized := Normalize(line)
		if normalized == "" {
			continue
		}

		if utf8.RuneCountInString(normalized) > MaxCustomRunes {
			return nil, fmt.Errorf("строка %d: длиннее %d знаков", i+1, MaxCustomRunes)
		}

		parsed = append(parsed, normalized)
	}

	if len(parsed) == 0 {
		return nil, ErrNoSentencesInFile
	}

	return parsed, nil
}

func resolveImportPath(raw string) string {
	path := strings.TrimSpace(raw)
	path = strings.Trim(path, "\"'")
	path = os.ExpandEnv(path)

	return strings.TrimSpace(path)
}

func (b *Bank) appendCustomBatch(lines []string) error {
	if b.customPath == "" {
		return nil
	}

	if err := os.MkdirAll(b.dir, 0o755); err != nil {
		return fmt.Errorf("sentences: create dir %s: %w", b.dir, err)
	}

	existing, err := os.ReadFile(b.customPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("sentences: read %s: %w", b.customPath, err)
	}

	var buf bytes.Buffer
	buf.Write(existing)
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		buf.WriteByte('\n')
	}

	for _, sentence := range lines {
		buf.WriteString(sentence)
		buf.WriteByte('\n')
	}

	if err := writeAtomicFile(b.customPath, buf.Bytes()); err != nil {
		return err
	}

	return nil
}

func (b *Bank) appendCustomFile(sentence string) error {
	if b.customPath == "" {
		return nil
	}

	if err := os.MkdirAll(b.dir, 0o755); err != nil {
		return fmt.Errorf("sentences: create dir %s: %w", b.dir, err)
	}

	prefix := ""
	existing, err := os.ReadFile(b.customPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("sentences: read %s: %w", b.customPath, err)
	}

	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		prefix = "\n"
	}

	file, err := os.OpenFile(b.customPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("sentences: open %s: %w", b.customPath, err)
	}

	if _, err := file.WriteString(prefix + sentence + "\n"); err != nil {
		_ = file.Close()
		return fmt.Errorf("sentences: write %s: %w", b.customPath, err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("sentences: close %s: %w", b.customPath, err)
	}

	return nil
}

func (b *Bank) rebuild() {
	seen := make(map[string]bool, len(b.builtin)+len(b.custom))
	all := make([]string, 0, len(b.builtin)+len(b.custom))

	for _, sentence := range b.builtin {
		if seen[sentence] {
			continue
		}

		seen[sentence] = true
		all = append(all, sentence)
	}

	uniqueCustom := make([]string, 0, len(b.custom))
	for _, sentence := range b.custom {
		if seen[sentence] {
			continue
		}

		seen[sentence] = true
		uniqueCustom = append(uniqueCustom, sentence)
		all = append(all, sentence)
	}

	b.custom = uniqueCustom
	b.sentences = all
}

func (b *Bank) normalize() {
	active := make(map[string]bool, len(b.sentences))
	for _, sentence := range b.sentences {
		active[sentence] = true
	}

	for sentence := range b.completed {
		if !active[sentence] {
			delete(b.completed, sentence)
		}
	}

	if len(b.sentences) > 0 && b.completedCount() >= len(b.sentences) {
		b.completed = make(map[string]bool)
	}
}

func (b *Bank) completedCount() int {
	count := 0
	for _, sentence := range b.sentences {
		if b.completed[sentence] {
			count++
		}
	}

	return count
}

func (b *Bank) contains(sentence string) bool {
	for _, candidate := range b.sentences {
		if candidate == sentence {
			return true
		}
	}

	return false
}

func writeAtomicFile(path string, payload []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("sentences: create dir %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".tren-*.tmp")
	if err != nil {
		return fmt.Errorf("sentences: create temp file: %w", err)
	}

	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		cleanup()

		return fmt.Errorf("sentences: write temp file: %w", err)
	}

	if err := tmp.Close(); err != nil {
		cleanup()

		return fmt.Errorf("sentences: close temp file: %w", err)
	}

	if err := os.Rename(tmpName, path); err != nil {
		cleanup()

		return fmt.Errorf("sentences: replace %s: %w", path, err)
	}

	return nil
}
