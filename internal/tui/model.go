package tui

import (
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/classifier"
	"github.com/CMLKevin/pigeonmusewatch/internal/events"
	"github.com/CMLKevin/pigeonmusewatch/internal/tui/locale"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

// PaneKind identifies the top-level navigation mode.
type PaneKind int

const (
	PaneOverview PaneKind = iota
	PaneAll
	PaneAgent
)

// DetailTab identifies the active section inside the Full-Truth Detail View.
type DetailTab int

const (
	DetailTabAll DetailTab = iota
	DetailTabCommand
	DetailTabStdin
	DetailTabOutput
	DetailTabRaw
)

// AgentSummary aggregates state for one agent+session (or untagged+stream) card.
type AgentSummary struct {
	Key            string
	Agent          string
	Session        string
	Stream         string
	DisplayName    string
	Latest         *events.CommandRecord
	RunningCount   int
	FailureCount   int
	TotalCount     int
	LastActivity   time.Time
	LongestRunning *events.CommandRecord
	SparkBuckets   []int
}

// StatsSnapshot holds header-level telemetry computed incrementally.
type StatsSnapshot struct {
	TotalCount     int
	TodayCount     int
	LastHourCount  int
	FailedCount    int
	RunningCount   int
	FailureRatePct float64
	Slowest        *events.CommandRecord
	LongestRunning *events.CommandRecord
	SparkBuckets   []int
}

type tickMsg time.Time

// Options configures the TUI application.
type Options struct {
	LogDir         string
	LogPath        string
	StaleThreshold time.Duration
	Version        string
	Lang           locale.Lang
}

// Model is the Bubble Tea state machine for pigeonmusewatch.
type Model struct {
	logDir         string
	logPath        string
	version        string
	staleThreshold time.Duration
	loc            *locale.Bundle

	store       *events.Store
	tailer      *events.Tailer
	logExists   bool
	searchCache *OutputSearchCache

	// Layout & sizing
	width  int
	height int

	// Navigation & view toggles
	pane           PaneKind
	activeAgentKey string
	detailOpen     bool
	detailID       string
	detailTab      DetailTab
	detailVP       viewport.Model
	detailVPReady  bool
	helpOpen       bool

	// Live state
	now            time.Time
	spinIdx        int
	paused         bool
	pausedBuffered int
	follow         bool
	newestFirst    bool
	compact        bool
	absoluteTime   bool

	// Selection & expansion state
	overviewIdx int
	feedIdx     int
	feedScroll  int
	expandedIDs map[string]bool

	// Filter/search bar
	filterInput  textinput.Model
	filterActive bool
	query        FilterQuery

	// Cached derived projections
	allRecords  []*events.CommandRecord
	agentCards  []*AgentSummary
	visibleRecs []*events.CommandRecord
	stats       StatsSnapshot

	// Live output tailers for detail / inline running command
	stdoutTailer LiveFileTailer
	stderrTailer LiveFileTailer
	tailedRecID  string

	// Clickable header tab hitboxes (xStart, xEnd, pane, agentKey)
	tabZones []tabHitZone

	// Toast notification
	toastMsg   string
	toastUntil time.Time
}

type tabHitZone struct {
	xStart   int
	xEnd     int
	pane     PaneKind
	agentKey string
}

// NewModel initializes the pigeonmusewatch TUI model.
func NewModel(opts Options) *Model {
	if opts.StaleThreshold <= 0 {
		opts.StaleThreshold = 15 * time.Second
	}
	loc := locale.New(opts.Lang)
	store := events.NewStore(classifier.ClassifyDefault)
	tailer := events.NewTailer(opts.LogPath, store)

	ti := textinput.New()
	ti.Placeholder = loc.T(locale.KeyFilterPlaceholder)
	ti.CharLimit = 256
	ti.Width = 60

	m := &Model{
		logDir:         opts.LogDir,
		logPath:        opts.LogPath,
		version:        opts.Version,
		staleThreshold: opts.StaleThreshold,
		loc:            loc,
		store:          store,
		tailer:         tailer,
		searchCache:    NewOutputSearchCache(),
		pane:           PaneOverview,
		now:            time.Now(),
		follow:         true,
		newestFirst:    true,
		expandedIDs:    make(map[string]bool),
		filterInput:    ti,
		width:          120,
		height:         36,
	}

	// Perform an initial poll so data is ready immediately on first frame.
	_, exists, _ := m.tailer.Poll()
	m.logExists = exists
	m.store.RefreshLiveness(m.now)
	m.rebuildProjections()
	return m
}

// Init starts the periodic live-tail and animation ticker.
func (m *Model) Init() tea.Cmd {
	return tickCmd()
}

func tickCmd() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// Update handles Bubble Tea messages (ticks, keys, mouse, resize).
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width < 40 {
			m.width = 40
		}
		if m.height < 14 {
			m.height = 14
		}
		m.filterInput.Width = maxInt(24, m.width-24)
		m.syncDetailViewportSize()
		if m.detailOpen {
			m.refreshDetailContent(false)
		}
		return m, nil

	case tickMsg:
		m.now = time.Time(msg)
		m.spinIdx = (m.spinIdx + 1) % len(spinnerFrames)
		if !m.toastUntil.IsZero() && m.now.After(m.toastUntil) {
			m.toastMsg = ""
			m.toastUntil = time.Time{}
		}

		if !m.paused {
			applied, exists, _ := m.tailer.Poll()
			m.logExists = exists
			m.store.RefreshLiveness(m.now)
			if applied > 0 || m.spinIdx%5 == 0 {
				m.rebuildProjections()
				if applied > 0 && m.follow && !m.detailOpen {
					m.applyFollowSelection()
				}
			}
			// Live-tail stdout/stderr while viewing a command in Detail View.
			if m.detailOpen && m.detailID != "" {
				changed := m.pollDetailLiveOutput()
				if changed || m.spinIdx%2 == 0 {
					m.refreshDetailContent(changed && m.follow)
				}
			}
		}
		return m, tickCmd()

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if key == "ctrl+c" {
		return m, tea.Quit
	}

	// Filter / search input mode captures typing first.
	if m.filterActive {
		switch key {
		case "esc":
			m.filterActive = false
			m.filterInput.Blur()
			m.filterInput.SetValue("")
			m.query = ParseQuery("")
			m.rebuildProjections()
			return m, nil
		case "enter":
			m.filterActive = false
			m.filterInput.Blur()
			m.query = ParseQuery(m.filterInput.Value())
			m.rebuildProjections()
			return m, nil
		default:
			var cmd tea.Cmd
			m.filterInput, cmd = m.filterInput.Update(msg)
			m.query = ParseQuery(m.filterInput.Value())
			m.rebuildProjections()
			return m, cmd
		}
	}

	// Help overlay intercepts navigation until dismissed.
	if m.helpOpen {
		switch key {
		case "?", "esc", "q", "enter", " ":
			m.helpOpen = false
		}
		return m, nil
	}

	// Full-Truth Detail View mode.
	if m.detailOpen {
		return m.handleDetailKey(msg)
	}

	// Main pane keys.
	switch key {
	case "q":
		return m, tea.Quit
	case "?":
		m.helpOpen = true
		return m, nil
	case "/", "f":
		m.filterActive = true
		m.filterInput.Focus()
		if key == "f" && m.filterInput.Value() == "" {
			m.filterInput.Placeholder = m.loc.T(locale.KeyFilterPlaceholderQuick)
		}
		return m, textinput.Blink
	case "esc":
		if !m.query.Empty() {
			m.filterInput.SetValue("")
			m.query = ParseQuery("")
			m.rebuildProjections()
			m.setToast(m.loc.T(locale.KeyToastClearedFilters))
			return m, nil
		}
		if m.pane == PaneAgent {
			m.pane = PaneOverview
			return m, nil
		}
		return m, nil
	case "backspace":
		if m.pane == PaneAgent {
			m.pane = PaneOverview
			return m, nil
		}
		return m, nil

	// Pane switching: Tab / Shift+Tab / 1..9
	case "tab":
		m.cyclePane(1)
		return m, nil
	case "shift+tab":
		m.cyclePane(-1)
		return m, nil
	case "1":
		m.switchToPane(PaneOverview, "")
		return m, nil
	case "2":
		m.switchToPane(PaneAll, "")
		return m, nil
	case "3", "4", "5", "6", "7", "8", "9":
		idx := int(key[0] - '3')
		if idx >= 0 && idx < len(m.agentCards) {
			m.switchToPane(PaneAgent, m.agentCards[idx].Key)
		}
		return m, nil

	// Pause, follow, sort, density, timestamp toggles
	case "p":
		m.paused = !m.paused
		if !m.paused {
			applied, exists, _ := m.tailer.Poll()
			m.logExists = exists
			m.store.RefreshLiveness(m.now)
			m.rebuildProjections()
			if applied > 0 {
				m.setToast(m.loc.Tf(locale.KeyToastResumedEvents, applied))
			} else {
				m.setToast(m.loc.T(locale.KeyToastResumed))
			}
		} else {
			m.setToast(m.loc.T(locale.KeyToastPaused))
		}
		return m, nil
	case "F":
		m.follow = !m.follow
		if m.follow {
			m.applyFollowSelection()
			m.setToast(m.loc.T(locale.KeyToastFollowOn))
		} else {
			m.setToast(m.loc.T(locale.KeyToastFollowOff))
		}
		return m, nil
	case "o":
		m.newestFirst = !m.newestFirst
		m.rebuildProjections()
		if m.newestFirst {
			m.setToast(m.loc.T(locale.KeyToastOrderNewest))
		} else {
			m.setToast(m.loc.T(locale.KeyToastOrderOldest))
		}
		return m, nil
	case "d":
		m.compact = !m.compact
		if m.compact {
			m.setToast(m.loc.T(locale.KeyToastDensityCompact))
		} else {
			m.setToast(m.loc.T(locale.KeyToastDensityComfortable))
		}
		return m, nil
	case "t":
		m.absoluteTime = !m.absoluteTime
		if m.absoluteTime {
			m.setToast(m.loc.T(locale.KeyToastTimeAbsolute))
		} else {
			m.setToast(m.loc.T(locale.KeyToastTimeRelative))
		}
		return m, nil

	// Quick status/class filter cycle shortcuts
	case "s":
		m.cycleQuickStatusFilter()
		return m, nil
	case "c":
		m.cycleQuickClassFilter()
		return m, nil

	// Failure navigation
	case "n":
		m.jumpFailure(1)
		return m, nil
	case "N":
		m.jumpFailure(-1)
		return m, nil

	// Clipboard copy & export
	case "y":
		if rec := m.selectedRecord(); rec != nil {
			if err := CopyToClipboard(rec.Command); err != nil {
				m.setToast(m.loc.Tf(locale.KeyToastCopyFailed, m.copyErrMessage(err)))
			} else {
				m.setToast(m.loc.T(locale.KeyToastCopiedCmd))
			}
		}
		return m, nil
	case "Y":
		if rec := m.selectedRecord(); rec != nil {
			out := m.combinedOutputText(rec)
			if out == "" {
				m.setToast(m.loc.T(locale.KeyToastNoOutputToCopy))
			} else if err := CopyToClipboard(out); err != nil {
				m.setToast(m.loc.Tf(locale.KeyToastCopyFailed, m.copyErrMessage(err)))
			} else {
				m.setToast(m.loc.T(locale.KeyToastCopiedOutput))
			}
		}
		return m, nil
	case "E":
		m.runExport()
		return m, nil

	// Navigation within current pane
	case "j", "down":
		m.moveSelection(1)
		return m, nil
	case "k", "up":
		m.moveSelection(-1)
		return m, nil
	case "pgdown", "ctrl+d":
		m.moveSelection(8)
		return m, nil
	case "pgup", "ctrl+u":
		m.moveSelection(-8)
		return m, nil
	case "g", "home":
		m.jumpEdge(true)
		return m, nil
	case "G", "end":
		m.jumpEdge(false)
		return m, nil
	case "x", "right", "l":
		if m.pane != PaneOverview {
			if rec := m.selectedRecord(); rec != nil {
				m.expandedIDs[rec.ID] = !m.expandedIDs[rec.ID]
			}
		}
		return m, nil
	case "enter":
		if m.pane == PaneOverview {
			if m.overviewIdx >= 0 && m.overviewIdx < len(m.agentCards) {
				m.switchToPane(PaneAgent, m.agentCards[m.overviewIdx].Key)
			}
			return m, nil
		}
		if rec := m.selectedRecord(); rec != nil {
			m.openDetail(rec.ID)
		}
		return m, nil
	}

	return m, nil
}

