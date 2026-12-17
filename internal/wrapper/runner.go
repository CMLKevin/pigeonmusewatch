package wrapper

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/config"
	"github.com/CMLKevin/pigeonmusewatch/internal/ctxtag"
	"github.com/CMLKevin/pigeonmusewatch/internal/events"
	"golang.org/x/term"
)

// Options configures a single wrapper invocation.
type Options struct {
	Config      config.Config
	OrigCommand string
	HasOrigCmd  bool
	Shell       string
	Env         []string
	Stdin       *os.File
	Stdout      *os.File
	Stderr      *os.File
	// DisableExecInteractive avoids calling syscall.Exec in tests where
	// the caller needs Run to return instead of replacing the test process.
	DisableExecInteractive bool
}

// DefaultOptions builds Options from the current process environment and config.
func DefaultOptions() Options {
	origCmd, hasOrig := os.LookupEnv("SSH_ORIGINAL_COMMAND")
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	return Options{
		Config:      config.Load(),
		OrigCommand: origCmd,
		HasOrigCmd:  hasOrig,
		Shell:       shell,
		Env:         os.Environ(),
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
	}
}

// Run executes the wrapped SSH command (or interactive login shell),
// logging start/end JSONL events and capturing streams fail-open.
// Returns the exact exit code to propagate to sshd.
func Run(opts Options) int {
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	shell := resolveShell(opts.Shell)

	startTime := time.Now()
	id := generateID(startTime)
	stdinIsTTY := term.IsTerminal(int(opts.Stdin.Fd()))
	stdoutIsTTY := term.IsTerminal(int(opts.Stdout.Fd()))
	stderrIsTTY := term.IsTerminal(int(opts.Stderr.Fd()))
	remoteIP := extractRemoteIP(opts.Env)
	childEnv := stripEnvKey(opts.Env, "SSH_ORIGINAL_COMMAND")

	// Interactive session when SSH_ORIGINAL_COMMAND is unset or empty.
	if !opts.HasOrigCmd || opts.OrigCommand == "" {
		appendEventFailOpen(opts.Config, events.Event{
			TS:          startTime.Format(time.RFC3339Nano),
			Event:       events.EventStart,
			ID:          id,
			Command:     "",
			Interactive: true,
			PID:         os.Getpid(),
			TTY:         stdinIsTTY,
			RemoteIP:    remoteIP,
			Agent:       ctxtag.UntaggedAgent,
			Stream:      ctxtag.DefaultStream,
		})

		if !opts.DisableExecInteractive {
			execLoginShell(shell, childEnv)
			// Only reached if all exec fallbacks failed.
			return 127
		}

		// Test-only non-exec path for interactive login shell.
		cmd := exec.Command(shell)
		cmd.Args = []string{"-" + filepath.Base(shell)}
		cmd.Env = childEnv
		cmd.Stdin = opts.Stdin
		cmd.Stdout = opts.Stdout
		cmd.Stderr = opts.Stderr
		err := cmd.Run()
		code := exitCodeFromErr(err)
		dur := time.Since(startTime).Milliseconds()
		appendEventFailOpen(opts.Config, events.Event{
			TS:         time.Now().Format(time.RFC3339Nano),
			Event:      events.EventEnd,
			ID:         id,
			TTY:        stdinIsTTY,
			RemoteIP:   remoteIP,
			Agent:      ctxtag.UntaggedAgent,
			Stream:     ctxtag.DefaultStream,
			ExitCode:   &code,
			DurationMS: &dur,
		})
		return code
	}

	// Parse cooperative AGENT_CTX (or compatible *_CTX) identity tag fail-open; command executes unchanged.
	parsedCtx := ctxtag.Parse(opts.OrigCommand)

	// One-shot command execution.
	appendEventFailOpen(opts.Config, events.Event{
		TS:       startTime.Format(time.RFC3339Nano),
		Event:    events.EventStart,
		ID:       id,
		Command:  opts.OrigCommand,
		PID:      os.Getpid(),
		TTY:      stdinIsTTY,
		RemoteIP: remoteIP,
		Agent:    parsedCtx.Agent,
		Session:  parsedCtx.Session,
		Label:    parsedCtx.Label,
		Stream:   parsedCtx.Stream,
	})

	cmd := exec.Command(shell, "-c", opts.OrigCommand)
	cmd.Env = childEnv

	stdinCap := NewCappedCapture(
		opts.Config.CaptureStdin && !stdinIsTTY,
		opts.Config.LogDir,
		filepath.Join(config.PayloadsSubdir, id+".stdin"),
		opts.Config.MaxStdinBytes,
	)
	stdoutCap := NewCappedCapture(
		opts.Config.CaptureOutput && !stdoutIsTTY,
		opts.Config.LogDir,
		filepath.Join(config.PayloadsSubdir, id+".stdout"),
		opts.Config.MaxStdoutBytes,
	)
	stderrCap := NewCappedCapture(
		opts.Config.CaptureOutput && !stderrIsTTY,
		opts.Config.LogDir,
		filepath.Join(config.PayloadsSubdir, id+".stderr"),
		opts.Config.MaxStderrBytes,
	)

	var stdinPipe io.WriteCloser
	var stdoutPipe io.ReadCloser
	var stderrPipe io.ReadCloser
	var err error

	if stdinIsTTY {
		cmd.Stdin = opts.Stdin
	} else {
		stdinPipe, err = cmd.StdinPipe()
		if err != nil {
			cmd.Stdin = opts.Stdin
			stdinPipe = nil
		}
	}

	if stdoutIsTTY {
		cmd.Stdout = opts.Stdout
	} else {
		stdoutPipe, err = cmd.StdoutPipe()
		if err != nil {
			cmd.Stdout = opts.Stdout
			stdoutPipe = nil
		}
	}

	if stderrIsTTY {
		cmd.Stderr = opts.Stderr
	} else {
		stderrPipe, err = cmd.StderrPipe()
		if err != nil {
			cmd.Stderr = opts.Stderr
			stderrPipe = nil
		}
	}

	if err := cmd.Start(); err != nil {
		// Fail-open fallback to /bin/sh if user's configured shell cannot be started.
		fallbackCmd := exec.Command("/bin/sh", "-c", opts.OrigCommand)
		fallbackCmd.Env = childEnv
		fallbackCmd.Stdin = opts.Stdin
		fallbackCmd.Stdout = opts.Stdout
		fallbackCmd.Stderr = opts.Stderr
		fbErr := fallbackCmd.Run()
		code := exitCodeFromErr(fbErr)
		dur := time.Since(startTime).Milliseconds()
		zero := int64(0)
		appendEventFailOpen(opts.Config, events.Event{
			TS:          time.Now().Format(time.RFC3339Nano),
			Event:       events.EventEnd,
			ID:          id,
			TTY:         stdinIsTTY,
			RemoteIP:    remoteIP,
			Agent:       parsedCtx.Agent,
			Session:     parsedCtx.Session,
			Label:       parsedCtx.Label,
			Stream:      parsedCtx.Stream,
			StdinBytes:  &zero,
			StdoutBytes: &zero,
			StderrBytes: &zero,
			ExitCode:    &code,
			DurationMS:  &dur,
		})
		return code
	}

	// Forward termination and terminal-resize signals to the child process.
	sigCh := make(chan os.Signal, 8)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGWINCH)
	stopSig := make(chan struct{})
	go func() {
		for {
			select {
			case sig := <-sigCh:
				if cmd.Process != nil {
					_ = cmd.Process.Signal(sig)
				}
			case <-stopSig:
				return
			}
		}
	}()

	// Forward stdin asynchronously without blocking exit if the SSH client keeps stdin open.
	var stdinDone chan struct{}
	if stdinPipe != nil {
		stdinDone = make(chan struct{})
		go func() {
			defer close(stdinDone)
			defer stdinPipe.Close()
			copyWithCapture(opts.Stdin, stdinPipe, stdinCap)
		}()
	}

	// Forward stdout and stderr completely before cmd.Wait().
	var ioWg sync.WaitGroup
	if stdoutPipe != nil {
		ioWg.Add(1)
		go func() {
			defer ioWg.Done()
			copyWithCapture(stdoutPipe, opts.Stdout, stdoutCap)
		}()
	}
	if stderrPipe != nil {
		ioWg.Add(1)
		go func() {
			defer ioWg.Done()
			copyWithCapture(stderrPipe, opts.Stderr, stderrCap)
		}()
	}

	ioWg.Wait()
	waitErr := cmd.Wait()

	signal.Stop(sigCh)
	close(stopSig)

	if stdinDone != nil {
		// Allow an already-finished stdin EOF to complete cleanly without ever hanging
		// when the remote client leaves stdin open for a command that ignores stdin.
		select {
		case <-stdinDone:
		case <-time.After(20 * time.Millisecond):
		}
	}

	stdinSummary := stdinCap.Finalize()
	stdoutSummary := stdoutCap.Finalize()
	stderrSummary := stderrCap.Finalize()

	exitCode := exitCodeFromErr(waitErr)
	durMS := time.Since(startTime).Milliseconds()

	appendEventFailOpen(opts.Config, events.Event{
		TS:              time.Now().Format(time.RFC3339Nano),
		Event:           events.EventEnd,
		ID:              id,
		TTY:             stdinIsTTY,
		RemoteIP:        remoteIP,
		Agent:           parsedCtx.Agent,
		Session:         parsedCtx.Session,
		Label:           parsedCtx.Label,
		Stream:          parsedCtx.Stream,
		StdinBytes:      &stdinSummary.TotalBytes,
		StdinFile:       stdinSummary.RelPath,
		StdinTruncated:  stdinSummary.Truncated,
		StdoutBytes:     &stdoutSummary.TotalBytes,
		StdoutFile:      stdoutSummary.RelPath,
		StdoutTruncated: stdoutSummary.Truncated,
		StderrBytes:     &stderrSummary.TotalBytes,
		StderrFile:      stderrSummary.RelPath,
		StderrTruncated: stderrSummary.Truncated,
		ExitCode:        &exitCode,
		DurationMS:      &durMS,
	})

	return exitCode
}

