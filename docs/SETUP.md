<p align="right">
  <strong>English</strong> | <a href="SETUP.zh-CN.md">简体中文</a> | <a href="../README.md">README</a>
</p>

# Setup Guide

This guide walks through installing `pigeonmusewatch`, verifying it safely with a throwaway test server, and wiring it into `~/.ssh/authorized_keys` without risking your SSH access.

## 1. Prerequisites

- **OS**: macOS or Linux.
- **Go**: Go toolchain installed (`go version` works in your shell).
- **OpenSSH**: `sshd` enabled on the host you want to monitor (on macOS: **System Settings > General > Sharing > Remote Login**).
- **Python 3**: used by `scripts/install.sh`, `scripts/uninstall.sh`, and `scripts/test_battery.sh` for safe atomic edits and test assertions.
- **Recommended**: give your AI agent its own dedicated SSH keypair (for example, commented `my-agent-key`) instead of reusing your personal SSH key. That way `pigeonmusewatch` wraps only agent traffic while your own logins stay untouched.

## 2. Clone and Build

```sh
git clone https://github.com/CMLKevin/pigeonmusewatch.git ~/pigeonmusewatch
cd ~/pigeonmusewatch
./scripts/install.sh
```

What `./scripts/install.sh` does (without `--enable-ssh`):

1. Builds `bin/pigeonmusewatch-wrap` and `bin/pigeonmusewatch`.
2. Creates `logs/` and `logs/payloads/` with mode `0700` (owner-only).
3. Symlinks `~/.local/bin/pigeonmusewatch` to `bin/pigeonmusewatch`.
4. **Does not modify `~/.ssh/authorized_keys`.**

If `~/.local/bin` is not yet on your `PATH`, add this to `~/.zshrc` or `~/.bashrc`:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

## 3. Verify with the Isolated Test Battery

Before touching `~/.ssh/authorized_keys`, run the 12-case end-to-end test battery:

```sh
./scripts/test_battery.sh
```

By default, `test_battery.sh` launches a private, unprivileged `sshd` on an ephemeral `127.0.0.1` port using a throwaway host key, throwaway client key, and temporary log directory inside `mktemp -d`. It **never modifies `~/.ssh/authorized_keys`** and cleans up everything on exit.

It checks:

1. Simple one-shot command + JSONL start/end logging
2. Complex shell quoting and Unicode passthrough
3. Stdin file writes (`cat > file`) byte-identical on remote file and captured payload
4. Non-zero exit code (`42`) and stderr propagation
5. Long-running command live stdout streaming before completion
6. Interactive PTY login shell handoff
7. Large output (`1.5 MB`) byte-identical passthrough with `1 MB` capture cap and truncation marker
8. Inline `AGENT_CTX` tagging
9. Export-form `AGENT_CTX` tagging on compound commands
10. Fail-open behavior on malformed tags
11. Custom uppercase `*_CTX` prefix compatibility
12. Fail-open behavior when the log directory is unwritable

All 12 cases should report `[PASS]`.

*(Optional: pass `./scripts/test_battery.sh --live-sshd` if you specifically want to test against your system `sshd` on port 22. It backs up `~/.ssh/authorized_keys`, appends a throwaway test key, and removes it on exit.)*

## 4. Wire the Wrapper into `authorized_keys` Safely

Keep a second local terminal (or an already-open SSH session) alive while changing `authorized_keys`.

First, list the active key entries in `~/.ssh/authorized_keys`:

```sh
./scripts/install.sh --list-keys
```

Pick a unique substring that matches **only** your AI agent's key line (usually its comment, such as `my-agent-key`). Preview the change with `--dry-run`:

```sh
./scripts/install.sh --enable-ssh --key-match "my-agent-key" --dry-run
```

If the dry run reports the expected number of matched lines (typically `1`), apply it:

```sh
./scripts/install.sh --enable-ssh --key-match "my-agent-key"
```

What this does:

- Saves a timestamped mode-`0600` backup in `backups/authorized_keys.pre-install.<timestamp>.bak`.
- Prepends `command="/Users/you/pigeonmusewatch/bin/pigeonmusewatch-wrap"` only to the matching line(s).
- Refuses to overwrite a key line that already has a different `command=...` option.
- Safe to re-run: if the line is already wrapped, no changes or duplicate prefixes are written.

## 5. Smoke Test and Launch the TUI

In one terminal, launch the TUI:

```sh
pigeonmusewatch
```

From your remote agent (or using the agent's SSH key), run a test command:

```sh
ssh you@your-machine 'AGENT_CTX="agent=coder;session=setup;label=verify logging" echo hello'
```

You should see `coder/setup` appear live in the Overview pane, with `verify logging` and `hello` visible when you press `Enter`.

## 6. Optional Configuration

By default, logs go to `<install-dir>/logs/` (for example `~/pigeonmusewatch/logs/`) with 2 MB stdin and 1 MB stdout/stderr capture caps.

To customize, copy `config.example.json` to `config.json`:

```sh
cp config.example.json config.json
```

Available fields in `config.json`:

| Field | Default | Meaning |
| :--- | :--- | :--- |
| `log_dir` | `<install-dir>/logs` | Where `commands.jsonl`, `payloads/`, and `exports/` live (`~` supported) |
| `lang` | `""` (auto) | TUI display language: `en`, `zh`, or `zh-CN` (case-insensitive; empty auto-detects from system locale) |
| `capture_stdin` | `true` | Save non-empty stdin streams to `payloads/<id>.stdin` |
| `capture_output` | `true` | Save non-empty stdout/stderr streams to `payloads/<id>.{stdout,stderr}` |
| `max_stdin_bytes` | `2097152` (2 MB) | Cap per-command stdin capture (passthrough is never truncated) |
| `max_stdout_bytes` | `1048576` (1 MB) | Cap per-command stdout capture |
| `max_stderr_bytes` | `1048576` (1 MB) | Cap per-command stderr capture |

Environment variables (take precedence over `config.json`):

- `PIGEONMUSEWATCH_HOME`: override default base directory
- `PIGEONMUSEWATCH_CONFIG`: explicit path to a config JSON file
- `PIGEONMUSEWATCH_LOG_DIR`: explicit log directory override
- `PMW_LANG`: TUI display language (`en`, `zh`, or `zh-CN`); precedence is `--lang` > `PMW_LANG` > `config.json` `lang` > `LC_ALL`/`LC_MESSAGES`/`LANG` (any `zh*` selects Chinese) > English fallback

## 7. Troubleshooting

### `pigeonmusewatch: command not found`
Ensure `~/.local/bin` is on your `PATH`, or invoke `~/pigeonmusewatch/bin/pigeonmusewatch` directly.

### TUI says "Waiting for SSH commands..."
1. Verify your agent actually connected using the wrapped key line (`./scripts/install.sh --list-keys` should show `[options: command="...pigeonmusewatch-wrap"]` on that key).
2. Confirm the TUI is watching the same log directory the wrapper writes to (check `config.json` or pass `--log-dir`).
3. Verify the wrapper binary is executable (`ls -l ~/pigeonmusewatch/bin/pigeonmusewatch-wrap`).

### `test_battery.sh` fails to start isolated `sshd`
On some Linux distributions, `sshd` requires `/run/sshd` or may live outside `PATH`. Make sure `openssh-server` is installed, or run `./scripts/test_battery.sh --live-sshd` if your system `sshd` is already listening on port 22.

### Clipboard copy (`y` / `Y`) shows an error on Linux
On macOS, `pbcopy` works out of the box. On Linux, install `wl-copy` (Wayland) or `xclip` / `xsel` (X11).

### Need to undo everything immediately?
Run `./scripts/uninstall.sh`, or restore the backup in `backups/authorized_keys.pre-install.*.bak`.
