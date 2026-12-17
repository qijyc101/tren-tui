package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tren-tui/internal/records"
	"tren-tui/internal/sentences"
)

func seedResetFixture(t *testing.T, f *fixture) (string, string) {
	t.Helper()

	dir := filepath.Dir(f.store.Path())
	bank := sentences.NewBank(dir)
	if err := bank.Load(); err != nil {
		t.Fatalf("bank Load() error = %v", err)
	}

	firstCustom := "Моё пользовательское предложение для сброса."
	secondCustom := "Второе своё предложение для сброса."
	if _, err := bank.AddCustom(firstCustom); err != nil {
		t.Fatalf("AddCustom(first) error = %v", err)
	}

	if _, err := bank.AddCustom(secondCustom); err != nil {
		t.Fatalf("AddCustom(second) error = %v", err)
	}

	bank.Complete(bank.All()[0])
	bank.Complete(firstCustom)
	if err := bank.SaveProgress(); err != nil {
		t.Fatalf("SaveProgress() error = %v", err)
	}

	best := records.Best{CPM: 180, Chars: 400, Errors: 10, Accuracy: 97.5, At: f.clock.Now()}
	runs := []records.Run{
		{CPM: 150, Chars: 200, Errors: 8, Accuracy: 96.15, At: f.clock.Now(), ErrorHeat: map[string]int{"к": 2}},
		{CPM: 180, Chars: 400, Errors: 10, Accuracy: 97.5, At: f.clock.Now(), ErrorHeat: map[string]int{"к": 1, "о": 2}},
	}

	if err := f.store.SaveSnapshot(records.Snapshot{Best: best, HasBest: true, Runs: runs}); err != nil {
		t.Fatalf("SaveSnapshot() error = %v", err)
	}

	return firstCustom, secondCustom
}

func TestHomeProgressAnchoredBottomRight(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(56, 18)

	view := assertFrame(t, m, 56, 18)
	lines := strings.Split(view, "\n")

	progressLine := lines[18-2]
	if !strings.Contains(progressLine, "предложения  0 / 200") {
		t.Fatalf("bottom-right home row = %q, want sentence progress", progressLine)
	}

	trimmed := strings.TrimRight(progressLine, " ")
	if got := lipgloss.Width(trimmed); got != 56-sideMargin {
		t.Fatalf("progress right edge = column %d, want %d (right margin %d): %q", got, 56-sideMargin, sideMargin, progressLine)
	}

	if !strings.HasSuffix(trimmed, "предложения  0 / 200") {
		t.Fatalf("progress is not at the right end of the bottom row: %q", progressLine)
	}

	if strings.Contains(progressLine, "сбросить статистику") {
		t.Fatalf("both reset buttons should not crowd the progress row: %q", progressLine)
	}

	if strings.Count(view, "0 / 200") != 1 {
		t.Fatalf("progress appears %d times, want once in the bottom-right corner:\n%s", strings.Count(view, "0 / 200"), view)
	}

	if !containsAll(view, "сбросить статистику", "удалить свои", "q/ctrl+c выход", "выход") {
		t.Fatalf("home view missing separate reset buttons or exit hint:\n%s", view)
	}

	if strings.Contains(view, "q выйти") || strings.Contains(view, "q выход") {
		t.Fatalf("home view still shows an old single-key q exit hint:\n%s", view)
	}

	if strings.Count(view, "q/ctrl+c") < 2 {
		t.Fatalf("home view should show q/ctrl+c on the exit button and in hints:\n%s", view)
	}

	// Reset buttons sit in the bottom-left corner; progress stays bottom-right.
	resetStatsRow := lines[18-3]
	if !strings.HasPrefix(strings.TrimLeft(resetStatsRow, " "), "сбросить статистику") {
		t.Fatalf("statistics reset button is not in the bottom-left corner: %q", resetStatsRow)
	}

	resetCustomRow := lines[18-2]
	if !strings.HasPrefix(strings.TrimLeft(resetCustomRow, " "), "удалить свои") {
		t.Fatalf("custom reset button is not in the bottom-left corner: %q", resetCustomRow)
	}
}

