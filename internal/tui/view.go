package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/classifier"
	"github.com/CMLKevin/pigeonmusewatch/internal/events"
	"github.com/CMLKevin/pigeonmusewatch/internal/tui/locale"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

const (
	statusColWidth = 6
	timeColWidth   = 9
	agentColWidth  = 16
)

type globalColLayout struct {
	statusW int
	timeW   int
	agentW  int
	classW  int
	durW    int
	ioW     int
}

// View renders the complete TUI frame.
func (m *Model) View() string {
	if m.helpOpen {
		return m.renderHelpOverlay()
	}

	var sections []string
	sections = append(sections, m.renderHeaderBar())
	sections = append(sections, m.renderStatsStrip())

	if m.filterActive || !m.query.Empty() {
		sections = append(sections, m.renderFilterBar())
	}

	bodyHeight := m.height - len(sections) - 1 // leave 1 line for footer
	if bodyHeight < 5 {
		bodyHeight = 5
	}

	if m.detailOpen {
		sections = append(sections, m.renderDetailScreen(bodyHeight))
	} else {
		switch m.pane {
		case PaneOverview:
			sections = append(sections, m.renderOverviewPane(bodyHeight))
		case PaneAll:
			sections = append(sections, m.renderFeedPane(bodyHeight, nil))
		case PaneAgent:
			sections = append(sections, m.renderFeedPane(bodyHeight, m.findAgentCard(m.activeAgentKey)))
		}
	}

	sections = append(sections, m.renderFooter())
	return strings.Join(sections, "\n")
}

func (m *Model) renderHeaderBar() string {
	m.tabZones = nil
	brand := styleBrand.Render("pigeonmusewatch")

	var live string
	if m.paused {
		live = stylePausedBadge.Render(m.loc.T(locale.KeyBadgePaused))
	} else {
		live = styleLiveBadge.Render(m.loc.T(locale.KeyBadgeLive))
	}

	var tabs []string
	cursorX := lipgloss.Width(brand) + 1

	addTab := func(label string, pane PaneKind, agentKey string) {
		active := m.pane == pane && m.activeAgentKey == agentKey && !m.detailOpen
		var rendered string
		if active {
			rendered = styleTabActive.Render(label)
		} else {
			rendered = styleTabInactive.Render(label)
		}
		w := lipgloss.Width(rendered)
		m.tabZones = append(m.tabZones, tabHitZone{
			xStart:   cursorX,
			xEnd:     cursorX + w - 1,
			pane:     pane,
			agentKey: agentKey,
		})
		cursorX += w + 1
		tabs = append(tabs, rendered)
	}

	addTab(m.loc.T(locale.KeyTabOverview), PaneOverview, "")
	addTab(m.loc.T(locale.KeyTabAll), PaneAll, "")

	maxAgentTabs := minInt(len(m.agentCards), 7)
	maxTabX := m.width - lipgloss.Width(live) - 2
	for i := 0; i < maxAgentTabs; i++ {
		c := m.agentCards[i]
		shortName := truncateText(c.DisplayName, 18)
		dot := ""
		if c.RunningCount > 0 {
			dot = "● "
		}
		lbl := fmt.Sprintf("%d:%s%s", i+3, dot, shortName)
		// Account for tab horizontal padding (2 cols) and trailing separator (1 col).
		tabW := runewidth.StringWidth(lbl) + 2
		if cursorX+tabW > maxTabX {
			break
		}
		addTab(lbl, PaneAgent, c.Key)
	}

	left := brand + " " + strings.Join(tabs, " ")
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(live)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + live
}

func (m *Model) renderStatsStrip() string {
	spark := RenderSparkline(m.stats.SparkBuckets)

	runningPart := styleMuted.Render(m.loc.T(locale.KeyStatsRunningZero))
	if m.stats.RunningCount > 0 {
		spin := spinnerFrames[m.spinIdx]
		lr := m.stats.LongestRunning
		extra := ""
		if lr != nil {
			el := FormatDuration(lr.Elapsed(m.now))
			stale := m.staleDuration(lr)
			if stale >= m.staleThreshold {
				extra = m.loc.Tf(locale.KeyStatsLongestStale, el, FormatDuration(stale))
			} else {
				extra = m.loc.Tf(locale.KeyStatsLongest, el, truncateText(lr.AgentDisplayName(), 16))
			}
		}
		runningPart = styleStatusRn.Render(m.loc.Tf(locale.KeyStatsRunning, spin, m.stats.RunningCount, extra))
	}

	failPart := styleMuted.Render(m.loc.Tf(locale.KeyStatsFailures, 0, 0.0))
	if m.stats.FailedCount > 0 {
		failPart = styleStatusEr.Render(m.loc.Tf(locale.KeyStatsFailures, m.stats.FailedCount, m.stats.FailureRatePct))
	}

	sep := "  │  "
	maxInnerW := maxInt(20, m.width-2)

	parts := []string{
		m.loc.Tf(locale.KeyStatsCounts, m.stats.LastHourCount, m.stats.TodayCount, m.stats.TotalCount),
		failPart,
		runningPart,
	}
	activityPart := m.loc.T(locale.KeyStatsActivity) + spark
	if lipgloss.Width(strings.Join(append(parts, activityPart), sep)) <= maxInnerW {
		parts = append(parts, activityPart)
	}
	if m.stats.Slowest != nil {
		slowPart := styleMuted.Render(m.loc.Tf(locale.KeyStatsSlowest, FormatDuration(time.Duration(m.stats.Slowest.DurationMS)*time.Millisecond)))
		if lipgloss.Width(strings.Join(append(parts, slowPart), sep)) <= maxInnerW {
			parts = append(parts, slowPart)
		}
	}
	if mal := m.store.MalformedLines(); mal > 0 {
		malPart := styleStatusLg.Render(m.loc.Tf(locale.KeyStatsSkippedBadJSONL, mal))
		if lipgloss.Width(strings.Join(append(parts, malPart), sep)) <= maxInnerW {
			parts = append(parts, malPart)
		}
	}

	line := strings.Join(parts, sep)
	return styleStatsBar.Width(m.width).MaxHeight(1).Render(line)
}

func (m *Model) renderFilterBar() string {
	prefix := styleSectionTitle.Render(m.loc.T(locale.KeyFilterPrefix))
	var bar string
	if m.filterActive {
		bar = prefix + m.filterInput.View()
	} else {
		bar = prefix + styleBold.Render(m.query.Raw) + styleMuted.Render(m.loc.T(locale.KeyFilterHint))
	}
	if m.query.RegexErr != "" {
		bar += "  " + styleStatusEr.Render(m.loc.Tf(locale.KeyFilterRegexErr, m.query.RegexErr))
	}
	return lipgloss.NewStyle().Padding(0, 1).Width(m.width).MaxHeight(1).Render(bar)
}

