<p align="right">
  <strong>English</strong> | <a href="LOG_SCHEMA.zh-CN.md">简体中文</a> | <a href="../README.md">README</a>
</p>

# Log Schema & Tagging Reference

All `pigeonmusewatch` data stays locally under your configured `log_dir` (default: `<install-dir>/logs/`, mode `0700`):

- `commands.jsonl`: append-only newline-delimited JSON events (mode `0600`).
- `payloads/<id>.stdin`, `payloads/<id>.stdout`, `payloads/<id>.stderr`: lazily created per-command capture files, only written when non-empty and capture is enabled (mode `0600`).
- `exports/`: Markdown and JSONL exports saved via the TUI `E` key.

## Event Lifecycle

Every one-shot SSH command writes two lines sharing the same `id`:

1. A `start` event written before the command executes (enabling live "Running Now" visibility and hung-command detection).
2. An `end` event written immediately after completion with exit code, duration, byte counts, and payload paths.

Interactive login sessions (`SSH_ORIGINAL_COMMAND` unset or empty) emit a `start` event with `interactive: true` and `pid`, then replace the wrapper process with the user's login shell via `execve`. The TUI automatically marks an interactive session `closed` once its PID exits.

## JSONL Event Fields

| Field | Type | Present On | Description |
| :--- | :--- | :--- | :--- |
| `ts` | string | start, end | RFC3339Nano local timestamp with timezone offset |
| `event` | string | start, end | `"start"` or `"end"` |
| `id` | string | start, end | Unique sortable ID (`YYYYMMDDTHHMMSS-<8hex>`) |
| `command` | string | start | Exact `$SSH_ORIGINAL_COMMAND` string (`""` for interactive sessions) |
| `interactive` | bool | start (if true) | `true` when `$SSH_ORIGINAL_COMMAND` was unset or empty |
| `pid` | int | start | Wrapper PID (becomes login shell PID on interactive `execve`) |
| `tty` | bool | start, end | Whether stdin was a TTY (`isatty(0)`) |
| `remote_ip` | string | start, end | Remote client IP extracted from `$SSH_CONNECTION` or `$SSH_CLIENT` |
| `agent` | string | start, end | Parsed context-tag `agent` name, or `"untagged"` |
| `session` | string | start, end | Parsed context-tag `session` ID (omitted if empty) |
| `label` | string | start, end | Parsed context-tag short human `label` (omitted if empty) |
| `stream` | string | start, end | Fallback workstream grouping for untagged commands |
| `stdin_bytes` | int64 | end | Total bytes forwarded on stdin (always recorded, even if capture is off or truncated) |
| `stdin_file` | string | end (if captured) | Relative path under `log_dir` (e.g. `payloads/<id>.stdin`) |
| `stdin_truncated` | bool | end (if true) | `true` when stdin exceeded `max_stdin_bytes` |
| `stdout_bytes` | int64 | end | Total bytes observed on stdout |
| `stdout_file` | string | end (if captured) | Relative path under `log_dir` (e.g. `payloads/<id>.stdout`) |
| `stdout_truncated` | bool | end (if true) | `true` when stdout exceeded `max_stdout_bytes` |
| `stderr_bytes` | int64 | end | Total bytes observed on stderr |
| `stderr_file` | string | end (if captured) | Relative path under `log_dir` (e.g. `payloads/<id>.stderr`) |
| `stderr_truncated` | bool | end (if true) | `true` when stderr exceeded `max_stderr_bytes` |
| `exit_code` | int | end | Exact exit code (`128 + signal` if killed by signal) |
| `duration_ms` | int64 | end | Wall-clock duration in milliseconds |

### Example Pair

```json
{"ts":"2026-12-17T10:15:02.180452+00:00","event":"start","id":"20261217T101502-70f6af2d","command":"AGENT_CTX=\"agent=coder;session=pr-42;label=check git status\" git status -sb","pid":42105,"tty":false,"remote_ip":"192.0.2.10","agent":"coder","session":"pr-42","label":"check git status"}
{"ts":"2026-12-17T10:15:02.285676+00:00","event":"end","id":"20261217T101502-70f6af2d","tty":false,"remote_ip":"192.0.2.10","agent":"coder","session":"pr-42","label":"check git status","stdin_bytes":0,"stdout_bytes":128,"stdout_file":"payloads/20261217T101502-70f6af2d.stdout","stderr_bytes":0,"exit_code":0,"duration_ms":105}
```

When a captured stream exceeds its configured cap, the capture file ends with:

```text
--- [pigeonmusewatch: truncated at <cap> bytes; total stream was <total> bytes] ---
```

## Context Tagging (`AGENT_CTX`)

Two leading shell forms are recognized:

1. **Inline env assignment** (single command):
   ```sh
   AGENT_CTX="agent=coder;session=pr-42;label=check git status" git status -sb
   ```
2. **Export form** (compound commands with `&&`, `;`, pipes, or subshells):
   ```sh
   export AGENT_CTX="agent=worker-1;session=run-7;label=build and test"; cd ~/project && go test ./...
   ```

Rules:

- Semicolon-separated `key=value` pairs: `agent` (required), `session` (optional), `label` (optional).
- Values can be double-quoted, single-quoted, or unquoted (no spaces).
- Any uppercase `<NAME>_CTX=` variable (for example `MUSE_CTX=`) carrying a valid `agent=...` payload is also recognized. Unrelated `*_CTX=` variables without an `agent=` key fail open as `untagged`.
- The wrapper executes `$SSH_ORIGINAL_COMMAND` completely unchanged. The tag prefix is stripped only for display and command classification.

## Fallback Streams & Command Classes

Untagged commands are grouped into fallback streams (`internal/ctxtag/ctxtag.go`, top-to-bottom):

| Pattern in Command | Derived `stream` |
| :--- | :--- |
| `pigeonmusewatch` | `pigeonmusewatch` |
| `tmux` | `tmux` |
| `git` or `gh` | `git` |
| `docker` or `docker-compose` | `docker` |
| Anything else | `general` |

Commands are also classified into 11 badge classes (`internal/classifier/classifier.go`):
`file-write`, `file-read`, `python`, `shell-script`, `git`, `network`, `process-control`, `package`, `gui`, `tmux`, `other`.