func TestResetStatisticsKeyboardAndPersistence(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Dir(f.store.Path())
	firstCustom, secondCustom := seedResetFixture(t, f)

	m := f.newModel(56, 18)
	homeView := assertFrame(t, m, 56, 18)
	if !containsAll(homeView, "предложения  2 / 202", "180 зн/мин", "сбросить статистику", "удалить свои") {
		t.Fatalf("seeded home view missing progress, record or reset buttons:\n%s", homeView)
	}

	m, _ = pressKey(t, m, "r")
	requireScreen(t, m, screenResetConfirm)
	if m.resetTarget != resetStatistics {
		t.Fatalf("resetTarget = %v, want statistics", m.resetTarget)
	}

	dialog := assertFrame(t, m, 56, 18)
	if !containsAll(dialog,
		"● сбросить статистику?",
		"личный рекорд, история забегов",
		"и прогресс предложений",
		"будут удалены без возможности вернуть",
		"сбросить",
		"y",
		"отмена",
		"esc",
		"трен",
	) {
		t.Fatalf("statistics reset dialog missing content:\n%s", dialog)
	}

	if strings.Contains(dialog, "удалить свои предложения?") {
		t.Fatalf("statistics reset dialog shows custom-sentences title:\n%s", dialog)
	}

	// Enter alone does not confirm the destructive action.
	m, _ = pressKey(t, m, "enter")
	requireScreen(t, m, screenResetConfirm)

	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenHome)

	// Esc cancelled: every file and in-memory value stays intact.
	if bank := f.newModel(56, 18).bank; bank.Progress().Completed != 2 || len(bank.Custom()) != 2 {
		t.Fatalf("cancel changed sentence state: progress=%+v custom=%q", bank.Progress(), bank.Custom())
	}

	snapshot, err := f.store.LoadSnapshot()
	if err != nil || !snapshot.HasBest || len(snapshot.Runs) != 2 {
		t.Fatalf("cancel changed records: snapshot=%+v err=%v", snapshot, err)
	}

	// Cyrillic к (physical R) opens the dialog and Cyrillic н (physical Y)
	// confirms the reset.
	m, _ = pressKey(t, m, "к")
	requireScreen(t, m, screenResetConfirm)
	m, cmd := pressKey(t, m, "н")
	if cmd == nil {
		t.Fatal("statistics reset confirmation returned nil toast timer command")
	}

	requireScreen(t, m, screenHome)
	if !m.toast.active || m.toast.kind != toastSuccess || m.toast.message != resetStatisticsToast {
		t.Fatalf("toast after statistics reset = %+v, want success %q", m.toast, resetStatisticsToast)
	}

	if m.hasBest || len(m.history) != 0 || m.bank.Progress().Completed != 0 {
		t.Fatalf("statistics reset state: hasBest=%v history=%d progress=%+v", m.hasBest, len(m.history), m.bank.Progress())
	}

	if len(m.bank.Custom()) != 2 {
		t.Fatalf("statistics reset removed custom sentences: %q", m.bank.Custom())
	}

	if progress := m.bank.Progress(); progress.Total != m.bank.BuiltinCount()+2 {
		t.Fatalf("total after statistics reset = %+v, want builtins plus custom", progress)
	}

	// records.json was deleted, sentences.txt and its custom sentences remain.
	if _, err := os.Stat(f.store.Path()); !os.IsNotExist(err) {
		t.Fatalf("records file still exists after statistics reset: stat err = %v", err)
	}

	customData, err := os.ReadFile(filepath.Join(dir, "sentences.txt"))
	if err != nil {
		t.Fatalf("ReadFile sentences.txt: %v", err)
	}

	if !strings.Contains(string(customData), firstCustom) || !strings.Contains(string(customData), secondCustom) {
		t.Fatalf("statistics reset removed custom sentences from sentences.txt:\n%s", customData)
	}

	// Persisted progress is empty while custom sentences stay in the pool.
	onDisk := sentences.NewBank(dir)
	if err := onDisk.Load(); err != nil {
		t.Fatalf("reloaded bank Load() error = %v", err)
	}

	if onDisk.Progress().Completed != 0 || onDisk.Progress().Total != onDisk.BuiltinCount()+2 || len(onDisk.Custom()) != 2 {
		t.Fatalf("reloaded bank after statistics reset = (progress=%+v custom=%q)", onDisk.Progress(), onDisk.Custom())
	}

	resetHome := assertFrame(t, m, 56, 18)
	if !containsAll(resetHome, "предложения  0 / 202", "пока пусто - начни первый забег") {
		t.Fatalf("home view after statistics reset missing clean state:\n%s", resetHome)
	}

	for _, stale := range []string{"180 зн/мин"} {
		if strings.Contains(resetHome, stale) {
			t.Fatalf("home view after statistics reset still shows %q:\n%s", stale, resetHome)
		}
	}

	// A fresh model sees empty statistics but keeps the custom sentence pool.
	restored := f.newModel(56, 18)
	if restored.hasBest || len(restored.history) != 0 || restored.bank.Progress().Completed != 0 || len(restored.bank.Custom()) != 2 {
		t.Fatalf("restored model after statistics reset: hasBest=%v history=%d progress=%+v custom=%q",
			restored.hasBest, len(restored.history), restored.bank.Progress(), restored.bank.Custom())
	}
}

