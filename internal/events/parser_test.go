package events

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/classifier"
)

func TestParseAndCorrelate(t *testing.T) {
	store := NewStore(classifier.ClassifyDefault)

	startLine := `{"ts":"2026-12-17T23:10:00.000Z","event":"start","id":"cmd-1","command":"AGENT_CTX=\"agent=coder;session=s1;label=check git\" git status","pid":999999,"tty":false,"remote_ip":"192.0.2.10","agent":"coder","session":"s1","label":"check git"}`
	ev1, err := ParseLine([]byte(startLine))
	if err != nil || ev1 == nil {
		t.Fatalf("parse start failed: %v", err)
	}
	store.ApplyWithRaw(ev1, startLine)

	rec := store.Get("cmd-1")
	if rec == nil {
		t.Fatalf("expected record cmd-1")
	}
	if rec.Status() != StatusRunning {
		t.Errorf("expected running, got %v", rec.Status())
	}
	if rec.Agent != "coder" || rec.Session != "s1" || rec.Label != "check git" {
		t.Errorf("unexpected identity: %+v", rec)
	}
	if rec.Class != classifier.ClassGit {
		t.Errorf("expected git class, got %q", rec.Class)
	}
	if rec.RawStart != startLine {
		t.Errorf("raw start mismatch")
	}

	endLine := `{"ts":"2026-12-17T23:10:01.250Z","event":"end","id":"cmd-1","tty":false,"agent":"coder","session":"s1","label":"check git","stdin_bytes":0,"stdout_bytes":42,"stdout_file":"payloads/cmd-1.stdout","exit_code":0,"duration_ms":1250}`
	ev2, err := ParseLine([]byte(endLine))
	if err != nil || ev2 == nil {
		t.Fatalf("parse end failed: %v", err)
	}
	store.ApplyWithRaw(ev2, endLine)

	if rec.Status() != StatusOK || rec.DurationMS != 1250 || rec.StdoutBytes != 42 {
		t.Errorf("unexpected completed record: %+v", rec)
	}
}

func TestLegacyEventWithoutAgentFields(t *testing.T) {
	store := NewStore(classifier.ClassifyDefault)
	legacy := `{"ts":"2026-12-17T23:10:00Z","event":"start","id":"old-1","command":"git status -sb","tty":false}`
	ev, err := ParseLine([]byte(legacy))
	if err != nil {
		t.Fatalf("parse legacy failed: %v", err)
	}
	store.ApplyWithRaw(ev, legacy)

	rec := store.Get("old-1")
	if rec.Agent != "untagged" || rec.Stream != "git" {
		t.Errorf("expected untagged/git, got %q/%q", rec.Agent, rec.Stream)
	}
}

func TestTailerMissingMalformedGrowthAndTruncation(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "commands.jsonl")
	store := NewStore(classifier.ClassifyDefault)
	tailer := NewTailer(logPath, store)

	// 1. Missing file is handled gracefully.
	n, exists, err := tailer.Poll()
	if err != nil || exists || n != 0 {
		t.Fatalf("missing file poll: n=%d exists=%v err=%v", n, exists, err)
	}

	// 2. Write valid line + malformed line + partial trailing line (no newline).
	content := "{\"ts\":\"2026-12-17T23:10:00Z\",\"event\":\"start\",\"id\":\"cmd-101\",\"command\":\"echo hi\",\"tty\":false}\n" +
		"{not valid json}\n" +
		"{\"ts\":\"2026-12-17T23:10:01Z\",\"event\":\"end\",\"id\":\"cmd-101\""
	if err := os.WriteFile(logPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	n, exists, err = tailer.Poll()
	if err != nil || !exists || n != 1 {
		t.Fatalf("first poll: n=%d exists=%v err=%v", n, exists, err)
	}
	if store.MalformedLines() != 1 {
		t.Errorf("malformed=%d, want 1", store.MalformedLines())
	}
	if store.Get("cmd-101").Status() != StatusRunning {
		t.Errorf("expected cmd-101 still running before partial line completes")
	}

	// 3. Complete the partial trailing line.
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(",\"exit_code\":0,\"duration_ms\":55}\n")
	_ = f.Close()

	n, exists, err = tailer.Poll()
	if err != nil || !exists || n != 1 {
		t.Fatalf("second poll: n=%d exists=%v err=%v", n, exists, err)
	}
	if store.Get("cmd-101").Status() != StatusOK || store.Get("cmd-101").DurationMS != 55 {
		t.Errorf("expected cmd-101 completed ok/55ms, got %+v", store.Get("cmd-101"))
	}

	// 4. Truncation / rotation resets store cleanly.
	rotated := "{\"ts\":\"2026-12-17T23:12:00Z\",\"event\":\"start\",\"id\":\"b1\",\"command\":\"pwd\",\"tty\":false}\n"
	if err := os.WriteFile(logPath, []byte(rotated), 0o600); err != nil {
		t.Fatal(err)
	}
	n, exists, err = tailer.Poll()
	if err != nil || !exists || n != 1 {
		t.Fatalf("rotated poll: n=%d exists=%v err=%v", n, exists, err)
	}
	if store.Count() != 1 || store.Get("b1") == nil {
		t.Fatalf("expected store reset to [b1], count=%d", store.Count())
	}
	_ = time.Now()
}