func (m *Model) handleDetailKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc", "backspace", "q":
		m.detailOpen = false
		return m, nil
	case "?":
		m.helpOpen = true
		return m, nil
	case "1":
		m.detailTab = DetailTabAll
		m.refreshDetailContent(false)
		return m, nil
	case "2":
		m.detailTab = DetailTabCommand
		m.refreshDetailContent(false)
		return m, nil
	case "3":
		m.detailTab = DetailTabStdin
		m.refreshDetailContent(false)
		return m, nil
	case "4":
		m.detailTab = DetailTabOutput
		m.refreshDetailContent(false)
		return m, nil
	case "5":
		m.detailTab = DetailTabRaw
		m.refreshDetailContent(false)
		return m, nil
	case "tab", "]":
		m.detailTab = (m.detailTab + 1) % 5
		m.refreshDetailContent(false)
		return m, nil
	case "shift+tab", "[":
		m.detailTab = (m.detailTab + 4) % 5
		m.refreshDetailContent(false)
		return m, nil
	case "p":
		m.paused = !m.paused
		if m.paused {
			m.setToast(m.loc.T(locale.KeyToastDetailPaused))
		} else {
			m.setToast(m.loc.T(locale.KeyToastDetailResumed))
		}
		return m, nil
	case "F":
		m.follow = !m.follow
		if m.follow {
			m.detailVP.GotoBottom()
			m.setToast(m.loc.T(locale.KeyToastDetailFollowOn))
		} else {
			m.setToast(m.loc.T(locale.KeyToastDetailFollowOff))
		}
		return m, nil
	case "y":
		if rec := m.store.Get(m.detailID); rec != nil {
			if err := CopyToClipboard(rec.Command); err != nil {
				m.setToast(m.loc.Tf(locale.KeyToastCopyFailed, m.copyErrMessage(err)))
			} else {
				m.setToast(m.loc.T(locale.KeyToastCopiedCmd))
			}
		}
		return m, nil
	case "Y":
		if rec := m.store.Get(m.detailID); rec != nil {
			out := m.combinedOutputText(rec)
			if out == "" {
				m.setToast(m.loc.T(locale.KeyToastNoOutputToCopy))
			} else if err := CopyToClipboard(out); err != nil {
				m.setToast(m.loc.Tf(locale.KeyToastCopyFailed, m.copyErrMessage(err)))
			} else {
				m.setToast(m.loc.T(locale.KeyToastCopiedOutput))
			}
		}
		return m, nil
	case "j", "down":
		m.detailVP.ScrollDown(1)
		return m, nil
	case "k", "up":
		m.detailVP.ScrollUp(1)
		return m, nil
	case "pgdown", "ctrl+d", " ":
		m.detailVP.PageDown()
		return m, nil
	case "pgup", "ctrl+u":
		m.detailVP.PageUp()
		return m, nil
	case "g", "home":
		m.detailVP.GotoTop()
		return m, nil
	case "G", "end":
		m.detailVP.GotoBottom()
		return m, nil
	}
	var cmd tea.Cmd
	m.detailVP, cmd = m.detailVP.Update(msg)
	return m, cmd
}