// renderOverviewPane draws the calm, Muse-inspired Agent Cards dashboard.
func (m *Model) renderOverviewPane(height int) string {
	if !m.logExists && len(m.agentCards) == 0 {
		return m.renderEmptyState(height,
			m.loc.T(locale.KeyEmptyWaitingTitle),
			m.loc.Tf(locale.KeyEmptyWaitingBody, m.logPath),
		)
	}
	if len(m.agentCards) == 0 {
		if !m.query.Empty() {
			return m.renderEmptyState(height, m.loc.T(locale.KeyEmptyNoAgentsFilterTitle), m.loc.T(locale.KeyEmptyNoAgentsFilterBody))
		}
		return m.renderEmptyState(height, m.loc.T(locale.KeyEmptyNoCommandsTitle), m.loc.Tf(locale.KeyEmptyWatchingPath, m.logPath))
	}

	var lines []string
	titlePart := styleSectionTitle.Render(m.loc.Tf(locale.KeyOverviewTitle, len(m.agentCards)))
	hintsAvail := maxInt(0, m.width-1-lipgloss.Width(titlePart))
	hintsPart := ""
	if hintsAvail > 4 {
		hintsPart = styleMuted.Render(truncateText(m.loc.T(locale.KeyOverviewHints), hintsAvail))
	}
	lines = append(lines, " "+titlePart+hintsPart)

	avail := height - 2
	if avail < 3 {
		avail = 3
	}

	cardLinesPerItem := 5
	if m.compact {
		cardLinesPerItem = 1
	}
	maxVisible := maxInt(1, avail/cardLinesPerItem)
	start := 0
	if m.overviewIdx >= maxVisible {
		start = m.overviewIdx - maxVisible + 1
	}
	end := minInt(len(m.agentCards), start+maxVisible)

	cardW := maxInt(40, m.width-4)
	for i := start; i < end; i++ {
		c := m.agentCards[i]
		selected := i == m.overviewIdx
		if m.compact {
			lines = append(lines, m.renderCompactAgentRow(c, selected, m.width))
		} else {
			lines = append(lines, m.renderMuseAgentCard(c, selected, cardW))
		}
	}

	if end < len(m.agentCards) {
		lines = append(lines, styleDim.Render(m.loc.Tf(locale.KeyOverviewMoreCards, len(m.agentCards)-end)))
	}

	return padToHeight(strings.Join(lines, "\n"), height)
}

func (m *Model) renderMuseAgentCard(c *AgentSummary, selected bool, cardW int) string {
	latest := c.Latest
	icon := styleStatusOK.Render("✓")
	statusLabel := styleMuted.Render(m.loc.T(locale.KeyStatusIdle))
	if c.RunningCount > 0 {
		icon = styleStatusRn.Render(spinnerFrames[m.spinIdx])
		el := FormatDuration(c.LongestRunning.Elapsed(m.now))
		stale := m.staleDuration(c.LongestRunning)
		if stale >= m.staleThreshold {
			statusLabel = styleStaleBadge.Render(m.loc.Tf(locale.KeyStatusStaleNoOutput, FormatDuration(stale))) +
				" " + styleStatusLg.Render(m.loc.Tf(locale.KeyStatusRunningLower, el))
		} else if c.LongestRunning.Elapsed(m.now) >= 5*time.Second {
			statusLabel = styleStatusLg.Render(m.loc.Tf(locale.KeyStatusRunningElapsed, el))
		} else {
			statusLabel = styleStatusRn.Render(m.loc.Tf(locale.KeyStatusRunningElapsed, el))
		}
	} else if latest != nil && latest.Status() == events.StatusFailed {
		icon = styleStatusEr.Render("✗")
		statusLabel = styleStatusEr.Render(m.loc.Tf(locale.KeyStatusFailedExit, latest.ExitCode))
	} else if c.FailureCount > 0 {
		statusLabel = styleStatusLg.Render(m.loc.Tf(locale.KeyFailCount, c.FailureCount))
	}

	// Inner width of boxStyle.Width(cardW) with Padding(0, 1) is cardW - 2.
	innerW := maxInt(30, cardW-2)

	friendlyTitle := m.friendlyCommandTitle(latest)
	agentBadge := AgentBadge(truncateText(c.DisplayName, 22))
	when := padLeftWidth(m.formatTime(c.LastActivity), timeColWidth)
	spark := RenderSparkline(c.SparkBuckets)
	cmdCount := padLeftWidth(m.loc.Tf(locale.KeyCmdCount, c.TotalCount), 9)

	metaRight := fmt.Sprintf("%s  %s  %s", spark, cmdCount, styleMuted.Render(when))
	if c.FailureCount > 0 {
		metaRight = styleStatusEr.Render(m.loc.Tf(locale.KeyFailCount, c.FailureCount)) + "  " + metaRight
	}

	// Compute exact available display width for the title so row1 never wraps.
	fixedRow1W := lipgloss.Width(icon) + 1 + 2 + lipgloss.Width(agentBadge) + 2 + lipgloss.Width(metaRight)
	availTitleW := maxInt(8, innerW-fixedRow1W)
	titleLineLeft := fmt.Sprintf("%s %s  %s", icon, styleBold.Render(truncateText(friendlyTitle, availTitleW)), agentBadge)
	gap := innerW - lipgloss.Width(titleLineLeft) - lipgloss.Width(metaRight)
	if gap < 1 {
		gap = 1
	}
	row1 := titleLineLeft + strings.Repeat(" ", gap) + metaRight

	// Line 2: calm plain-language activity + class badge + live status.
	row2Prefix := "  " + statusLabel
	if latest != nil {
		clsBadge := ClassBadge(latest.Class)
		row2Prefix += "  " + clsBadge + "  "
		availActW := maxInt(8, innerW-lipgloss.Width(row2Prefix))
		dispCmd := m.displayCommand(latest)
		if latest.Label != "" {
			human := m.humanizeCommand(dispCmd, latest.Class, latest.Interactive)
			if human == dispCmd {
				row2Prefix += styleMuted.Render(truncateText(dispCmd, availActW))
			} else {
				humanTrunc := truncateText(human, maxInt(8, availActW/2))
				remW := availActW - runewidth.StringWidth(humanTrunc) - 4
				if remW >= 8 {
					cmdSnip := truncateText(dispCmd, remW)
					row2Prefix += styleMuted.Render(humanTrunc) + "  " + styleDim.Render("· "+cmdSnip)
				} else {
					row2Prefix += styleMuted.Render(truncateText(human, availActW))
				}
			}
		} else {
			row2Prefix += styleMuted.Render(truncateText(dispCmd, availActW))
		}
	}
	row2 := row2Prefix

	// Line 3: if actively running, show live last output snippet or silent duration.
	body := row1 + "\n" + row2
	if c.RunningCount > 0 && c.LongestRunning != nil {
		outInfo := InspectLiveOutputActivity(m.logDir, c.LongestRunning)
		var liveText string
		if outInfo.HasOutput {
			liveText = m.loc.Tf(locale.KeyLiveOutput, FormatBytes(outInfo.Bytes), FormatRelativeLocalized(outInfo.LastByteAt, m.now, m.loc))
		} else {
			liveText = m.loc.Tf(locale.KeyNoOutputYet, FormatRelativeLocalized(c.LongestRunning.StartTime, m.now, m.loc))
		}
		body += "\n" + styleDim.Render(truncateText(liveText, innerW))
	}

	boxStyle := styleCard
	if c.RunningCount > 0 {
		if selected {
			boxStyle = styleCardRunningSel
		} else {
			boxStyle = styleCardRunning
		}
	} else if selected {
		boxStyle = styleCardSelected
	}
	return boxStyle.Width(cardW).Render(body)
}

