package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultMaxStdinBytes  = 2 * 1024 * 1024 // 2 MB
	DefaultMaxStdoutBytes = 1 * 1024 * 1024 // 1 MB
	DefaultMaxStderrBytes = 1 * 1024 * 1024 // 1 MB
	CommandsLogName       = "commands.jsonl"
	PayloadsSubdir        = "payloads"
)

// DefaultBaseDir resolves the default pigeonmusewatch base directory.
// Resolution order:
//  1. PIGEONMUSEWATCH_HOME environment variable, if set
//  2. Parent directory of a sibling "bin/" directory containing the running binary
//  3. ~/pigeonmusewatch (via os.UserHomeDir)
//  4. "." as a last-resort fallback
func DefaultBaseDir() string {
	if envHome := strings.TrimSpace(os.Getenv("PIGEONMUSEWATCH_HOME")); envHome != "" {
		return expandHome(envHome)
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		binDir := filepath.Dir(exe)
		if filepath.Base(binDir) == "bin" {
			return filepath.Dir(binDir)
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "pigeonmusewatch")
	}
	return "."
}

// DefaultLogDir returns the default directory for commands.jsonl and payloads/.
func DefaultLogDir() string {
	return filepath.Join(DefaultBaseDir(), "logs")
}

// DefaultConfigPath returns the default path to config.json.
func DefaultConfigPath() string {
	return filepath.Join(DefaultBaseDir(), "config.json")
}

// Config controls how the command wrapper logs events and captures streams,
// as well as optional TUI preferences such as UI language.
type Config struct {
	LogDir         string `json:"log_dir"`
	Lang           string `json:"lang,omitempty"`
	CaptureStdin   bool   `json:"capture_stdin"`
	CaptureOutput  bool   `json:"capture_output"`
	MaxStdinBytes  int64  `json:"max_stdin_bytes"`
	MaxStdoutBytes int64  `json:"max_stdout_bytes"`
	MaxStderrBytes int64  `json:"max_stderr_bytes"`
}

// Default returns the fail-open default configuration.
func Default() Config {
	return Config{
		LogDir:         DefaultLogDir(),
		CaptureStdin:   true,
		CaptureOutput:  true,
		MaxStdinBytes:  DefaultMaxStdinBytes,
		MaxStdoutBytes: DefaultMaxStdoutBytes,
		MaxStderrBytes: DefaultMaxStderrBytes,
	}
}

// Load reads configuration from PIGEONMUSEWATCH_CONFIG (or DefaultConfigPath()),
// applying environment overrides and falling back silently to defaults on any error.
func Load() Config {
	cfg := Default()

	cfgPath := strings.TrimSpace(os.Getenv("PIGEONMUSEWATCH_CONFIG"))
	if cfgPath == "" {
		cfgPath = DefaultConfigPath()
	} else {
		cfgPath = expandHome(cfgPath)
	}

	if data, err := os.ReadFile(cfgPath); err == nil {
		// Unmarshal over defaults so omitted boolean fields retain default true.
		_ = json.Unmarshal(data, &cfg)
	}

	if envLogDir := strings.TrimSpace(os.Getenv("PIGEONMUSEWATCH_LOG_DIR")); envLogDir != "" {
		cfg.LogDir = envLogDir
	}

	cfg.Lang = strings.TrimSpace(cfg.Lang)
	cfg.LogDir = expandHome(cfg.LogDir)
	if cfg.LogDir == "" {
		cfg.LogDir = DefaultLogDir()
	}
	if cfg.MaxStdinBytes <= 0 {
		cfg.MaxStdinBytes = DefaultMaxStdinBytes
	}
	if cfg.MaxStdoutBytes <= 0 {
		cfg.MaxStdoutBytes = DefaultMaxStdoutBytes
	}
	if cfg.MaxStderrBytes <= 0 {
		cfg.MaxStderrBytes = DefaultMaxStderrBytes
	}
	return cfg
}

// CommandsLogPath returns the full path to commands.jsonl.
func (c Config) CommandsLogPath() string {
	return filepath.Join(c.LogDir, CommandsLogName)
}

// PayloadsDir returns the full path to the per-command payloads directory.
func (c Config) PayloadsDir() string {
	return filepath.Join(c.LogDir, PayloadsSubdir)
}

func expandHome(p string) string {
	if p == "" {
		return ""
	}
	if p == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home
		}
		return p
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}