func (m *Model) copyErrMessage(err error) string {
	if errors.Is(err, ErrNoClipboardTool) {
		return m.loc.T(locale.KeyToastNoClipboardTool)
	}
	return err.Error()
}

func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.helpOpen {
		if msg.Action == tea.MouseActionPress {
			m.helpOpen = false
		}
		return m, nil
	}

	if m.detailOpen {
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			m.detailVP.ScrollUp(3)
		case tea.MouseButtonWheelDown:
			m.detailVP.ScrollDown(3)
		}
		return m, nil
	}

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.moveSelection(-2)
		return m, nil
	case tea.MouseButtonWheelDown:
		m.moveSelection(2)
		return m, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		// Header tab click (row 0)
		if msg.Y == 0 {
			for _, z := range m.tabZones {
				if msg.X >= z.xStart && msg.X <= z.xEnd {
					m.switchToPane(z.pane, z.agentKey)
					return m, nil
				}
			}
		}
		// Approximate content clicks for Overview / Feed rows.
		headerRows := 3
		if m.filterActive || !m.query.Empty() {
			headerRows++
		}
		if m.pane == PaneAll && len(m.visibleRecs) > 0 {
			headerRows++ // column header row
		}
		if msg.Y >= headerRows {
			relY := msg.Y - headerRows
			if m.pane == PaneOverview {
				cardHeight := 5
				if m.compact {
					cardHeight = 1
				}
				clicked := relY / cardHeight
				if clicked >= 0 && clicked < len(m.agentCards) {
					if m.overviewIdx == clicked {
						m.switchToPane(PaneAgent, m.agentCards[clicked].Key)
					} else {
						m.overviewIdx = clicked
					}
				}
			} else if len(m.visibleRecs) > 0 {
				// Click in feed list selects item.
				rowsPerItem := 2
				if m.compact {
					rowsPerItem = 1
				}
				idx := m.feedScroll + relY/rowsPerItem
				if idx >= 0 && idx < len(m.visibleRecs) {
					if m.feedIdx == idx {
						m.openDetail(m.visibleRecs[idx].ID)
					} else {
						m.feedIdx = idx
						m.follow = false
					}
				}
			}
		}
	}
	return m, nil
}

