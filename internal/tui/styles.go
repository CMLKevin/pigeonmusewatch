package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/classifier"
	"github.com/CMLKevin/pigeonmusewatch/internal/tui/locale"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

// Calm Muse-inspired dark palette with high-contrast running/alert accents.
var (
	colorBgSubtle  = lipgloss.Color("#1E2028")
	colorBgCard    = lipgloss.Color("#232632")
	colorBgSelect  = lipgloss.Color("#2D3347")
	colorBorder    = lipgloss.Color("#3A4056")
	colorBorderHi  = lipgloss.Color("#7AA2F7")
	colorBorderRun = lipgloss.Color("#2AC3DE")
	colorBorderWrn = lipgloss.Color("#E0AF68")
	colorBorderErr = lipgloss.Color("#F7768E")

	colorText      = lipgloss.Color("#E2E6F3")
	colorTextMuted = lipgloss.Color("#8B92AB")
	colorTextDim   = lipgloss.Color("#5C637A")

	colorAccent = lipgloss.Color("#7AA2F7")
	colorCyan   = lipgloss.Color("#2AC3DE")
	colorGreen  = lipgloss.Color("#9ECE6A")
	colorAmber  = lipgloss.Color("#E0AF68")
	colorRed    = lipgloss.Color("#F7768E")
	colorPurple = lipgloss.Color("#BB9AF7")
	colorTeal   = lipgloss.Color("#73DACA")

	styleBrand = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#15161E")).
			Background(colorAccent).
			Padding(0, 1)

	styleLiveBadge = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#15161E")).
			Background(colorGreen).
			Padding(0, 1)

	stylePausedBadge = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#15161E")).
				Background(colorAmber).
				Padding(0, 1)

	styleTabActive = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorBgSelect).
			Padding(0, 1)

	styleTabInactive = lipgloss.NewStyle().
				Foreground(colorTextMuted).
				Padding(0, 1)

	styleStatsBar = lipgloss.NewStyle().
			Foreground(colorTextMuted).
			Background(colorBgSubtle).
			Padding(0, 1)

	styleCard = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1).
			MarginLeft(1)

	styleCardSelected = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorBorderHi).
				Background(colorBgCard).
				Padding(0, 1).
				MarginLeft(1)

	styleCardRunning = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorBorderRun).
				Padding(0, 1).
				MarginLeft(1)

	styleCardRunningSel = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorCyan).
				Background(colorBgCard).
				Padding(0, 1).
				MarginLeft(1)

	styleRunningBanner = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorBorderRun).
				Padding(0, 1).
				MarginLeft(1)

	styleStaleBanner = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorBorderWrn).
				Padding(0, 1).
				MarginLeft(1)

	styleSectionTitle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorAccent)

	styleMuted = lipgloss.NewStyle().Foreground(colorTextMuted)
	styleDim   = lipgloss.NewStyle().Foreground(colorTextDim)
	styleBold  = lipgloss.NewStyle().Bold(true).Foreground(colorText)

	styleColHeader = lipgloss.NewStyle().
			Foreground(colorTextMuted).
			Bold(true)

	styleStatusOK = lipgloss.NewStyle().Foreground(colorGreen).Bold(true)
	styleStatusEr = lipgloss.NewStyle().Foreground(colorRed).Bold(true)
	styleStatusRn = lipgloss.NewStyle().Foreground(colorCyan).Bold(true)
	styleStatusLg = lipgloss.NewStyle().Foreground(colorAmber).Bold(true)
	styleStatusCl = lipgloss.NewStyle().Foreground(colorTextMuted)

	styleStaleBadge = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#15161E")).
			Background(colorAmber).
			Padding(0, 1)

	styleRowSelected = lipgloss.NewStyle().
				Background(colorBgSelect).
				Foreground(colorText)

	styleInlineBox = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, false, true).
			BorderForeground(colorBorderHi).
			PaddingLeft(1).
			MarginLeft(2)

	styleDetailHeader = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorBorder).
				Padding(0, 1)

	styleHelpModal = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(colorAccent).
			Padding(0, 2)

	styleFooter = lipgloss.NewStyle().
			Foreground(colorTextMuted).
			Background(colorBgSubtle).
			Padding(0, 1)

	styleToast = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#15161E")).
			Background(colorTeal).
			Padding(0, 1)
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// ClassBadge renders a compact color-coded badge for a command class.
func ClassBadge(class string) string {
	fg := colorTextMuted
	switch class {
	case classifier.ClassFileWrite:
		fg = lipgloss.Color("#FF9E64")
	case classifier.ClassFileRead:
		fg = lipgloss.Color("#7DCFFF")
	case classifier.ClassPython:
		fg = lipgloss.Color("#E0AF68")
	case classifier.ClassShellScript:
		fg = lipgloss.Color("#9ECE6A")
	case classifier.ClassGit:
		fg = lipgloss.Color("#F7768E")
	case classifier.ClassNetwork:
		fg = lipgloss.Color("#2AC3DE")
	case classifier.ClassProcessControl:
		fg = lipgloss.Color("#BB9AF7")
	case classifier.ClassPackage:
		fg = lipgloss.Color("#73DACA")
	case classifier.ClassGUI:
		fg = lipgloss.Color("#FF75A0")
	case classifier.ClassTmux:
		fg = lipgloss.Color("#7AA2F7")
	default:
		fg = colorTextMuted
	}
	if class == "" {
		class = classifier.ClassOther
	}
	return lipgloss.NewStyle().Foreground(fg).Render("[" + class + "]")
}

