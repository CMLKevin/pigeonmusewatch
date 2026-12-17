package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/config"
	tea "github.com/charmbracelet/bubbletea"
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
