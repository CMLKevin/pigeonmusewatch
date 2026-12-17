package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/config"
	"github.com/CMLKevin/pigeonmusewatch/internal/tui/locale"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

func TestQueryParsingAndOutputSearch(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, config.CommandsLogName)
	payloadDir := filepath.Join(dir, config.PayloadsSubdir)
	if err := os.MkdirAll(payloadDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(payloadDir, "c2.stdout"), []byte("build failed: missing frobnicate symbol\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	jsonl := strings.Join([]string{
		`{"ts":"2026-12-17T23:00:00Z","event":"start","id":"c1","command":"AGENT_CTX=\"agent=coder;session=s1;label=check git\" git status","tty":false,"agent":"coder","session":"s1","label":"check git"}`,
		`{"ts":"2026-12-17T23:00:01Z","event":"end","id":"c1","tty":false,"agent":"coder","session":"s1","label":"check git","exit_code":0,"duration_ms":210}`,
		`{"ts":"2026-12-17T23:01:00Z","event":"start","id":"c2","command":"AGENT_CTX=\"agent=worker-1;session=s2;label=build app\" python3 build.py","tty":false,"agent":"worker-1","session":"s2","label":"build app"}`,
		`{"ts":"2026-12-17T23:01:02Z","event":"end","id":"c2","tty":false,"agent":"worker-1","session":"s2","label":"build app","stdout_bytes":40,"stdout_file":"payloads/c2.stdout","exit_code":2,"duration_ms":2000}`,
		`{"ts":"2026-12-17T23:02:00Z","event":"start","id":"c3","command":"tmux list-sessions","tty":false,"agent":"untagged","stream":"tmux"}`,
		`{"ts":"2026-12-17T23:02:01Z","event":"end","id":"c3","tty":false,"agent":"untagged","stream":"tmux","exit_code":0,"duration_ms":15}`,
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(jsonl), 0o600); err != nil {
		t.Fatal(err)
	}

	m := NewModel(Options{LogDir: dir, LogPath: logPath, StaleThreshold: 15 * time.Second, Version: "test"})
	if len(m.agentCards) != 3 {
		t.Fatalf("expected 3 agent cards (coder/s1, worker-1/s2, untagged/tmux), got %d", len(m.agentCards))
	}

	// Filter by status:fail and output text match ("frobnicate").
	q := ParseQuery("status:fail frobnicate")
	m.query = q
	m.rebuildProjections()
	if len(m.visibleRecs) != 1 || m.visibleRecs[0].ID != "c2" {
		t.Fatalf("expected only c2 to match output+status filter, got %d recs", len(m.visibleRecs))
	}

	// Regex across output
	m.query = ParseQuery("/frob[a-z]+/")
	m.rebuildProjections()
	if len(m.visibleRecs) != 1 || m.visibleRecs[0].ID != "c2" {
		t.Fatalf("expected regex match on captured output for c2")
	}

	// Clear filter & test view rendering across Overview, All, Agent pane, Detail view, and Export.
	m.query = ParseQuery("")
	m.rebuildProjections()

	overview := m.View()
	if !strings.Contains(overview, "coder/s1") || !strings.Contains(overview, "untagged/tmux") {
		t.Fatalf("overview missing expected agent cards:\n%s", overview)
	}

	// Switch to All pane (key '2') and jump to failure (key 'n').
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	if m.pane != PaneAll {
		t.Fatalf("expected PaneAll")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if sel := m.selectedRecord(); sel == nil || sel.ID != "c2" {
		t.Fatalf("expected failure jump to select c2, got %+v", sel)
	}

	// Open Full-Truth Detail View.
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.detailOpen || m.detailID != "c2" {
		t.Fatalf("expected detail view open on c2")
	}
	detailView := m.View()
	if !strings.Contains(detailView, "missing frobnicate symbol") {
		t.Fatalf("detail view missing captured stdout content")
	}

	// Export view to Markdown + JSONL.
	mdPath, jsonlPath, err := ExportView(dir, "worker-1", m.visibleRecs)
	if err != nil {
		t.Fatalf("export failed: %v", err)
	}
	if _, err := os.Stat(mdPath); err != nil {
		t.Fatalf("missing exported markdown: %v", err)
	}
	if _, err := os.Stat(jsonlPath); err != nil {
		t.Fatalf("missing exported jsonl: %v", err)
	}
}

func TestCJKWidthHelpers(t *testing.T) {
	// CJK string "中文测试对齐检查" has 8 runes, 16 display columns.
	s := "中文测试对齐检查"
	if got := truncateText(s, 10); runewidth.StringWidth(got) > 10 {
		t.Fatalf("truncateText(%q, 10) = %q (width %d > 10)", s, got, runewidth.StringWidth(got))
	}
	if got := fitWidth("12分钟前", 9); lipgloss.Width(got) != 9 {
		t.Fatalf("fitWidth CJK time width = %d, want 9 (%q)", lipgloss.Width(got), got)
	}
	if got := fitWidth("just now", 9); lipgloss.Width(got) != 9 {
		t.Fatalf("fitWidth ASCII time width = %d, want 9 (%q)", lipgloss.Width(got), got)
	}
	wrapped := wrapHard("这是一段用于测试中文字符自动换行宽度的长文本消息", 12)
	for _, line := range strings.Split(wrapped, "\n") {
		if w := runewidth.StringWidth(line); w > 12 {
			t.Errorf("wrapHard line %q exceeded display width 12 (got %d)", line, w)
		}
	}
}

func TestChineseTUIRenderingAndAlignment(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, config.CommandsLogName)
	payloadDir := filepath.Join(dir, config.PayloadsSubdir)
	if err := os.MkdirAll(payloadDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(payloadDir, "c2.stdout"), []byte("构建失败：缺少依赖项\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(payloadDir, "c2.stderr"), []byte("exit status 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(payloadDir, "c1.stdin"), []byte{0x00, 0x01, 0x02, 0xff}, 0o600); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	ts1 := now.Add(-3 * time.Minute).Format(time.RFC3339)
	ts1End := now.Add(-3*time.Minute + 210*time.Millisecond).Format(time.RFC3339)
	ts2 := now.Add(-45 * time.Second).Format(time.RFC3339)
	ts2End := now.Add(-43 * time.Second).Format(time.RFC3339)
	ts3 := now.Add(-20 * time.Second).Format(time.RFC3339)

	jsonl := strings.Join([]string{
		`{"ts":"` + ts1 + `","event":"start","id":"c1","command":"AGENT_CTX=\"agent=代码助手;session=主分支;label=检查仓库状态与变更\" git status -sb","tty":false,"agent":"代码助手","session":"主分支","label":"检查仓库状态与变更","pid":999999}`,
		`{"ts":"` + ts1End + `","event":"end","id":"c1","tty":false,"agent":"代码助手","session":"主分支","label":"检查仓库状态与变更","stdin_bytes":4,"stdin_file":"payloads/c1.stdin","exit_code":0,"duration_ms":210}`,
		`{"ts":"` + ts2 + `","event":"start","id":"c2","command":"AGENT_CTX=\"agent=worker-1;session=build;label=构建发布包并执行测试\" python3 build.py","tty":false,"agent":"worker-1","session":"build","label":"构建发布包并执行测试","pid":999998}`,
		`{"ts":"` + ts2End + `","event":"end","id":"c2","tty":false,"agent":"worker-1","session":"build","label":"构建发布包并执行测试","stdout_bytes":31,"stdout_file":"payloads/c2.stdout","stderr_bytes":14,"stderr_file":"payloads/c2.stderr","exit_code":2,"duration_ms":2000}`,
		`{"ts":"` + ts3 + `","event":"start","id":"c3","command":"AGENT_CTX=\"agent=coder;session=ci;label=运行单元测试\" go test -v ./...","tty":false,"agent":"coder","session":"ci","label":"运行单元测试","pid":` + "1" + `}`,
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(jsonl), 0o600); err != nil {
		t.Fatal(err)
	}

	const termW = 100
	const termH = 32
	m := NewModel(Options{
		LogDir:         dir,
		LogPath:        logPath,
		StaleThreshold: 15 * time.Second,
		Version:        "test",
		Lang:           locale.LangZH,
	})
	m.Update(tea.WindowSizeMsg{Width: termW, Height: termH})

	assertNoOverflow := func(viewName, rendered string) {
		t.Helper()
		for i, line := range strings.Split(rendered, "\n") {
			if w := lipgloss.Width(line); w > termW {
				t.Errorf("%s line %d overflowed terminal width %d (got %d): %q", viewName, i+1, termW, w, line)
			}
		}
	}

	// 1. Overview (card mode)
	ov := m.View()
	assertNoOverflow("overview-cards-zh", ov)
	for _, want := range []string{"1:总览", "2:全局流", "● 实时", "Agent 与会话", "代码助手/主分支"} {
		if !strings.Contains(ov, want) {
			t.Errorf("zh overview missing %q:\n%s", want, ov)
		}
	}

	// 2. Overview (compact mode)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	ovCompact := m.View()
	assertNoOverflow("overview-compact-zh", ovCompact)
	if !strings.Contains(ovCompact, "显示密度: 紧凑") {
		t.Errorf("expected Chinese density toast in compact overview")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}}) // back to comfortable

	// 3. All Feed (with column headers)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	allView := m.View()
	assertNoOverflow("all-feed-zh", allView)
	for _, want := range []string{"状态", "时间", "Agent / 会话", "类别", "耗时", "命令"} {
		if !strings.Contains(allView, want) {
			t.Errorf("zh All feed missing column header %q:\n%s", want, allView)
		}
	}

	// 4. Per-Agent Timeline + inline expansion
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	timelineView := m.View()
	assertNoOverflow("timeline-zh", timelineView)
	if !strings.Contains(timelineView, "命令:") {
		t.Errorf("zh timeline inline expansion missing Chinese command label:\n%s", timelineView)
	}

	// 5. Detail view (open c2 with stdout/stderr)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	detailView := m.View()
	assertNoOverflow("detail-zh", detailView)
	for _, want := range []string{"1:全部", "2:命令", "3:标准输入", "4:输出", "5:原始事件", "完整命令", "构建失败：缺少依赖项"} {
		if !strings.Contains(detailView, want) {
			t.Errorf("zh detail view missing %q:\n%s", want, detailView)
		}
	}

	// 6. Help overlay
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	helpView := m.View()
	assertNoOverflow("help-zh", helpView)
	if !strings.Contains(helpView, "快捷键与鼠标操作参考") {
		t.Errorf("zh help overlay missing Chinese title:\n%s", helpView)
	}

	// 7. Localized Export preserves verbatim JSONL while localizing Markdown headings
	mdPath, jsonlPath, err := ExportViewLocalized(dir, "all", m.allRecords, locale.New(locale.LangZH))
	if err != nil {
		t.Fatalf("ExportViewLocalized failed: %v", err)
	}
	mdBytes, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mdBytes), "导出报告") || !strings.Contains(string(mdBytes), "git status -sb") {
		t.Errorf("exported zh markdown missing expected header or raw command:\n%s", string(mdBytes))
	}
	jlBytes, err := os.ReadFile(jsonlPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(jlBytes), `"agent":"代码助手"`) {
		t.Errorf("exported JSONL should preserve verbatim log data:\n%s", string(jlBytes))
	}
}