func (m *Model) switchToPane(pane PaneKind, agentKey string) {
	m.pane = pane
	m.activeAgentKey = agentKey
	m.feedIdx = 0
	m.feedScroll = 0
	m.rebuildProjections()
	if m.follow {
		m.applyFollowSelection()
	}
}

func (m *Model) cyclePane(delta int) {
	type target struct {
		pane PaneKind
		key  string
	}
	targets := []target{
		{PaneOverview, ""},
		{PaneAll, ""},
	}
	limit := minInt(len(m.agentCards), 7)
	for i := 0; i < limit; i++ {
		targets = append(targets, target{PaneAgent, m.agentCards[i].Key})
	}
	cur := 0
	for i, t := range targets {
		if t.pane == m.pane && t.key == m.activeAgentKey {
			cur = i
			break
		}
	}
	next := (cur + delta + len(targets)) % len(targets)
	m.switchToPane(targets[next].pane, targets[next].key)
}

func (m *Model) moveSelection(delta int) {
	if m.pane == PaneOverview {
		if len(m.agentCards) == 0 {
			return
		}
		m.overviewIdx = clampInt(m.overviewIdx+delta, 0, len(m.agentCards)-1)
		return
	}
	if len(m.visibleRecs) == 0 {
		return
	}
	m.feedIdx = clampInt(m.feedIdx+delta, 0, len(m.visibleRecs)-1)
	if delta != 0 {
		m.follow = false
	}
}

