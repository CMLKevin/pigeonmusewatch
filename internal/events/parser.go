package events

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"syscall"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/ctxtag"
)

// ClassifierFunc classifies a command string into a class label.
type ClassifierFunc func(command string, interactive bool) string

// ParseLine parses a single JSONL line into an Event.
// Empty/whitespace-only lines return (nil, nil).
// Malformed JSON or events missing required fields return an error.
func ParseLine(line []byte) (*Event, error) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return nil, nil
	}
	var ev Event
	if err := json.Unmarshal(trimmed, &ev); err != nil {
		return nil, err
	}
	if ev.ID == "" || (ev.Event != EventStart && ev.Event != EventEnd) {
		return nil, errInvalidEvent
	}
	return &ev, nil
}

type parseError string

func (e parseError) Error() string { return string(e) }

const errInvalidEvent = parseError("invalid event: missing id or unknown event type")

// Store maintains correlated command records in chronological order.
type Store struct {
	byID           map[string]*CommandRecord
	order          []string
	malformedLines int
	classify       ClassifierFunc
}

// NewStore creates an empty command record store.
func NewStore(classify ClassifierFunc) *Store {
	return &Store{
		byID:     make(map[string]*CommandRecord),
		classify: classify,
	}
}

// Reset clears all records in the store (used on log truncation/rotation).
func (s *Store) Reset() {
	s.byID = make(map[string]*CommandRecord)
	s.order = nil
	s.malformedLines = 0
}

// Apply ingests a single parsed Event into the store.
func (s *Store) Apply(ev *Event) {
	s.ApplyWithRaw(ev, "")
}

// ApplyWithRaw ingests a parsed Event along with its verbatim JSONL line.
func (s *Store) ApplyWithRaw(ev *Event, rawLine string) {
	if ev == nil {
		return
	}
	rec, exists := s.byID[ev.ID]
	if !exists {
		rec = &CommandRecord{ID: ev.ID}
		s.byID[ev.ID] = rec
		s.order = append(s.order, ev.ID)
	}

	ts := ParseTimestamp(ev.TS)
	switch ev.Event {
	case EventStart:
		rec.HasStart = true
		if rawLine != "" {
			rec.RawStart = rawLine
		}
		if !ts.IsZero() {
			rec.StartTime = ts
		}
		if ev.Command != "" || !rec.HasEnd {
			rec.Command = ev.Command
		}
		rec.Interactive = ev.Interactive
		if ev.PID > 0 {
			rec.PID = ev.PID
		}
		rec.TTY = ev.TTY
		if ev.RemoteIP != "" {
			rec.RemoteIP = ev.RemoteIP
		}
		applyIdentity(rec, ev)
	case EventEnd:
		rec.HasEnd = true
		rec.ProcessDead = false
		if rawLine != "" {
			rec.RawEnd = rawLine
		}
		if !ts.IsZero() {
			rec.EndTime = ts
			if rec.StartTime.IsZero() && ev.DurationMS != nil {
				rec.StartTime = ts.Add(-time.Duration(*ev.DurationMS) * time.Millisecond)
			}
		}
		if ev.Command != "" && rec.Command == "" {
			rec.Command = ev.Command
		}
		if ev.TTY {
			rec.TTY = true
		}
		if ev.RemoteIP != "" && rec.RemoteIP == "" {
			rec.RemoteIP = ev.RemoteIP
		}
		applyIdentity(rec, ev)
		if ev.ExitCode != nil {
			rec.ExitCode = *ev.ExitCode
		}
		if ev.DurationMS != nil {
			rec.DurationMS = *ev.DurationMS
		}
		if ev.StdinBytes != nil {
			rec.StdinBytes = *ev.StdinBytes
		}
		if ev.StdinFile != "" {
			rec.StdinFile = ev.StdinFile
		}
		rec.StdinTruncated = ev.StdinTruncated
		if ev.StdoutBytes != nil {
			rec.StdoutBytes = *ev.StdoutBytes
		}
		if ev.StdoutFile != "" {
			rec.StdoutFile = ev.StdoutFile
		}
		rec.StdoutTruncated = ev.StdoutTruncated
		if ev.StderrBytes != nil {
			rec.StderrBytes = *ev.StderrBytes
		}
		if ev.StderrFile != "" {
			rec.StderrFile = ev.StderrFile
		}
		rec.StderrTruncated = ev.StderrTruncated
	}

	// Ensure StrippedCommand and fallback identity fields are populated
	// even for older events that predate agent/session/label/stream fields.
	parsed := ctxtag.Parse(rec.Command)
	rec.StrippedCommand = parsed.StrippedCommand
	if rec.Agent == "" {
		rec.Agent = parsed.Agent
	}
	if rec.Agent == ctxtag.UntaggedAgent && rec.Stream == "" {
		rec.Stream = ctxtag.DeriveStream(rec.Command)
	}
	if rec.Agent == "" {
		rec.Agent = ctxtag.UntaggedAgent
	}
	if rec.Session == "" && parsed.Tagged {
		rec.Session = parsed.Session
	}
	if rec.Label == "" && parsed.Tagged {
		rec.Label = parsed.Label
	}

	if s.classify != nil {
		rec.Class = s.classify(rec.StrippedCommand, rec.Interactive)
	}
}

