package wrapper

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// CappedCapture records a stream lazily to disk up to maxBytes while always
// counting total bytes observed. All filesystem errors are absorbed (fail-open).
type CappedCapture struct {
	mu         sync.Mutex
	enabled    bool
	baseDir    string
	relPath    string
	maxBytes   int64
	totalBytes int64
	captured   int64
	truncated  bool
	failed     bool
	finalized  bool
	file       *os.File
}

// NewCappedCapture prepares a lazy, fail-open stream capture.
// baseDir is the log directory (e.g. ~/pigeonmusewatch/logs),
// relPath is the relative path under baseDir (e.g. payloads/<id>.stdout).
func NewCappedCapture(enabled bool, baseDir, relPath string, maxBytes int64) *CappedCapture {
	return &CappedCapture{
		enabled:  enabled,
		baseDir:  baseDir,
		relPath:  relPath,
		maxBytes: maxBytes,
	}
}

// Record observes a chunk of bytes from the stream.
// It never returns an error and never blocks stream forwarding on I/O issues.
func (c *CappedCapture) Record(p []byte) {
	if len(p) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	c.totalBytes += int64(len(p))
	if !c.enabled || c.failed || c.finalized || c.maxBytes <= 0 {
		return
	}

	remaining := c.maxBytes - c.captured
	if remaining <= 0 {
		c.truncated = true
		return
	}

	if c.file == nil {
		fullPath := filepath.Join(c.baseDir, c.relPath)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o700); err != nil {
			c.failed = true
			return
		}
		f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			c.failed = true
			return
		}
		c.file = f
	}

	toWrite := p
	if int64(len(toWrite)) > remaining {
		toWrite = p[:remaining]
		c.truncated = true
	}

	n, err := c.file.Write(toWrite)
	c.captured += int64(n)
	if err != nil {
		c.failed = true
		_ = c.file.Close()
		c.file = nil
	}
}

// CaptureSummary holds the final statistics after Finalize.
type CaptureSummary struct {
	TotalBytes int64
	RelPath    string // empty if no file was written
	Truncated  bool
}

// Finalize appends a truncation marker if truncated, closes any open file,
// and returns the capture summary. Safe to call multiple times.
func (c *CappedCapture) Finalize() CaptureSummary {
	c.mu.Lock()
	defer c.mu.Unlock()

	var rel string
	if c.file != nil {
		if c.truncated && !c.failed {
			marker := fmt.Sprintf(
				"\n\n--- [pigeonmusewatch: truncated at %d bytes; total stream was %d bytes] ---\n",
				c.captured, c.totalBytes,
			)
			_, _ = c.file.WriteString(marker)
		}
		_ = c.file.Close()
		c.file = nil
		if c.captured > 0 {
			rel = c.relPath
		}
	} else if c.finalized && c.captured > 0 && !c.failed {
		rel = c.relPath
	}

	c.finalized = true
	return CaptureSummary{
		TotalBytes: c.totalBytes,
		RelPath:    rel,
		Truncated:  c.truncated,
	}
}
