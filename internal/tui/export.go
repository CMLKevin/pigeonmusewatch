package tui

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CMLKevin/pigeonmusewatch/internal/events"
	"github.com/CMLKevin/pigeonmusewatch/internal/tui/locale"
)

// ErrNoClipboardTool is returned when no supported clipboard utility is in PATH.
var ErrNoClipboardTool = errors.New("no clipboard tool found (tried pbcopy, wl-copy, xclip, xsel)")

// LiveFileTailer incrementally reads a single capture file (stdout/stderr)
// without re-reading earlier bytes on every TUI tick.
type LiveFileTailer struct {
	Path   string
	Offset int64
	Buf    []byte
	ModAt  time.Time
}

const maxLiveBufferBytes = 2 * 1024 * 1024

// Reset points the tailer at a new file path.
func (t *LiveFileTailer) Reset(path string) {
	if t.Path == path {
		return
	}
	t.Path = path
	t.Offset = 0
	t.Buf = nil
	t.ModAt = time.Time{}
}

// Poll reads any newly appended bytes from the capture file.
// Returns true if new bytes arrived.
func (t *LiveFileTailer) Poll() bool {
	if t.Path == "" {
		return false
	}
	info, err := os.Stat(t.Path)
	if err != nil {
		return false
	}
	t.ModAt = info.ModTime()
	if info.Size() < t.Offset {
		t.Offset = 0
		t.Buf = nil
	}
	if info.Size() == t.Offset {
		return false
	}
	f, err := os.Open(t.Path)
	if err != nil {
		return false
	}
	defer f.Close()
	if _, err := f.Seek(t.Offset, io.SeekStart); err != nil {
		return false
	}
	toRead := info.Size() - t.Offset
	if toRead > 512*1024 {
		toRead = 512 * 1024
	}
	chunk := make([]byte, toRead)
	n, _ := f.Read(chunk)
	if n <= 0 {
		return false
	}
	t.Offset += int64(n)
	t.Buf = append(t.Buf, chunk[:n]...)
	if len(t.Buf) > maxLiveBufferBytes {
		t.Buf = t.Buf[len(t.Buf)-maxLiveBufferBytes:]
	}
	return true
}

// OutputActivityInfo reports live output bytes and time since last output byte
// for a running command (used for hung-command / stale detection).
type OutputActivityInfo struct {
	Bytes      int64
	LastByteAt time.Time
	HasOutput  bool
}

// InspectLiveOutputActivity stats the stdout/stderr capture files for a running command.
func InspectLiveOutputActivity(logDir string, rec *events.CommandRecord) OutputActivityInfo {
	var info OutputActivityInfo
	for _, p := range []string{rec.LiveStdoutPath(logDir), rec.LiveStderrPath(logDir)} {
		if p == "" {
			continue
		}
		st, err := os.Stat(p)
		if err != nil || st.Size() == 0 {
			continue
		}
		info.HasOutput = true
		info.Bytes += st.Size()
		if st.ModTime().After(info.LastByteAt) {
			info.LastByteAt = st.ModTime()
		}
	}
	return info
}

// ReadPayloadFormatted reads a payload file and formats it safely for terminal display
// using the default English locale.
func ReadPayloadFormatted(path string, maxBytes int64) (string, int64, bool) {
	return ReadPayloadFormattedLocalized(path, maxBytes, locale.Default())
}

// ReadPayloadFormattedLocalized reads a payload file and formats it safely for terminal display
// (rendering UTF-8 text verbatim, or a localized hex preview header if binary).
func ReadPayloadFormattedLocalized(path string, maxBytes int64, loc *locale.Bundle) (string, int64, bool) {
	if path == "" {
		return "", 0, false
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", 0, false
	}
	f, err := os.Open(path)
	if err != nil {
		return "", 0, false
	}
	defer f.Close()

	limit := info.Size()
	if maxBytes > 0 && limit > maxBytes {
		limit = maxBytes
	}
	data := make([]byte, limit)
	n, _ := io.ReadFull(f, data)
	data = data[:n]
	return FormatPayloadBytesLocalized(data, loc), info.Size(), true
}

// FormatPayloadBytes renders arbitrary bytes cleanly for terminal display in English.
func FormatPayloadBytes(data []byte) string {
	return FormatPayloadBytesLocalized(data, locale.Default())
}