func applyIdentity(rec *CommandRecord, ev *Event) {
	if ev.Agent != "" {
		rec.Agent = ev.Agent
	}
	if ev.Session != "" {
		rec.Session = ev.Session
	}
	if ev.Label != "" {
		rec.Label = ev.Label
	}
	if ev.Stream != "" {
		rec.Stream = ev.Stream
	}
}

// RecordMalformed increments the malformed line counter.
func (s *Store) RecordMalformed() {
	s.malformedLines++
}

// MalformedLines returns the number of malformed JSONL lines skipped.
func (s *Store) MalformedLines() int {
	return s.malformedLines
}

// Records returns all records in chronological order (oldest first).
func (s *Store) Records() []*CommandRecord {
	out := make([]*CommandRecord, 0, len(s.order))
	for _, id := range s.order {
		if r, ok := s.byID[id]; ok {
			out = append(out, r)
		}
	}
	return out
}

// Get returns a record by ID, if present.
func (s *Store) Get(id string) *CommandRecord {
	return s.byID[id]
}

// Count returns total tracked commands.
func (s *Store) Count() int {
	return len(s.order)
}

// RefreshLiveness checks whether processes for start-only commands are still alive.
// This prevents interactive exec sessions (which replace the wrapper via execve and
// emit no end event) or SIGKILL'd commands from remaining stuck as "running" forever.
func (s *Store) RefreshLiveness(now time.Time) {
	for _, id := range s.order {
		rec := s.byID[id]
		if rec == nil || rec.HasEnd || rec.ProcessDead || rec.PID <= 0 {
			continue
		}
		// Give newly started commands a brief grace window before probing PID.
		if !rec.StartTime.IsZero() && now.Sub(rec.StartTime) < 1500*time.Millisecond {
			continue
		}
		if !isProcessAlive(rec.PID) {
			rec.ProcessDead = true
		}
	}
}

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	// nil or EPERM (exists, owned by another user) means the PID is alive; ESRCH means dead.
	return err == nil || err == syscall.EPERM
}

// Tailer incrementally tails a JSONL log file, tolerating missing files,
// partial trailing lines, malformed lines, and file truncation/rotation.
type Tailer struct {
	Path   string
	offset int64
	store  *Store
}

// NewTailer constructs a Tailer reading into store.
func NewTailer(path string, store *Store) *Tailer {
	return &Tailer{
		Path:  path,
		store: store,
	}
}

// Poll reads any newly appended complete lines from the log file.
// Returns the number of valid events applied and whether the file currently exists.
func (t *Tailer) Poll() (applied int, exists bool, err error) {
	info, statErr := os.Stat(t.Path)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return 0, false, nil
		}
		return 0, false, statErr
	}

	// Handle log truncation or rotation.
	if info.Size() < t.offset {
		t.offset = 0
		t.store.Reset()
	}
	if info.Size() == t.offset {
		return 0, true, nil
	}

	f, openErr := os.Open(t.Path)
	if openErr != nil {
		return 0, false, openErr
	}
	defer f.Close()

	if _, seekErr := f.Seek(t.offset, io.SeekStart); seekErr != nil {
		return 0, true, seekErr
	}

	reader := bufio.NewReaderSize(f, 64*1024)
	var consumed int64
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			if line[len(line)-1] != '\n' {
				// Partial line still being written; leave offset before it for next poll.
				break
			}
			consumed += int64(len(line))
			ev, parseErr := ParseLine(line)
			if parseErr != nil {
				t.store.RecordMalformed()
			} else if ev != nil {
				t.store.ApplyWithRaw(ev, string(bytes.TrimSpace(line)))
				applied++
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			t.offset += consumed
			return applied, true, readErr
		}
	}

	t.offset += consumed
	return applied, true, nil
}