func TestResetCustomSentencesKeyboardAndPersistence(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Dir(f.store.Path())
	firstCustom, secondCustom := seedResetFixture(t, f)
	builtin := f.newModel(56, 18).bank.All()[0]

	m := f.newModel(56, 18)
	m, _ = pressKey(t, m, "u")
	requireScreen(t, m, screenResetConfirm)
	if m.resetTarget != resetCustomSentences {
		t.Fatalf("resetTarget = %v, want custom sentences", m.resetTarget)
	}

	dialog := assertFrame(t, m, 56, 18)
	if !containsAll(dialog,
		"● удалить свои предложения?",
		"все добавленные и импортированные",
		"предложения будут удалены",
		"без возможности вернуть",
		"удалить",
		"y",
		"отмена",
		"esc",
		"трен",
	) {
		t.Fatalf("custom sentences reset dialog missing content:\n%s", dialog)
	}

	if strings.Contains(dialog, "сбросить статистику?") {
		t.Fatalf("custom sentences dialog shows statistics title:\n%s", dialog)
	}

	// Enter alone does not confirm; Esc cancels without touching anything.
	m, _ = pressKey(t, m, "enter")
	requireScreen(t, m, screenResetConfirm)
	m, _ = pressKey(t, m, "esc")
	requireScreen(t, m, screenHome)

	if len(m.bank.Custom()) != 2 || m.bank.Progress().Completed != 2 || !m.hasBest {
		t.Fatalf("cancel changed data: custom=%q progress=%+v hasBest=%v", m.bank.Custom(), m.bank.Progress(), m.hasBest)
	}

	// Cyrillic г (physical U) opens the dialog and Cyrillic н confirms.
	m, _ = pressKey(t, m, "г")
	requireScreen(t, m, screenResetConfirm)
	m, cmd := pressKey(t, m, "н")
	if cmd == nil {
		t.Fatal("custom reset confirmation returned nil toast timer command")
	}

	requireScreen(t, m, screenHome)
	if !m.toast.active || m.toast.kind != toastSuccess || m.toast.message != resetCustomToast {
		t.Fatalf("toast after custom reset = %+v, want success %q", m.toast, resetCustomToast)
	}

	if len(m.bank.Custom()) != 0 {
		t.Fatalf("custom sentences after reset = %q, want empty", m.bank.Custom())
	}

	if !m.bank.IsCompleted(builtin) {
		t.Fatal("deleting custom sentences dropped completion of a built-in sentence")
	}

	if m.bank.IsCompleted(firstCustom) {
		t.Fatal("deleted custom sentence is still marked completed")
	}

	if progress := m.bank.Progress(); progress.Completed != 1 || progress.Total != m.bank.BuiltinCount() {
		t.Fatalf("progress after custom reset = %+v, want 1 built-in completed out of %d", progress, m.bank.BuiltinCount())
	}

	if !m.hasBest || m.best.CPM != 180 || len(m.history) != 2 {
		t.Fatalf("custom reset changed statistics: hasBest=%v best=%+v history=%d", m.hasBest, m.best, len(m.history))
	}

	// sentences.txt is back to the comment header, with no user phrases.
	customData, err := os.ReadFile(filepath.Join(dir, "sentences.txt"))
	if err != nil {
		t.Fatalf("ReadFile sentences.txt: %v", err)
	}

	if strings.Contains(string(customData), firstCustom) || strings.Contains(string(customData), secondCustom) {
		t.Fatalf("sentences.txt still contains custom sentences:\n%s", customData)
	}

	if !strings.HasPrefix(string(customData), "#") {
		t.Fatalf("sentences.txt was not reset to header:\n%s", customData)
	}

	// Statistics and built-in progress survive in their files; custom completion
	// marks were dropped from progress.json.
	snapshot, err := f.store.LoadSnapshot()
	if err != nil || !snapshot.HasBest || snapshot.Best.CPM != 180 || len(snapshot.Runs) != 2 {
		t.Fatalf("records after custom reset = (%+v, %v), want intact statistics", snapshot, err)
	}

	onDisk := sentences.NewBank(dir)
	if err := onDisk.Load(); err != nil {
		t.Fatalf("reloaded bank Load() error = %v", err)
	}

	if onDisk.Progress().Completed != 1 || onDisk.Progress().Total != onDisk.BuiltinCount() || len(onDisk.Custom()) != 0 {
		t.Fatalf("reloaded bank after custom reset = (progress=%+v custom=%q)", onDisk.Progress(), onDisk.Custom())
	}

	resetHome := assertFrame(t, m, 56, 18)
	if !containsAll(resetHome, "предложения  1 / 200", "180 зн/мин") {
		t.Fatalf("home view after custom reset missing kept state:\n%s", resetHome)
	}

	// A fresh model still has statistics and built-in progress, no custom text.
	restored := f.newModel(56, 18)
	if !restored.hasBest || restored.best.CPM != 180 || len(restored.history) != 2 ||
		restored.bank.Progress().Completed != 1 || len(restored.bank.Custom()) != 0 {
		t.Fatalf("restored model after custom reset: hasBest=%v best=%+v history=%d progress=%+v custom=%q",
			restored.hasBest, restored.best, len(restored.history), restored.bank.Progress(), restored.bank.Custom())
	}
}