func (m *Model) renderCompactAgentRow(c *AgentSummary, selected bool, width int) string {
	icon := styleStatusOK.Render("✓")
	if c.RunningCount > 0 {
		icon = styleStatusRn.Render(spinnerFrames[m.spinIdx])
	} else if c.Latest != nil && c.Latest.Status() == events.StatusFailed {
		icon = styleStatusEr.Render("✗")
	}

	agentCol := AgentBadge(fitWidth(c.DisplayName, 22))
	cmdCol := padLeftWidth(m.loc.Tf(locale.KeyCmdCountShort, c.TotalCount), 8)
	sparkCol := RenderSparkline(c.SparkBuckets)
	timeCol := styleMuted.Render(padLeftWidth(truncateText(m.formatTime(c.LastActivity), timeColWidth), timeColWidth))

	rightPart := fmt.Sprintf("  %s  %s  %s", cmdCol, sparkCol, timeCol)
	leftPrefix := fmt.Sprintf(" %s %s  ", icon, agentCol)
	titleW := maxInt(10, width-lipgloss.Width(leftPrefix)-lipgloss.Width(rightPart)-1)
	titleCol := fitWidth(m.friendlyCommandTitle(c.Latest), titleW)

	line := leftPrefix + titleCol + rightPart
	if selected {
		return styleRowSelected.Width(width).Render(line)
	}
	return line
}

// renderFeedPane draws either the Global All feed (agentCard == nil) or a
// Per-Agent Timeline view (agentCard != nil), including Running-Now banner and inline expand.
func (m *Model) renderFeedPane(height int, agentCard *AgentSummary) string {
	var blocks []string

	// Agent header banner when inside a per-agent timeline pane.
	if agentCard != nil {
		hdr := fmt.Sprintf("%s  %s  %s",
			AgentBadge(agentCard.DisplayName),
			RenderSparkline(agentCard.SparkBuckets),
			m.loc.Tf(locale.KeyCmdCount, agentCard.TotalCount),
		)
		if agentCard.RunningCount > 0 {
			hdr += "  " + styleStatusRn.Render(m.loc.Tf(locale.KeyAgentHeaderRunning, spinnerFrames[m.spinIdx], agentCard.RunningCount))
		}
		if agentCard.FailureCount > 0 {
			hdr += "  " + styleStatusEr.Render(m.loc.Tf(locale.KeyAgentHeaderFailed, agentCard.FailureCount))
		}
		remW := maxInt(0, m.width-1-lipgloss.Width(hdr))
		if remW > 4 {
			hdr += styleMuted.Render(truncateText(m.loc.T(locale.KeyAgentHeaderHints), remW))
		}
		blocks = append(blocks, " "+hdr)
	}

	// Collect running commands in the current scope for the Running-Now banner.
	var running []*events.CommandRecord
	for _, r := range m.visibleRecs {
		if r.Status() == events.StatusRunning {
			running = append(running, r)
		}
	}
	if len(running) > 0 {
		blocks = append(blocks, m.renderRunningBanner(running))
	}

	isTimeline := agentCard != nil
	var layout globalColLayout
	if !isTimeline && len(m.visibleRecs) > 0 {
		layout = m.computeGlobalColLayout(m.visibleRecs)
		blocks = append(blocks, m.renderGlobalColumnHeader(layout))
	}

	usedLines := 0
	for _, b := range blocks {
		usedLines += strings.Count(b, "\n") + 1
	}
	listHeight := height - usedLines
	if listHeight < 4 {
		listHeight = 4
	}

	if len(m.visibleRecs) == 0 {
		msg := m.loc.T(locale.KeyFeedEmptyView)
		if !m.logExists {
			msg = m.loc.Tf(locale.KeyFeedEmptyWaiting, m.logPath)
		} else if !m.query.Empty() {
			msg = m.loc.Tf(locale.KeyFeedEmptyFilter, m.query.Raw)
		}
		blocks = append(blocks, m.renderEmptyState(listHeight, msg, m.loc.T(locale.KeyFeedEmptyHint)))
		return padToHeight(strings.Join(blocks, "\n"), height)
	}

	// Keep feedScroll aligned with feedIdx.
	rowsPerItem := 2
	if m.compact {
		rowsPerItem = 1
	}
	visibleCapacity := maxInt(1, listHeight/rowsPerItem)
	if m.feedIdx < m.feedScroll {
		m.feedScroll = m.feedIdx
	}
	if m.feedIdx >= m.feedScroll+visibleCapacity {
		m.feedScroll = m.feedIdx - visibleCapacity + 1
	}

	var rows []string
	linesUsed := 0

	for i := m.feedScroll; i < len(m.visibleRecs) && linesUsed < listHeight; i++ {
		rec := m.visibleRecs[i]
		selected := i == m.feedIdx
		expanded := m.expandedIDs[rec.ID]

		var rendered string
		if isTimeline {
			rendered = m.renderTimelineStep(rec, selected, expanded, i == len(m.visibleRecs)-1)
		} else {
			rendered = m.renderGlobalRow(rec, selected, expanded, layout)
		}
		h := strings.Count(rendered, "\n") + 1
		if linesUsed+h > listHeight && linesUsed > 0 {
			break
		}
		rows = append(rows, rendered)
		linesUsed += h
	}

	blocks = append(blocks, strings.Join(rows, "\n"))
	return padToHeight(strings.Join(blocks, "\n"), height)
}

