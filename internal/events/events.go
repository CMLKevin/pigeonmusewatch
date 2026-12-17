package events

import (
	"path/filepath"
	"strings"
	"time"
)

const (
	EventStart = "start"
	EventEnd   = "end"
)

// Event represents a single line in commands.jsonl.
// Start events record initiation metadata; end events record completion metrics and capture files.
type Event struct {
	TS              string `json:"ts"`
	Event           string `json:"event"`
	ID              string `json:"id"`
	Command         string `json:"command,omitempty"`
	Interactive     bool   `json:"interactive,omitempty"`
	PID             int    `json:"pid,omitempty"`
	TTY             bool   `json:"tty"`
	RemoteIP        string `json:"remote_ip,omitempty"`
	Agent           string `json:"agent,omitempty"`
	Session         string `json:"session,omitempty"`
	Label           string `json:"label,omitempty"`
	Stream          string `json:"stream,omitempty"`
	StdinBytes      *int64 `json:"stdin_bytes,omitempty"`
	StdinFile       string `json:"stdin_file,omitempty"`
	StdinTruncated  bool   `json:"stdin_truncated,omitempty"`
	StdoutBytes     *int64 `json:"stdout_bytes,omitempty"`
	StdoutFile      string `json:"stdout_file,omitempty"`
	StdoutTruncated bool   `json:"stdout_truncated,omitempty"`
	StderrBytes     *int64 `json:"stderr_bytes,omitempty"`
	StderrFile      string `json:"stderr_file,omitempty"`
	StderrTruncated bool   `json:"stderr_truncated,omitempty"`
	ExitCode        *int   `json:"exit_code,omitempty"`
	DurationMS      *int64 `json:"duration_ms,omitempty"`
}

// Status describes the lifecycle state of a correlated command record.
type Status string

const (
	StatusRunning Status = "running"
	StatusOK      Status = "ok"
	StatusFailed  Status = "failed"
	StatusClosed  Status = "closed" // interactive exec session or dead PID with no end event
)

// CommandRecord is the correlated view of a command built from its start and/or end events.
type CommandRecord struct {
	ID              string
	Command         string
	StrippedCommand string
	Interactive     bool
	PID             int
	TTY             bool
	RemoteIP        string
	Agent           string
	Session         string
	Label           string
	Stream          string
	StartTime       time.Time
	EndTime         time.Time
	HasStart        bool
	HasEnd          bool
	ExitCode        int
	DurationMS      int64
	StdinBytes      int64
	StdinFile       string
	StdinTruncated  bool
	StdoutBytes     int64
	StdoutFile      string
	StdoutTruncated bool
	StderrBytes     int64
	StderrFile      string
	StderrTruncated bool
	Class           string
	ProcessDead     bool
	RawStart        string
	RawEnd          string
}

// Status returns the current lifecycle status of the command.
func (r *CommandRecord) Status() Status {
	if r.HasEnd {
		if r.ExitCode == 0 {
			return StatusOK
		}
		return StatusFailed
	}
	if r.ProcessDead {
		return StatusClosed
	}
	return StatusRunning
}

// Elapsed returns the final duration if completed, or live elapsed duration if running.
func (r *CommandRecord) Elapsed(now time.Time) time.Duration {
	if r.HasEnd {
		return time.Duration(r.DurationMS) * time.Millisecond
	}
	if r.StartTime.IsZero() {
		return 0
	}
	if d := now.Sub(r.StartTime); d > 0 {
		return d
	}
	return 0
}

// DisplayCommand returns a human-readable command string, handling interactive sessions.
func (r *CommandRecord) DisplayCommand() string {
	cmd := r.StrippedCommand
	if strings.TrimSpace(cmd) == "" {
		cmd = r.Command
	}
	if strings.TrimSpace(cmd) == "" {
		if r.Interactive {
			return "(interactive login shell)"
		}
		return "(empty command)"
	}
	return cmd
}

// AgentKey uniquely identifies an agent+session group (or untagged+stream group).
func (r *CommandRecord) AgentKey() string {
	agent := r.Agent
	if agent == "" {
		agent = "untagged"
	}
	if agent == "untagged" {
		stream := r.Stream
		if stream == "" {
			stream = "general"
		}
		return "untagged::" + stream
	}
	return agent + "::" + r.Session
}

// AgentDisplayName returns the concise label for this command's agent/session or untagged stream.
func (r *CommandRecord) AgentDisplayName() string {
	agent := r.Agent
	if agent == "" {
		agent = "untagged"
	}
	if agent == "untagged" {
		stream := r.Stream
		if stream == "" {
			stream = "general"
		}
		return "untagged/" + stream
	}
	if r.Session != "" {
		return agent + "/" + r.Session
	}
	return agent
}

// LiveStdoutPath returns the expected stdout capture path even before an end event arrives.
func (r *CommandRecord) LiveStdoutPath(logDir string) string {
	if r.StdoutFile != "" {
		return ResolvePayloadPath(logDir, r.StdoutFile)
	}
	if r.ID == "" {
		return ""
	}
	return filepath.Join(logDir, "payloads", r.ID+".stdout")
}

// LiveStderrPath returns the expected stderr capture path even before an end event arrives.
func (r *CommandRecord) LiveStderrPath(logDir string) string {
	if r.StderrFile != "" {
		return ResolvePayloadPath(logDir, r.StderrFile)
	}
	if r.ID == "" {
		return ""
	}
	return filepath.Join(logDir, "payloads", r.ID+".stderr")
}

// LiveStdinPath returns the expected stdin capture path.
func (r *CommandRecord) LiveStdinPath(logDir string) string {
	if r.StdinFile != "" {
		return ResolvePayloadPath(logDir, r.StdinFile)
	}
	if r.ID == "" {
		return ""
	}
	return filepath.Join(logDir, "payloads", r.ID+".stdin")
}

// ResolvePayloadPath resolves a stored payload file path (relative to logDir or absolute).
func ResolvePayloadPath(logDir, storedPath string) string {
	if storedPath == "" {
		return ""
	}
	if filepath.IsAbs(storedPath) {
		return storedPath
	}
	return filepath.Join(logDir, storedPath)
}

// ParseTimestamp parses an event timestamp flexibly.
func ParseTimestamp(ts string) time.Time {
	if ts == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, ts); err == nil {
		return t
	}
	return time.Time{}
}