func TestResetConfirmationMouseFlow(t *testing.T) {
	f := newFixture(t)
	seedResetFixture(t, f)

	m := f.newModel(80, 24)
	before := m.View().Content
	zones := viewWithZones(t, m, zoneStart, zoneHomeStats, zoneHomeCustom, zoneHomeResetStats, zoneHomeResetCustom, zoneQuit)

	m, _ = updateMsg(t, m, moveZone(zones[zoneHomeResetStats]))
	if m.hoverZone != zoneHomeResetStats {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneHomeResetStats)
	}

	if after := m.View().Content; after == before {
		t.Fatal("hovering statistics reset button did not change rendered output")
	}

	m, cmd := updateMsg(t, m, clickZone(zones[zoneHomeResetStats]))
	if cmd != nil {
		t.Fatal("statistics reset click returned non-nil command")
	}

	requireScreen(t, m, screenResetConfirm)
	if m.resetTarget != resetStatistics {
		t.Fatalf("resetTarget = %v, want statistics", m.resetTarget)
	}

	// Right click on confirm must be ignored.
	zones = viewWithZones(t, m, zoneResetConfirm, zoneResetCancel)
	rightClick := clickZone(zones[zoneResetConfirm])
	rightClick.Button = tea.MouseRight
	m, _ = updateMsg(t, m, rightClick)
	requireScreen(t, m, screenResetConfirm)
	if len(m.bank.Custom()) != 2 || !m.hasBest || m.bank.Progress().Completed != 2 {
		t.Fatal("right click on confirm reset data")
	}

	// Hover cancel and click it: dialog closes without deleting data.
	before = m.View().Content
	zones = viewWithZones(t, m, zoneResetConfirm, zoneResetCancel)
	m, _ = updateMsg(t, m, moveZone(zones[zoneResetCancel]))
	if m.hoverZone != zoneResetCancel {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneResetCancel)
	}

	if after := m.View().Content; after == before {
		t.Fatal("hovering cancel button did not change rendered output")
	}

	m, cmd = updateMsg(t, m, clickZone(zones[zoneResetCancel]))
	if cmd != nil {
		t.Fatal("cancel click returned non-nil command")
	}

	requireScreen(t, m, screenHome)
	if len(m.bank.Custom()) != 2 || m.bank.Progress().Completed != 2 || !m.hasBest {
		t.Fatal("cancel click changed data")
	}

	// Open custom sentences reset via mouse and confirm it: only custom text goes.
	zones = viewWithZones(t, m, zoneHomeResetStats, zoneHomeResetCustom)
	m, _ = updateMsg(t, m, clickZone(zones[zoneHomeResetCustom]))
	requireScreen(t, m, screenResetConfirm)
	if m.resetTarget != resetCustomSentences {
		t.Fatalf("resetTarget after custom click = %v, want custom sentences", m.resetTarget)
	}

	before = m.View().Content
	zones = viewWithZones(t, m, zoneResetConfirm, zoneResetCancel)
	m, _ = updateMsg(t, m, moveZone(zones[zoneResetConfirm]))
	if m.hoverZone != zoneResetConfirm {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneResetConfirm)
	}

	if after := m.View().Content; after == before {
		t.Fatal("hovering custom confirm button did not change rendered output")
	}

	m, cmd = updateMsg(t, m, clickZone(zones[zoneResetConfirm]))
	if cmd == nil {
		t.Fatal("custom confirm click returned nil toast timer command")
	}

	requireScreen(t, m, screenHome)
	if !m.toast.active || m.toast.kind != toastSuccess || m.toast.message != resetCustomToast {
		t.Fatalf("toast after custom reset = %+v, want success %q", m.toast, resetCustomToast)
	}

	if len(m.bank.Custom()) != 0 || !m.hasBest || len(m.history) != 2 || m.bank.Progress().Completed != 1 {
		t.Fatalf("custom confirm click state: custom=%q hasBest=%v history=%d progress=%+v",
			m.bank.Custom(), m.hasBest, len(m.history), m.bank.Progress())
	}

	// Open statistics reset via mouse and confirm it: statistics go, custom stays gone.
	zones = viewWithZones(t, m, zoneHomeResetStats, zoneHomeResetCustom)
	m, _ = updateMsg(t, m, clickZone(zones[zoneHomeResetStats]))
	requireScreen(t, m, screenResetConfirm)

	zones = viewWithZones(t, m, zoneResetConfirm, zoneResetCancel)
	m, cmd = updateMsg(t, m, clickZone(zones[zoneResetConfirm]))
	if cmd == nil {
		t.Fatal("statistics confirm click returned nil toast timer command")
	}

	requireScreen(t, m, screenHome)
	if !m.toast.active || m.toast.kind != toastSuccess || m.toast.message != resetStatisticsToast {
		t.Fatalf("toast after statistics reset = %+v, want success %q", m.toast, resetStatisticsToast)
	}

	if m.hasBest || len(m.history) != 0 || m.bank.Progress().Completed != 0 || len(m.bank.Custom()) != 0 {
		t.Fatalf("statistics confirm click state: hasBest=%v history=%d progress=%+v custom=%q",
			m.hasBest, len(m.history), m.bank.Progress(), m.bank.Custom())
	}

	view := assertFrame(t, m, 80, 24)
	if !containsAll(view, "предложения  0 / 200", "пока пусто - начни первый забег") {
		t.Fatalf("home view after mouse resets:\n%s", view)
	}
}