func (m *Model) computeGlobalColLayout(recs []*events.CommandRecord) globalColLayout {
	l := globalColLayout{
		statusW: statusColWidth,
		timeW:   timeColWidth,
		agentW:  agentColWidth,
		classW:  maxInt(8, runewidth.StringWidth(m.loc.T(locale.KeyColClass))),
		durW:    maxInt(7, runewidth.StringWidth(m.loc.T(locale.KeyColDuration))),
		ioW:     maxInt(4, runewidth.StringWidth(m.loc.T(locale.KeyColIO))),
	}
	for _, r := range recs {
		if w := lipgloss.Width(ClassBadge(r.Class)); w > l.classW {
			l.classW = w
		}
		if w := lipgloss.Width(m.renderDurationToken(r)); w > l.durW {
			l.durW = w
		}
		if w := lipgloss.Width(m.renderPayloadBadges(r)); w > l.ioW {
			l.ioW = w
		}
	}
	return l
}

func (m *Model) renderGlobalColumnHeader(l globalColLayout) string {
	line := fmt.Sprintf("  %s %s %s %s %s %s %s",
		fitWidth(m.loc.T(locale.KeyColStatus), l.statusW),
		fitWidth(m.loc.T(locale.KeyColTime), l.timeW),
		fitWidth(m.loc.T(locale.KeyColAgent), l.agentW),
		fitWidth(m.loc.T(locale.KeyColClass), l.classW),
		padLeftWidth(truncateText(m.loc.T(locale.KeyColDuration), l.durW), l.durW),
		fitWidth(m.loc.T(locale.KeyColIO), l.ioW),
		m.loc.T(locale.KeyColCommand),
	)
	return styleColHeader.Render(truncateText(line, maxInt(20, m.width-1)))
}

func (m *Model) renderRunningBanner(running []*events.CommandRecord) string {
	bannerW := maxInt(40, m.width-4)
	innerW := maxInt(30, bannerW-2)
	anyStale := false
	var lines []string
	maxShow := minInt(len(running), 3)
	for i := 0; i < maxShow; i++ {
		r := running[i]
		el := r.Elapsed(m.now)
		stale := m.staleDuration(r)
		outInfo := InspectLiveOutputActivity(m.logDir, r)
		spin := spinnerFrames[m.spinIdx]

		timerStyle := styleStatusRn
		if el >= 5*time.Second {
			timerStyle = styleStatusLg
		}
		timerTok := timerStyle.Render(spin + " " + FormatDuration(el))
		agentTok := AgentBadge(truncateText(r.AgentDisplayName(), 18))
		clsTok := ClassBadge(r.Class)

		staleTag := styleMuted.Render(m.loc.Tf(locale.KeyRunningBannerOut, FormatBytes(outInfo.Bytes)))
		if stale >= m.staleThreshold {
			anyStale = true
			staleTag = styleStaleBadge.Render(m.loc.Tf(locale.KeyRunningBannerStale, FormatDuration(stale)))
		}

		prefix := fmt.Sprintf("%s  %s  %s  ", timerTok, agentTok, clsTok)
		remW := innerW - lipgloss.Width(prefix) - lipgloss.Width(staleTag) - 2
		title := m.friendlyCommandTitle(r)
		var line string
		if remW > 26 {
			cmdW := minInt(24, remW/3)
			titleW := maxInt(10, remW-cmdW-2)
			line = fmt.Sprintf("%s%s  %s  %s",
				prefix,
				styleBold.Render(truncateText(title, titleW)),
				staleTag,
				styleDim.Render(truncateText(m.displayCommand(r), cmdW)),
			)
		} else {
			titleW := maxInt(8, remW)
			line = fmt.Sprintf("%s%s  %s",
				prefix,
				styleBold.Render(truncateText(title, titleW)),
				staleTag,
			)
		}
		lines = append(lines, line)
	}
	if len(running) > maxShow {
		lines = append(lines, styleMuted.Render(m.loc.Tf(locale.KeyRunningBannerMore, len(running)-maxShow)))
	}

	bannerStyle := styleRunningBanner
	if anyStale {
		bannerStyle = styleStaleBanner
	}
	header := styleSectionTitle.Render(m.loc.Tf(locale.KeyRunningBannerTitle, len(running)))
	return bannerStyle.Width(bannerW).Render(header + "\n" + strings.Join(lines, "\n"))
}

func (m *Model) renderGlobalRow(r *events.CommandRecord, selected, expanded bool, l globalColLayout) string {
	statusStr := padRightWidth(m.renderStatusToken(r), l.statusW)
	ts := styleMuted.Render(fitWidth(m.formatTime(r.StartTime), l.timeW))
	agent := AgentBadge(fitWidth(r.AgentDisplayName(), l.agentW))
	cls := padRightWidth(ClassBadge(r.Class), l.classW)
	dur := padLeftWidth(m.renderDurationToken(r), l.durW)
	ioBadges := padRightWidth(m.renderPayloadBadges(r), l.ioW)

	prefix := " "
	if selected {
		prefix = "▸"
	}

	rowPrefix := fmt.Sprintf("%s %s %s %s %s %s %s ", prefix, statusStr, ts, agent, cls, dur, ioBadges)
	previewW := maxInt(10, m.width-lipgloss.Width(rowPrefix)-1)
	title := m.friendlyCommandTitle(r)
	line1 := rowPrefix + truncateText(title, previewW)

	var out string
	if m.compact {
		out = line1
	} else {
		cmdLine := styleDim.Render("    " + truncateText(m.displayCommand(r), maxInt(20, m.width-6)))
		out = line1 + "\n" + cmdLine
	}

	if selected {
		out = styleRowSelected.Width(m.width).Render(out)
	}
	if expanded {
		out += "\n" + m.renderInlineExpansion(r)
	}
	return out
}

func (m *Model) renderTimelineStep(r *events.CommandRecord, selected, expanded, isLast bool) string {
	node := styleStatusOK.Render("●")
	if r.Status() == events.StatusRunning {
		node = styleStatusRn.Render(spinnerFrames[m.spinIdx])
	} else if r.Status() == events.StatusFailed {
		node = styleStatusEr.Render("✗")
	} else if r.Status() == events.StatusClosed {
		node = styleStatusCl.Render("○")
	}

	connector := styleDim.Render("│")
	if isLast {
		connector = " "
	}

	marker := " "
	if selected {
		marker = "▸"
	}

	ts := styleMuted.Render(fitWidth(m.formatTime(r.StartTime), timeColWidth))
	dur := m.renderDurationToken(r)
	ioBadges := m.renderPayloadBadges(r)
	cls := ClassBadge(r.Class)
	exitTag := ""
	if r.Status() == events.StatusFailed {
		exitTag = " " + styleStatusEr.Render(m.loc.Tf(locale.KeyExitCode, r.ExitCode))
	}

	leftMark := fmt.Sprintf("%s %s ", marker, node)
	rightMeta := fmt.Sprintf("  %s  %s  %s%s  %s", cls, dur, ts, exitTag, ioBadges)
	titleW := maxInt(12, m.width-lipgloss.Width(leftMark)-lipgloss.Width(rightMeta)-1)
	title := m.friendlyCommandTitle(r)

	line1 := leftMark + styleBold.Render(truncateText(title, titleW)) + rightMeta

	var out string
	if m.compact {
		out = line1
	} else {
		sub := fmt.Sprintf("  %s  %s", connector, styleDim.Render(truncateText(m.displayCommand(r), maxInt(20, m.width-8))))
		out = line1 + "\n" + sub
	}

	if selected {
		out = styleRowSelected.Width(m.width).Render(out)
	}
	if expanded {
		out += "\n" + m.renderInlineExpansion(r)
	}
	return out
}