func copyWithCapture(src io.Reader, dst io.Writer, cap *CappedCapture) {
	buf := make([]byte, 32*1024)
	for {
		nr, rerr := src.Read(buf)
		if nr > 0 {
			chunk := buf[:nr]
			if cap != nil {
				cap.Record(chunk)
			}
			// Write full chunk to destination byte-identical.
			written := 0
			for written < nr {
				nw, werr := dst.Write(chunk[written:])
				if nw > 0 {
					written += nw
				}
				if werr != nil {
					return
				}
			}
		}
		if rerr != nil {
			return
		}
	}
}

func execLoginShell(shell string, env []string) {
	candidates := []string{shell, "/bin/zsh", "/bin/bash", "/bin/sh"}
	for _, sh := range candidates {
		if sh == "" {
			continue
		}
		argv0 := "-" + filepath.Base(sh)
		_ = syscall.Exec(sh, []string{argv0}, env)
	}
}

func resolveShell(shell string) string {
	if shell != "" {
		if info, err := os.Stat(shell); err == nil && !info.IsDir() {
			return shell
		}
	}
	if _, err := os.Stat("/bin/zsh"); err == nil {
		return "/bin/zsh"
	}
	if _, err := os.Stat("/bin/bash"); err == nil {
		return "/bin/bash"
	}
	return "/bin/sh"
}

