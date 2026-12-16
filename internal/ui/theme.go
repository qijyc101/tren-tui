package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// palette is the single source of truth for colors: neutral monochrome plus
// three semantic accents. Lime marks primary actions and progress, amber marks
// warnings and hints, red marks mistakes and hot error cells. Dark and light
// variants are chosen from the terminal background.
type palette struct {
	ink         color.Color
	muted       color.Color
	faint       color.Color
	ghost       color.Color
	accent      color.Color
	accentHover color.Color
	accentInk   color.Color
	warning     color.Color
	error       color.Color
}

func newPalette(dark bool) palette {
	if dark {
		return palette{
			ink:         lipgloss.Color("#F2F2EC"),
			muted:       lipgloss.Color("#A8A8A1"),
			faint:       lipgloss.Color("#6C6C66"),
			ghost:       lipgloss.Color("#242422"),
			accent:      lipgloss.Color("#B8FF3C"),
			accentHover: lipgloss.Color("#CCFF73"),
			accentInk:   lipgloss.Color("#0A1004"),
			warning:     lipgloss.Color("#FFB020"),
			error:       lipgloss.Color("#FF6B6B"),
		}
	}

	return palette{
		ink:         lipgloss.Color("#161614"),
		muted:       lipgloss.Color("#55554F"),
		faint:       lipgloss.Color("#82827B"),
		ghost:       lipgloss.Color("#ECECE6"),
		accent:      lipgloss.Color("#3F7600"),
		accentHover: lipgloss.Color("#315D00"),
		accentInk:   lipgloss.Color("#FFFFFF"),
		warning:     lipgloss.Color("#9A6700"),
		error:       lipgloss.Color("#B91C1C"),
	}
}

// dim collapses the palette into low-contrast monochrome for the backdrop behind
// the pause dialog.
func (p palette) dim() palette {
	return palette{
		ink:         p.faint,
		muted:       p.faint,
		faint:       p.faint,
		ghost:       p.faint,
		accent:      p.faint,
		accentHover: p.faint,
		accentInk:   p.ghost,
		warning:     p.faint,
		error:       p.faint,
	}
}

func text(c color.Color) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c)
}

func bold(c color.Color) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c).Bold(true)
}
