package locale

import (
	"fmt"
	"os"
	"strings"
)

// Lang identifies a supported UI display language.
type Lang string

const (
	LangEN Lang = "en"
	LangZH Lang = "zh"
)

// Key identifies a localized UI string in the catalog.
type Key string

const (
	// CLI / Usage
	KeyCLIUsageHeader    Key = "cli.usage_header"
	KeyCLIDescription    Key = "cli.description"
	KeyCLIOptionsHeader  Key = "cli.options_header"
	KeyCLIFlagLogDir     Key = "cli.flag.log_dir"
	KeyCLIFlagStaleAfter Key = "cli.flag.stale_after"
	KeyCLIFlagLang       Key = "cli.flag.lang"
	KeyCLIFlagVersion    Key = "cli.flag.version"
	KeyCLIFlagDefault    Key = "cli.flag.default"
	KeyCLIError          Key = "cli.error"

	// Header Bar & Tabs
	KeyBadgeLive   Key = "header.badge.live"
	KeyBadgePaused Key = "header.badge.paused"
	KeyTabOverview Key = "header.tab.overview"
	KeyTabAll      Key = "header.tab.all"

	// Stats Strip
	KeyStatsCounts          Key = "stats.counts"
	KeyStatsFailures        Key = "stats.failures"
	KeyStatsRunningZero     Key = "stats.running_zero"
	KeyStatsRunning         Key = "stats.running"
	KeyStatsLongestStale    Key = "stats.longest_stale"
	KeyStatsLongest         Key = "stats.longest"
	KeyStatsActivity        Key = "stats.activity"
	KeyStatsSlowest         Key = "stats.slowest"
	KeyStatsSkippedBadJSONL Key = "stats.skipped_bad_jsonl"

	// Filter Bar
	KeyFilterPrefix           Key = "filter.prefix"
	KeyFilterHint             Key = "filter.hint"
	KeyFilterRegexErr         Key = "filter.regex_err"
	KeyFilterPlaceholder      Key = "filter.placeholder"
	KeyFilterPlaceholderQuick Key = "filter.placeholder_quick"

	// Overview Pane & Cards
	KeyOverviewTitle            Key = "overview.title"
	KeyOverviewHints            Key = "overview.hints"
	KeyOverviewMoreCards        Key = "overview.more_cards"
	KeyEmptyWaitingTitle        Key = "empty.waiting.title"
	KeyEmptyWaitingBody         Key = "empty.waiting.body"
	KeyEmptyNoAgentsFilterTitle Key = "empty.no_agents_filter.title"
	KeyEmptyNoAgentsFilterBody  Key = "empty.no_agents_filter.body"
	KeyEmptyNoCommandsTitle     Key = "empty.no_commands.title"
	KeyEmptyWatchingPath        Key = "empty.watching_path"
	KeyStatusIdle               Key = "status.idle"
	KeyStatusRunningElapsed     Key = "status.running_elapsed"
	KeyStatusRunningLower       Key = "status.running_lower"
	KeyStatusStaleNoOutput      Key = "status.stale_no_output"
	KeyStatusFailedExit         Key = "status.failed_exit"
	KeyFailCount                Key = "card.fail_count"
	KeyCmdCount                 Key = "card.cmd_count"
	KeyCmdCountShort            Key = "card.cmd_count_short"
	KeyLiveOutput               Key = "card.live_output"
	KeyNoOutputYet              Key = "card.no_output_yet"

	// Feed & Timeline
	KeyAgentHeaderRunning Key = "agent.header.running"
	KeyAgentHeaderFailed  Key = "agent.header.failed"
	KeyAgentHeaderHints   Key = "agent.header.hints"
	KeyFeedEmptyView      Key = "feed.empty.view"
	KeyFeedEmptyWaiting   Key = "feed.empty.waiting"
	KeyFeedEmptyFilter    Key = "feed.empty.filter"
	KeyFeedEmptyHint      Key = "feed.empty.hint"
	KeyRunningBannerTitle Key = "running_banner.title"
	KeyRunningBannerOut   Key = "running_banner.out"
	KeyRunningBannerStale Key = "running_banner.stale"
	KeyRunningBannerMore  Key = "running_banner.more"

	// Table Column Headers
	KeyColStatus   Key = "col.status"
	KeyColTime     Key = "col.time"
	KeyColAgent    Key = "col.agent"
	KeyColClass    Key = "col.class"
	KeyColDuration Key = "col.duration"
	KeyColIO       Key = "col.io"
	KeyColCommand  Key = "col.command"

	// Compact Status / IO Tokens
	KeyTokenRun      Key = "token.run"
	KeyTokenOK       Key = "token.ok"
	KeyTokenEnd      Key = "token.end"
	KeyTokenFailExit Key = "token.fail_exit"
	KeyTokenStale    Key = "token.stale"
	KeyBadgeIn       Key = "badge.in"
	KeyBadgeOut      Key = "badge.out"
	KeyBadgeErr      Key = "badge.err"
	KeyBadgeTTY      Key = "badge.tty"

	// Timeline & Inline Preview
	KeyExitCode            Key = "timeline.exit_code"
	KeyInlineCommand       Key = "inline.command"
	KeyInlineStdoutPreview Key = "inline.stdout_preview"
	KeyInlineStderrPreview Key = "inline.stderr_preview"
	KeyInlineHint          Key = "inline.hint"

	// Detail Screen
	KeyDetailNotFound         Key = "detail.not_found"
	KeyDetailUnavailable      Key = "detail.unavailable"
	KeyDetailExitSuffix       Key = "detail.exit_suffix"
	KeyDetailStaleSince       Key = "detail.stale_since"
	KeyDetailStreamingLive    Key = "detail.streaming_live"
	KeyDetailStillRunning     Key = "detail.still_running"
	KeyDetailEndFormat        Key = "detail.end_format"
	KeyDetailElapsed          Key = "detail.elapsed"
	KeyDetailIDLabel          Key = "detail.id_label"
	KeyDetailMetaLine2        Key = "detail.meta_line2"
	KeyDetailMetaLine3        Key = "detail.meta_line3"
	KeyDetailNone             Key = "detail.none"
	KeyDetailTruncated        Key = "detail.truncated"
	KeyDetailTabAll           Key = "detail.tab.all"
	KeyDetailTabCommand       Key = "detail.tab.command"
	KeyDetailTabStdin         Key = "detail.tab.stdin"
	KeyDetailTabOutput        Key = "detail.tab.output"
	KeyDetailTabRaw           Key = "detail.tab.raw"
	KeyDetailTabStatus        Key = "detail.tab.status"
	KeyBoolOn                 Key = "common.bool_on"
	KeyBoolOff                Key = "common.bool_off"
	KeyDetailSectionCommand   Key = "detail.section.command"
	KeyDetailSectionStdin     Key = "detail.section.stdin"
	KeyDetailFileLabel        Key = "detail.file_label"
	KeyDetailStdinUnavailable Key = "detail.stdin_unavailable"
	KeyDetailStdinEmpty       Key = "detail.stdin_empty"
	KeyDetailLiveTailingTag   Key = "detail.live_tailing_tag"
	KeyDetailSectionStdout    Key = "detail.section.stdout"
	KeyDetailStdoutEmpty      Key = "detail.stdout_empty"
	KeyDetailSectionStderr    Key = "detail.section.stderr"
	KeyDetailStderrEmpty      Key = "detail.stderr_empty"
	KeyDetailSectionRaw       Key = "detail.section.raw"
	KeyDetailRawStartLabel    Key = "detail.raw.start_label"
	KeyDetailRawStartMissing  Key = "detail.raw.start_missing"
	KeyDetailRawEndLabel      Key = "detail.raw.end_label"
	KeyDetailRawEndPending    Key = "detail.raw.end_pending"

	// Help Overlay
	KeyHelpTitle         Key = "help.title"
	KeyHelpSecNav        Key = "help.sec.nav"
	KeyHelpNavPanes      Key = "help.nav.panes"
	KeyHelpNavCycle      Key = "help.nav.cycle"
	KeyHelpNavMove       Key = "help.nav.move"
	KeyHelpNavEdge       Key = "help.nav.edge"
	KeyHelpNavEnter      Key = "help.nav.enter"
	KeyHelpNavExpand     Key = "help.nav.expand"
	KeyHelpNavBack       Key = "help.nav.back"
	KeyHelpSecFilter     Key = "help.sec.filter"
	KeyHelpKeySlashOrF   Key = "help.key.slash_or_f"
	KeyHelpFilterOpen    Key = "help.filter.open"
	KeyHelpFilterSyntax1 Key = "help.filter.syntax1"
	KeyHelpFilterSyntax2 Key = "help.filter.syntax2"
	KeyHelpFilterSyntax3 Key = "help.filter.syntax3"
	KeyHelpFilterNote    Key = "help.filter.note"
	KeyHelpFilterQuick   Key = "help.filter.quick"
	KeyHelpFilterFailJmp Key = "help.filter.fail_jump"
	KeyHelpSecLive       Key = "help.sec.live"
	KeyHelpPause         Key = "help.live.pause"
	KeyHelpFollow        Key = "help.live.follow"
	KeyHelpSort          Key = "help.live.sort"
	KeyHelpDensity       Key = "help.live.density"
	KeyHelpTime          Key = "help.live.time"
	KeyHelpCopy          Key = "help.live.copy"
	KeyHelpExport        Key = "help.live.export"
	KeyHelpKeyMouse      Key = "help.key.mouse"
	KeyHelpMouse         Key = "help.live.mouse"
	KeyHelpQuit          Key = "help.live.quit"
	KeyHelpClose         Key = "help.close"

	// Footer Hints
	KeyFooterDetail   Key = "footer.detail"
	KeyFooterOverview Key = "footer.overview"
	KeyFooterFeed     Key = "footer.feed"

	// Toasts
	KeyToastClearedFilters     Key = "toast.cleared_filters"
	KeyToastResumedEvents      Key = "toast.resumed_events"
	KeyToastResumed            Key = "toast.resumed"
	KeyToastPaused             Key = "toast.paused"
	KeyToastDetailPaused       Key = "toast.detail_paused"
	KeyToastDetailResumed      Key = "toast.detail_resumed"
	KeyToastFollowOn           Key = "toast.follow_on"
	KeyToastFollowOff          Key = "toast.follow_off"
	KeyToastDetailFollowOn     Key = "toast.detail_follow_on"
	KeyToastDetailFollowOff    Key = "toast.detail_follow_off"
	KeyToastOrderNewest        Key = "toast.order_newest"
	KeyToastOrderOldest        Key = "toast.order_oldest"
	KeyToastDensityCompact     Key = "toast.density_compact"
	KeyToastDensityComfortable Key = "toast.density_comfortable"
	KeyToastTimeAbsolute       Key = "toast.time_absolute"
	KeyToastTimeRelative       Key = "toast.time_relative"
	KeyToastCopyFailed         Key = "toast.copy_failed"
	KeyToastCopiedCmd          Key = "toast.copied_cmd"
	KeyToastNoOutputToCopy     Key = "toast.no_output_to_copy"
	KeyToastCopiedOutput       Key = "toast.copied_output"
	KeyToastNoClipboardTool    Key = "toast.no_clipboard_tool"
	KeyToastJumpAgentFail      Key = "toast.jump_agent_fail"
	KeyToastNoAgentFailures    Key = "toast.no_agent_failures"
	KeyToastJumpCmdFail        Key = "toast.jump_cmd_fail"
	KeyToastNoCmdFailures      Key = "toast.no_cmd_failures"
	KeyToastStatusFilterAll    Key = "toast.status_filter_all"
	KeyToastClassFilterAll     Key = "toast.class_filter_all"
	KeyToastFilterApplied      Key = "toast.filter_applied"
	KeyToastExportFailed       Key = "toast.export_failed"
	KeyToastExported           Key = "toast.exported"

	// Relative Time
	KeyTimeJustNow  Key = "time.just_now"
	KeyTimeSecsAgo  Key = "time.secs_ago"
	KeyTimeMinsAgo  Key = "time.mins_ago"
	KeyTimeHoursAgo Key = "time.hours_ago"
	KeyTimeDaysAgo  Key = "time.days_ago"

	// Payload & Export Formatting
	KeyBinaryPayloadHeader   Key = "payload.binary_header"
	KeyBinaryPayloadOmitted  Key = "payload.binary_omitted"
	KeyNoCommandsPlaceholder Key = "cmd.none"
	KeyInteractiveShellCmd   Key = "cmd.interactive_shell"
	KeyEmptyCmd              Key = "cmd.empty"
	KeyExportTitle           Key = "export.title"
	KeyExportGenerated       Key = "export.generated"
	KeyExportCommands        Key = "export.commands"
	KeyExportAgentSession    Key = "export.agent_session"
	KeyExportClass           Key = "export.class"
	KeyExportStarted         Key = "export.started"
	KeyExportExit            Key = "export.exit"
	KeyExportDuration        Key = "export.duration"
	KeyExportStdout          Key = "export.stdout"
	KeyExportStderr          Key = "export.stderr"

	// Command Humanization Summaries
	KeyHumanInteractiveShell   Key = "human.interactive_shell"
	KeyHumanEmptyCommand       Key = "human.empty_command"
	KeyHumanRunningCommand     Key = "human.running_command"
	KeyHumanWritingTarget      Key = "human.writing_target"
	KeyHumanCreatingDir        Key = "human.creating_dir"
	KeyHumanRemovingTarget     Key = "human.removing_target"
	KeyHumanCopyingTo          Key = "human.copying_to"
	KeyHumanMovingTo           Key = "human.moving_to"
	KeyHumanTouchingTarget     Key = "human.touching_target"
	KeyHumanWritingFile        Key = "human.writing_file"
	KeyHumanListingTarget      Key = "human.listing_target"
	KeyHumanListingFiles       Key = "human.listing_files"
	KeyHumanSearchingWith      Key = "human.searching_with"
	KeyHumanInspectingTarget   Key = "human.inspecting_target"
	KeyHumanInspectingFile     Key = "human.inspecting_file"
	KeyHumanReadingTarget      Key = "human.reading_target"
	KeyHumanReadingFiles       Key = "human.reading_files"
	KeyHumanRunningGitSub      Key = "human.running_git_sub"
	KeyHumanRunningGit         Key = "human.running_git"
	KeyHumanRunningPythonFile  Key = "human.running_python_file"
	KeyHumanRunningPythonTests Key = "human.running_python_tests"
	KeyHumanRunningPythonCmd   Key = "human.running_python_cmd"
	KeyHumanPackage3           Key = "human.package_3"
	KeyHumanPackage2           Key = "human.package_2"
	KeyHumanManagingPackages   Key = "human.managing_packages"
	KeyHumanProcessControl     Key = "human.process_control"
	KeyHumanCheckingProcesses  Key = "human.checking_processes"
	KeyHumanHTTPRequest        Key = "human.http_request"
	KeyHumanNetworkOp          Key = "human.network_op"
	KeyHumanAppleScript        Key = "human.applescript"
	KeyHumanScreenCapture      Key = "human.screen_capture"
	KeyHumanOpeningTarget      Key = "human.opening_target"
	KeyHumanOpeningMacItem     Key = "human.opening_mac_item"
	KeyHumanGUIAction          Key = "human.gui_action"
	KeyHumanTmuxSub            Key = "human.tmux_sub"
	KeyHumanManagingTmux       Key = "human.managing_tmux"
	KeyHumanRunningScript      Key = "human.running_script"
	KeyHumanRunningShellScript Key = "human.running_shell_script"
)

