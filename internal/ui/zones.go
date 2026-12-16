package ui

import (
	tea "charm.land/bubbletea/v2"
	zone "github.com/lrstanley/bubblezone/v2"
)

const (
	zoneStart      = "home.start"
	zoneHomeStats  = "home.stats"
	zoneHomeCustom = "home.custom"
	zoneQuit       = "home.quit"
	zonePause      = "run.pause"
	zoneResume     = "pause.resume"
	zoneFinish     = "pause.finish"
	zoneAgain      = "stats.again"
	zoneMenu       = "stats.menu"
	zoneExit       = "stats.exit"
	zoneCustomAdd  = "custom.add"
	zoneCustomBack = "custom.back"
)

func (m *Model) activeZones() []string {
	switch m.screen {
	case screenHome:
		return []string{zoneStart, zoneHomeStats, zoneHomeCustom, zoneQuit}
	case screenRun:
		return []string{zonePause}
	case screenPause:
		return []string{zoneResume, zoneFinish}
	case screenStats:
		return []string{zoneAgain, zoneMenu, zoneExit}
	case screenCustom:
		return []string{zoneCustomAdd, zoneCustomBack}
	default:
		return nil
	}
}

func (m *Model) updateHover(msg tea.MouseMsg) {
	for _, id := range m.activeZones() {
		z := zone.Get(id)
		if z != nil && !z.IsZero() && z.InBounds(msg) {
			m.hoverZone = id
			return
		}
	}

	m.hoverZone = ""
}
