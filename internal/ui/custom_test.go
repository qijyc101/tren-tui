package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tren-tui/internal/sentences"
)

func typeText(t *testing.T, m Model, text string) Model {
	t.Helper()

	for _, r := range text {
		m, _ = pressRune(t, m, r)
	}

	return m
}

func typeUntilSentenceCompleted(t *testing.T, m Model) (Model, string) {
	t.Helper()

	before := m.bank.CompletedCopy()

	for i := 0; i < 2000; i++ {
		m, _ = pressRune(t, m, m.run.Expected())

		for sentence := range m.bank.CompletedCopy() {
			if !before[sentence] {
				return m, sentence
			}
		}
	}

	t.Fatal("no sentence completion event within 2000 keystrokes")

	return m, ""
}

func TestSentenceCompletionProgressAcrossRuns(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Dir(f.store.Path())
	m := startRun(t, f.newModel(100, 32))

	m, first := typeUntilSentenceCompleted(t, m)
	if m.bank.Progress().Completed != 1 || !m.bank.IsCompleted(first) {
		t.Fatalf("progress after first sentence = %+v, completed=%v", m.bank.Progress(), m.bank.IsCompleted(first))
	}

	// Progress is persisted immediately, even before the run finishes.
	onDisk := sentences.NewBank(dir)
	if err := onDisk.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if onDisk.Progress().Completed != 1 || !onDisk.IsCompleted(first) {
		t.Fatalf("saved progress = %+v, want first sentence completed", onDisk.Progress())
	}

	// Stop in the middle of the next sentence: it must not be marked done.
	m = typeExpected(t, m, 3)
	m = finishViaPause(t, m)
	if m.bank.Progress().Completed != 1 {
		t.Fatalf("partial sentence changed progress: %+v", m.bank.Progress())
	}

	// Next run skips the completed sentence.
	m, _ = pressKey(t, m, "r")
	m, second := typeUntilSentenceCompleted(t, m)
	if second == first {
		t.Fatalf("completed sentence %q appeared again in the next run", first)
	}

	if m.bank.Progress().Completed != 2 {
		t.Fatalf("progress after second sentence = %+v, want 2 completed", m.bank.Progress())
	}

	m = typeExpected(t, m, 2)
	m = finishViaPause(t, m)
	m, _ = pressKey(t, m, "m")
	requireScreen(t, m, screenHome)

	homeView := plainView(m)
	if !containsAll(homeView, "предложения", "2 / 200") {
		t.Fatalf("home progress line missing on home view:\n%s", homeView)
	}

	// A fresh model loads the progress from progress.json.
	restored := f.newModel(100, 32)
	if restored.bank.Progress().Completed != 2 || !restored.bank.IsCompleted(first) || !restored.bank.IsCompleted(second) {
		t.Fatalf("restored progress = %+v, completed set lacks saved sentences", restored.bank.Progress())
	}

	restoredHome := plainView(restored)
	if !containsAll(restoredHome, "предложения", "2 / 200") {
		t.Fatalf("restored home progress line missing:\n%s", restoredHome)
	}
}

