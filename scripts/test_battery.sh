#!/usr/bin/env bash
# End-to-end SSH test battery for pigeonmusewatch-wrap using a throwaway SSH keypair.
#
# By default (--isolated), runs a private unprivileged sshd on an ephemeral localhost
# port with a temporary authorized_keys file inside mktemp -d. Your real
# ~/.ssh/authorized_keys and live logs are NEVER touched.
#
# Pass --live-sshd to test against your system sshd on 127.0.0.1:22 instead
# (backs up ~/.ssh/authorized_keys, appends a temporary key, and removes it on exit).

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
WRAPPER_BIN="${WRAPPER_BIN:-$PROJECT_DIR/bin/pigeonmusewatch-wrap}"
SSH_USER="${USER:-$(id -un)}"
SSH_HOST="127.0.0.1"
SSH_PORT=22
MODE="isolated"

usage() {
  cat <<EOF
Usage: $0 [--isolated | --live-sshd]

Options:
  --isolated    (default) Start a temporary unprivileged sshd on a random localhost port.
                Never modifies ~/.ssh/authorized_keys.
  --live-sshd   Test against the system sshd on 127.0.0.1:22 by temporarily adding a
                throwaway key to ~/.ssh/authorized_keys (with backup and cleanup on exit).
  -h, --help    Show this help message.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --isolated)
      MODE="isolated"
      shift
      ;;
    --live-sshd)
      MODE="live"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ ! -x "$WRAPPER_BIN" ]]; then
  echo "==> Wrapper binary not found at $WRAPPER_BIN; building..."
  mkdir -p "$(dirname "$WRAPPER_BIN")"
  (cd "$PROJECT_DIR" && go build -o "$WRAPPER_BIN" ./cmd/pigeonmusewatch-wrap)
  chmod 755 "$WRAPPER_BIN"
fi

TMPDIR_WORK="$(mktemp -d "${TMPDIR:-/tmp}/pigeonmusewatch-battery.XXXXXX")"
TEST_KEY="$TMPDIR_WORK/throwaway_ed25519"
TEST_LOG_DIR="$TMPDIR_WORK/logs"
STAMP="$(date +%Y%m%d-%H%M%S)"
TEST_COMMENT="pigeonmusewatch-throwaway-test-${STAMP}"
mkdir -p "$TEST_LOG_DIR"

SSHD_PID=""
AUTH_KEYS="$HOME/.ssh/authorized_keys"

cleanup() {
  local rc=$?
  if [[ -n "$SSHD_PID" ]]; then
    kill "$SSHD_PID" 2>/dev/null || true
    wait "$SSHD_PID" 2>/dev/null || true
  fi
  if [[ "$MODE" == "live" && -f "$AUTH_KEYS" ]] && grep -qF "$TEST_COMMENT" "$AUTH_KEYS"; then
    local tmp_ak
    tmp_ak="$(mktemp "$HOME/.ssh/authorized_keys.clean.XXXXXX")"
    grep -vF "$TEST_COMMENT" "$AUTH_KEYS" > "$tmp_ak" || true
    chmod 600 "$tmp_ak"
    mv "$tmp_ak" "$AUTH_KEYS"
  fi
  rm -rf "$TMPDIR_WORK"
  exit "$rc"
}
trap cleanup EXIT

ssh-keygen -t ed25519 -N "" -C "$TEST_COMMENT" -f "$TEST_KEY" >/dev/null
TEST_PUBKEY="$(cat "${TEST_KEY}.pub")"
TEST_LINE="command=\"PIGEONMUSEWATCH_LOG_DIR=${TEST_LOG_DIR} ${WRAPPER_BIN}\" ${TEST_PUBKEY}"