func (m *Model) jumpEdge(top bool) {
	if m.pane == PaneOverview {
		if top {
			m.overviewIdx = 0
		} else if len(m.agentCards) > 0 {
			m.overviewIdx = len(m.agentCards) - 1
		}
		return
	}
	if len(m.visibleRecs) == 0 {
		return
	}
	if top {
		m.feedIdx = 0
		m.feedScroll = 0
	} else {
		m.feedIdx = len(m.visibleRecs) - 1
	}
}

func (m *Model) applyFollowSelection() {
	if len(m.visibleRecs) == 0 {
		m.feedIdx = 0
		m.feedScroll = 0
		return
	}
	if m.newestFirst {
		m.feedIdx = 0
		m.feedScroll = 0
	} else {
		m.feedIdx = len(m.visibleRecs) - 1
	}
}

func (m *Model) jumpFailure(dir int) {
	if m.pane == PaneOverview {
		n := len(m.agentCards)
		if n == 0 {
			return
		}
		for step := 1; step <= n; step++ {
			idx := (m.overviewIdx + dir*step + n) % n
			if m.agentCards[idx].FailureCount > 0 {
				m.overviewIdx = idx
				m.setToast(m.loc.Tf(locale.KeyToastJumpAgentFail, m.agentCards[idx].DisplayName, m.agentCards[idx].FailureCount))
				return
			}
		}
		m.setToast(m.loc.T(locale.KeyToastNoAgentFailures))
		return
	}

	n := len(m.visibleRecs)
	if n == 0 {
		return
	}
	for step := 1; step <= n; step++ {
		idx := (m.feedIdx + dir*step + n) % n
		if m.visibleRecs[idx].Status() == events.StatusFailed {
			m.feedIdx = idx
			m.follow = false
			m.setToast(m.loc.Tf(locale.KeyToastJumpCmdFail, idx+1, m.visibleRecs[idx].ExitCode))
			return
		}
	}
	m.setToast(m.loc.T(locale.KeyToastNoCmdFailures))
}