// AgentBadge renders a consistent colored badge for an agent/session or stream.
func AgentBadge(name string) string {
	palette := []lipgloss.Color{
		lipgloss.Color("#7AA2F7"),
		lipgloss.Color("#BB9AF7"),
		lipgloss.Color("#73DACA"),
		lipgloss.Color("#FF9E64"),
		lipgloss.Color("#2AC3DE"),
		lipgloss.Color("#9ECE6A"),
	}
	if strings.HasPrefix(name, "untagged") {
		return lipgloss.NewStyle().Foreground(colorTextMuted).Render(name)
	}
	var h int
	for _, r := range name {
		h = h*31 + int(r)
	}
	if h < 0 {
		h = -h
	}
	fg := palette[h%len(palette)]
	return lipgloss.NewStyle().Foreground(fg).Bold(true).Render(name)
}

// RenderSparkline converts non-negative bucket counts into a Unicode block sparkline.
func RenderSparkline(counts []int) string {
	blocks := []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
	maxVal := 0
	for _, c := range counts {
		if c > maxVal {
			maxVal = c
		}
	}
	var b strings.Builder
	for _, c := range counts {
		if c <= 0 || maxVal == 0 {
			b.WriteRune('▁')
			continue
		}
		idx := (c * (len(blocks) - 1)) / maxVal
		if idx < 0 {
			idx = 0
		}
		if idx >= len(blocks) {
			idx = len(blocks) - 1
		}
		b.WriteRune(blocks[idx])
	}
	return lipgloss.NewStyle().Foreground(colorCyan).Render(b.String())
}

// FormatDuration renders human-friendly millisecond/second/minute durations.
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	mins := int(d.Minutes())
	secs := int(d.Seconds()) % 60
	if mins < 60 {
		return fmt.Sprintf("%dm%02ds", mins, secs)
	}
	hrs := mins / 60
	mins = mins % 60
	return fmt.Sprintf("%dh%02dm", hrs, mins)
}

// FormatRelative renders calm Muse-style relative timestamps in English.
func FormatRelative(t, now time.Time) string {
	return FormatRelativeLocalized(t, now, locale.Default())
}

// FormatRelativeLocalized renders relative timestamps in the active locale.
func FormatRelativeLocalized(t, now time.Time, loc *locale.Bundle) string {
	if t.IsZero() {
		return "-"
	}
	if loc == nil {
		loc = locale.Default()
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < 2*time.Second:
		return loc.T(locale.KeyTimeJustNow)
	case d < time.Minute:
		return loc.Tf(locale.KeyTimeSecsAgo, int(d.Seconds()))
	case d < time.Hour:
		return loc.Tf(locale.KeyTimeMinsAgo, int(d.Minutes()))
	case d < 24*time.Hour:
		return loc.Tf(locale.KeyTimeHoursAgo, int(d.Hours()))
	default:
		return loc.Tf(locale.KeyTimeDaysAgo, int(d.Hours()/24))
	}
}

// FormatBytes renders compact byte sizes.
func FormatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%dB", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1fKB", float64(n)/1024.0)
	default:
		return fmt.Sprintf("%.2fMB", float64(n)/(1024.0*1024.0))
	}
}

// truncateText truncates s so its terminal display width is at most maxWidth columns,
// handling CJK double-width runes, newlines, and tabs cleanly.
func truncateText(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	clean := strings.ReplaceAll(s, "\r", "")
	clean = strings.ReplaceAll(clean, "\n", " ↵ ")
	clean = strings.ReplaceAll(clean, "\t", " ")
	if runewidth.StringWidth(clean) <= maxWidth {
		return clean
	}
	if maxWidth <= 3 {
		return runewidth.Truncate(clean, maxWidth, "")
	}
	return runewidth.Truncate(clean, maxWidth, "...")
}

// padRightWidth pads a plain or ANSI-styled string on the right to targetWidth display columns.
func padRightWidth(s string, targetWidth int) string {
	w := lipgloss.Width(s)
	if w >= targetWidth {
		return s
	}
	return s + strings.Repeat(" ", targetWidth-w)
}

// padLeftWidth pads a plain or ANSI-styled string on the left to targetWidth display columns.
func padLeftWidth(s string, targetWidth int) string {
	w := lipgloss.Width(s)
	if w >= targetWidth {
		return s
	}
	return strings.Repeat(" ", targetWidth-w) + s
}

// fitWidth truncates a plain string to at most targetWidth display columns and
// pads on the right with spaces so its exact display width is targetWidth.
func fitWidth(s string, targetWidth int) string {
	if targetWidth <= 0 {
		return ""
	}
	return padRightWidth(truncateText(s, targetWidth), targetWidth)
}