if [[ "$MODE" == "isolated" ]]; then
  SSHD_BIN="$(command -v sshd || true)"
  if [[ -z "$SSHD_BIN" && -x /usr/sbin/sshd ]]; then
    SSHD_BIN="/usr/sbin/sshd"
  elif [[ -z "$SSHD_BIN" && -x /sbin/sshd ]]; then
    SSHD_BIN="/sbin/sshd"
  fi
  if [[ -z "$SSHD_BIN" ]]; then
    echo "ERROR: sshd binary not found in PATH, /usr/sbin/sshd, or /sbin/sshd." >&2
    exit 1
  fi

  SSH_PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
  HOST_KEY="$TMPDIR_WORK/sshd_host_ed25519_key"
  ISO_AUTH_KEYS="$TMPDIR_WORK/authorized_keys"
  SSHD_CFG="$TMPDIR_WORK/sshd_config"

  ssh-keygen -t ed25519 -N "" -f "$HOST_KEY" >/dev/null
  printf '%s\n' "$TEST_LINE" > "$ISO_AUTH_KEYS"
  chmod 600 "$ISO_AUTH_KEYS"

  cat > "$SSHD_CFG" <<EOF
Port ${SSH_PORT}
ListenAddress 127.0.0.1
HostKey ${HOST_KEY}
AuthorizedKeysFile ${ISO_AUTH_KEYS}
StrictModes no
PasswordAuthentication no
KbdInteractiveAuthentication no
UsePAM no
PidFile ${TMPDIR_WORK}/sshd.pid
Subsystem sftp internal-sftp
EOF

  "$SSHD_BIN" -f "$SSHD_CFG" -D -e 2>"$TMPDIR_WORK/sshd.err" &
  SSHD_PID=$!

  # Wait briefly for the isolated sshd listener to accept connections.
  READY=0
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    if python3 - "$SSH_PORT" << 'PYEOF'
import socket, sys
s = socket.socket()
try:
    s.settimeout(0.2)
    s.connect(("127.0.0.1", int(sys.argv[1])))
    sys.exit(0)
except OSError:
    sys.exit(1)
finally:
    s.close()
PYEOF
    then
      READY=1
      break
    fi
    sleep 0.1
  done

  if [[ "$READY" -ne 1 ]]; then
    echo "ERROR: isolated sshd failed to start on 127.0.0.1:${SSH_PORT}:" >&2
    cat "$TMPDIR_WORK/sshd.err" >&2 || true
    exit 1
  fi
  echo "Started isolated test sshd on 127.0.0.1:${SSH_PORT} (~/.ssh/authorized_keys untouched)"
else
  BACKUP_DIR="$PROJECT_DIR/backups"
  mkdir -p "$BACKUP_DIR"
  BACKUP_FILE="$BACKUP_DIR/authorized_keys.pre-battery.${STAMP}.bak"
  cp -p "$AUTH_KEYS" "$BACKUP_FILE"
  chmod 600 "$BACKUP_FILE"
  echo "Backed up $AUTH_KEYS -> $BACKUP_FILE"

  {
    cat "$AUTH_KEYS"
    [[ -s "$AUTH_KEYS" && "$(tail -c 1 "$AUTH_KEYS" | wc -l)" -eq 0 ]] && echo ""
    echo "$TEST_LINE"
  } > "${TMPDIR_WORK}/ak.new"
  chmod 600 "${TMPDIR_WORK}/ak.new"
  mv "${TMPDIR_WORK}/ak.new" "$AUTH_KEYS"
fi

SSH_OPTS=(
  -p "$SSH_PORT"
  -i "$TEST_KEY"
  -o BatchMode=yes
  -o StrictHostKeyChecking=no
  -o UserKnownHostsFile=/dev/null
  -o IdentitiesOnly=yes
  -o LogLevel=ERROR
  -o ConnectTimeout=5
)

PASS_COUNT=0
FAIL_COUNT=0

pass() {
  PASS_COUNT=$((PASS_COUNT + 1))
  echo "  [PASS] $1"
}

fail() {
  FAIL_COUNT=$((FAIL_COUNT + 1))
  echo "  [FAIL] $1" >&2
}

LOG_FILE="$TEST_LOG_DIR/commands.jsonl"

echo ""
echo "Running pigeonmusewatch SSH wrapper test battery against ${SSH_USER}@${SSH_HOST}:${SSH_PORT}..."
echo ""

# ---------------------------------------------------------------------------
# Case 1: Simple one-shot command
# ---------------------------------------------------------------------------
out1="$(ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" 'echo hello-pigeonmusewatch')"
if [[ "$out1" == "hello-pigeonmusewatch" ]] && grep -q '"echo hello-pigeonmusewatch"' "$LOG_FILE"; then
  pass "1. Simple one-shot command (stdout + JSONL start/end)"
