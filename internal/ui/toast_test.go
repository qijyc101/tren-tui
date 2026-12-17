package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tren-tui/internal/records"
)

func TestToastAutoExpiryAndReplacement(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(80, 24)

	cmd := m.showToast("первое уведомление", toastSuccess)
	if cmd == nil {
		t.Fatal("showToast returned nil timer command")
	}

	firstID := m.toast.id
	if !m.toast.active || m.toast.kind != toastSuccess {
		t.Fatalf("toast after showToast = %+v, want active success", m.toast)
	}

	cmd = m.showToast("второе уведомление", toastError)
	if cmd == nil {
		t.Fatal("replacement showToast returned nil timer command")
	}

	secondID := m.toast.id
	if secondID == firstID {
		t.Fatalf("toast id did not change on replacement: %d", secondID)
	}

	// A stale timer from the replaced toast must not close the new one.
	m, _ = updateMsg(t, m, toastExpireMsg{id: firstID})
	if !m.toast.active || m.toast.message != "второе уведомление" {
		t.Fatalf("stale toast timer dismissed the current toast: %+v", m.toast)
	}

	view := plainView(m)
	if !containsAll(view, "второе уведомление", "✕") {
		t.Fatalf("home view missing active toast:\n%s", view)
	}

	// The current timer closes the toast on its own.
	m, cmd = updateMsg(t, m, toastExpireMsg{id: secondID})
	if cmd != nil {
		t.Fatal("toast auto-expiry returned non-nil command")
	}

	if m.toast.active {
		t.Fatalf("toast is still active after expiry: %+v", m.toast)
	}

	if strings.Contains(plainView(m), "второе уведомление") {
		t.Fatalf("toast text is still visible after expiry:\n%s", plainView(m))
	}
}

func TestToastCrossHoverAndClick(t *testing.T) {
	f := newFixture(t)
	seedResetFixture(t, f)
	m := f.newModel(56, 18)

	m, _ = pressKey(t, m, "r")
	m, cmd := pressKey(t, m, "y")
	if cmd == nil {
		t.Fatal("statistics reset confirmation returned nil toast timer command")
	}

	requireScreen(t, m, screenHome)
	if !m.toast.active || m.toast.kind != toastSuccess || m.toast.message != resetStatisticsToast {
		t.Fatalf("toast after statistics reset = %+v, want success %q", m.toast, resetStatisticsToast)
	}

	view := assertFrame(t, m, 56, 18)
	if !containsAll(view, resetStatisticsToast, "✕") {
		t.Fatalf("home view missing reset success toast:\n%s", view)
	}

	zones := viewWithZones(t, m, zoneToastClose)
	before := m.View().Content

	m, _ = updateMsg(t, m, moveZone(zones[zoneToastClose]))
	if m.hoverZone != zoneToastClose {
		t.Fatalf("hoverZone = %q, want %q", m.hoverZone, zoneToastClose)
	}

	if after := m.View().Content; after == before {
		t.Fatal("hovering toast close cross did not change rendered output")
	}

	m, cmd = updateMsg(t, m, clickZone(zones[zoneToastClose]))
	if cmd != nil {
		t.Fatal("clicking toast close cross returned non-nil command")
	}

	if m.toast.active {
		t.Fatalf("toast still active after cross click: %+v", m.toast)
	}

	if strings.Contains(plainView(m), resetStatisticsToast) {
		t.Fatalf("toast text is still visible after cross click:\n%s", plainView(m))
	}
}

func TestResetToastsForBothActionsAndError(t *testing.T) {
	t.Run("custom sentences", func(t *testing.T) {
		f := newFixture(t)
		seedResetFixture(t, f)
		m := f.newModel(56, 18)

		m, _ = pressKey(t, m, "u")
		m, cmd := pressKey(t, m, "н")
		if cmd == nil {
			t.Fatal("custom reset returned nil toast timer command")
		}

		requireScreen(t, m, screenHome)
		if !m.toast.active || m.toast.kind != toastSuccess || m.toast.message != resetCustomToast {
			t.Fatalf("toast after custom reset = %+v, want success %q", m.toast, resetCustomToast)
		}

		view := assertFrame(t, m, 56, 18)
		if !containsAll(view, resetCustomToast, "✕") {
			t.Fatalf("home view missing custom reset toast:\n%s", view)
		}
	})

	t.Run("error", func(t *testing.T) {
		f := newFixture(t)
		blockingDir := testTempDir(t)
		if err := os.WriteFile(filepath.Join(blockingDir, "keep"), []byte("x"), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		f.store = records.NewStore(blockingDir)
		m := f.newModel(56, 18)

		m, _ = pressKey(t, m, "r")
		m, cmd := pressKey(t, m, "y")
		if cmd == nil {
			t.Fatal("failed reset returned nil toast timer command")
		}

		requireScreen(t, m, screenHome)
		if !m.toast.active || m.toast.kind != toastError || m.toast.message != resetFailedNotice {
			t.Fatalf("toast after failed reset = %+v, want error %q", m.toast, resetFailedNotice)
		}

		view := assertFrame(t, m, 56, 18)
		if !containsAll(view, resetFailedNotice, "✕") {
			t.Fatalf("home view missing reset error toast:\n%s", view)
		}
	})
}

func TestToastFramesAtVariousSizes(t *testing.T) {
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
		m.showToast(resetStatisticsToast, toastSuccess)

		view := assertFrame(t, m, size[0], size[1])
		if !containsAll(view, resetStatisticsToast, "✕") {
			t.Fatalf("%dx%d toast missing content:\n%s", size[0], size[1], view)
		}
	}
}

func TestToastDismissedOnNavigation(t *testing.T) {
	f := newFixture(t)
	m := f.newModel(80, 24)
	m.showToast(resetStatisticsToast, toastSuccess)

	m, _ = pressKey(t, m, "s")
	requireScreen(t, m, screenStats)
	if m.toast.active {
		t.Fatalf("toast stayed active after opening statistics: %+v", m.toast)
	}

	if strings.Contains(plainView(m), resetStatisticsToast) {
		t.Fatalf("toast text leaked onto statistics screen:\n%s", plainView(m))
	}
}
