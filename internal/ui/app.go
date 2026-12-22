package ui

import (
	"math/rand/v2"
	"time"

	tea "charm.land/bubbletea/v2"
	zone "github.com/lrstanley/bubblezone/v2"

	"tren-tui/internal/records"
	"tren-tui/internal/sentences"
	"tren-tui/internal/settings"
	"tren-tui/internal/typing"
)

const (
	defaultWidth           = 80
	defaultHeight          = 24
	tickInterval           = 100 * time.Millisecond
	backspaceHint          = "backspace отключён - просто печатай дальше"
	multilineBackspaceHint = "backspace стирает только ошибочный символ"
	modeSaveFailedNotice   = "не удалось сохранить режим"
	saveFailedNotice       = "не удалось сохранить статистику на диск"
	shortRunNotice         = "забег короче минуты - в статистику не засчитан"
	minRankedRunDuration   = time.Minute
	windowTitle            = "трен - слепая печать"
)

type screen uint8

const (
	screenHome screen = iota
	screenRun
	screenPause
	screenStats
	screenCustom
	screenResetConfirm
)

// Config customizes the Bubble Tea model. Zero values fall back to sensible
// defaults, which also makes deterministic UI tests straightforward.
type Config struct {
	Store    *records.Store
	Bank     *sentences.Bank
	Settings *settings.Store
	Clock    func() time.Time
	NextSeed func() uint64
	Width    int
	Height   int
	Dark     bool
}

// DefaultConfig returns the production configuration.
func DefaultConfig(store *records.Store) Config {
	return Config{
		Store:  store,
		Width:  defaultWidth,
		Height: defaultHeight,
		Dark:   true,
	}
}

// Model is the root Bubble Tea model of the trainer.
type Model struct {
	screen screen
	width  int
	height int
	dark   bool
	p      palette

	clock    func() time.Time
	nextSeed func() uint64
	store    *records.Store
	bank     *sentences.Bank
	settings *settings.Store
	mode     typing.Mode

	best    records.Best
	hasBest bool
	history []records.Run

	run    *typing.Session
	runID  int
	tickID int

	result        typing.Stats
	heat          map[rune]int
	statsFromHome bool
	newRecord     bool
	prevBest      records.Best
	prevHasBest   bool
	notice        string

	progressSaveFailed bool

	customInput     []rune
	customImport    bool
	customNotice    string
	customNoticeErr bool
	resetTarget     resetTarget

	toast    toastState
	toastSeq int

	hoverZone   string
	lastWrong   rune
	latinStreak int
	hint        string

	chartOffset          int
	chartSelected        int
	chartHover           int
	chartDrag            bool
	chartDragMoved       bool
	chartDragStartX      int
	chartDragStartOffset int

	runSamples    []runSpeedSample
	runChartHover int
}

type tickMsg struct {
	runID  int
	tickID int
}

// NewModel builds the root model and loads the personal record if available.
func NewModel(cfg Config) Model {
	width := cfg.Width
	if width <= 0 {
		width = defaultWidth
	}

	height := cfg.Height
	if height <= 0 {
		height = defaultHeight
	}

	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}

	nextSeed := cfg.NextSeed
	if nextSeed == nil {
		nextSeed = rand.Uint64
	}

	bank := cfg.Bank
	if bank == nil {
		bank = sentences.NewBank("")
		_ = bank.Load()
	}

	model := Model{
		screen:        screenHome,
		width:         width,
		height:        height,
		dark:          cfg.Dark,
		p:             newPalette(cfg.Dark),
		clock:         clock,
		nextSeed:      nextSeed,
		store:         cfg.Store,
		bank:          bank,
		settings:      cfg.Settings,
		chartOffset:   -1,
		chartSelected: -1,
		chartHover:    -1,
		runChartHover: -1,
	}

	if cfg.Store != nil {
		if snapshot, err := cfg.Store.LoadSnapshot(); err == nil && snapshot.HasBest {
			model.best = snapshot.Best
			model.hasBest = true
			model.history = snapshot.Runs
		}
	}

	if cfg.Settings != nil {
		if mode, err := cfg.Settings.LoadMode(); err == nil {
			model.mode = mode
		}
	}

	return model
}

// Init requests the terminal background color so the palette can adapt.
func (m Model) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

// Update handles Bubble Tea messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		return m, nil

	case tea.BackgroundColorMsg:
		m.dark = msg.IsDark()
		m.p = newPalette(m.dark)

		return m, nil

	case tickMsg:
		if m.screen == screenRun && m.run != nil && msg.runID == m.runID && msg.tickID == m.tickID {
			return m, tickCmd(m.runID, m.tickID)
		}

		return m, nil

	case toastExpireMsg:
		if m.toast.active && msg.id == m.toast.id {
			m.dismissToast()
		}

		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)

	case tea.MouseMotionMsg:
		m.updateHover(msg)
		m.handleChartMotion(msg)

		return m, nil

	case tea.MouseClickMsg:
		return m.handleClick(msg)

	case tea.MouseReleaseMsg:
		m.handleChartRelease()

		return m, nil

	case tea.MouseWheelMsg:
		m.handleChartWheel(msg)

		return m, nil
	}

	return m, nil
}