else
  fail "1. Simple one-shot command (got out='$out1')"
fi

# ---------------------------------------------------------------------------
# Case 2: Complex quoting and Unicode
# ---------------------------------------------------------------------------
printf '%s\n%s\n' 'single '\''q'\'' double "dq" $dollar `bt`' '鸽子 🐦 café naïve' > "$TMPDIR_WORK/want2.bin"
ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" 'printf "%s\n%s\n" "single '\''q'\'' double \"dq\" \$dollar \`bt\`" "鸽子 🐦 café naïve"' > "$TMPDIR_WORK/out2.bin"
if cmp -s "$TMPDIR_WORK/want2.bin" "$TMPDIR_WORK/out2.bin"; then
  if python3 -c 'import json,sys; [json.loads(l) for l in open(sys.argv[1])]' "$LOG_FILE"; then
    pass "2. Complex quoting and Unicode (byte-identical + valid JSONL)"
  else
    fail "2. Complex quoting and Unicode (invalid JSONL produced)"
  fi
else
  fail "2. Complex quoting and Unicode (output mismatch)"
fi

# ---------------------------------------------------------------------------
# Case 3: File write via stdin (cat > file) verifying byte-identical result
# ---------------------------------------------------------------------------
SRC_SCRIPT="$TMPDIR_WORK/src_script.py"
DST_SCRIPT="$TMPDIR_WORK/dst_script.py"
cat > "$SRC_SCRIPT" << 'EOF'
#!/usr/bin/env python3
# Unicode check: 鸽子监控テスト
def greet(name: str) -> str:
    return f"hello, {name}! 'quotes' \"double\" \\backslash"

if __name__ == "__main__":
    print(greet("pigeon"))
EOF

ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" "cat > '$DST_SCRIPT'" < "$SRC_SCRIPT"
if cmp -s "$SRC_SCRIPT" "$DST_SCRIPT"; then
  if python3 - "$LOG_FILE" "$TEST_LOG_DIR" "$SRC_SCRIPT" << 'PYEOF'
import json, os, sys
log_file, log_dir, src = sys.argv[1], sys.argv[2], sys.argv[3]
src_bytes = open(src, "rb").read()
events = [json.loads(l) for l in open(log_file)]
ends = [e for e in events if e.get("event") == "end" and e.get("stdin_bytes") == len(src_bytes)]
assert ends, f"no end event with stdin_bytes={len(src_bytes)}"
sf = ends[-1].get("stdin_file")
assert sf, "stdin_file missing"
cap_bytes = open(os.path.join(log_dir, sf), "rb").read()
assert cap_bytes == src_bytes, "captured stdin_file not byte-identical"
PYEOF
  then
    pass "3. File write via stdin (remote file + captured stdin_file byte-identical)"
  else
    fail "3. File write via stdin (stdin capture verification failed)"
  fi
else
  fail "3. File write via stdin (destination file differs from source)"
fi

# ---------------------------------------------------------------------------
# Case 4: Failing command (exact exit code + stderr propagation)
# ---------------------------------------------------------------------------
set +e
err4="$(ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" '(echo "boom-stderr-line" >&2; exit 42)' 2>&1 >/dev/null)"
rc4=$?
set -e
if [[ "$rc4" -eq 42 && "$err4" == "boom-stderr-line" ]]; then
  if python3 - "$LOG_FILE" "$TEST_LOG_DIR" << 'PYEOF'
import json, os, sys
events = [json.loads(l) for l in open(sys.argv[1])]
ends = [e for e in events if e.get("event") == "end" and e.get("exit_code") == 42]
assert ends, "missing exit_code=42 event"
ef = ends[-1].get("stderr_file")
assert ef and "boom-stderr-line" in open(os.path.join(sys.argv[2], ef)).read()
PYEOF
  then
    pass "4. Failing command (exit code 42 + stderr propagated & captured)"
  else
    fail "4. Failing command (JSONL/stderr verification failed)"
  fi
else
  fail "4. Failing command (got rc=$rc4 err='$err4')"
