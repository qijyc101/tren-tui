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

var importFormatHelp = []string{
	"формат: UTF-8, одна фраза в строке, до 400 знаков",
	"# комментарий, пустые строки пропускаются",
	"пробелы схлопываются, дубли пропускаются",
	"пример:",
	"  # комментарий",
	"  Моё первое предложение.",
	"  Второе предложение!",
}

func (m Model) customScreen() string {
	p := m.p

	header := headerLines(m.width, p, renderWordmark(p), text(p.muted).Render("свои предложения"))

	var hints []keyHint
	if m.customImport {
		hints = []keyHint{
			{key: "enter", label: "импортировать"},
			{key: "esc", label: "отмена"},
		}
	} else {
		hints = []keyHint{
			{key: "enter", label: "добавить"},
			{key: "tab", label: "импорт"},
			{key: "esc", label: "назад"},
		}
	}

	footer := footerLines(m.width, p, renderHints(p, hints...), "")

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

	sections := [][]string{{head}}
	reserved := 3 // head, input, buttons

	if m.customImport {
		help := make([]string, 0, len(importFormatHelp))
		for i, raw := range importFormatHelp {
			style := text(p.muted)
			switch i {
			case 0:
				style = text(p.ink)
			case 3:
				style = text(p.faint)
			}

			help = append(help, padLine(fitWidth(style.Render(raw), blockWidth), blockWidth))
		}

		sections = append(sections, help)
		reserved += len(help)
	}

	placeholder := "новое предложение"
	if m.customImport {
		placeholder = "путь к файлу .txt"
	}

	sections = append(sections, []string{m.customInputLine(p, blockWidth, placeholder)})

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

func (m Model) customInputLine(p palette, width int, placeholderText string) string {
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
			placeholder := ansi.Truncate(" "+placeholderText, avail, "")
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
	if m.customImport {
		run := zone.Mark(zoneCustomImport, renderButton(p, "импортировать", "enter ↵", customImportGoWidth, buttonPrimary, m.hoverZone == zoneCustomImport))
		cancel := zone.Mark(zoneCustomBack, renderButton(p, "отмена", "esc", customBackWidth, buttonGhost, m.hoverZone == zoneCustomBack))

		return run + spaces(buttonGap) + cancel
	}

	add := zone.Mark(zoneCustomAdd, renderButton(p, "добавить", "enter ↵", customAddWidth, buttonPrimary, m.hoverZone == zoneCustomAdd))
	importButton := zone.Mark(zoneCustomImport, renderButton(p, "импорт", "tab", customImportWidth, buttonGhost, m.hoverZone == zoneCustomImport))
	back := zone.Mark(zoneCustomBack, renderButton(p, "назад", "esc", customBackWidth, buttonGhost, m.hoverZone == zoneCustomBack))

	return add + spaces(buttonGap) + importButton + spaces(buttonGap) + back
}

func (m *Model) openCustom() {
	if m.bank != nil {
		if err := m.bank.ReloadCustom(); err == nil {
			m.persistProgress()
		}
	}

	m.dismissToast()
	m.screen = screenCustom
	m.customInput = nil
	m.customImport = false
	m.customNotice = ""
	m.customNoticeErr = false
	m.hoverZone = ""
	m.tickID++
}

func (m *Model) closeCustom() {
	m.screen = screenHome
	m.customInput = nil
	m.customImport = false
	m.customNotice = ""
	m.customNoticeErr = false
	m.hoverZone = ""
	m.tickID++
}

func (m *Model) enterImport() {
	m.customImport = true
	m.customInput = nil
	m.customNotice = ""
	m.customNoticeErr = false
	m.hoverZone = ""
}

func (m *Model) cancelImport() {
	m.customImport = false
	m.customInput = nil
	m.customNotice = ""
	m.customNoticeErr = false
	m.hoverZone = ""
}

func (m Model) handleCustomKey(msg tea.KeyPressMsg, name string) (tea.Model, tea.Cmd) {
	if m.customImport {
		return m.handleImportKey(msg, name)
	}

	switch name {
	case "esc":
		m.closeCustom()
		return m, nil
	case "enter":
		m.submitCustom()
		return m, nil
	case "tab":
		m.enterImport()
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

func (m Model) handleImportKey(msg tea.KeyPressMsg, name string) (tea.Model, tea.Cmd) {
	switch name {
	case "esc":
		m.cancelImport()
		return m, nil
	case "enter":
		m.submitImport()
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
		m.customNotice = "путь слишком длинный"
		m.customNoticeErr = true

		return m, nil
	}

	m.customInput = append(m.customInput, r)
	m.customNotice = ""
	m.customNoticeErr = false

	return m, nil
}

func (m *Model) submitImport() {
	if m.bank == nil {
		return
	}

	result, err := m.bank.ImportFile(string(m.customInput))
	if err != nil {
		m.customNotice = err.Error()
		m.customNoticeErr = true

		return
	}

	m.customImport = false
	m.customInput = nil
	m.customNoticeErr = false
	m.hoverZone = ""

	switch {
	case result.Added > 0 && result.Duplicates > 0:
		m.customNotice = fmt.Sprintf("импортировано %d · дублей %d", result.Added, result.Duplicates)
	case result.Added > 0:
		m.customNotice = fmt.Sprintf("импортировано %d", result.Added)
	default:
		m.customNotice = fmt.Sprintf("новых нет · дублей %d", result.Duplicates)
	}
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