func (m *Model) cycleQuickStatusFilter() {
	order := []string{"", "status:running", "status:fail", "status:ok"}
	cur := strings.TrimSpace(m.filterInput.Value())
	next := order[1]
	for i, opt := range order {
		if cur == opt {
			next = order[(i+1)%len(order)]
			break
		}
	}
	m.filterInput.SetValue(next)
	m.query = ParseQuery(next)
	m.rebuildProjections()
	if next == "" {
		m.setToast(m.loc.T(locale.KeyToastStatusFilterAll))
	} else {
		m.setToast(m.loc.Tf(locale.KeyToastFilterApplied, next))
	}
}

func (m *Model) cycleQuickClassFilter() {
	order := append([]string{""}, classifier.AllClasses...)
	cur := strings.TrimSpace(m.filterInput.Value())
	curClass := strings.TrimPrefix(cur, "class:")
	nextIdx := 1
	if cur == "" {
		nextIdx = 1
	} else if strings.HasPrefix(cur, "class:") {
		for i, c := range order {
			if c == curClass {
				nextIdx = (i + 1) % len(order)
				break
			}
		}
	}
	nextVal := ""
	if order[nextIdx] != "" {
		nextVal = "class:" + order[nextIdx]
	}
	m.filterInput.SetValue(nextVal)
	m.query = ParseQuery(nextVal)
	m.rebuildProjections()
	if nextVal == "" {
		m.setToast(m.loc.T(locale.KeyToastClassFilterAll))
	} else {
		m.setToast(m.loc.Tf(locale.KeyToastFilterApplied, nextVal))
	}
}

func (m *Model) selectedRecord() *events.CommandRecord {
	if m.pane == PaneOverview {
		if m.overviewIdx >= 0 && m.overviewIdx < len(m.agentCards) {
			return m.agentCards[m.overviewIdx].Latest
		}
		return nil
	}
	if m.feedIdx >= 0 && m.feedIdx < len(m.visibleRecs) {
		return m.visibleRecs[m.feedIdx]
	}
	return nil
}