fi

# ---------------------------------------------------------------------------
# Case 5: Long-running command (visible as running + live stdout, then completes)
# ---------------------------------------------------------------------------
LONG_MARKER="pmw-long-run-$$"
ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" "echo ${LONG_MARKER}-start; sleep 2; echo ${LONG_MARKER}-done" > "$TMPDIR_WORK/long.out" &
LONG_PID=$!

SEEN_RUNNING=0
for _ in 1 2 3 4 5 6 7 8; do
  sleep 0.2
  if python3 - "$LOG_FILE" "$TEST_LOG_DIR" "$LONG_MARKER" << 'PYEOF'
import json, os, sys
log_file, log_dir, marker = sys.argv[1], sys.argv[2], sys.argv[3]
if not os.path.exists(log_file):
    sys.exit(1)
events = [json.loads(l) for l in open(log_file)]
starts = [e for e in events if e.get("event") == "start" and marker in e.get("command", "")]
if not starts:
    sys.exit(1)
cid = starts[-1]["id"]
ends = [e for e in events if e.get("event") == "end" and e.get("id") == cid]
if ends:
    sys.exit(1)
live_out = os.path.join(log_dir, "payloads", cid + ".stdout")
if not os.path.exists(live_out):
    sys.exit(1)
if (marker + "-start") not in open(live_out).read():
    sys.exit(1)
sys.exit(0)
PYEOF
  then
    SEEN_RUNNING=1
    break
  fi
done

wait "$LONG_PID"
LONG_RC=$?
if [[ "$SEEN_RUNNING" -eq 1 && "$LONG_RC" -eq 0 ]] && grep -q "${LONG_MARKER}-done" "$TMPDIR_WORK/long.out"; then
  if python3 - "$LOG_FILE" "$LONG_MARKER" << 'PYEOF'
import json, sys
events = [json.loads(l) for l in open(sys.argv[1])]
cid = [e["id"] for e in events if e.get("event") == "start" and sys.argv[2] in e.get("command", "")][-1]
ends = [e for e in events if e.get("event") == "end" and e.get("id") == cid]
assert ends and ends[-1]["exit_code"] == 0 and ends[-1]["duration_ms"] >= 1500
PYEOF
  then
    pass "5. Long-running command (visible running + live stdout streaming, then completes)"
  else
    fail "5. Long-running command (completion event missing or duration too short)"
  fi
else
  fail "5. Long-running command (SEEN_RUNNING=$SEEN_RUNNING rc=$LONG_RC)"
fi

# ---------------------------------------------------------------------------
# Case 6: Interactive session (ssh with no command gets working login shell)
# ---------------------------------------------------------------------------
INTER_OUT="$(python3 - "$TEST_KEY" "$SSH_USER" "$SSH_HOST" "$SSH_PORT" << 'PYEOF'
import os, pty, select, subprocess, sys, time

key, user, host, port = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
master, slave = pty.openpty()
proc = subprocess.Popen(
    [
        "ssh", "-tt",
        "-p", port,
        "-i", key,
        "-o", "BatchMode=yes",
        "-o", "StrictHostKeyChecking=no",
        "-o", "UserKnownHostsFile=/dev/null",
        "-o", "IdentitiesOnly=yes",
        "-o", "LogLevel=ERROR",
        f"{user}@{host}",
    ],
    stdin=slave, stdout=slave, stderr=slave, close_fds=True,
)
os.close(slave)

buf = b""
sent = False
deadline = time.time() + 10
while time.time() < deadline:
    r, _, _ = select.select([master], [], [], 0.25)
    if r:
        try:
            chunk = os.read(master, 4096)
            if not chunk:
                break
            buf += chunk
        except OSError:
            break
    if not sent and (len(buf) > 0 or time.time() > deadline - 8):
        time.sleep(0.3)
        os.write(master, b"echo PMW_INTERACTIVE_OK; exit 0\n")
        sent = True
    if proc.poll() is not None:
        break

try:
    os.close(master)
except OSError:
    pass
