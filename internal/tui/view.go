package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/classifier"
	"github.com/CMLKevin/pigeonmusewatch/internal/events"
	"github.com/charmbracelet/lipgloss"
)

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
		live = stylePausedBadge.Render("⏸ PAUSED")
	} else {
		live = styleLiveBadge.Render("● LIVE")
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

	addTab("1:Overview", PaneOverview, "")
	addTab("2:All", PaneAll, "")

	maxAgentTabs := minInt(len(m.agentCards), 7)
	maxTabX := m.width - lipgloss.Width(live) - 4
	for i := 0; i < maxAgentTabs; i++ {
		c := m.agentCards[i]
		shortName := truncateText(c.DisplayName, 18)
		dot := ""
		if c.RunningCount > 0 {
			dot = "● "
		}
		lbl := fmt.Sprintf("%d:%s%s", i+3, dot, shortName)
		if cursorX+len(lbl)+4 > maxTabX {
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

	runningPart := styleMuted.Render("Running: 0")
	if m.stats.RunningCount > 0 {
		spin := spinnerFrames[m.spinIdx]
		lr := m.stats.LongestRunning
		extra := ""
		if lr != nil {
			el := FormatDuration(lr.Elapsed(m.now))
			stale := m.staleDuration(lr)
			if stale >= m.staleThreshold {
				extra = fmt.Sprintf(" (longest %s · STALE %s)", el, FormatDuration(stale))
			} else {
				extra = fmt.Sprintf(" (longest %s %s)", el, truncateText(lr.AgentDisplayName(), 16))
			}
		}
		runningPart = styleStatusRn.Render(fmt.Sprintf("%s Running: %d%s", spin, m.stats.RunningCount, extra))
	}

	failPart := styleMuted.Render(fmt.Sprintf("Failures: 0 (0.0%%)"))
	if m.stats.FailedCount > 0 {
		failPart = styleStatusEr.Render(fmt.Sprintf("Failures: %d (%.1f%%)", m.stats.FailedCount, m.stats.FailureRatePct))
	}

	slowPart := ""
	if m.stats.Slowest != nil {
		slowPart = styleMuted.Render(fmt.Sprintf("Slowest: %s", FormatDuration(time.Duration(m.stats.Slowest.DurationMS)*time.Millisecond)))
	}

	parts := []string{
		fmt.Sprintf("1h: %d  Today: %d  Total: %d", m.stats.LastHourCount, m.stats.TodayCount, m.stats.TotalCount),
		failPart,
		runningPart,
		"Activity(1h): " + spark,
	}
	if slowPart != "" && m.width >= 110 {
		parts = append(parts, slowPart)
	}
	if mal := m.store.MalformedLines(); mal > 0 {
		parts = append(parts, styleStatusLg.Render(fmt.Sprintf("skipped %d bad JSONL", mal)))
	}

	line := strings.Join(parts, "  │  ")
	return styleStatsBar.Width(m.width).Render(line)
}

func (m *Model) renderFilterBar() string {
	prefix := styleSectionTitle.Render("Filter: ")
	var bar string
	if m.filterActive {
		bar = prefix + m.filterInput.View()
	} else {
		bar = prefix + styleBold.Render(m.query.Raw) + styleMuted.Render("  (Esc to clear, / or f to edit)")
	}
	if m.query.RegexErr != "" {
		bar += "  " + styleStatusEr.Render("regex err: "+m.query.RegexErr)
	}
	return lipgloss.NewStyle().Padding(0, 1).Width(m.width).Render(bar)
}

// renderOverviewPane draws the calm, Muse-inspired Agent Cards dashboard.
func (m *Model) renderOverviewPane(height int) string {
	if !m.logExists && len(m.agentCards) == 0 {
		return m.renderEmptyState(height,
			"Waiting for SSH commands...",
			fmt.Sprintf("Watching %s (file does not exist yet).\nCommands sent through your wrapped SSH key will appear here live as agent cards.", m.logPath),
		)
	}
	if len(m.agentCards) == 0 {
		if !m.query.Empty() {
			return m.renderEmptyState(height, "No agents match current filter", "Press Esc to clear filter or / to edit query.")
		}
		return m.renderEmptyState(height, "No commands logged yet", fmt.Sprintf("Watching %s", m.logPath))
	}

	var lines []string
	title := styleSectionTitle.Render(fmt.Sprintf("Agents & Sessions (%d)", len(m.agentCards))) +
		styleMuted.Render("   Enter: open timeline  ·  2: All feed  ·  n: jump to failures  ·  d: density")
	lines = append(lines, " "+title)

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
			lines = append(lines, m.renderCompactAgentRow(c, selected, cardW))
		} else {
			lines = append(lines, m.renderMuseAgentCard(c, selected, cardW))
		}
	}

	if end < len(m.agentCards) {
		lines = append(lines, styleDim.Render(fmt.Sprintf("   ... %d more agent cards below (j/k to scroll)", len(m.agentCards)-end)))
	}

	return padToHeight(strings.Join(lines, "\n"), height)
}

