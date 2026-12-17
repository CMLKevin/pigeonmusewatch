package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFromConfigFileAndEnvOverride(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("PIGEONMUSEWATCH_HOME", "")
	t.Setenv("PIGEONMUSEWATCH_CONFIG", "")
	t.Setenv("PIGEONMUSEWATCH_LOG_DIR", "")

	// Defaults resolve under HOME/pigeonmusewatch when running outside a bin/ directory.
	def := Default()
	wantLogs := filepath.Join(tmpHome, "pigeonmusewatch", "logs")
	if def.LogDir != wantLogs {
		t.Fatalf("Default().LogDir = %q, want %q", def.LogDir, wantLogs)
	}

	// Config file with tilde expansion, lang preference, and explicit false override.
	cfgPath := filepath.Join(tmpHome, "custom-config.json")
	cfgJSON := `{"log_dir":"~/custom-logs","lang":" zh-CN ","capture_output":false,"max_stdin_bytes":4096}`
	if err := os.WriteFile(cfgPath, []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PIGEONMUSEWATCH_CONFIG", cfgPath)

	loaded := Load()
	if loaded.LogDir != filepath.Join(tmpHome, "custom-logs") {
		t.Errorf("LogDir = %q, want expanded custom-logs", loaded.LogDir)
	}
	if loaded.Lang != "zh-CN" {
		t.Errorf("Lang = %q, want %q", loaded.Lang, "zh-CN")
	}
	if !loaded.CaptureStdin {
		t.Errorf("expected CaptureStdin default true when omitted")
	}
	if loaded.CaptureOutput {
		t.Errorf("expected CaptureOutput false from config")
	}
	if loaded.MaxStdinBytes != 4096 {
		t.Errorf("MaxStdinBytes = %d, want 4096", loaded.MaxStdinBytes)
	}

	// Environment override wins over config file.
	envLogs := filepath.Join(tmpHome, "env-logs")
	t.Setenv("PIGEONMUSEWATCH_LOG_DIR", envLogs)
	loaded2 := Load()
	if loaded2.LogDir != envLogs {
		t.Errorf("LogDir = %q, want %q", loaded2.LogDir, envLogs)
	}
}

func TestLoadFailOpenOnMalformedJSON(t *testing.T) {
	tmp := t.TempDir()
	badCfg := filepath.Join(tmp, "bad.json")
	if err := os.WriteFile(badCfg, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tmp)
	t.Setenv("PIGEONMUSEWATCH_HOME", "")
	t.Setenv("PIGEONMUSEWATCH_CONFIG", badCfg)
	t.Setenv("PIGEONMUSEWATCH_LOG_DIR", "")

	cfg := Load()
	if cfg.MaxStdoutBytes != DefaultMaxStdoutBytes {
		t.Errorf("expected fail-open defaults on bad JSON, got %+v", cfg)
	}
}