// View renders the active screen with the alternate screen and mouse support.
func (m Model) View() tea.View {
	view := tea.NewView(zone.Scan(m.render()))
	view.AltScreen = true
	view.MouseMode = tea.MouseModeAllMotion
	view.WindowTitle = windowTitle

	return view
}

func (m Model) render() string {
	if m.width < minTerminalWidth || m.height < minTerminalHeight {
		return m.tooSmallScreen()
	}

	var content string

	switch m.screen {
	case screenRun:
		content = m.runScreen(m.p, true)
	case screenPause:
		content = m.pauseScreen()
	case screenStats:
		content = m.statsScreen()
	case screenCustom:
		content = m.customScreen()
	case screenResetConfirm:
		content = m.resetConfirmScreen()
	default:
		content = m.homeScreen()
	}

	if m.toastVisible() {
		return m.overlayToast(content)
	}

	return content
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	name := keyName(msg)
	if name == "ctrl+c" {
		return m, tea.Quit
	}

	switch m.screen {
	case screenHome:
		switch name {
		case "enter":
			cmd := m.startRun()
			return m, cmd
		case "s", "ы":
			m.openProgress()
			return m, nil
		case "d", "в":
			m.openCustom()
			return m, nil
		case "r", "к":
			m.openResetConfirm(resetStatistics)
			return m, nil
		case "u", "г":
			m.openResetConfirm(resetCustomSentences)
			return m, nil
		case "m", "ь":
			m.toggleMode()
			return m, nil
		case "q", "й":
			return m, tea.Quit
		}

	case screenResetConfirm:
		switch name {
		case "esc":
			m.cancelReset()
		case "y", "н":
			return m, m.confirmReset()
		}

		return m, nil

	case screenCustom:
		return m.handleCustomKey(msg, name)

	case screenRun:
		return m.handleRunKey(msg, name)

	case screenPause:
		switch name {
		case "esc", "enter":
			cmd := m.resumeRun()
			return m, cmd
		case "f", "а":
			m.finishRun()
			return m, nil
		}

	case screenStats:
		switch name {
		case "enter", "r", "к":
			cmd := m.startRun()
			return m, cmd
		case "esc":
			m.goHome()
			return m, nil
		case "q", "й":
			return m, tea.Quit
		}
	}

	return m, nil
}

func (m Model) handleRunKey(msg tea.KeyPressMsg, name string) (tea.Model, tea.Cmd) {
	if m.run == nil {
		return m, nil
	}

	switch name {
	case "esc":
		m.pauseRun()
		return m, nil
	case "backspace":
		m.handleRunBackspace()
		return m, nil
	}

	r, ok := singleRune(msg)
	if !ok {
		return m, nil
	}

	switch m.run.TypeRune(r) {
	case typing.OutcomeAccepted:
		m.lastWrong = 0
		m.latinStreak = 0
		m.hint = ""
		m.consumeSentenceEvents()
	case typing.OutcomeMistake:
		m.hint = ""
		m.lastWrong = r
		if isLatinLetter(r) {
			m.latinStreak++
		} else {
			m.latinStreak = 0
		}
	case typing.OutcomeIgnored:
		// In multiline mode typing is blocked while the inserted mistake is
		// waiting for Backspace; keep the mistake feedback visible.
	}

	return m, nil
}

func (m *Model) handleRunBackspace() {
	if m.run == nil {
		return
	}

	if m.run.Mode() == typing.ModeMultiline {
		m.lastWrong = 0
		if m.run.Backspace() {
			m.hint = ""

			return
		}

		m.hint = multilineBackspaceHint

		return
	}

	m.lastWrong = 0
	m.latinStreak = 0
	m.hint = backspaceHint
}

func (m *Model) handleClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if msg.Mouse().Button != tea.MouseLeft {
		return *m, nil
	}

	switch m.zoneAt(msg) {
	case zoneStart, zoneAgain:
		cmd := m.startRun()
		return *m, cmd

	case zoneHomeStats:
		m.openProgress()

	case zoneHomeCustom:
		m.openCustom()

	case zoneHomeResetStats:
		m.openResetConfirm(resetStatistics)

	case zoneHomeResetCustom:
		m.openResetConfirm(resetCustomSentences)

	case zoneHomeMode:
		m.toggleMode()

	case zoneStatsChart:
		m.handleChartClick(msg)

	case zoneResetConfirm:
		return *m, m.confirmReset()

	case zoneResetCancel:
		m.cancelReset()

	case zoneToastClose:
		m.dismissToast()
		return *m, nil

	case zoneCustomBack:
		if m.customImport {
			m.cancelImport()
		} else {
			m.closeCustom()
		}

	case zoneCustomImport:
		if m.customImport {
			m.submitImport()
		} else {
			m.enterImport()
		}

	case zoneCustomAdd:
		m.submitCustom()

	case zoneQuit, zoneExit:
		return *m, tea.Quit

	case zonePause:
		m.pauseRun()

	case zoneResume:
		cmd := m.resumeRun()
		return *m, cmd

	case zoneFinish:
		m.finishRun()

	case zoneMenu:
		m.goHome()
	}

	return *m, nil
}