func (m *Model) renderInlineExpansion(r *events.CommandRecord) string {
	boxW := maxInt(36, m.width-8)
	innerW := maxInt(28, boxW-3)
	var b strings.Builder
	b.WriteString(styleSectionTitle.Render(m.loc.T(locale.KeyInlineCommand)) + wrapHard(r.Command, innerW) + "\n")
	if so, _, ok := ReadPayloadFormattedLocalized(r.LiveStdoutPath(m.logDir), 4096, m.loc); ok && so != "" {
		b.WriteString(styleMuted.Render(m.loc.T(locale.KeyInlineStdoutPreview)) + "\n" + tailLines(so, 6) + "\n")
	}
	if se, _, ok := ReadPayloadFormattedLocalized(r.LiveStderrPath(m.logDir), 4096, m.loc); ok && se != "" {
		b.WriteString(styleStatusEr.Render(m.loc.T(locale.KeyInlineStderrPreview)) + "\n" + tailLines(se, 4) + "\n")
	}
	b.WriteString(styleDim.Render(truncateText(m.loc.T(locale.KeyInlineHint), innerW)))
	return styleInlineBox.Width(boxW).Render(b.String())
}

// renderDetailScreen renders the Full-Truth Detail Inspector.
func (m *Model) renderDetailScreen(height int) string {
	rec := m.store.Get(m.detailID)
	if rec == nil {
		return padToHeight(m.loc.T(locale.KeyDetailNotFound), height)
	}

	hdrW := maxInt(40, m.width-2)
	innerW := maxInt(32, hdrW-2)

	// Metadata header card
	statusStr := m.renderStatusTokenCompact(rec)
	if rec.HasEnd {
		statusStr += styleMuted.Render(m.loc.Tf(locale.KeyDetailExitSuffix, rec.ExitCode))
	}
	if rec.Status() == events.StatusRunning {
		stale := m.staleDuration(rec)
		if stale >= m.staleThreshold {
			statusStr += "  " + styleStaleBadge.Render(m.loc.Tf(locale.KeyDetailStaleSince, FormatDuration(stale)))
		} else {
			statusStr += "  " + styleStatusRn.Render(m.loc.T(locale.KeyDetailStreamingLive))
		}
	}

	startAbs := "-"
	startRel := "-"
	if !rec.StartTime.IsZero() {
		startAbs = rec.StartTime.Format("2006-01-02 15:04:05.000")
		startRel = FormatRelativeLocalized(rec.StartTime, m.now, m.loc)
	}
	endInfo := m.loc.T(locale.KeyDetailStillRunning)
	if rec.HasEnd {
		endInfo = m.loc.Tf(locale.KeyDetailEndFormat, rec.EndTime.Format("15:04:05.000"), FormatRelativeLocalized(rec.EndTime, m.now, m.loc), rec.DurationMS)
	} else {
		endInfo = m.loc.Tf(locale.KeyDetailElapsed, FormatDuration(rec.Elapsed(m.now)))
	}

	agentTok := AgentBadge(rec.AgentDisplayName())
	clsTok := ClassBadge(rec.Class)
	idTok := m.loc.Tf(locale.KeyDetailIDLabel, styleMuted.Render(rec.ID))
	fixedLine1W := lipgloss.Width(statusStr) + 2 + lipgloss.Width(agentTok) + 2 + lipgloss.Width(clsTok) + 2 + 2 + lipgloss.Width(idTok)
	availTitleW := maxInt(10, innerW-fixedLine1W)

	line1 := fmt.Sprintf("%s  %s  %s  %s  %s",
		statusStr,
		agentTok,
		clsTok,
		styleBold.Render(truncateText(m.friendlyCommandTitle(rec), availTitleW)),
		idTok,
	)
	line2 := truncateText(m.loc.Tf(locale.KeyDetailMetaLine2,
		startAbs, startRel, endInfo, rec.PID, rec.TTY, nonEmpty(rec.RemoteIP, "-")), innerW)
	line3 := truncateText(m.loc.Tf(locale.KeyDetailMetaLine3,
		FormatBytes(rec.StdinBytes), m.truncFlag(rec.StdinTruncated),
		FormatBytes(maxInt64(rec.StdoutBytes, m.stdoutTailer.Offset)), m.truncFlag(rec.StdoutTruncated),
		FormatBytes(maxInt64(rec.StderrBytes, m.stderrTailer.Offset)), m.truncFlag(rec.StderrTruncated),
		nonEmpty(rec.Label, m.loc.T(locale.KeyDetailNone)),
	), innerW)
	hdr := styleDetailHeader.Width(hdrW).Render(line1 + "\n" + styleMuted.Render(line2) + "\n" + styleMuted.Render(line3))

	// Detail sub-tabs
	tabNames := []string{
		m.loc.T(locale.KeyDetailTabAll),
		m.loc.T(locale.KeyDetailTabCommand),
		m.loc.T(locale.KeyDetailTabStdin),
		m.loc.T(locale.KeyDetailTabOutput),
		m.loc.T(locale.KeyDetailTabRaw),
	}
	var tabs []string
	for i, name := range tabNames {
		if DetailTab(i) == m.detailTab {
			tabs = append(tabs, styleTabActive.Render(name))
		} else {
			tabs = append(tabs, styleTabInactive.Render(name))
		}
	}
	followTxt := m.loc.T(locale.KeyBoolOff)
	if m.follow {
		followTxt = m.loc.T(locale.KeyBoolOn)
	}
	tabsJoined := " " + strings.Join(tabs, " ")
	statusAvail := maxInt(0, m.width-lipgloss.Width(tabsJoined)-1)
	tabStatus := ""
	if statusAvail > 4 {
		tabStatus = styleMuted.Render(truncateText(
			m.loc.Tf(locale.KeyDetailTabStatus, m.detailVP.ScrollPercent()*100, followTxt),
			statusAvail,
		))
	}
	tabBar := tabsJoined + tabStatus

	return hdr + "\n" + tabBar + "\n" + m.detailVP.View()
}

