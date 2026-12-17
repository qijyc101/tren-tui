package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	maxMultilineWidth   = 84
	minMultilineRows    = 6
	maxMultilineRows    = 8
	multilinePastRows   = 1
	multilineHeightBias = 1
)

type wrappedRow struct {
	start int
	end   int
}

func multilineTextWidth(screenWidth int) int {
	inner := screenWidth - 2*sideMargin
	if inner > maxMultilineWidth {
		inner = maxMultilineWidth
	}

	if inner < 1 {
		inner = 1
	}

	return inner
}

func multilineTextRows(screenHeight int) int {
	rows := (screenHeight - screenChromeLines - multilineHeightBias) / 2
	if rows < minMultilineRows {
		rows = minMultilineRows
	}

	if rows > maxMultilineRows {
		rows = maxMultilineRows
	}

	return rows
}

// wrapRunes breaks a rune stream into rows of at most width cells. When a row
// would split a word, it breaks after the last space inside the row instead;
// a single word longer than width is hard-wrapped. Rows stay contiguous, so
// every absolute stream index maps to exactly one row and column.
func wrapRunes(at func(int) rune, width, through int) []wrappedRow {
	if width < 1 {
		width = 1
	}

	rows := make([]wrappedRow, 0, through/width+3)
	start := 0
	for {
		end := start + width
		if at(end-1) != ' ' {
			for i := end - 2; i > start; i-- {
				if at(i) == ' ' {
					end = i + 1
					break
				}
			}
		}

		rows = append(rows, wrappedRow{start: start, end: end})
		start = end

		if end > through {
			break
		}
	}

	return rows
}

func multilineWindowStart(cursorRow int) int {
	top := cursorRow - multilinePastRows
	if top < 0 {
		return 0
	}

	return top
}

func (m Model) multilineRunBody(p palette, interactive bool) []string {
	rowCount := multilineTextRows(m.height)
	blockWidth := multilineTextWidth(m.width)
	pos := m.run.Cursor()
	through := pos + rowCount*blockWidth
	rows := wrapRunes(m.run.RuneAt, blockWidth, through)

	cursorRow := 0
	for i, row := range rows {
		if pos >= row.start && pos < row.end {
			cursorRow = i
			break
		}
	}

	top := multilineWindowStart(cursorRow)
	body := make([]string, 0, rowCount+2)
	for i := 0; i < rowCount; i++ {
		index := top + i
		if index >= len(rows) {
			body = append(body, blank(blockWidth))
			continue
		}

		line := m.multilineRowLine(p, rows[index], pos)
		body = append(body, padLine(line, blockWidth))
	}

	status := ""
	if interactive {
		status, _ = m.statusLine(p)
	}

	body = append(body, "", centered(blockWidth, status))

	return body
}

func (m Model) multilineRowLine(p palette, row wrappedRow, pos int) string {
	pending, hasPending := m.run.PendingMistake()

	typedStyle := text(p.accent)
	upcomingStyle := text(p.ink)
	cursorStyle := lipgloss.NewStyle().
		Foreground(p.accentInk).
		Background(p.accent).
		Bold(true)
	wrongStyle := lipgloss.NewStyle().
		Foreground(p.accentInk).
		Background(p.error).
		Bold(true)

	var out strings.Builder
	out.Grow((row.end - row.start) * 16)

	for index := row.start; index < row.end; index++ {
		switch {
		case index < pos:
			r := m.run.RuneAt(index)
			if r == ' ' {
				out.WriteByte(' ')
				continue
			}

			out.WriteString(typedStyle.Render(string(r)))
		case index == pos:
			r := m.run.RuneAt(index)
			style := cursorStyle
			if hasPending {
				r = pending
				style = wrongStyle
			}

			out.WriteString(style.Render(string(r)))
		default:
			r := m.run.RuneAt(index)
			if r == ' ' {
				out.WriteByte(' ')
				continue
			}

			out.WriteString(upcomingStyle.Render(string(r)))
		}
	}

	return out.String()
}