func (m *Model) openDetail(id string) {
	m.detailOpen = true
	m.detailID = id
	m.detailTab = DetailTabAll
	m.syncDetailViewportSize()
	m.resetDetailTailers(id)
	m.pollDetailLiveOutput()
	m.refreshDetailContent(false)
	m.detailVP.GotoTop()
}

func (m *Model) syncDetailViewportSize() {
	vpW := maxInt(36, m.width-2)
	vpH := maxInt(6, m.height-11)
	if !m.detailVPReady {
		m.detailVP = viewport.New(vpW, vpH)
		m.detailVPReady = true
	} else {
		m.detailVP.Width = vpW
		m.detailVP.Height = vpH
	}
}

func (m *Model) resetDetailTailers(id string) {
	rec := m.store.Get(id)
	if rec == nil {
		return
	}
	if m.tailedRecID != id {
		m.tailedRecID = id
		m.stdoutTailer.Reset(rec.LiveStdoutPath(m.logDir))
		m.stderrTailer.Reset(rec.LiveStderrPath(m.logDir))
	}
}

func (m *Model) pollDetailLiveOutput() bool {
	rec := m.store.Get(m.detailID)
	if rec == nil {
		return false
	}
	m.stdoutTailer.Reset(rec.LiveStdoutPath(m.logDir))
	m.stderrTailer.Reset(rec.LiveStderrPath(m.logDir))
	c1 := m.stdoutTailer.Poll()
	c2 := m.stderrTailer.Poll()
	return c1 || c2
}

func (m *Model) refreshDetailContent(scrollBottom bool) {
	rec := m.store.Get(m.detailID)
	if rec == nil {
		m.detailVP.SetContent(m.loc.T(locale.KeyDetailUnavailable))
		return
	}
	content := m.renderDetailBody(rec)
	m.detailVP.SetContent(content)
	if scrollBottom {
		m.detailVP.GotoBottom()
	}
}

func (m *Model) combinedOutputText(rec *events.CommandRecord) string {
	var parts []string
	if so, _, ok := ReadPayloadFormattedLocalized(rec.LiveStdoutPath(m.logDir), 0, m.loc); ok && so != "" {
		parts = append(parts, so)
	}
	if se, _, ok := ReadPayloadFormattedLocalized(rec.LiveStderrPath(m.logDir), 0, m.loc); ok && se != "" {
		if len(parts) > 0 {
			parts = append(parts, "\n--- stderr ---\n"+se)
		} else {
			parts = append(parts, se)
		}
	}
	return strings.Join(parts, "")
}

func (m *Model) runExport() {
	scope := "all"
	recs := m.visibleRecs
	if m.pane == PaneOverview {
		recs = m.filteredRecords("")
		scope = "overview"
	} else if m.pane == PaneAgent {
		scope = m.activeAgentKey
	}
	mdPath, _, err := ExportViewLocalized(m.logDir, scope, recs, m.loc)
	if err != nil {
		m.setToast(m.loc.Tf(locale.KeyToastExportFailed, err.Error()))
		return
	}
	m.setToast(m.loc.Tf(locale.KeyToastExported, mdPath))
}

func (m *Model) setToast(msg string) {
	m.toastMsg = msg
	m.toastUntil = m.now.Add(4 * time.Second)
}

func (m *Model) rebuildProjections() {
	m.allRecords = m.store.Records()
	m.stats = computeStats(m.allRecords, m.now)
	m.agentCards = m.buildAgentCards()

	if m.pane == PaneAgent {
		m.visibleRecs = m.filteredRecords(m.activeAgentKey)
	} else {
		m.visibleRecs = m.filteredRecords("")
	}

	if m.overviewIdx >= len(m.agentCards) {
		m.overviewIdx = maxInt(0, len(m.agentCards)-1)
	}
	if m.feedIdx >= len(m.visibleRecs) {
		m.feedIdx = maxInt(0, len(m.visibleRecs)-1)
	}
}