// FormatPayloadBytesLocalized renders arbitrary bytes cleanly for terminal display.
func FormatPayloadBytesLocalized(data []byte, loc *locale.Bundle) string {
	if len(data) == 0 {
		return ""
	}
	if loc == nil {
		loc = locale.Default()
	}
	if isLikelyBinary(data) {
		preview := data
		note := ""
		if len(preview) > 4096 {
			preview = preview[:4096]
			note = loc.Tf(locale.KeyBinaryPayloadOmitted, len(data)-4096)
		}
		return fmt.Sprintf("%s\n%s%s", loc.Tf(locale.KeyBinaryPayloadHeader, len(data)), hex.Dump(preview), note)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

func isLikelyBinary(data []byte) bool {
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	return !utf8.Valid(sample)
}

// CopyToClipboard writes text to the system clipboard (pbcopy on macOS,
// wl-copy / xclip / xsel on Linux).
func CopyToClipboard(text string) error {
	candidates := [][]string{
		{"pbcopy"},
		{"wl-copy"},
		{"xclip", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--input"},
	}
	for _, args := range candidates {
		if _, err := exec.LookPath(args[0]); err != nil {
			continue
		}
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Stdin = strings.NewReader(text)
		return cmd.Run()
	}
	return ErrNoClipboardTool
}

// ExportView writes the given records to both a Markdown report and a JSONL file
// inside <logDir>/exports/ using the default English locale.
func ExportView(logDir, scopeName string, records []*events.CommandRecord) (mdPath, jsonlPath string, err error) {
	return ExportViewLocalized(logDir, scopeName, records, locale.Default())
}

// ExportViewLocalized writes the given records to both a Markdown report (localized headers)
// and an unchanged JSONL file inside <logDir>/exports/ and returns the created file paths.
func ExportViewLocalized(logDir, scopeName string, records []*events.CommandRecord, loc *locale.Bundle) (mdPath, jsonlPath string, err error) {
	if loc == nil {
		loc = locale.Default()
	}
	exportDir := filepath.Join(logDir, "exports")
	if err := os.MkdirAll(exportDir, 0o700); err != nil {
		return "", "", err
	}
	stamp := time.Now().Format("20060102-150405")
	safeScope := sanitizeFilename(scopeName)
	if safeScope == "" {
		safeScope = "view"
	}
	base := fmt.Sprintf("export-%s-%s", safeScope, stamp)
	mdPath = filepath.Join(exportDir, base+".md")
	jsonlPath = filepath.Join(exportDir, base+".jsonl")

	var md strings.Builder
	md.WriteString(loc.Tf(locale.KeyExportTitle, scopeName))
	md.WriteString(loc.Tf(locale.KeyExportGenerated, time.Now().Format(time.RFC3339)))
	md.WriteString(loc.Tf(locale.KeyExportCommands, len(records)))

	var jl strings.Builder
	for _, r := range records {
		title := r.Label
		if title == "" {
			title = r.DisplayCommand()
		}
		md.WriteString(fmt.Sprintf("## [%s] %s\n\n", r.Status(), title))
		md.WriteString(fmt.Sprintf("- **ID**: `%s`\n", r.ID))
		md.WriteString(fmt.Sprintf("- **%s**: `%s`", loc.T(locale.KeyExportAgentSession), r.AgentDisplayName()))
		if r.Class != "" {
			md.WriteString(fmt.Sprintf(" | **%s**: `%s`", loc.T(locale.KeyExportClass), r.Class))
		}
		md.WriteString("\n")
		if !r.StartTime.IsZero() {
			md.WriteString(fmt.Sprintf("- **%s**: %s", loc.T(locale.KeyExportStarted), r.StartTime.Format(time.RFC3339Nano)))
		}
		if r.HasEnd {
			md.WriteString(fmt.Sprintf(" | **%s**: `%d` | **%s**: `%dms`", loc.T(locale.KeyExportExit), r.ExitCode, loc.T(locale.KeyExportDuration), r.DurationMS))
		}
		md.WriteString("\n\n```sh\n")
		md.WriteString(r.Command)
		md.WriteString("\n```\n\n")

		if out, _, ok := ReadPayloadFormattedLocalized(r.LiveStdoutPath(logDir), 64*1024, loc); ok && out != "" {
			md.WriteString(fmt.Sprintf("**%s:**\n\n```text\n", loc.T(locale.KeyExportStdout)))
			md.WriteString(out)
			if !strings.HasSuffix(out, "\n") {
				md.WriteString("\n")
			}
			md.WriteString("```\n\n")
		}
		if errOut, _, ok := ReadPayloadFormattedLocalized(r.LiveStderrPath(logDir), 64*1024, loc); ok && errOut != "" {
			md.WriteString(fmt.Sprintf("**%s:**\n\n```text\n", loc.T(locale.KeyExportStderr)))
			md.WriteString(errOut)
			if !strings.HasSuffix(errOut, "\n") {
				md.WriteString("\n")
			}
			md.WriteString("```\n\n")
		}

		if r.RawStart != "" {
			jl.WriteString(r.RawStart + "\n")
		} else {
			b, _ := json.Marshal(events.Event{
				TS:      r.StartTime.Format(time.RFC3339Nano),
				Event:   events.EventStart,
				ID:      r.ID,
				Command: r.Command,
				Agent:   r.Agent,
				Session: r.Session,
				Label:   r.Label,
				Stream:  r.Stream,
			})
			jl.Write(b)
			jl.WriteByte('\n')
		}
		if r.RawEnd != "" {
			jl.WriteString(r.RawEnd + "\n")
		}
	}

	if err := os.WriteFile(mdPath, []byte(md.String()), 0o600); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(jsonlPath, []byte(jl.String()), 0o600); err != nil {
		return mdPath, "", err
	}
	return mdPath, jsonlPath, nil
}

func sanitizeFilename(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == '/' || r == ' ' || r == ':' {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
