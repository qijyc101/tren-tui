package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/records"
	"tren-tui/internal/typing"
)

const (
	resetCardMaxWidth = 58
	resetCardInset    = 4
	resetCardChrome   = 6
	resetFailedNotice = "не удалось сбросить данные"

	resetStatisticsToast = "статистика сброшена"
	resetCustomToast     = "свои предложения удалены"
)

type resetTarget uint8

const (
	resetStatistics resetTarget = iota
	resetCustomSentences
)

func (m Model) resetConfirmScreen() string {
	background := m.homeScreenWith(m.p.dim())

	return overlayCard(background, m.resetConfirmCard(), m.width, m.height)
}

func (m Model) resetConfirmCard() []string {
	p := m.p
	cardWidth := resetCardMaxWidth
	if maxWidth := m.width - resetCardInset; cardWidth > maxWidth {
		cardWidth = maxWidth
	}

	inner := cardWidth - resetCardChrome
	confirmLabel := "сбросить"
	title := "сбросить статистику?"
	details := []string{
		"личный рекорд, история забегов",
		"и прогресс предложений",
		"будут удалены без возможности вернуть",
	}

	if m.resetTarget == resetCustomSentences {
		confirmLabel = "удалить"
		title = "удалить свои предложения?"
		details = []string{
			"все добавленные и импортированные",
			"предложения будут удалены",
			"без возможности вернуть",
		}
	}

	confirm := zone.Mark(zoneResetConfirm, renderButton(p, confirmLabel, "y", resetConfirmWidth, buttonDanger, m.hoverZone == zoneResetConfirm))
	cancel := zone.Mark(zoneResetCancel, renderButton(p, "отмена", "esc", resetCancelWidth, buttonGhost, m.hoverZone == zoneResetCancel))

	content := []string{
		centered(inner, text(p.error).Render("●")+" "+bold(p.ink).Render(title)),
		"",
	}

	for _, line := range details {
		content = append(content, centered(inner, text(p.muted).Render(line)))
	}

	content = append(content, "", centered(inner, confirm+spaces(buttonGap)+cancel))

	style := lipgloss.NewStyle().
		Width(cardWidth).
		Border(lipgloss.NormalBorder()).
		BorderForeground(p.faint).
		Padding(1, 2)

	card := style.Render(strings.Join(content, "\n"))

	return strings.Split(card, "\n")
}

func (m *Model) openResetConfirm(target resetTarget) {
	m.dismissToast()
	m.resetTarget = target
	m.screen = screenResetConfirm
	m.hoverZone = ""
	m.tickID++
}

func (m *Model) cancelReset() {
	m.screen = screenHome
	m.hoverZone = ""
	m.tickID++
}

func (m *Model) confirmReset() tea.Cmd {
	failed := false
	message := resetStatisticsToast
	if m.resetTarget == resetCustomSentences {
		failed = m.resetCustomSentences()
		message = resetCustomToast
	} else {
		failed = m.resetStatistics()
	}

	m.hoverZone = ""
	m.tickID++
	m.screen = screenHome
	m.notice = ""

	if failed {
		return m.showToast(resetFailedNotice, toastError)
	}

	return m.showToast(message, toastSuccess)
}

func (m *Model) resetStatistics() bool {
	failed := false

	if m.bank != nil {
		if err := m.bank.ResetProgress(); err != nil {
			failed = true
		}
	}

	if m.store != nil {
		if err := m.store.Reset(); err != nil {
			failed = true
		}
	}

	m.best = records.Best{}
	m.hasBest = false
	m.history = nil
	m.result = typing.Stats{}
	m.heat = nil
	m.newRecord = false
	m.prevBest = records.Best{}
	m.prevHasBest = false
	m.statsFromHome = false
	m.progressSaveFailed = false
	m.runSamples = nil
	m.resetChartNavigation()

	return failed
}

func (m *Model) resetCustomSentences() bool {
	failed := false

	if m.bank != nil {
		if err := m.bank.ClearCustom(); err != nil {
			failed = true
		}
	}

	m.customInput = nil
	m.customImport = false
	m.customNotice = ""
	m.customNoticeErr = false

	return failed
}