func exitCodeFromErr(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok {
			if ws.Signaled() {
				return 128 + int(ws.Signal())
			}
			return ws.ExitStatus()
		}
		return exitErr.ExitCode()
	}
	return 127
}

func appendEventFailOpen(cfg config.Config, ev events.Event) {
	if cfg.LogDir == "" {
		return
	}
	if err := os.MkdirAll(cfg.LogDir, 0o700); err != nil {
		return
	}
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	data = append(data, '\n')

	logPath := cfg.CommandsLogPath()
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(data)
	_ = f.Close()
}

func generateID(now time.Time) string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s-%d", now.Format("20060102T150405"), now.UnixNano()%1000000)
	}
	return fmt.Sprintf("%s-%s", now.Format("20060102T150405"), hex.EncodeToString(b[:]))
}

func extractRemoteIP(env []string) string {
	for _, key := range []string{"SSH_CONNECTION=", "SSH_CLIENT="} {
		// Scan from the end so later overrides win, matching execve env semantics.
		for i := len(env) - 1; i >= 0; i-- {
			kv := env[i]
			if strings.HasPrefix(kv, key) {
				val := strings.TrimPrefix(kv, key)
				fields := strings.Fields(val)
				if len(fields) > 0 {
					return fields[0]
				}
			}
		}
	}
	return ""
}

func stripEnvKey(env []string, key string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	return out
}