func (m *Model) filteredRecords(agentKey string) []*events.CommandRecord {
	var out []*events.CommandRecord
	for _, r := range m.allRecords {
		if agentKey != "" && r.AgentKey() != agentKey {
			continue
		}
		if !m.query.Matches(r, m.logDir, m.searchCache) {
			continue
		}
		out = append(out, r)
	}
	if m.newestFirst {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

func (m *Model) buildAgentCards() []*AgentSummary {
	byKey := make(map[string]*AgentSummary)
	var keys []string

	hourStart := m.now.Add(-60 * time.Minute)
	const bucketCount = 12

	for _, r := range m.allRecords {
		if !m.query.Empty() && !m.query.Matches(r, m.logDir, m.searchCache) {
			continue
		}
		k := r.AgentKey()
		card, exists := byKey[k]
		if !exists {
			card = &AgentSummary{
				Key:          k,
				Agent:        r.Agent,
				Session:      r.Session,
				Stream:       r.Stream,
				DisplayName:  r.AgentDisplayName(),
				SparkBuckets: make([]int, bucketCount),
			}
			byKey[k] = card
			keys = append(keys, k)
		}
		card.TotalCount++
		card.Latest = r
		act := r.StartTime
		if !r.EndTime.IsZero() && r.EndTime.After(act) {
			act = r.EndTime
		}
		if act.After(card.LastActivity) {
			card.LastActivity = act
		}
		switch r.Status() {
		case events.StatusRunning:
			card.RunningCount++
			if card.LongestRunning == nil || r.Elapsed(m.now) > card.LongestRunning.Elapsed(m.now) {
				card.LongestRunning = r
			}
		case events.StatusFailed:
			card.FailureCount++
		}
		if !r.StartTime.IsZero() && !r.StartTime.Before(hourStart) {
			b := int(r.StartTime.Sub(hourStart) / (5 * time.Minute))
			if b >= 0 && b < bucketCount {
				card.SparkBuckets[b]++
			}
		}
	}

	cards := make([]*AgentSummary, 0, len(keys))
	for _, k := range keys {
		cards = append(cards, byKey[k])
	}

	// Running agents first, then most recently active.
	sort.Slice(cards, func(i, j int) bool {
		ri := cards[i].RunningCount > 0
		rj := cards[j].RunningCount > 0
		if ri != rj {
			return ri
		}
		if !cards[i].LastActivity.Equal(cards[j].LastActivity) {
			return cards[i].LastActivity.After(cards[j].LastActivity)
		}
		return cards[i].DisplayName < cards[j].DisplayName
	})

	return cards
}

func computeStats(records []*events.CommandRecord, now time.Time) StatsSnapshot {
	st := StatsSnapshot{
		TotalCount:   len(records),
		SparkBuckets: make([]int, 12),
	}
	y, mo, d := now.Date()
	loc := now.Location()
	dayStart := time.Date(y, mo, d, 0, 0, 0, 0, loc)
	hourStart := now.Add(-60 * time.Minute)

	var completedCount int
	for _, r := range records {
		if !r.StartTime.IsZero() {
			if !r.StartTime.Before(dayStart) {
				st.TodayCount++
			}
			if !r.StartTime.Before(hourStart) {
				st.LastHourCount++
				b := int(r.StartTime.Sub(hourStart) / (5 * time.Minute))
				if b >= 0 && b < len(st.SparkBuckets) {
					st.SparkBuckets[b]++
				}
			}
		}
		switch r.Status() {
		case events.StatusRunning:
			st.RunningCount++
			if st.LongestRunning == nil || r.Elapsed(now) > st.LongestRunning.Elapsed(now) {
				st.LongestRunning = r
			}
		case events.StatusFailed:
			st.FailedCount++
			completedCount++
		case events.StatusOK:
			completedCount++
		}
		if r.HasEnd {
			if st.Slowest == nil || r.DurationMS > st.Slowest.DurationMS {
				st.Slowest = r
			}
		}
	}

	if completedCount > 0 {
		st.FailureRatePct = (float64(st.FailedCount) * 100.0) / float64(completedCount)
	}
	return st
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