func TestAllSentencesCompletedResetsCounter(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Dir(f.store.Path())

	bank := sentences.NewBank(dir)
	if err := bank.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	all := bank.All()
	for _, sentence := range all[:len(all)-1] {
		if bank.Complete(sentence) {
			t.Fatalf("cycle reset too early after completing %q", sentence)
		}
	}

	if err := bank.SaveProgress(); err != nil {
		t.Fatalf("SaveProgress() error = %v", err)
	}

	m := f.newModel(100, 32)
	if progress := m.bank.Progress(); progress.Completed != len(all)-1 || progress.Total != len(all) {
		t.Fatalf("loaded progress = %+v, want %d/%d", progress, len(all)-1, len(all))
	}

	last := all[len(all)-1]
	lastRunes := []rune(last)

	m = startRun(t, m)
	if got := m.run.Expected(); got != lastRunes[0] {
		t.Fatalf("first expected rune = %q, want start of the only remaining sentence %q", got, last)
	}

	resetSeen := false
	for i := 0; i < 2000; i++ {
		m, _ = pressRune(t, m, m.run.Expected())
		if m.bank.Progress().Completed == 0 {
			resetSeen = true
			break
		}
	}

	if !resetSeen {
		t.Fatal("counter did not reset after the last remaining sentence was completed")
	}

	if len(m.bank.CompletedCopy()) != 0 {
		t.Fatalf("completed set after reset = %v, want empty", m.bank.CompletedCopy())
	}

	onDisk := sentences.NewBank(dir)
	if err := onDisk.Load(); err != nil {
		t.Fatalf("reloaded bank error = %v", err)
	}

	if onDisk.Progress().Completed != 0 {
		t.Fatalf("persisted progress after reset = %+v, want 0 completed", onDisk.Progress())
	}

	m = finishViaPause(t, m)
	m, _ = pressKey(t, m, "m")
	homeView := plainView(m)
	if !containsAll(homeView, "предложения", "0 / 200") {
		t.Fatalf("home progress after reset:\n%s", homeView)
	}

	// A new run starts a fresh full cycle and marks newly completed sentences
	// again from zero.
	m = startRun(t, m)
	m, third := typeUntilSentenceCompleted(t, m)
	if m.bank.Progress().Completed != 1 {
		t.Fatalf("fresh cycle progress = %+v, want 1 completed", m.bank.Progress())
	}

	if third == "" {
		t.Fatal("fresh cycle completed an empty sentence")
	}
}