func (m *Model) renderMuseAgentCard(c *AgentSummary, selected bool, cardW int) string {
	latest := c.Latest
	icon := styleStatusOK.Render("✓")
	statusLabel := styleMuted.Render("idle")
	if c.RunningCount > 0 {
		icon = styleStatusRn.Render(spinnerFrames[m.spinIdx])
		el := FormatDuration(c.LongestRunning.Elapsed(m.now))
		stale := m.staleDuration(c.LongestRunning)
		if stale >= m.staleThreshold {
			statusLabel = styleStaleBadge.Render(fmt.Sprintf("STALE %s no output", FormatDuration(stale))) +
				" " + styleStatusLg.Render("running "+el)
		} else if c.LongestRunning.Elapsed(m.now) >= 5*time.Second {
			statusLabel = styleStatusLg.Render(fmt.Sprintf("RUNNING %s", el))
		} else {
			statusLabel = styleStatusRn.Render(fmt.Sprintf("RUNNING %s", el))
		}
	} else if latest != nil && latest.Status() == events.StatusFailed {
		icon = styleStatusEr.Render("✗")
		statusLabel = styleStatusEr.Render(fmt.Sprintf("failed (exit %d)", latest.ExitCode))
	} else if c.FailureCount > 0 {
		statusLabel = styleStatusLg.Render(fmt.Sprintf("%d fail", c.FailureCount))
	}

	friendlyTitle := friendlyCommandTitle(latest)
	agentBadge := AgentBadge(c.DisplayName)
	when := m.formatTime(c.LastActivity)
	spark := RenderSparkline(c.SparkBuckets)

	metaRight := fmt.Sprintf("%s  %d cmds  %s", spark, c.TotalCount, styleMuted.Render(when))
	if c.FailureCount > 0 {
		metaRight = styleStatusEr.Render(fmt.Sprintf("%d fail", c.FailureCount)) + "  " + metaRight
	}

	titleLineLeft := fmt.Sprintf("%s %s  %s", icon, styleBold.Render(truncateText(friendlyTitle, maxInt(20, cardW-46))), agentBadge)
	gap := maxInt(2, cardW-lipgloss.Width(titleLineLeft)-lipgloss.Width(metaRight)-4)
	row1 := titleLineLeft + strings.Repeat(" ", gap) + metaRight

	// Line 2: calm plain-language activity + class badge + live status.
	activity := ""
	if latest != nil {
		human := classifier.Humanize(latest.DisplayCommand(), latest.Class, latest.Interactive)
		cmdSnip := truncateText(latest.DisplayCommand(), maxInt(20, cardW-54))
		if latest.Label != "" {
			activity = fmt.Sprintf("%s  %s  %s", ClassBadge(latest.Class), styleMuted.Render(human), styleDim.Render("· "+cmdSnip))
		} else {
			activity = fmt.Sprintf("%s  %s", ClassBadge(latest.Class), styleMuted.Render(cmdSnip))
		}
	}
	row2 := "  " + statusLabel + "  " + activity

	// Line 3: if actively running, show live last output snippet or silent duration!
	body := row1 + "\n" + row2
	if c.RunningCount > 0 && c.LongestRunning != nil {
		outInfo := InspectLiveOutputActivity(m.logDir, c.LongestRunning)
		var liveLine string
		if outInfo.HasOutput {
			liveLine = styleDim.Render(fmt.Sprintf("  live output: %s (last byte %s)", FormatBytes(outInfo.Bytes), FormatRelative(outInfo.LastByteAt, m.now)))
		} else {
			liveLine = styleDim.Render(fmt.Sprintf("  no output bytes yet (started %s)", FormatRelative(c.LongestRunning.StartTime, m.now)))
		}
		body += "\n" + liveLine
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
	return " " + boxStyle.Width(cardW).Render(body)
}

func (m *Model) renderCompactAgentRow(c *AgentSummary, selected bool, width int) string {
	icon := styleStatusOK.Render("✓")
	if c.RunningCount > 0 {
		icon = styleStatusRn.Render(spinnerFrames[m.spinIdx])
	} else if c.Latest != nil && c.Latest.Status() == events.StatusFailed {
		icon = styleStatusEr.Render("✗")
	}
	title := truncateText(friendlyCommandTitle(c.Latest), maxInt(16, width-62))
	line := fmt.Sprintf(" %s %-22s  %-28s  %3d cmds  %s  %s",
		icon,
		AgentBadge(truncateText(c.DisplayName, 22)),
		title,
		c.TotalCount,
		RenderSparkline(c.SparkBuckets),
		styleMuted.Render(m.formatTime(c.LastActivity)),
	)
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
		hdr := fmt.Sprintf("%s  %s  %d cmds",
			AgentBadge(agentCard.DisplayName),
			RenderSparkline(agentCard.SparkBuckets),
			agentCard.TotalCount,
		)
		if agentCard.RunningCount > 0 {
			hdr += "  " + styleStatusRn.Render(fmt.Sprintf("%s %d running", spinnerFrames[m.spinIdx], agentCard.RunningCount))
		}
		if agentCard.FailureCount > 0 {
			hdr += "  " + styleStatusEr.Render(fmt.Sprintf("%d failed", agentCard.FailureCount))
		}
		hdr += styleMuted.Render("   (Esc: Overview · x: inline expand · Enter: full detail)")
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

	usedLines := 0
	for _, b := range blocks {
		usedLines += strings.Count(b, "\n") + 1
	}
	listHeight := height - usedLines
	if listHeight < 4 {
		listHeight = 4
	}

	if len(m.visibleRecs) == 0 {
		msg := "No commands in this view."
		if !m.logExists {
			msg = fmt.Sprintf("Waiting for %s to be created...", m.logPath)
		} else if !m.query.Empty() {
			msg = "No commands match filter: " + m.query.Raw
		}
		blocks = append(blocks, m.renderEmptyState(listHeight, msg, "Press Esc to clear filters or 1 for Overview."))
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
	isTimeline := agentCard != nil

	for i := m.feedScroll; i < len(m.visibleRecs) && linesUsed < listHeight; i++ {
		rec := m.visibleRecs[i]
		selected := i == m.feedIdx
		expanded := m.expandedIDs[rec.ID]

		var rendered string
		if isTimeline {
			rendered = m.renderTimelineStep(rec, selected, expanded, i == len(m.visibleRecs)-1)
		} else {
			rendered = m.renderGlobalRow(rec, selected, expanded)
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

func (m *Model) renderRunningBanner(running []*events.CommandRecord) string {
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
		staleTag := styleMuted.Render(fmt.Sprintf("out %s", FormatBytes(outInfo.Bytes)))
		if stale >= m.staleThreshold {
			anyStale = true
			staleTag = styleStaleBadge.Render(fmt.Sprintf("⚠ STALE %s idle", FormatDuration(stale)))
		}

		title := friendlyCommandTitle(r)
		line := fmt.Sprintf("%s %s  %s  %s  %s  %s",
			timerStyle.Render(spin+" "+FormatDuration(el)),
			AgentBadge(truncateText(r.AgentDisplayName(), 18)),
			ClassBadge(r.Class),
			styleBold.Render(truncateText(title, maxInt(16, m.width-66))),
			staleTag,
			styleDim.Render(truncateText(r.DisplayCommand(), 28)),
		)
		lines = append(lines, line)
	}
	if len(running) > maxShow {
		lines = append(lines, styleMuted.Render(fmt.Sprintf("... and %d more running", len(running)-maxShow)))
	}

	bannerStyle := styleRunningBanner
	if anyStale {
		bannerStyle = styleStaleBanner
	}
	header := styleSectionTitle.Render(fmt.Sprintf("Running Now (%d)", len(running)))
	return " " + bannerStyle.Width(maxInt(40, m.width-4)).Render(header+"\n"+strings.Join(lines, "\n"))
}

func (m *Model) renderGlobalRow(r *events.CommandRecord, selected, expanded bool) string {
	statusStr := m.renderStatusToken(r)
	ts := styleMuted.Render(fmt.Sprintf("%-9s", m.formatTime(r.StartTime)))
	agent := AgentBadge(fmt.Sprintf("%-16s", truncateText(r.AgentDisplayName(), 16)))
	cls := ClassBadge(r.Class)
	dur := m.renderDurationToken(r)
	ioBadges := renderPayloadBadges(r)

	prefix := " "
	if selected {
		prefix = "▸"
	}

	previewW := maxInt(16, m.width-68)
	title := friendlyCommandTitle(r)
	line1 := fmt.Sprintf("%s %s %s %s %s %s %s %s",
		prefix, statusStr, ts, agent, cls, dur, ioBadges, truncateText(title, previewW))

	var out string
	if m.compact {
		out = line1
	} else {
		cmdLine := styleDim.Render("    " + truncateText(r.DisplayCommand(), maxInt(20, m.width-8)))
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

	title := friendlyCommandTitle(r)
	ts := styleMuted.Render(m.formatTime(r.StartTime))
	dur := m.renderDurationToken(r)
	ioBadges := renderPayloadBadges(r)
	exitTag := ""
	if r.Status() == events.StatusFailed {
		exitTag = " " + styleStatusEr.Render(fmt.Sprintf("exit %d", r.ExitCode))
	}

	line1 := fmt.Sprintf("%s %s %s  %s  %s  %s%s  %s",
		marker,
		node,
		styleBold.Render(truncateText(title, maxInt(18, m.width-58))),
		ClassBadge(r.Class),
		dur,
		ts,
		exitTag,
		ioBadges,
	)

	var out string
	if m.compact {
		out = line1
	} else {
		sub := fmt.Sprintf("  %s  %s", connector, styleDim.Render(truncateText(r.DisplayCommand(), maxInt(20, m.width-10))))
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
	var b strings.Builder
	b.WriteString(styleSectionTitle.Render("Command: ") + r.Command + "\n")
	if so, _, ok := ReadPayloadFormatted(r.LiveStdoutPath(m.logDir), 4096); ok && so != "" {
		b.WriteString(styleMuted.Render("Stdout (preview):") + "\n" + tailLines(so, 6) + "\n")
	}
	if se, _, ok := ReadPayloadFormatted(r.LiveStderrPath(m.logDir), 4096); ok && se != "" {
		b.WriteString(styleStatusEr.Render("Stderr (preview):") + "\n" + tailLines(se, 4) + "\n")
	}
	b.WriteString(styleDim.Render("Press Enter for full-truth view (complete output, stdin, raw events) · y copy cmd · Y copy output"))
	return styleInlineBox.Width(maxInt(36, m.width-8)).Render(b.String())
}

// renderDetailScreen renders the Full-Truth Detail Inspector.
func (m *Model) renderDetailScreen(height int) string {
	rec := m.store.Get(m.detailID)
	if rec == nil {
		return padToHeight("Command not found. Press Esc to return.", height)
	}

	// Metadata header card
	statusStr := m.renderStatusToken(rec)
	if rec.HasEnd {
		statusStr += styleMuted.Render(fmt.Sprintf(" (exit %d)", rec.ExitCode))
	}
	if rec.Status() == events.StatusRunning {
		stale := m.staleDuration(rec)
		if stale >= m.staleThreshold {
			statusStr += "  " + styleStaleBadge.Render(fmt.Sprintf("⚠ STALE %s since last output", FormatDuration(stale)))
		} else {
			statusStr += "  " + styleStatusRn.Render("● STREAMING LIVE")
		}
	}

	startAbs := "-"
	startRel := "-"
	if !rec.StartTime.IsZero() {
		startAbs = rec.StartTime.Format("2006-01-02 15:04:05.000")
		startRel = FormatRelative(rec.StartTime, m.now)
	}
	endInfo := "still running"
	if rec.HasEnd {
		endInfo = fmt.Sprintf("%s (%s) · %dms", rec.EndTime.Format("15:04:05.000"), FormatRelative(rec.EndTime, m.now), rec.DurationMS)
	} else {
		endInfo = fmt.Sprintf("elapsed %s", FormatDuration(rec.Elapsed(m.now)))
	}

	line1 := fmt.Sprintf("%s  %s  %s  %s  ID: %s",
		statusStr,
		AgentBadge(rec.AgentDisplayName()),
		ClassBadge(rec.Class),
		styleBold.Render(truncateText(friendlyCommandTitle(rec), maxInt(16, m.width-66))),
		styleMuted.Render(rec.ID),
	)
	line2 := fmt.Sprintf("Start: %s (%s)  │  End: %s  │  PID: %d  │  TTY: %v  │  IP: %s",
		startAbs, startRel, endInfo, rec.PID, rec.TTY, nonEmpty(rec.RemoteIP, "-"))
	line3 := fmt.Sprintf("Stdin: %s%s  │  Stdout: %s%s  │  Stderr: %s%s  │  Label: %s",
		FormatBytes(rec.StdinBytes), truncFlag(rec.StdinTruncated),
		FormatBytes(maxInt64(rec.StdoutBytes, m.stdoutTailer.Offset)), truncFlag(rec.StdoutTruncated),
		FormatBytes(maxInt64(rec.StderrBytes, m.stderrTailer.Offset)), truncFlag(rec.StderrTruncated),
		nonEmpty(rec.Label, "(none)"),
	)
	hdr := styleDetailHeader.Width(maxInt(40, m.width-2)).Render(line1 + "\n" + styleMuted.Render(line2) + "\n" + styleMuted.Render(line3))

	// Detail sub-tabs
	tabNames := []string{"1:All", "2:Command", "3:Stdin", "4:Output", "5:Raw Events"}
	var tabs []string
	for i, name := range tabNames {
		if DetailTab(i) == m.detailTab {
			tabs = append(tabs, styleTabActive.Render(name))
		} else {
			tabs = append(tabs, styleTabInactive.Render(name))
		}
	}
	tabBar := " " + strings.Join(tabs, " ") +
		styleMuted.Render(fmt.Sprintf("   [scroll %3.0f%%  ·  y:copy cmd  Y:copy out  F:follow(%v)  Esc:back]",
			m.detailVP.ScrollPercent()*100, m.follow))

	return hdr + "\n" + tabBar + "\n" + m.detailVP.View()
}

func (m *Model) renderDetailBody(rec *events.CommandRecord) string {
	var b strings.Builder
	wrapW := maxInt(36, m.detailVP.Width-2)

	writeCommand := func() {
		b.WriteString(styleSectionTitle.Render("── Full Command (complete, never truncated) ──") + "\n")
		b.WriteString(wrapHard(rec.Command, wrapW) + "\n\n")
	}

	writeStdin := func() {
		b.WriteString(styleSectionTitle.Render(fmt.Sprintf("── Stdin Payload (%s) ──", FormatBytes(rec.StdinBytes))) + "\n")
		p := rec.LiveStdinPath(m.logDir)
		if content, sz, ok := ReadPayloadFormatted(p, 0); ok && sz > 0 {
			b.WriteString(styleDim.Render("File: "+p) + "\n")
			b.WriteString(content + "\n\n")
		} else if rec.StdinBytes > 0 {
			b.WriteString(styleMuted.Render(fmt.Sprintf("(%d bytes observed; capture disabled or unavailable)", rec.StdinBytes)) + "\n\n")
		} else {
			b.WriteString(styleDim.Render("(empty stdin)") + "\n\n")
		}
	}

	writeOutput := func() {
		// Stdout: prefer live tailer buffer when present, else full file read.
		stdoutPath := rec.LiveStdoutPath(m.logDir)
		var stdoutText string
		if len(m.stdoutTailer.Buf) > 0 && m.tailedRecID == rec.ID {
			stdoutText = FormatPayloadBytes(m.stdoutTailer.Buf)
		} else if content, _, ok := ReadPayloadFormatted(stdoutPath, 0); ok {
			stdoutText = content
		}

		stderrPath := rec.LiveStderrPath(m.logDir)
		var stderrText string
		if len(m.stderrTailer.Buf) > 0 && m.tailedRecID == rec.ID {
			stderrText = FormatPayloadBytes(m.stderrTailer.Buf)
		} else if content, _, ok := ReadPayloadFormatted(stderrPath, 0); ok {
			stderrText = content
		}

		liveTag := ""
		if rec.Status() == events.StatusRunning {
			liveTag = " [LIVE TAILING]"
		}

		b.WriteString(styleSectionTitle.Render(fmt.Sprintf("── Stdout (%s)%s ──", FormatBytes(maxInt64(rec.StdoutBytes, int64(len(m.stdoutTailer.Buf)))), liveTag)) + "\n")
		if stdoutText != "" {
			b.WriteString(styleDim.Render("File: "+stdoutPath) + "\n")
			b.WriteString(stdoutText + "\n\n")
		} else {
			b.WriteString(styleDim.Render("(no stdout captured)") + "\n\n")
		}

		b.WriteString(styleStatusEr.Render(fmt.Sprintf("── Stderr (%s)%s ──", FormatBytes(maxInt64(rec.StderrBytes, int64(len(m.stderrTailer.Buf)))), liveTag)) + "\n")
		if stderrText != "" {
			b.WriteString(styleDim.Render("File: "+stderrPath) + "\n")
			b.WriteString(stderrText + "\n\n")
		} else {
			b.WriteString(styleDim.Render("(no stderr captured)") + "\n\n")
		}
	}

	writeRaw := func() {
		b.WriteString(styleSectionTitle.Render("── Raw JSONL Log Events ──") + "\n")
		if rec.RawStart != "" {
			b.WriteString(styleMuted.Render("start: ") + wrapHard(rec.RawStart, wrapW) + "\n\n")
		} else {
			b.WriteString(styleDim.Render("start: (missing)\n\n"))
		}
		if rec.RawEnd != "" {
			b.WriteString(styleMuted.Render("end:   ") + wrapHard(rec.RawEnd, wrapW) + "\n\n")
		} else {
			b.WriteString(styleDim.Render("end:   (not yet completed)\n\n"))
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
	help := strings.Join([]string{
		styleSectionTitle.Render("pigeonmusewatch - Keyboard & Mouse Reference"),
		"",
		styleBold.Render("Navigation & Panes"),
		"  1 / 2 / 3-9       Jump to Overview, All, or Agent Panes",
		"  Tab / Shift-Tab   Cycle through Overview, All, and Agent Panes",
		"  j / k or ↑ / ↓    Move selection (or scroll in Detail View)",
		"  g / G             Jump to top / bottom",
		"  Enter             Open Agent Timeline (Overview) or Full-Truth Detail View",
		"  x / →             Toggle inline step expansion in Timeline / All feed",
		"  Esc / Backspace   Close Detail View, clear filter, or return to Overview",
		"",
		styleBold.Render("Power-User Filtering & Search"),
		"  /  or  f          Open Filter/Search bar",
		"                    Syntax: agent:<name> session:<id> stream:<name>",
		"                            class:<cls> status:<running|ok|fail>",
		"                            re:<regex> or /<regex>/  or free text",
		"                    Free text & regex match BOTH commands AND captured output.",
		"  s / c             Quick-cycle status filter / class filter",
		"  n / N             Jump to next / previous failed command (or failed agent)",
		"",
		styleBold.Render("Live Monitoring, Clipboard & Export"),
		"  p                 Pause / resume live log & output tailing",
		"  F                 Toggle Follow mode (pin to newest / auto-scroll output)",
		"  o                 Toggle sort order (newest-first vs oldest-first)",
		"  d                 Toggle density (comfortable vs compact)",
		"  t                 Toggle timestamps (relative vs absolute)",
		"  y / Y             Copy selected command / captured output to clipboard",
		"  E                 Export current view to Markdown + JSONL in logs/exports/",
		"  Mouse             Wheel scrolls; click tabs to switch; click row/card twice to open",
		"  ? / q             Toggle this help / Quit",
		"",
		styleMuted.Render("Press ?, Esc, or Enter to close this help screen."),
	}, "\n")

	box := styleHelpModal.Render(help)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) renderFooter() string {
	if m.toastMsg != "" {
		return styleToast.Width(m.width).Render(" " + m.toastMsg)
	}
	var hint string
	if m.detailOpen {
		hint = "1-5:tabs  j/k:scroll  F:follow  p:pause  y:copy cmd  Y:copy out  Esc:back  ?:help"
	} else if m.pane == PaneOverview {
		hint = "Enter:open agent  2:All  Tab:panes  /:search  f:filter  n/N:failures  d:density  t:time  E:export  p:pause  ?:help  q:quit"
	} else {
		hint = "Enter:detail  x:inline  /:search  f:filter  s:status  c:class  n/N:fail  y/Y:copy  E:export  p:pause  F:follow  d:density  t:time  ?:help"
	}
	return styleFooter.Width(m.width).Render(truncateText(hint, maxInt(20, m.width-2)))
}

func (m *Model) renderEmptyState(height int, title, body string) string {
	content := styleBold.Render(title) + "\n\n" + styleMuted.Render(body)
	return lipgloss.Place(m.width, height, lipgloss.Center, lipgloss.Center, content)
}

func (m *Model) renderStatusToken(r *events.CommandRecord) string {
	switch r.Status() {
	case events.StatusRunning:
		if r.Elapsed(m.now) >= 5*time.Second {
			return styleStatusLg.Render(spinnerFrames[m.spinIdx] + " RUN ")
		}
		return styleStatusRn.Render(spinnerFrames[m.spinIdx] + " RUN ")
	case events.StatusOK:
		return styleStatusOK.Render("✓ OK  ")
	case events.StatusFailed:
		return styleStatusEr.Render(fmt.Sprintf("✗ E%-3d", r.ExitCode))
	default:
		return styleStatusCl.Render("○ END ")
	}
}

func (m *Model) renderDurationToken(r *events.CommandRecord) string {
	d := r.Elapsed(m.now)
	txt := fmt.Sprintf("%7s", FormatDuration(d))
	if r.Status() == events.StatusRunning {
		if m.staleDuration(r) >= m.staleThreshold {
			return styleStaleBadge.Render("STALE " + FormatDuration(d))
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
	return FormatRelative(t, m.now)
}

func (m *Model) findAgentCard(key string) *AgentSummary {
	for _, c := range m.agentCards {
		if c.Key == key {
			return c
		}
	}
	return nil
}

func friendlyCommandTitle(r *events.CommandRecord) string {
	if r == nil {
		return "(no commands)"
	}
	if strings.TrimSpace(r.Label) != "" {
		return r.Label
	}
	return classifier.Humanize(r.DisplayCommand(), r.Class, r.Interactive)
}

func renderPayloadBadges(r *events.CommandRecord) string {
	var b []string
	if r.StdinBytes > 0 {
		b = append(b, lipgloss.NewStyle().Foreground(colorPurple).Render("IN"))
	}
	if r.StdoutBytes > 0 || r.StdoutFile != "" {
		b = append(b, lipgloss.NewStyle().Foreground(colorTeal).Render("OUT"))
	}
	if r.StderrBytes > 0 || r.StderrFile != "" {
		b = append(b, lipgloss.NewStyle().Foreground(colorRed).Render("ERR"))
	}
	if r.TTY {
		b = append(b, lipgloss.NewStyle().Foreground(colorAmber).Render("TTY"))
	}
	if len(b) == 0 {
		return styleDim.Render("   ")
	}
	return strings.Join(b, " ")
}

func tailLines(s string, maxLines int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= maxLines {
		return strings.Join(lines, "\n")
	}
	return "...\n" + strings.Join(lines[len(lines)-maxLines:], "\n")
}

func wrapHard(s string, width int) string {
	if width <= 4 {
		return s
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		runes := []rune(line)
		if len(runes) <= width {
			out = append(out, line)
			continue
		}
		for len(runes) > width {
			out = append(out, string(runes[:width]))
			runes = runes[width:]
		}
		if len(runes) > 0 {
			out = append(out, string(runes))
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

func truncFlag(t bool) string {
	if t {
		return " [TRUNCATED]"
	}
	return ""
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
