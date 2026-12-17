<p align="right">
  <strong>English</strong> | <a href="README.zh-CN.md">简体中文</a>
</p>

# pigeonmusewatch

[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Linux-lightgrey)](#quick-install)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**An OpenSSH forced-command wrapper and live terminal UI to watch every SSH command your AI agent runs on your machine.**

When you give a remote AI agent (such as Muse, a cloud coding agent, or a multi-agent orchestrator on a VM) SSH access to your Mac or Linux workstation, commands happen silently in the background. `pigeonmusewatch` sits transparently at the SSH boundary, records every command and stream locally, and gives you a calm, real-time TUI to see what is running right now, what just failed, and every byte sent or returned.

---

## Who This Is For

- You run an AI agent on another host or VM that connects to your Mac or Linux machine over SSH.
- You run multiple subagents or sessions over a single SSH key and want to tell them apart at a glance.
- You want full local auditability (including piped stdin file writes and live stdout/stderr) without slowing down or breaking your agent's workflow.

## Features

- **Zero-trust visibility at the SSH boundary**: wraps a specific key in `~/.ssh/authorized_keys` via OpenSSH `command="..."`. No changes needed on the remote agent to start logging.
- **Calm Overview + Full-Truth TUI**:
  - **Overview (`1`)**: live agent cards grouped by `agent/session` (or fallback workstream for untagged traffic), with 1-hour activity sparklines, failure counts, and plain-language summaries.
  - **All Feed (`2`)**: global live stream with a pinned **Running Now** banner and hung/stale command alerts (default threshold: `15s` without output).
  - **Per-Agent Timeline (`3`-`9`)**: step-by-step vertical timeline for a single agent session, with inline preview (`x`).
  - **Full-Truth Inspector (`Enter`)**: complete, untruncated command text, live-tailing stdout/stderr, stdin payload viewer (with automatic hex dump for binary data), millisecond timing, and raw JSONL start/end records.
- **Cooperative Agent Tagging (`AGENT_CTX`)**: agents can prefix commands with `AGENT_CTX="agent=...;session=...;label=..."` so concurrent workers split cleanly into separate cards and tabs.
- **Automatic Command Classification**: labels commands into 11 color-coded classes (`file-write`, `file-read`, `python`, `shell-script`, `git`, `network`, `process-control`, `package`, `gui`, `tmux`, `other`).
- **Power-User Search & Export**: filter by `agent:`, `session:`, `stream:`, `class:`, `status:`, regex (`/pattern/`), or free text across both commands and captured output; copy to clipboard (`y`/`Y`) or export any view to Markdown + JSONL (`E`).
- **Safe by Default**: isolated end-to-end SSH test battery, backup-first install script, and one-line rollback.

## How It Works

```text
  Remote AI Agent (VM / Cloud)
       │
       │  ssh you@your-machine 'AGENT_CTX="agent=coder;session=s1;label=run tests" go test ./...'
       ▼
  OpenSSH Server (sshd)
       │  matches your agent's key in ~/.ssh/authorized_keys:
       │  command="/Users/you/pigeonmusewatch/bin/pigeonmusewatch-wrap" ssh-ed25519 ...
       ▼
  pigeonmusewatch-wrap (Go binary)
       ├──► Runs your real login shell with byte-identical stdin / stdout / stderr / exit code
       └──► Appends fail-open start/end JSONL + capped stream captures to local logs/ (0700)
                                                                             │
                                                                             ▼
                                                                pigeonmusewatch (Live TUI)
```

For interactive sessions (`ssh you@your-machine` with no remote command), the wrapper logs an `interactive: true` start event and hands off directly to your login shell via `execve`.

## Safety Model

`pigeonmusewatch` is built around one rule: **logging must never break your SSH access or corrupt agent I/O.**

- **Byte-identical passthrough**: stdin, stdout, stderr, binary data, Unicode, signals (`SIGINT`, `SIGTERM`, `SIGHUP`, `SIGQUIT`, `SIGWINCH`), and exact exit codes (`128 + signal` when signaled) pass through untouched.
- **Fail-open logging**: if `config.json` is malformed, disk is full, or `logs/` is unwritable, the wrapper silently skips logging and runs your command normally.
- **Local-only storage**: no telemetry, no outbound network calls, no daemon. Logs stay on your machine under `logs/` (`0700`), with `commands.jsonl` and `payloads/*` created mode `0600`.
- **Bounded stream capture**: defaults cap captured payloads at **2 MB** for stdin and **1 MB** each for stdout and stderr. Streams larger than the cap still pass through 100% intact, while the local capture file receives a clear truncation marker.
- **Scoped to one SSH key**: only the specific key line you choose in `~/.ssh/authorized_keys` is wrapped. Your own human SSH keys remain untouched.

## TUI Preview

```text
 pigeonmusewatch  1:Overview  2:All  3:● coder/main  4:worker/tests  5:untagged/git     ● LIVE
 1h: 24  Today: 61  Total: 148 │ Failures: 1 (1.6%) │ ⠋ Running: 1 (longest 4.2s) │ Activity(1h): ▁▂▃▅█▄▂▃

 Agents & Sessions (3)   Enter: open timeline · 2: All feed · n: jump to failures · d: density
 ╭────────────────────────────────────────────────────────────────────────────────────────────╮
 │ ⠋ run Go unit tests  coder/main                                  ▁▂▃▅█▄▂▃  18 cmds  2s ago │
 │   RUNNING 4.2s  [other]  Running command · go test -v ./...                                │
 │   live output: 1.4KB (last byte just now)                                                  │
 ╰────────────────────────────────────────────────────────────────────────────────────────────╯
 ╭────────────────────────────────────────────────────────────────────────────────────────────╮
 │ ✗ build release artifact  worker/tests                   1 fail  ▁▁▂▁▃▁▁▁   9 cmds  3m ago │
 │   failed (exit 2)  [python]  Running Python build.py · python3 build.py                    │
 ╰────────────────────────────────────────────────────────────────────────────────────────────╯
 ╭────────────────────────────────────────────────────────────────────────────────────────────╮
 │ ✓ Running git status  untagged/git                               ▁▁▁▂▁▁▁▁   6 cmds 12m ago │
 │   idle  [git]  git status -sb                                                              │
 ╰────────────────────────────────────────────────────────────────────────────────────────────╯
 Enter:open agent  2:All  Tab:panes  /:search  f:filter  n/N:failures  d:density  t:time  ?:help
```

## Quick Install

**Prerequisites**: Go (`go` in `PATH`), OpenSSH (`sshd`), and `python3` (used by the install/test scripts).

```sh
# 1. Clone into ~/pigeonmusewatch (or any directory you prefer)
git clone https://github.com/CMLKevin/pigeonmusewatch.git ~/pigeonmusewatch
cd ~/pigeonmusewatch

# 2. Build binaries and symlink ~/.local/bin/pigeonmusewatch
#    (Does NOT modify ~/.ssh/authorized_keys)
./scripts/install.sh

# 3. Run the isolated 12-case SSH test battery
#    (Uses a throwaway sshd on localhost; never touches ~/.ssh/authorized_keys)
./scripts/test_battery.sh

# 4. Find the key line used by your AI agent
./scripts/install.sh --list-keys

# 5. Preview, then enable the SSH wrapper for that key only
./scripts/install.sh --enable-ssh --key-match "my-agent-key" --dry-run
./scripts/install.sh --enable-ssh --key-match "my-agent-key"
```

> **Tip**: Keep a second terminal open when modifying `~/.ssh/authorized_keys`, and use a dedicated SSH key for your AI agent separate from your personal key. See the full [Setup Guide](docs/SETUP.md) for details.

Want your AI agent to set this up for you and start tagging its commands automatically? Paste [AGENT_PROMPT.md](AGENT_PROMPT.md) into your agent chat.

## Basic Usage

### Launching the TUI

```sh
pigeonmusewatch
```

Optional CLI flags:

```sh
pigeonmusewatch --log-dir ~/pigeonmusewatch/logs --stale-after 15s
pigeonmusewatch --lang zh
pigeonmusewatch --version
```

- `--log-dir`: directory containing `commands.jsonl` and `payloads/` (defaults to `config.json`, or `<install-dir>/logs`).
- `--stale-after`: silence duration before a running command shows a `STALE` warning badge (default `15s`).
- `--lang`: UI language (`en`, `zh`, or `zh-CN`, case-insensitive). Resolution order: `--lang` > `PMW_LANG` > `lang` in `config.json` > system locale (`LC_ALL`/`LC_MESSAGES`/`LANG`; any `zh*` selects Simplified Chinese) > English fallback. Invalid values fall back cleanly through the chain.

### Cooperative Agent Tagging (`AGENT_CTX`)

When multiple agents or subagents share one SSH key, prefix commands with `AGENT_CTX` so each session gets its own card and timeline:

```sh
# Inline assignment (single command)
AGENT_CTX="agent=coder;session=pr-42;label=check git status" git status -sb

# Export form (compound commands and subshells)
export AGENT_CTX="agent=worker-1;session=run-7;label=build and test"; cd ~/project && go test ./...
```

- Format: semicolon-separated `key=value` pairs with `agent` (required), `session` (optional), and `label` (optional short human description).
- Values may be double-quoted, single-quoted, or unquoted (if no spaces).
- Any uppercase `<NAME>_CTX=` variable carrying a valid `agent=...` payload is also accepted (for custom agent naming or legacy setups).
- Missing or malformed tags fail open: the command runs normally and is logged as `untagged/<stream>`.

### Key Bindings

| Key / Input | Action |
| :--- | :--- |
| `1` / `2` / `3`-`9` | Switch to Overview, All feed, or an Agent pane |
| `Tab` / `Shift+Tab` | Cycle panes (or sub-tabs inside Detail View) |
| `j` / `k` or `↑` / `↓` | Move selection / scroll viewport |
| `g` / `G` | Jump to top / bottom |
| `Enter` | Open Agent Timeline (from Overview) or Full-Truth Detail View |
| `x` / `→` | Toggle inline preview in Timeline or All feed |
| `Esc` / `Backspace` | Close Detail View, clear filter, or return to Overview |
| `/` or `f` | Open search/filter bar (`agent:`, `session:`, `stream:`, `class:`, `status:`, `/regex/`, or text) |
| `s` / `c` | Quick-cycle status filter / command class filter |
| `n` / `N` | Jump to next / previous failed command (or failed agent) |
| `p` | Pause / resume live tailing |
| `F` | Toggle Follow mode |
| `o` / `d` / `t` | Toggle sort order / density (comfortable vs compact) / timestamps (relative vs absolute) |
| `y` / `Y` | Copy selected command / captured output to clipboard |
| `E` | Export current view to Markdown + JSONL in `logs/exports/` |
| `?` / `q` | Help overlay / Quit |
| Mouse | Scroll wheel, click header tabs, double-click card or row to open |

## Configuration

`pigeonmusewatch` works with zero configuration. To customize capture behavior or size limits, copy `config.example.json` to `config.json`:

```json
{
  "log_dir": "~/pigeonmusewatch/logs",
  "lang": "",
  "capture_stdin": true,
  "capture_output": true,
  "max_stdin_bytes": 2097152,
  "max_stdout_bytes": 1048576,
  "max_stderr_bytes": 1048576
}
```

Environment overrides: `PIGEONMUSEWATCH_HOME`, `PIGEONMUSEWATCH_CONFIG`, `PIGEONMUSEWATCH_LOG_DIR`, and `PMW_LANG` (`en`, `zh`, or `zh-CN`).

## Uninstall & Rollback

Cleanly remove the SSH hook and `~/.local/bin/pigeonmusewatch` symlink (keeps `logs/` and `backups/` unless you pass `--purge-logs`):

```sh
~/pigeonmusewatch/scripts/uninstall.sh
```

**Emergency one-line rollback** (no scripts required):

```sh
sed -i.rollback 's|^command="[^"]*pigeonmusewatch-wrap" ||' ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys
```

Or restore any timestamped backup from `backups/`:

```sh
cp -p ~/pigeonmusewatch/backups/authorized_keys.pre-install.*.bak ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys
```

## Documentation

- [Setup & Troubleshooting Guide](docs/SETUP.md) ([中文](docs/SETUP.zh-CN.md))
- [Log Schema & Tagging Reference](docs/LOG_SCHEMA.md) ([中文](docs/LOG_SCHEMA.zh-CN.md))
- [Paste-Ready AI Agent Setup Prompt](AGENT_PROMPT.md) ([中文](AGENT_PROMPT.zh-CN.md))

## License

[MIT](LICENSE)