func TestCustomScreenKeyboardAndMouseFlow(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Dir(f.store.Path())
	m := f.newModel(56, 18)

	m, _ = pressKey(t, m, "d")
	requireScreen(t, m, screenCustom)

	view := assertFrame(t, m, 56, 18)
	if !containsAll(view, "свои предложения", "встроенных 200 · своих 0", "пока нет своих предложений", "новое предложение", "добавить", "enter ↵", "назад", "esc") {
		t.Fatalf("empty custom screen missing content:\n%s", view)
	}

	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenHome)

	// Cyrillic в (physical D) opens the same screen.
	m, _ = pressKey(t, m, "в")
	requireScreen(t, m, screenCustom)

	m = typeText(t, m, "привет")
	if string(m.customInput) != "привет" {
		t.Fatalf("customInput = %q, want привет", string(m.customInput))
	}

	m, _ = pressKey(t, m, "backspace")
	m, _ = pressKey(t, m, "backspace")
	if string(m.customInput) != "прив" {
		t.Fatalf("customInput after backspace = %q, want прив", string(m.customInput))
	}

	for len(m.customInput) > 0 {
		m, _ = pressKey(t, m, "backspace")
	}

	m = typeText(t, m, "  Моё   предложение! ")
	m, _ = pressKey(t, m, "enter")
	requireScreen(t, m, screenCustom)

	if m.customNotice != "добавлено" || m.customNoticeErr {
		t.Fatalf("notice after add = (%q, %v), want success", m.customNotice, m.customNoticeErr)
	}

	if len(m.customInput) != 0 {
		t.Fatalf("input was not cleared after add: %q", string(m.customInput))
	}

	view = assertFrame(t, m, 56, 18)
	if !containsAll(view, "своих 1", "✓ добавлено", "Моё предложение!") {
		t.Fatalf("custom screen after add missing content:\n%s", view)
	}

	if !strings.Contains(view, "· Моё предложение!") {
		t.Fatalf("new custom sentence is not shown as pending:\n%s", view)
	}

	data, err := os.ReadFile(filepath.Join(dir, "sentences.txt"))
	if err != nil {
		t.Fatalf("ReadFile sentences.txt: %v", err)
	}

	if !strings.Contains(string(data), "Моё предложение!\n") {
		t.Fatalf("sentences.txt does not contain added sentence:\n%s", data)
	}

	// Duplicate rejection.
	m = typeText(t, m, "Моё предложение!")
	m, _ = pressKey(t, m, "enter")
	if !m.customNoticeErr || m.customNotice != sentences.ErrDuplicateSentence.Error() {
		t.Fatalf("duplicate notice = (%q, %v), want duplicate error", m.customNotice, m.customNoticeErr)
	}

	if len(m.customInput) == 0 {
		t.Fatal("duplicate submit cleared the input, want it preserved for editing")
	}

	view = assertFrame(t, m, 56, 18)
	if !strings.Contains(view, "× такое предложение уже есть") {
		t.Fatalf("duplicate error missing from view:\n%s", view)
	}

	// Empty rejection.
	for len(m.customInput) > 0 {
		m, _ = pressKey(t, m, "backspace")
	}

	m, _ = pressKey(t, m, "enter")
	if !m.customNoticeErr || m.customNotice != sentences.ErrEmptySentence.Error() {
		t.Fatalf("empty notice = (%q, %v), want empty error", m.customNotice, m.customNoticeErr)
	}

	// Mouse: hover and click "назад".
	zones := viewWithZones(t, m, zoneCustomAdd, zoneCustomBack)
	before := m.View().Content
	m, _ = updateMsg(t, m, moveZone(zones[zoneCustomBack]))
	if m.hoverZone != zoneCustomBack {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneCustomBack)
	}

	if after := m.View().Content; after == before {
		t.Fatal("hovering custom back button did not change rendered output")
	}

	m, cmd := updateMsg(t, m, clickZone(zones[zoneCustomBack]))
	if cmd != nil {
		t.Fatal("custom back click returned non-nil command")
	}

	requireScreen(t, m, screenHome)
	if m.customNotice != "" || len(m.customInput) != 0 {
		t.Fatal("closing custom screen did not clear input or notice")
	}

	// Mouse: open from home via the custom sentences button, then click add.
	zones = viewWithZones(t, m, zoneStart, zoneHomeStats, zoneHomeCustom, zoneQuit)
	before = m.View().Content
	m, _ = updateMsg(t, m, moveZone(zones[zoneHomeCustom]))
	if m.hoverZone != zoneHomeCustom {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneHomeCustom)
	}

	if after := m.View().Content; after == before {
		t.Fatal("hovering custom sentences home button did not change rendered output")
	}

	m, cmd = updateMsg(t, m, clickZone(zones[zoneHomeCustom]))
	if cmd != nil {
		t.Fatal("custom home button click returned non-nil command")
	}

	requireScreen(t, m, screenCustom)

	m = typeText(t, m, "Второе своё предложение.")
	zones = viewWithZones(t, m, zoneCustomAdd, zoneCustomBack)
	m, cmd = updateMsg(t, m, clickZone(zones[zoneCustomAdd]))
	if cmd != nil {
		t.Fatal("add click returned non-nil command")
	}

	if m.customNotice != "добавлено" || len(m.customInput) != 0 {
		t.Fatalf("add click did not submit input: notice=%q input=%q", m.customNotice, string(m.customInput))
	}

	view = assertFrame(t, m, 56, 18)
	if !containsAll(view, "своих 2", "Моё предложение!", "Второе своё предложение.") {
		t.Fatalf("custom screen after second add missing content:\n%s", view)
	}

	// Completed custom sentences are visibly marked with a check mark.
	m.bank.Complete("Моё предложение!")
	view = assertFrame(t, m, 56, 18)
	if !strings.Contains(view, "✓ Моё предложение!") {
		t.Fatalf("completed custom sentence is not marked:\n%s", view)
	}

	// A fresh model loads custom sentences from disk.
	restored := f.newModel(100, 32)
	restored, _ = pressKey(t, restored, "d")
	restoredView := plainView(restored)
	if !containsAll(restoredView, "своих 2", "Моё предложение!", "Второе своё предложение.") {
		t.Fatalf("restored custom screen missing saved sentences:\n%s", restoredView)
	}
}