// Bundle provides localized string lookups for a resolved language.
type Bundle struct {
	lang    Lang
	catalog map[Key]string
}

// New returns the Bundle for lang, falling back to English if unsupported.
func New(lang Lang) *Bundle {
	if lang == LangZH {
		return &Bundle{lang: LangZH, catalog: catalogZH}
	}
	return &Bundle{lang: LangEN, catalog: catalogEN}
}

// Default returns the English fallback bundle.
func Default() *Bundle {
	return New(LangEN)
}

// Lang returns the active language of the bundle.
func (b *Bundle) Lang() Lang {
	if b == nil {
		return LangEN
	}
	return b.lang
}

// T returns the localized string for k, falling back to English if missing.
func (b *Bundle) T(k Key) string {
	if b != nil && b.catalog != nil {
		if s, ok := b.catalog[k]; ok {
			return s
		}
	}
	if s, ok := catalogEN[k]; ok {
		return s
	}
	return string(k)
}

// Tf formats the localized string for k using fmt.Sprintf.
func (b *Bundle) Tf(k Key, args ...any) string {
	return fmt.Sprintf(b.T(k), args...)
}

// ParseLang parses an explicitly configured language tag (en, zh, zh-CN, case-insensitive).
// Returns ("", false) for empty or unrecognized values.
func ParseLang(raw string) (Lang, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "en":
		return LangEN, true
	case "zh", "zh-cn":
		return LangZH, true
	default:
		return "", false
	}
}

