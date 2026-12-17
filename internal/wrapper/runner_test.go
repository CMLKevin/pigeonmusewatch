package wrapper

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CMLKevin/pigeonmusewatch/internal/config"
	"github.com/CMLKevin/pigeonmusewatch/internal/events"
)

func TestCappedCaptureAndTruncationMarker(t *testing.T) {
	dir := t.TempDir()
	cap := NewCappedCapture(true, dir, filepath.Join("payloads", "test.stdout"), 16)
	cap.Record([]byte("0123456789"))
	cap.Record([]byte("ABCDEFGHIJ"))
	summary := cap.Finalize()

	if summary.TotalBytes != 20 {
		t.Fatalf("TotalBytes=%d, want 20", summary.TotalBytes)
	}
	if !summary.Truncated {
		t.Fatalf("expected Truncated=true")
	}
	if summary.RelPath != filepath.Join("payloads", "test.stdout") {
		t.Fatalf("RelPath=%q", summary.RelPath)
	}
	data, err := os.ReadFile(filepath.Join(dir, summary.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("0123456789ABCDEF")) {
		t.Fatalf("unexpected captured prefix: %q", string(data))
	}
	if !strings.Contains(string(data), "truncated at 16 bytes; total stream was 20 bytes") {
		t.Fatalf("missing truncation marker in %q", string(data))
	}
}

func TestCappedCaptureFailOpenOnUnwritablePath(t *testing.T) {
	// Point baseDir to a regular file so MkdirAll fails; Record & Finalize must not panic or fail.
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cap := NewCappedCapture(true, blocker, filepath.Join("payloads", "x.stdout"), 1024)
	cap.Record([]byte("hello"))
	summary := cap.Finalize()
	if summary.TotalBytes != 5 {
		t.Fatalf("TotalBytes=%d, want 5", summary.TotalBytes)
	}
	if summary.RelPath != "" {
		t.Fatalf("expected empty RelPath on fail-open error, got %q", summary.RelPath)
	}
}

func TestRunnerTaggedStdinAndExitCode(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.LogDir = dir

	outFile := filepath.Join(dir, "written.txt")
	stdinPayload := "line1\nunicode: 鸽子\x00binary\nline3\n"

	inR, inW, _ := os.Pipe()
	go func() {
		_, _ = inW.Write([]byte(stdinPayload))
		_ = inW.Close()
	}()
	outR, outW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()

	cmd := `AGENT_CTX="agent=test-agent;session=sess-1;label=write payload" cat > ` + outFile + ` && echo "ok-out" && echo "ok-err" >&2`
	code := Run(Options{
		Config:      cfg,
		OrigCommand: cmd,
		HasOrigCmd:  true,
		Shell:       "/bin/sh",
		Env:         append(os.Environ(), "SSH_CONNECTION=192.0.2.10 55555 192.0.2.20 22"),
		Stdin:       inR,
		Stdout:      outW,
		Stderr:      errW,
	})
	_ = outW.Close()
	_ = errW.Close()
	_ = inR.Close()

	var stdoutBuf, stderrBuf bytes.Buffer
	_, _ = stdoutBuf.ReadFrom(outR)
	_, _ = stderrBuf.ReadFrom(errR)
	_ = outR.Close()
	_ = errR.Close()

	if code != 0 {
		t.Fatalf("exit code=%d, want 0 (stderr=%q)", code, stderrBuf.String())
	}
	written, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != stdinPayload {
		t.Fatalf("written file not byte-identical: got %q, want %q", string(written), stdinPayload)
	}
	if stdoutBuf.String() != "ok-out\n" || stderrBuf.String() != "ok-err\n" {
		t.Fatalf("stdout=%q stderr=%q", stdoutBuf.String(), stderrBuf.String())
	}

	// Verify JSONL events recorded start + end with agent/session/label and capture files.
	store := events.NewStore(nil)
	tailer := events.NewTailer(cfg.CommandsLogPath(), store)
	applied, exists, err := tailer.Poll()
	if err != nil || !exists || applied != 2 {
		t.Fatalf("poll: applied=%d exists=%v err=%v", applied, exists, err)
	}
	recs := store.Records()
	if len(recs) != 1 {
		t.Fatalf("records=%d, want 1", len(recs))
	}
	r := recs[0]
	if r.Agent != "test-agent" || r.Session != "sess-1" || r.Label != "write payload" {
		t.Errorf("identity mismatch: %+v", r)
	}
	if r.RemoteIP != "192.0.2.10" {
		t.Errorf("remote_ip=%q, want 192.0.2.10", r.RemoteIP)
	}
	if r.StdinBytes != int64(len(stdinPayload)) || r.StdinFile == "" {
		t.Errorf("stdin capture mismatch: bytes=%d file=%q", r.StdinBytes, r.StdinFile)
	}
	capturedIn, err := os.ReadFile(events.ResolvePayloadPath(dir, r.StdinFile))
	if err != nil || string(capturedIn) != stdinPayload {
		t.Errorf("captured stdin not byte-identical: err=%v", err)
	}
}