func TestCustomScreenFramesOverflowAndLongInput(t *testing.T) {
	sizes := [][2]int{
		{56, 18},
		{60, 20},
		{80, 24},
		{100, 32},
		{140, 40},
	}

	for _, size := range sizes {
		width, height := size[0], size[1]

		f := newFixture(t)
		dir := filepath.Dir(f.store.Path())
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}

		var b strings.Builder
		b.WriteString("# мои предложения\n")
		for i := 1; i <= 14; i++ {
			fmt.Fprintf(&b, "Своё предложение номер %d для проверки списка.\n", i)
		}

		b.WriteString(strings.Repeat("Длинное ", 16) + "предложение.\n")

		if err := os.WriteFile(filepath.Join(dir, "sentences.txt"), []byte(b.String()), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		m := f.newModel(width, height)
		m, _ = pressKey(t, m, "d")
		requireScreen(t, m, screenCustom)

		view := assertFrame(t, m, width, height)
		if !containsAll(view, "свои предложения", "встроенных 200 · своих 15", "Своё предложение номер 14 для проверки списка.", "добавить", "назад") {
			t.Fatalf("%dx%d custom screen missing content:\n%s", width, height, view)
		}

		if width == 56 && !strings.Contains(view, "… ещё") {
			t.Fatalf("56x18 custom screen should indicate hidden older sentences:\n%s", view)
		}

		longInput := strings.Repeat("Очень длинное предложение для проверки ввода ", 3)
		m = typeText(t, m, longInput)
		view = assertFrame(t, m, width, height)
		if !strings.Contains(view, "▌") {
			t.Fatalf("%dx%d custom input cursor missing:\n%s", width, height, view)
		}

		m, _ = pressKey(t, m, "enter")
		view = assertFrame(t, m, width, height)
		if !containsAll(view, "✓ добавлено", "своих 16") {
			t.Fatalf("%dx%d custom screen after adding long sentence:\n%s", width, height, view)
		}
	}
}

func TestCustomSentenceJoinsRunAfterExternalEdit(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Dir(f.store.Path())

	bank := sentences.NewBank(dir)
	if err := bank.Load(); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	custom := "Уникальное пользовательское предложение для забега."
	if _, err := bank.AddCustom(custom); err != nil {
		t.Fatalf("AddCustom() error = %v", err)
	}

	all := bank.All()
	for _, sentence := range all {
		if sentence == custom {
			continue
		}

		bank.Complete(sentence)
	}

	if err := bank.SaveProgress(); err != nil {
		t.Fatalf("SaveProgress() error = %v", err)
	}

	m := f.newModel(100, 32)
	if m.bank.Progress().Completed != len(all)-1 {
		t.Fatalf("progress = %+v, want %d/%d", m.bank.Progress(), len(all)-1, len(all))
	}

	// External file edit before the run: one more custom sentence is appended.
	extra := "Внешнее предложение из файла."
	file, err := os.OpenFile(filepath.Join(dir, "sentences.txt"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}

	if _, err := file.WriteString("\n" + extra + "\n"); err != nil {
		t.Fatalf("WriteString: %v", err)
	}

	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	m = startRun(t, m)
	if m.bank.Progress().Total != len(all)+1 {
		t.Fatalf("custom file reload did not add external sentence: total=%d want=%d", m.bank.Progress().Total, len(all)+1)
	}

	// Both remaining uncompleted sentences are custom; typing completes one of
	// them and marks it in the bank.
	m, completed := typeUntilSentenceCompleted(t, m)
	if completed != custom && completed != extra {
		t.Fatalf("completed sentence = %q, want one of the custom sentences", completed)
	}

	if !m.bank.IsCompleted(completed) {
		t.Fatalf("custom sentence %q was not marked completed", completed)
	}
}