func (m *Model) renderDetailBody(rec *events.CommandRecord) string {
	var b strings.Builder
	wrapW := maxInt(36, m.detailVP.Width-2)

	writeCommand := func() {
		b.WriteString(styleSectionTitle.Render(m.loc.T(locale.KeyDetailSectionCommand)) + "\n")
		b.WriteString(wrapHard(rec.Command, wrapW) + "\n\n")
	}

	writeStdin := func() {
		b.WriteString(styleSectionTitle.Render(m.loc.Tf(locale.KeyDetailSectionStdin, FormatBytes(rec.StdinBytes))) + "\n")
		p := rec.LiveStdinPath(m.logDir)
		if content, sz, ok := ReadPayloadFormattedLocalized(p, 0, m.loc); ok && sz > 0 {
			b.WriteString(styleDim.Render(m.loc.Tf(locale.KeyDetailFileLabel, p)) + "\n")
			b.WriteString(content + "\n\n")
		} else if rec.StdinBytes > 0 {
			b.WriteString(styleMuted.Render(m.loc.Tf(locale.KeyDetailStdinUnavailable, rec.StdinBytes)) + "\n\n")
		} else {
			b.WriteString(styleDim.Render(m.loc.T(locale.KeyDetailStdinEmpty)) + "\n\n")
		}
	}

	writeOutput := func() {
		// Stdout: prefer live tailer buffer when present, else full file read.
		stdoutPath := rec.LiveStdoutPath(m.logDir)
		var stdoutText string
		if len(m.stdoutTailer.Buf) > 0 && m.tailedRecID == rec.ID {
			stdoutText = FormatPayloadBytesLocalized(m.stdoutTailer.Buf, m.loc)
		} else if content, _, ok := ReadPayloadFormattedLocalized(stdoutPath, 0, m.loc); ok {
			stdoutText = content
		}

		stderrPath := rec.LiveStderrPath(m.logDir)
		var stderrText string
		if len(m.stderrTailer.Buf) > 0 && m.tailedRecID == rec.ID {
			stderrText = FormatPayloadBytesLocalized(m.stderrTailer.Buf, m.loc)
		} else if content, _, ok := ReadPayloadFormattedLocalized(stderrPath, 0, m.loc); ok {
			stderrText = content
		}

		liveTag := ""
		if rec.Status() == events.StatusRunning {
			liveTag = m.loc.T(locale.KeyDetailLiveTailingTag)
		}

		b.WriteString(styleSectionTitle.Render(m.loc.Tf(locale.KeyDetailSectionStdout, FormatBytes(maxInt64(rec.StdoutBytes, int64(len(m.stdoutTailer.Buf)))), liveTag)) + "\n")
		if stdoutText != "" {
			b.WriteString(styleDim.Render(m.loc.Tf(locale.KeyDetailFileLabel, stdoutPath)) + "\n")
			b.WriteString(stdoutText + "\n\n")
		} else {
			b.WriteString(styleDim.Render(m.loc.T(locale.KeyDetailStdoutEmpty)) + "\n\n")
		}

		b.WriteString(styleStatusEr.Render(m.loc.Tf(locale.KeyDetailSectionStderr, FormatBytes(maxInt64(rec.StderrBytes, int64(len(m.stderrTailer.Buf)))), liveTag)) + "\n")
		if stderrText != "" {
			b.WriteString(styleDim.Render(m.loc.Tf(locale.KeyDetailFileLabel, stderrPath)) + "\n")
			b.WriteString(stderrText + "\n\n")
		} else {
			b.WriteString(styleDim.Render(m.loc.T(locale.KeyDetailStderrEmpty)) + "\n\n")
		}
	}

	writeRaw := func() {
		b.WriteString(styleSectionTitle.Render(m.loc.T(locale.KeyDetailSectionRaw)) + "\n")
		if rec.RawStart != "" {
			b.WriteString(styleMuted.Render(m.loc.T(locale.KeyDetailRawStartLabel)) + wrapHard(rec.RawStart, wrapW) + "\n\n")
		} else {
			b.WriteString(styleDim.Render(m.loc.T(locale.KeyDetailRawStartMissing)) + "\n\n")
		}
		if rec.RawEnd != "" {
			b.WriteString(styleMuted.Render(m.loc.T(locale.KeyDetailRawEndLabel)) + wrapHard(rec.RawEnd, wrapW) + "\n\n")
		} else {
			b.WriteString(styleDim.Render(m.loc.T(locale.KeyDetailRawEndPending)) + "\n\n")
		}
	}

	switch m.detailTab {
	case DetailTabAll:
		writeCommand()
		writeStdin()
		writeOutput()
		writeRaw()
	case DetailTabCommand:
		writeCommand()
	case DetailTabStdin:
		writeStdin()
	case DetailTabOutput:
		writeOutput()
	case DetailTabRaw:
		writeRaw()
	}

	return b.String()
}