func TestResetConfirmDialogFrames(t *testing.T) {
	sizes := [][2]int{
		{56, 18},
		{60, 20},
		{68, 22},
		{80, 24},
		{100, 32},
		{140, 40},
	}

	for _, size := range sizes {
		f := newFixture(t)
		m := f.newModel(size[0], size[1])

		m, _ = pressKey(t, m, "r")
		requireScreen(t, m, screenResetConfirm)

		view := assertFrame(t, m, size[0], size[1])
		if !containsAll(view,
			"● сбросить статистику?",
			"личный рекорд, история забегов",
			"и прогресс предложений",
			"будут удалены без возможности вернуть",
			"сбросить",
			"отмена",
		) {
			t.Fatalf("%dx%d statistics reset dialog missing content:\n%s", size[0], size[1], view)
		}

		m, _ = pressKey(t, m, "esc")
		requireScreen(t, m, screenHome)

		m, _ = pressKey(t, m, "u")
		requireScreen(t, m, screenResetConfirm)

		view = assertFrame(t, m, size[0], size[1])
		if !containsAll(view,
			"● удалить свои предложения?",
			"все добавленные и импортированные",
			"предложения будут удалены",
			"без возможности вернуть",
			"удалить",
			"отмена",
		) {
			t.Fatalf("%dx%d custom reset dialog missing content:\n%s", size[0], size[1], view)
		}
	}
}

func TestResetFailureShowsErrorToastOnHome(t *testing.T) {
	f := newFixture(t)

	// Make records.Reset() fail: point the store at a non-empty directory.
	blockingDir := testTempDir(t)
	if err := os.WriteFile(filepath.Join(blockingDir, "keep"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	f.store = records.NewStore(blockingDir)

	m := f.newModel(80, 24)
	m, _ = pressKey(t, m, "r")
	requireScreen(t, m, screenResetConfirm)
	m, cmd := pressKey(t, m, "y")
	if cmd == nil {
		t.Fatal("reset confirm returned nil toast timer command")
	}

	requireScreen(t, m, screenHome)
	if !m.toast.active || m.toast.kind != toastError || m.toast.message != resetFailedNotice {
		t.Fatalf("toast = %+v, want error %q", m.toast, resetFailedNotice)
	}

	if m.notice != "" {
		t.Fatalf("inline notice = %q, want empty (error shown as toast)", m.notice)
	}

	view := assertFrame(t, m, 80, 24)
	if !containsAll(view, resetFailedNotice, "✕") {
		t.Fatalf("home view missing error toast:\n%s", view)
	}
}