func (m *Model) zoneAt(msg tea.MouseMsg) string {
	for _, id := range m.activeZones() {
		z := zone.Get(id)
		if z != nil && !z.IsZero() && z.InBounds(msg) {
			return id
		}
	}

	return ""
}

func (m *Model) startRun() tea.Cmd {
	m.notice = ""
	m.progressSaveFailed = false
	m.dismissToast()
	m.resetChartNavigation()
	m.runSamples = nil

	if m.bank != nil {
		_ = m.bank.ReloadCustom()
		m.persistProgress()
	}

	sentencesPool := m.bank.All()
	completed := m.bank.CompletedCopy()
	m.run = typing.NewSessionWithMode(m.nextSeed(), m.clock, sentencesPool, completed, m.mode)
	m.screen = screenRun
	m.runID++
	m.tickID++
	m.hoverZone = ""
	m.lastWrong = 0
	m.latinStreak = 0
	m.hint = ""
	m.result = typing.Stats{}
	m.heat = nil
	m.statsFromHome = false
	m.newRecord = false
	m.prevBest = records.Best{}
	m.prevHasBest = false

	return tickCmd(m.runID, m.tickID)
}

func (m *Model) toggleMode() {
	if m.mode == typing.ModeTape {
		m.mode = typing.ModeMultiline
	} else {
		m.mode = typing.ModeTape
	}

	if m.settings == nil {
		return
	}

	if err := m.settings.SaveMode(m.mode); err != nil {
		m.notice = modeSaveFailedNotice

		return
	}

	if m.notice == modeSaveFailedNotice {
		m.notice = ""
	}
}

func (m *Model) pauseRun() {
	if m.run == nil || !m.run.Pause() {
		return
	}

	m.screen = screenPause
	m.tickID++
	m.hoverZone = ""
	m.lastWrong = 0
	m.latinStreak = 0
	m.hint = ""
}

func (m *Model) resumeRun() tea.Cmd {
	if m.run == nil || !m.run.Resume() {
		return nil
	}

	m.screen = screenRun
	m.tickID++
	m.hoverZone = ""

	return tickCmd(m.runID, m.tickID)
}

func (m *Model) finishRun() {
	if m.run == nil {
		return
	}

	m.tickID++
	m.hoverZone = ""
	m.lastWrong = 0
	m.latinStreak = 0
	m.hint = ""

	now := m.clock()
	m.result = m.run.Finish()
	m.heat = m.run.SymbolErrors()
	m.runSamples = buildRunSpeedSamples(m.run.TypedRunes(), m.result.Elapsed)
	m.statsFromHome = false
	m.prevBest = m.best
	m.prevHasBest = m.hasBest
	m.newRecord = false
	m.notice = ""

	ranked := m.result.Chars > 0 && m.result.Elapsed >= minRankedRunDuration
	if ranked {
		candidate := records.FromStats(m.result, now)
		m.newRecord = records.IsBetter(candidate, m.best, m.hasBest)
		if m.newRecord {
			m.best = candidate
			m.hasBest = true
		}

		entry := records.RunFromStats(m.result, now)
		entry.ErrorHeat = records.SymbolHeatFromErrors(m.heat)
		m.history = append(m.history, entry)
	}

	if m.progressSaveFailed {
		m.notice = saveFailedNotice
	} else if m.result.Chars > 0 && !ranked {
		m.notice = shortRunNotice
	}

	if ranked && m.store != nil {
		snapshot := records.Snapshot{Best: m.best, HasBest: m.hasBest, Runs: m.history}
		if err := m.store.SaveSnapshot(snapshot); err != nil {
			m.notice = saveFailedNotice
		}
	}

	m.resetChartNavigation()
	m.screen = screenStats
}

func (m *Model) goHome() {
	m.screen = screenHome
	m.statsFromHome = false
	m.notice = ""
	m.tickID++
	m.hoverZone = ""
	m.lastWrong = 0
	m.latinStreak = 0
	m.hint = ""
	m.resetChartNavigation()
}

func (m *Model) openProgress() {
	m.screen = screenStats
	m.statsFromHome = true
	m.notice = ""
	m.hoverZone = ""
	m.tickID++
	m.resetChartNavigation()
	m.dismissToast()
}

func (m *Model) consumeSentenceEvents() {
	if m.run == nil || m.bank == nil {
		return
	}

	events := m.run.DrainEvents()
	if len(events) == 0 {
		return
	}

	for _, event := range events {
		m.bank.Complete(event.Sentence)
	}

	m.persistProgress()
}

func (m *Model) persistProgress() {
	if m.bank == nil {
		return
	}

	if err := m.bank.SaveProgress(); err != nil {
		m.progressSaveFailed = true
		return
	}

	m.progressSaveFailed = false
}

func tickCmd(runID, tickID int) tea.Cmd {
	return tea.Tick(tickInterval, func(time.Time) tea.Msg {
		return tickMsg{runID: runID, tickID: tickID}
	})
}