func (m *Model) renderHelpOverlay() string {
	const keyColW = 18
	row := func(keyText, desc string) string {
		return "  " + padRightWidth(keyText, keyColW) + desc
	}
	indent := strings.Repeat(" ", 2+keyColW)

	help := strings.Join([]string{
		styleSectionTitle.Render(m.loc.T(locale.KeyHelpTitle)),
		styleBold.Render(m.loc.T(locale.KeyHelpSecNav)),
		row("1 / 2 / 3-9", m.loc.T(locale.KeyHelpNavPanes)),
		row("Tab / Shift-Tab", m.loc.T(locale.KeyHelpNavCycle)),
		row("j / k, ↑ / ↓", m.loc.T(locale.KeyHelpNavMove)),
		row("g / G", m.loc.T(locale.KeyHelpNavEdge)),
		row("Enter", m.loc.T(locale.KeyHelpNavEnter)),
		row("x / →", m.loc.T(locale.KeyHelpNavExpand)),
		row("Esc / Backspace", m.loc.T(locale.KeyHelpNavBack)),
		"",
		styleBold.Render(m.loc.T(locale.KeyHelpSecFilter)),
		row(m.loc.T(locale.KeyHelpKeySlashOrF), m.loc.T(locale.KeyHelpFilterOpen)),
		indent + m.loc.T(locale.KeyHelpFilterSyntax1),
		indent + m.loc.T(locale.KeyHelpFilterSyntax2),
		indent + m.loc.T(locale.KeyHelpFilterSyntax3),
		indent + m.loc.T(locale.KeyHelpFilterNote),
		row("s / c", m.loc.T(locale.KeyHelpFilterQuick)),
		row("n / N", m.loc.T(locale.KeyHelpFilterFailJmp)),
		"",
		styleBold.Render(m.loc.T(locale.KeyHelpSecLive)),
		row("p", m.loc.T(locale.KeyHelpPause)),
		row("F", m.loc.T(locale.KeyHelpFollow)),
		row("o", m.loc.T(locale.KeyHelpSort)),
		row("d", m.loc.T(locale.KeyHelpDensity)),
		row("t", m.loc.T(locale.KeyHelpTime)),
		row("y / Y", m.loc.T(locale.KeyHelpCopy)),
		row("E", m.loc.T(locale.KeyHelpExport)),
		row(m.loc.T(locale.KeyHelpKeyMouse), m.loc.T(locale.KeyHelpMouse)),
		row("? / q", m.loc.T(locale.KeyHelpQuit)),
		styleMuted.Render(m.loc.T(locale.KeyHelpClose)),
	}, "\n")

	box := styleHelpModal.Render(help)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) renderFooter() string {
	if m.toastMsg != "" {
		return styleToast.Width(m.width).MaxHeight(1).Render(" " + truncateText(m.toastMsg, maxInt(16, m.width-3)))
	}
	var hint string
	if m.detailOpen {
		hint = m.loc.T(locale.KeyFooterDetail)
	} else if m.pane == PaneOverview {
		hint = m.loc.T(locale.KeyFooterOverview)
	} else {
		hint = m.loc.T(locale.KeyFooterFeed)
	}
	return styleFooter.Width(m.width).MaxHeight(1).Render(truncateText(hint, maxInt(20, m.width-2)))
}

func (m *Model) renderEmptyState(height int, title, body string) string {
	content := styleBold.Render(title) + "\n\n" + styleMuted.Render(body)
	return lipgloss.Place(m.width, height, lipgloss.Center, lipgloss.Center, content)
}

func (m *Model) renderStatusToken(r *events.CommandRecord) string {
	switch r.Status() {
	case events.StatusRunning:
		tok := fitWidth(spinnerFrames[m.spinIdx]+" "+m.loc.T(locale.KeyTokenRun), statusColWidth)
		if r.Elapsed(m.now) >= 5*time.Second {
			return styleStatusLg.Render(tok)
		}
		return styleStatusRn.Render(tok)
	case events.StatusOK:
		return styleStatusOK.Render(fitWidth("✓ "+m.loc.T(locale.KeyTokenOK), statusColWidth))
	case events.StatusFailed:
		return styleStatusEr.Render(fitWidth("✗ "+m.loc.Tf(locale.KeyTokenFailExit, r.ExitCode), statusColWidth))
	default:
		return styleStatusCl.Render(fitWidth("○ "+m.loc.T(locale.KeyTokenEnd), statusColWidth))
	}
}

func (m *Model) renderStatusTokenCompact(r *events.CommandRecord) string {
	switch r.Status() {
	case events.StatusRunning:
		tok := spinnerFrames[m.spinIdx] + " " + m.loc.T(locale.KeyTokenRun)
		if r.Elapsed(m.now) >= 5*time.Second {
			return styleStatusLg.Render(tok)
		}
		return styleStatusRn.Render(tok)
	case events.StatusOK:
		return styleStatusOK.Render("✓ " + m.loc.T(locale.KeyTokenOK))
	case events.StatusFailed:
		return styleStatusEr.Render("✗ " + m.loc.Tf(locale.KeyTokenFailExit, r.ExitCode))
	default:
		return styleStatusCl.Render("○ " + m.loc.T(locale.KeyTokenEnd))
	}
}

func (m *Model) renderDurationToken(r *events.CommandRecord) string {
	d := r.Elapsed(m.now)
	txt := padLeftWidth(FormatDuration(d), 7)
	if r.Status() == events.StatusRunning {
		if m.staleDuration(r) >= m.staleThreshold {
			return styleStaleBadge.Render(m.loc.Tf(locale.KeyTokenStale, FormatDuration(d)))
		}
		if d >= 5*time.Second {
			return styleStatusLg.Render(txt)
		}
		return styleStatusRn.Render(txt)
	}
	if d >= 10*time.Second {
		return styleStatusLg.Render(txt)
	}
	return styleMuted.Render(txt)
}

func (m *Model) staleDuration(r *events.CommandRecord) time.Duration {
	if r == nil || r.Status() != events.StatusRunning {
		return 0
	}
	outInfo := InspectLiveOutputActivity(m.logDir, r)
	ref := r.StartTime
	if outInfo.HasOutput && outInfo.LastByteAt.After(ref) {
		ref = outInfo.LastByteAt
	}
	if ref.IsZero() {
		return 0
	}
	if d := m.now.Sub(ref); d > 0 {
		return d
	}
	return 0
}

func (m *Model) formatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	if m.absoluteTime {
		return t.Local().Format("15:04:05")
	}
	return FormatRelativeLocalized(t, m.now, m.loc)
}

func (m *Model) findAgentCard(key string) *AgentSummary {
	for _, c := range m.agentCards {
		if c.Key == key {
			return c
		}
	}
	return nil
}

func (m *Model) displayCommand(r *events.CommandRecord) string {
	if r == nil {
		return ""
	}
	cmd := r.StrippedCommand
	if strings.TrimSpace(cmd) == "" {
		cmd = r.Command
	}
	if strings.TrimSpace(cmd) == "" {
		if r.Interactive {
			return m.loc.T(locale.KeyInteractiveShellCmd)
		}
		return m.loc.T(locale.KeyEmptyCmd)
	}
	return cmd
}

func (m *Model) friendlyCommandTitle(r *events.CommandRecord) string {
	if r == nil {
		return m.loc.T(locale.KeyNoCommandsPlaceholder)
	}
	if strings.TrimSpace(r.Label) != "" {
		return r.Label
	}
	rawCmd := r.StrippedCommand
	if strings.TrimSpace(rawCmd) == "" {
		rawCmd = r.Command
	}
	return m.humanizeCommand(rawCmd, r.Class, r.Interactive)
}

