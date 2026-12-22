package ui

import (
	tea "charm.land/bubbletea/v2"
	zone "github.com/lrstanley/bubblezone/v2"
)

const (
	zoneStart           = "home.start"
	zoneHomeStats       = "home.stats"
	zoneHomeCustom      = "home.custom"
	zoneHomeResetStats  = "home.reset.stats"
	zoneHomeResetCustom = "home.reset.custom"
	zoneHomeMode        = "home.mode"
	zoneQuit            = "home.quit"
	zonePause           = "run.pause"
	zoneResume          = "pause.resume"
	zoneFinish          = "pause.finish"
	zoneAgain           = "stats.again"
	zoneMenu            = "stats.menu"
	zoneExit            = "stats.exit"
	zoneStatsChart      = "stats.chart"
	zoneCustomAdd       = "custom.add"
	zoneCustomImport    = "custom.import"
	zoneCustomBack      = "custom.back"
	zoneResetConfirm    = "reset.confirm"
	zoneResetCancel     = "reset.cancel"
	zoneToastClose      = "toast.close"
)

func (m *Model) activeZones() []string {
	var ids []string

	switch m.screen {
	case screenHome:
		ids = []string{zoneStart, zoneHomeStats, zoneHomeCustom, zoneHomeResetStats, zoneHomeResetCustom, zoneHomeMode, zoneQuit}
	case screenResetConfirm:
		ids = []string{zoneResetConfirm, zoneResetCancel}
	case screenRun:
		ids = []string{zonePause}
	case screenPause:
		ids = []string{zoneResume, zoneFinish}
	case screenStats:
		ids = []string{zoneStatsChart, zoneAgain, zoneMenu, zoneExit}
	case screenCustom:
		if m.customImport {
			ids = []string{zoneCustomImport, zoneCustomBack}
		} else {
			ids = []string{zoneCustomAdd, zoneCustomImport, zoneCustomBack}
		}
	}

	if m.toastVisible() {
		ids = append(ids, zoneToastClose)
	}

	return ids
}

func (m *Model) updateHover(msg tea.MouseMsg) {
	for _, id := range m.activeZones() {
		z := zone.Get(id)
		if z != nil && !z.IsZero() && z.InBounds(msg) {
			if id == zoneStatsChart {
				m.hoverZone = ""
				if m.statsFromHome {
					m.runChartHover = -1
					m.updateChartHover(msg)
				} else {
					m.chartHover = -1
					m.runChartHover = m.runChartSampleAt(msg)
				}

				return
			}

			m.hoverZone = id
			m.chartHover = -1
			m.runChartHover = -1

			return
		}
	}

	m.hoverZone = ""
	m.chartHover = -1
	m.runChartHover = -1
}