proc.wait(timeout=5)
sys.stdout.write(buf.decode("utf-8", errors="replace"))
PYEOF
)"
if echo "$INTER_OUT" | grep -q "PMW_INTERACTIVE_OK"; then
  if python3 - "$LOG_FILE" << 'PYEOF'
import json, sys
events = [json.loads(l) for l in open(sys.argv[1])]
inter = [e for e in events if e.get("event") == "start" and e.get("interactive") is True and e.get("tty") is True]
assert inter, "no interactive tty start event logged"
PYEOF
  then
    pass "6. Interactive session (real PTY login shell + interactive start event logged)"
  else
    fail "6. Interactive session (interactive start event not found in JSONL)"
  fi
else
  fail "6. Interactive session (shell did not echo marker)"
fi

# ---------------------------------------------------------------------------
# Case 7: Large output (1.5 MB transparency + 1 MB capture cap + truncation marker)
# ---------------------------------------------------------------------------
LARGE_OUT="$TMPDIR_WORK/large.out"
ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" "python3 -c 'import sys; sys.stdout.write(\"Z\" * 1572864)'" > "$LARGE_OUT"
LARGE_SIZE="$(wc -c < "$LARGE_OUT" | tr -d ' ')"
if [[ "$LARGE_SIZE" -eq 1572864 ]]; then
  if python3 - "$LOG_FILE" "$TEST_LOG_DIR" << 'PYEOF'
import json, os, sys
events = [json.loads(l) for l in open(sys.argv[1])]
ends = [e for e in events if e.get("event") == "end" and e.get("stdout_bytes") == 1572864]
assert ends, "missing end event with stdout_bytes=1572864"
e = ends[-1]
assert e.get("stdout_truncated") is True, "stdout_truncated should be True"
cap_path = os.path.join(sys.argv[2], e["stdout_file"])
cap_data = open(cap_path, "rb").read()
assert len(cap_data) < 1572864 and len(cap_data) > 1048576, f"unexpected cap file size: {len(cap_data)}"
assert b"truncated at 1048576 bytes; total stream was 1572864 bytes" in cap_data
PYEOF
  then
    pass "7. Large output (1.5MB byte-identical pass-through + 1MB cap with truncation marker)"
  else
    fail "7. Large output (capture cap verification failed)"
  fi
else
  fail "7. Large output (received $LARGE_SIZE bytes, expected 1572864)"
fi

# ---------------------------------------------------------------------------
# Case 8: Tagged inline AGENT_CTX command
# ---------------------------------------------------------------------------
out8="$(ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" 'AGENT_CTX="agent=main-agent;session=main-chat;label=check workspace" sh -c '\''echo "GOT:$AGENT_CTX"'\''')"
if [[ "$out8" == "GOT:agent=main-agent;session=main-chat;label=check workspace" ]]; then
  if python3 - "$LOG_FILE" << 'PYEOF'
import json, sys
events = [json.loads(l) for l in open(sys.argv[1])]
starts = [e for e in events if e.get("event") == "start" and e.get("agent") == "main-agent" and e.get("session") == "main-chat" and e.get("label") == "check workspace"]
assert starts, "missing tagged start event"
cid = starts[-1]["id"]
ends = [e for e in events if e.get("event") == "end" and e.get("id") == cid and e.get("agent") == "main-agent" and e.get("session") == "main-chat" and e.get("label") == "check workspace"]
assert ends, "missing tagged end event"
PYEOF
  then
    pass "8. Tagged inline AGENT_CTX command (agent/session/label on start+end, executes identically)"
  else
    fail "8. Tagged inline AGENT_CTX command (start/end tag fields missing)"
  fi
else
  fail "8. Tagged inline AGENT_CTX command (got '$out8')"
fi

# ---------------------------------------------------------------------------
# Case 9: Export-form tagged compound AGENT_CTX command
# ---------------------------------------------------------------------------
out9="$(ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" 'export AGENT_CTX="agent=worker-build;session=sess-42;label=build and test"; echo "p1:$AGENT_CTX" && sh -c '\''echo "p2:$AGENT_CTX"'\''')"
want9=$'p1:agent=worker-build;session=sess-42;label=build and test\np2:agent=worker-build;session=sess-42;label=build and test'
if [[ "$out9" == "$want9" ]]; then
  if python3 - "$LOG_FILE" << 'PYEOF'