func (m *Model) humanizeCommand(command, class string, interactive bool) string {
	s := classifier.Describe(command, class, interactive)
	switch s.Kind {
	case classifier.SummaryInteractiveShell:
		return m.loc.T(locale.KeyHumanInteractiveShell)
	case classifier.SummaryEmptyCommand:
		return m.loc.T(locale.KeyHumanEmptyCommand)
	case classifier.SummaryRunningCommand:
		return m.loc.T(locale.KeyHumanRunningCommand)
	case classifier.SummaryWritingTarget:
		return m.loc.Tf(locale.KeyHumanWritingTarget, s.Args[0])
	case classifier.SummaryCreatingDir:
		return m.loc.Tf(locale.KeyHumanCreatingDir, s.Args[0])
	case classifier.SummaryRemovingTarget:
		return m.loc.Tf(locale.KeyHumanRemovingTarget, s.Args[0])
	case classifier.SummaryCopyingTo:
		return m.loc.Tf(locale.KeyHumanCopyingTo, s.Args[0])
	case classifier.SummaryMovingTo:
		return m.loc.Tf(locale.KeyHumanMovingTo, s.Args[0])
	case classifier.SummaryTouchingTarget:
		return m.loc.Tf(locale.KeyHumanTouchingTarget, s.Args[0])
	case classifier.SummaryWritingFile:
		return m.loc.T(locale.KeyHumanWritingFile)
	case classifier.SummaryListingTarget:
		return m.loc.Tf(locale.KeyHumanListingTarget, s.Args[0])
	case classifier.SummaryListingFiles:
		return m.loc.T(locale.KeyHumanListingFiles)
	case classifier.SummarySearchingWith:
		return m.loc.Tf(locale.KeyHumanSearchingWith, s.Args[0])
	case classifier.SummaryInspectingTarget:
		return m.loc.Tf(locale.KeyHumanInspectingTarget, s.Args[0])
	case classifier.SummaryInspectingFile:
		return m.loc.T(locale.KeyHumanInspectingFile)
	case classifier.SummaryReadingTarget:
		return m.loc.Tf(locale.KeyHumanReadingTarget, s.Args[0])
	case classifier.SummaryReadingFiles:
		return m.loc.T(locale.KeyHumanReadingFiles)
	case classifier.SummaryRunningGitSub:
		return m.loc.Tf(locale.KeyHumanRunningGitSub, s.Args[0], s.Args[1])
	case classifier.SummaryRunningGit:
		return m.loc.T(locale.KeyHumanRunningGit)
	case classifier.SummaryRunningPythonFile:
		return m.loc.Tf(locale.KeyHumanRunningPythonFile, s.Args[0])
	case classifier.SummaryRunningPythonTests:
		return m.loc.T(locale.KeyHumanRunningPythonTests)
	case classifier.SummaryRunningPythonCmd:
		return m.loc.T(locale.KeyHumanRunningPythonCmd)
	case classifier.SummaryPackage3:
		return m.loc.Tf(locale.KeyHumanPackage3, s.Args[0], s.Args[1], s.Args[2])
	case classifier.SummaryPackage2:
		return m.loc.Tf(locale.KeyHumanPackage2, s.Args[0], s.Args[1])
	case classifier.SummaryManagingPackages:
		return m.loc.T(locale.KeyHumanManagingPackages)
	case classifier.SummaryProcessControl:
		return m.loc.Tf(locale.KeyHumanProcessControl, s.Args[0], s.Args[1])
	case classifier.SummaryCheckingProcesses:
		return m.loc.T(locale.KeyHumanCheckingProcesses)
	case classifier.SummaryHTTPRequest:
		return m.loc.Tf(locale.KeyHumanHTTPRequest, s.Args[0])
	case classifier.SummaryNetworkOp:
		return m.loc.Tf(locale.KeyHumanNetworkOp, s.Args[0])
	case classifier.SummaryAppleScript:
		return m.loc.T(locale.KeyHumanAppleScript)
	case classifier.SummaryScreenCapture:
		return m.loc.T(locale.KeyHumanScreenCapture)
	case classifier.SummaryOpeningTarget:
		return m.loc.Tf(locale.KeyHumanOpeningTarget, s.Args[0])
	case classifier.SummaryOpeningMacItem:
		return m.loc.T(locale.KeyHumanOpeningMacItem)
	case classifier.SummaryGUIAction:
		return m.loc.Tf(locale.KeyHumanGUIAction, s.Args[0])
	case classifier.SummaryTmuxSub:
		return m.loc.Tf(locale.KeyHumanTmuxSub, s.Args[0])
	case classifier.SummaryManagingTmux:
		return m.loc.T(locale.KeyHumanManagingTmux)
	case classifier.SummaryRunningScript:
		return m.loc.Tf(locale.KeyHumanRunningScript, s.Args[0])
	case classifier.SummaryRunningShellScript:
		return m.loc.T(locale.KeyHumanRunningShellScript)
	default:
		return s.Fallback
	}
}

func (m *Model) renderPayloadBadges(r *events.CommandRecord) string {
	var b []string
	if r.StdinBytes > 0 {
		b = append(b, lipgloss.NewStyle().Foreground(colorPurple).Render(m.loc.T(locale.KeyBadgeIn)))
	}
	if r.StdoutBytes > 0 || r.StdoutFile != "" {
		b = append(b, lipgloss.NewStyle().Foreground(colorTeal).Render(m.loc.T(locale.KeyBadgeOut)))
	}
	if r.StderrBytes > 0 || r.StderrFile != "" {
		b = append(b, lipgloss.NewStyle().Foreground(colorRed).Render(m.loc.T(locale.KeyBadgeErr)))
	}
	if r.TTY {
		b = append(b, lipgloss.NewStyle().Foreground(colorAmber).Render(m.loc.T(locale.KeyBadgeTTY)))
	}
	if len(b) == 0 {
		return styleDim.Render("   ")
	}
	return strings.Join(b, " ")
}

func (m *Model) truncFlag(t bool) string {
	if t {
		return m.loc.T(locale.KeyDetailTruncated)
	}
	return ""
}

func tailLines(s string, maxLines int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= maxLines {
		return strings.Join(lines, "\n")
	}
	return "...\n" + strings.Join(lines[len(lines)-maxLines:], "\n")
}

// wrapHard wraps text to at most width display columns per line,
// properly accounting for double-width CJK runes.
func wrapHard(s string, width int) string {
	if width <= 4 {
		return s
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if runewidth.StringWidth(line) <= width {
			out = append(out, line)
			continue
		}
		var cur strings.Builder
		curW := 0
		for _, r := range line {
			rw := runewidth.RuneWidth(r)
			if r == '\t' {
				rw = 4
			}
			if curW > 0 && curW+rw > width {
				out = append(out, cur.String())
				cur.Reset()
				curW = 0
			}
			cur.WriteRune(r)
			curW += rw
		}
		if cur.Len() > 0 {
			out = append(out, cur.String())
		}
	}
	return strings.Join(out, "\n")
}

func padToHeight(s string, height int) string {
	lines := strings.Count(s, "\n") + 1
	if lines >= height {
		return s
	}
	return s + strings.Repeat("\n", height-lines)
}

func nonEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
