package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/sentences"
)

const (
	customBlockMaxWidth = 76
	customFieldPrefixW  = 2
	customListReserve   = 1
)

func (m Model) customScreen() string {
	p := m.p

	header := headerLines(m.width, p, renderWordmark(p), text(p.muted).Render("свои предложения"))

	footer := footerLines(
		m.width,
		p,
		renderHints(
			p,
			keyHint{key: "enter", label: "добавить"},
			keyHint{key: "esc", label: "назад"},
		),
		"",
	)

	body := m.customBody(p)

	return composeScreen(m.width, m.height, header, footer, body)
}

func (m Model) customBody(p palette) []string {
	inner := m.width - 2*sideMargin
	if inner < 1 {
		inner = 1
	}

	blockWidth := inner
	if blockWidth > customBlockMaxWidth {
		blockWidth = customBlockMaxWidth
	}

	bodyHeight := m.height - screenChromeLines
	if bodyHeight < 1 {
		bodyHeight = 1
	}

	builtin := 0
	custom := []string(nil)
	if m.bank != nil {
		builtin = m.bank.BuiltinCount()
		custom = m.bank.Custom()
	}

	right := text(p.muted).Render(fmt.Sprintf("встроенных %d · своих %d", builtin, len(custom)))
	head := joinSides(blockWidth, renderOverline(p, "свои предложения"), right)
	input := m.customInputLine(p, blockWidth)

	sections := [][]string{{head}, {input}}
	reserved := 3 // head, input, buttons

	if m.customNotice != "" {
		style := text(p.accent)
		prefix := "✓ "
		if m.customNoticeErr {
			style = text(p.error)
			prefix = "× "
		}

		notice := style.Render(prefix + m.customNotice)
		sections = append(sections, []string{padLine(fitWidth(notice, blockWidth), blockWidth)})
		reserved++
	}

	listCapacity := bodyHeight - reserved
	if listCapacity < 1 {
		listCapacity = 1
	}

	sections = append(sections, m.customListLines(p, custom, blockWidth, listCapacity))
	sections = append(sections, []string{m.customButtons(p)})

	return joinSections(sections, bodyHeight)
}

func (m Model) customInputLine(p palette, width int) string {
	fieldWidth := width - customFieldPrefixW
	if fieldWidth < 1 {
		fieldWidth = 1
	}

	prefix := text(p.accent).Render("> ")
	baseStyle := lipgloss.NewStyle().Foreground(p.ink).Background(p.ghost)
	cursorStyle := lipgloss.NewStyle().Foreground(p.accentInk).Background(p.accent).Bold(true)
	placeholderStyle := lipgloss.NewStyle().Foreground(p.faint).Background(p.ghost)

	typed := m.customInput
	maxText := fieldWidth - 1
	if maxText < 0 {
		maxText = 0
	}

	if len(typed) > maxText {
		typed = typed[len(typed)-maxText:]
	}

	used := 0
	var b strings.Builder
	b.WriteString(prefix)

	if len(typed) > 0 {
		textPart := string(typed)
		b.WriteString(baseStyle.Render(textPart))
		used += lipgloss.Width(textPart)
	}

	b.WriteString(cursorStyle.Render("▌"))
	used++

	if len(m.customInput) == 0 {
		avail := fieldWidth - used
		if avail > 0 {
			placeholder := ansi.Truncate(" новое предложение", avail, "")
			b.WriteString(placeholderStyle.Render(placeholder))
			used += lipgloss.Width(placeholder)
		}
	}

	if remaining := fieldWidth - used; remaining > 0 {
		b.WriteString(baseStyle.Render(spaces(remaining)))
	}

	return padLine(b.String(), width)
}

func (m Model) customListLines(p palette, custom []string, width, capacity int) []string {
	if len(custom) == 0 {
		return []string{padLine(text(p.muted).Render("пока нет своих предложений"), width)}
	}

	shown := custom
	overflow := 0

	if len(custom) > capacity {
		if capacity <= customListReserve {
			return []string{padLine(text(p.faint).Render(fmt.Sprintf("… ещё %d", len(custom))), width)}
		}

		visible := capacity - customListReserve
		overflow = len(custom) - visible
		shown = custom[overflow:]
	}

	lines := make([]string, 0, capacity)
	if overflow > 0 {
		lines = append(lines, padLine(text(p.faint).Render(fmt.Sprintf("… ещё %d", overflow)), width))
	}

	for _, sentence := range shown {
		completed := m.bank != nil && m.bank.IsCompleted(sentence)

		marker := text(p.faint).Render("· ")
		bodyStyle := text(p.ink)
		if completed {
			marker = text(p.accent).Render("✓ ")
			bodyStyle = text(p.muted)
		}

		line := marker + bodyStyle.Render(sentence)
		lines = append(lines, padLine(fitWidth(line, width), width))
	}

	return lines
}

func (m Model) customButtons(p palette) string {
	add := zone.Mark(zoneCustomAdd, renderButton(p, "добавить", "enter ↵", customAddWidth, buttonPrimary, m.hoverZone == zoneCustomAdd))
	back := zone.Mark(zoneCustomBack, renderButton(p, "назад", "esc", customBackWidth, buttonGhost, m.hoverZone == zoneCustomBack))

	return add + spaces(buttonGap) + back
}

func (m *Model) openCustom() {
	if m.bank != nil {
		if err := m.bank.ReloadCustom(); err == nil {
			m.persistProgress()
		}
	}

	m.screen = screenCustom
	m.customInput = nil
	m.customNotice = ""
	m.customNoticeErr = false
	m.hoverZone = ""
	m.tickID++
}

func (m *Model) closeCustom() {
	m.screen = screenHome
	m.customInput = nil
	m.customNotice = ""
	m.customNoticeErr = false
	m.hoverZone = ""
	m.tickID++
}

func (m Model) handleCustomKey(msg tea.KeyPressMsg, name string) (tea.Model, tea.Cmd) {
	switch name {
	case "esc":
		m.closeCustom()
		return m, nil
	case "enter":
		m.submitCustom()
		return m, nil
	case "backspace":
		if len(m.customInput) > 0 {
			m.customInput = m.customInput[:len(m.customInput)-1]
		}

		m.customNotice = ""
		m.customNoticeErr = false

		return m, nil
	}

	r, ok := singleRune(msg)
	if !ok {
		return m, nil
	}

	if len(m.customInput) >= sentences.MaxCustomRunes {
		m.customNotice = sentences.ErrSentenceTooLong.Error()
		m.customNoticeErr = true

		return m, nil
	}

	m.customInput = append(m.customInput, r)
	m.customNotice = ""
	m.customNoticeErr = false

	return m, nil
}

func (m *Model) submitCustom() {
	if m.bank == nil {
		return
	}

	if _, err := m.bank.AddCustom(string(m.customInput)); err != nil {
		m.customNotice = err.Error()
		m.customNoticeErr = true

		return
	}

	m.customInput = nil
	m.customNotice = "добавлено"
	m.customNoticeErr = false
	m.hoverZone = ""
}
