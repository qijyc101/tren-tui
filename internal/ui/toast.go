package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	zone "github.com/lrstanley/bubblezone/v2"
)

const (
	toastDuration  = 4 * time.Second
	toastTopOffset = 2
	toastCloseGap  = 2
	toastPadding   = 2
)

type toastKind uint8

const (
	toastSuccess toastKind = iota
	toastError
)

type toastState struct {
	active  bool
	id      int
	message string
	kind    toastKind
}

type toastExpireMsg struct {
	id int
}

func toastExpireCmd(id int) tea.Cmd {
	return tea.Tick(toastDuration, func(time.Time) tea.Msg {
		return toastExpireMsg{id: id}
	})
}

func (m *Model) showToast(message string, kind toastKind) tea.Cmd {
	m.toastSeq++
	m.toast = toastState{
		active:  true,
		id:      m.toastSeq,
		message: message,
		kind:    kind,
	}

	if m.hoverZone == zoneToastClose {
		m.hoverZone = ""
	}

	return toastExpireCmd(m.toastSeq)
}

func (m *Model) dismissToast() {
	m.toast = toastState{}

	if m.hoverZone == zoneToastClose {
		m.hoverZone = ""
	}
}

func (m Model) toastVisible() bool {
	return m.toast.active && m.screen == screenHome
}

func (m Model) overlayToast(background string) string {
	card := m.toastCard()
	cardW := widestLine(card)

	x0 := (m.width - cardW) / 2
	if x0 < 0 {
		x0 = 0
	}

	y0 := toastTopOffset
	if maxY := m.height - len(card); y0 > maxY {
		y0 = maxY
	}

	if y0 < 0 {
		y0 = 0
	}

	// Blank the strip behind the toast so background text does not peek out
	// right next to its border.
	lines := strings.Split(background, "\n")
	for y := y0; y < y0+len(card) && y < len(lines); y++ {
		lines[y] = blank(m.width)
	}

	return overlayCardAt(strings.Join(lines, "\n"), card, m.width, m.height, x0, y0)
}

func (m Model) toastCard() []string {
	p := m.p

	accent := p.accent
	if m.toast.kind == toastError {
		accent = p.error
	}

	closeButton := zone.Mark(zoneToastClose, " "+renderToastClose(p, m.hoverZone == zoneToastClose)+" ")
	content := text(accent).Render("●") + " " + bold(p.ink).Render(m.toast.message)
	line := content + spaces(toastCloseGap) + closeButton

	style := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(accent).
		Padding(0, toastPadding)

	card := style.Render(line)

	return strings.Split(card, "\n")
}

func renderToastClose(p palette, hovered bool) string {
	style := lipgloss.NewStyle().Foreground(p.muted)
	if hovered {
		style = lipgloss.NewStyle().Foreground(p.accent).Bold(true)
	}

	return style.Render("✕")
}