// ResolveInput holds all inputs to language resolution in precedence order.
type ResolveInput struct {
	FlagLang   string
	EnvPMWLang string
	ConfigLang string
	LCAll      string
	LCMessages string
	LangEnv    string
}

// Resolve determines the active UI language using the documented precedence:
// --lang CLI flag > PMW_LANG env var > config lang > system locale (LC_ALL/LC_MESSAGES/LANG; any zh* selects Chinese) > English.
// Invalid values fall through cleanly to the next source without error.
func Resolve(in ResolveInput) Lang {
	if lang, ok := ParseLang(in.FlagLang); ok {
		return lang
	}
	if lang, ok := ParseLang(in.EnvPMWLang); ok {
		return lang
	}
	if lang, ok := ParseLang(in.ConfigLang); ok {
		return lang
	}
	// POSIX locale precedence: first non-empty of LC_ALL, LC_MESSAGES, LANG.
	for _, sysLoc := range []string{in.LCAll, in.LCMessages, in.LangEnv} {
		trimmed := strings.TrimSpace(sysLoc)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(trimmed), "zh") {
			return LangZH
		}
		return LangEN
	}
	return LangEN
}

// ResolveFromEnv resolves the active UI language using flagLang, configLang,
// and the current process environment variables.
func ResolveFromEnv(flagLang, configLang string) Lang {
	return Resolve(ResolveInput{
		FlagLang:   flagLang,
		EnvPMWLang: os.Getenv("PMW_LANG"),
		ConfigLang: configLang,
		LCAll:      os.Getenv("LC_ALL"),
		LCMessages: os.Getenv("LC_MESSAGES"),
		LangEnv:    os.Getenv("LANG"),
	})
}

// Catalogs returns all registered language catalogs (used by completeness tests).
func Catalogs() map[Lang]map[Key]string {
	return map[Lang]map[Key]string{
		LangEN: catalogEN,
		LangZH: catalogZH,
	}
}