import json, sys
events = [json.loads(l) for l in open(sys.argv[1])]
starts = [e for e in events if e.get("event") == "start" and e.get("agent") == "worker-build" and e.get("session") == "sess-42" and e.get("label") == "build and test"]
assert starts, "missing export-form tagged start event"
cid = starts[-1]["id"]
ends = [e for e in events if e.get("event") == "end" and e.get("id") == cid and e.get("agent") == "worker-build" and e.get("session") == "sess-42" and e.get("label") == "build and test"]
assert ends, "missing export-form tagged end event"
PYEOF
  then
    pass "9. Export-form tagged compound command (env exported to children + start/end tagged)"
  else
    fail "9. Export-form tagged compound command (start/end tag fields missing)"
  fi
else
  fail "9. Export-form tagged compound command (output mismatch: '$out9')"
fi

# ---------------------------------------------------------------------------
# Case 10: Malformed tag (executes fine, logged untagged)
# ---------------------------------------------------------------------------
out10="$(ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" 'AGENT_CTX="not-valid-kv-at-all" echo malformed-still-works')"
if [[ "$out10" == "malformed-still-works" ]]; then
  if python3 - "$LOG_FILE" << 'PYEOF'
import json, sys
events = [json.loads(l) for l in open(sys.argv[1])]
starts = [e for e in events if e.get("event") == "start" and "not-valid-kv-at-all" in e.get("command", "")]
assert starts, "missing malformed-tag start event"
s = starts[-1]
assert s.get("agent") == "untagged", f"expected untagged, got {s.get('agent')}"
ends = [e for e in events if e.get("event") == "end" and e.get("id") == s["id"] and e.get("agent") == "untagged" and e.get("exit_code") == 0]
assert ends, "missing untagged end event"
PYEOF
  then
    pass "10. Malformed tag (fail-open: executes cleanly, logged as untagged)"
  else
    fail "10. Malformed tag (JSONL verification failed)"
  fi
else
  fail "10. Malformed tag (got '$out10')"
fi

# ---------------------------------------------------------------------------
# Case 11: Custom *_CTX prefix compatibility (e.g. MUSE_CTX)
# ---------------------------------------------------------------------------
out11="$(ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" 'MUSE_CTX="agent=muse-helper;session=s9;label=custom prefix check" echo custom-ctx-ok')"
if [[ "$out11" == "custom-ctx-ok" ]]; then
  if python3 - "$LOG_FILE" << 'PYEOF'
import json, sys
events = [json.loads(l) for l in open(sys.argv[1])]
starts = [e for e in events if e.get("event") == "start" and e.get("agent") == "muse-helper" and e.get("session") == "s9"]
assert starts, "missing custom *_CTX start event"
cid = starts[-1]["id"]
ends = [e for e in events if e.get("event") == "end" and e.get("id") == cid and e.get("agent") == "muse-helper"]
assert ends, "missing custom *_CTX end event"
PYEOF
  then
    pass "11. Custom *_CTX prefix compatibility (agent/session parsed cleanly)"
  else
    fail "11. Custom *_CTX prefix compatibility (JSONL verification failed)"
  fi
else
  fail "11. Custom *_CTX prefix compatibility (got '$out11')"
fi

# ---------------------------------------------------------------------------
# Case 12: Fail-open when log directory is unwritable
# ---------------------------------------------------------------------------
out12="$(PIGEONMUSEWATCH_LOG_DIR="/dev/null/cannot-create" SSH_ORIGINAL_COMMAND='echo fail-open-ok' "$WRAPPER_BIN" 2>&1)"
rc12=$?
if [[ "$rc12" -eq 0 && "$out12" == "fail-open-ok" ]]; then
  pass "12. Fail-open logging error (unwritable log_dir never blocks or pollutes output)"
else
  fail "12. Fail-open logging error (rc=$rc12 out='$out12')"
fi

echo ""
echo "=========================================="
echo "Battery summary: ${PASS_COUNT} passed, ${FAIL_COUNT} failed"
echo "=========================================="

if [[ "$FAIL_COUNT" -ne 0 ]]; then
  exit 1
fi
