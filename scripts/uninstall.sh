#!/usr/bin/env bash
# Cleanly and idempotently reverses pigeonmusewatch installation:
#   1. Backs up ~/.ssh/authorized_keys (when matching hook lines exist)
#   2. Removes ONLY the pigeonmusewatch-wrap command="..." prefix from ~/.ssh/authorized_keys
#   3. Removes the ~/.local/bin/pigeonmusewatch symlink
#   4. Preserves logs and backups unless --purge-logs is explicitly passed

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
BACKUP_DIR="$PROJECT_DIR/backups"
LOCAL_BIN_DIR="${PMW_BIN_DIR:-$HOME/.local/bin}"
LOCAL_BIN="$LOCAL_BIN_DIR/pigeonmusewatch"
AUTH_KEYS="${PMW_AUTHORIZED_KEYS:-$HOME/.ssh/authorized_keys}"

PURGE_LOGS=0

usage() {
  cat <<EOF
Usage: $0 [options]

Options:
  --purge-logs                Also delete $PROJECT_DIR/logs (default: kept).
  --bin-dir <dir>             Directory containing the TUI symlink (default: \$HOME/.local/bin).
  --authorized-keys <path>    Path to authorized_keys (default: \$HOME/.ssh/authorized_keys).
  -h, --help                  Show this help message.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --purge-logs)
      PURGE_LOGS=1
      shift
      ;;
    --bin-dir)
      [[ $# -ge 2 ]] || { echo "ERROR: --bin-dir requires a value." >&2; exit 2; }
      LOCAL_BIN_DIR="$2"
      LOCAL_BIN="$LOCAL_BIN_DIR/pigeonmusewatch"
      shift 2
      ;;
    --authorized-keys)
      [[ $# -ge 2 ]] || { echo "ERROR: --authorized-keys requires a value." >&2; exit 2; }
      AUTH_KEYS="$2"
      shift 2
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

mkdir -p "$BACKUP_DIR"

if [[ -f "$AUTH_KEYS" ]]; then
  if ! command -v python3 >/dev/null 2>&1; then
    echo "ERROR: python3 is required to safely edit $AUTH_KEYS." >&2
    exit 1
  fi

  TMP_OUT="$(mktemp "${AUTH_KEYS}.uninstall.XXXXXX")"
  trap 'rm -f "$TMP_OUT"' EXIT

  CHANGED="$(python3 - "$AUTH_KEYS" "$TMP_OUT" << 'PYEOF'
import re
import sys

src_path, dst_path = sys.argv[1:3]
# Match leading command="...pigeonmusewatch-wrap" option added by install.sh.
pattern = re.compile(r'^(\s*)command="[^"]*pigeonmusewatch-wrap"\s+')
changed = 0
out_lines = []

with open(src_path, "r", encoding="utf-8") as f:
    for raw in f:
        line = raw.rstrip("\r\n")
        new_line, n = pattern.subn(r'\1', line, count=1)
        if n > 0:
            changed += 1
            line = new_line
        out_lines.append(line + "\n")

with open(dst_path, "w", encoding="utf-8") as f:
    f.writelines(out_lines)

print(changed)
PYEOF
)"

  if [[ "$CHANGED" -gt 0 ]]; then
    STAMP="$(date +%Y%m%d-%H%M%S)"
    BACKUP_FILE="$BACKUP_DIR/authorized_keys.pre-uninstall.${STAMP}.bak"
    cp -p "$AUTH_KEYS" "$BACKUP_FILE"
    chmod 600 "$BACKUP_FILE"
    echo "==> Backed up $AUTH_KEYS -> $BACKUP_FILE"

    chmod 600 "$TMP_OUT"
    mv "$TMP_OUT" "$AUTH_KEYS"
    trap - EXIT
    echo "==> Removed pigeonmusewatch forced-command prefix from $CHANGED line(s) in $AUTH_KEYS"
  else
    rm -f "$TMP_OUT"
    trap - EXIT
    echo "==> No pigeonmusewatch hook found in $AUTH_KEYS (nothing to change)"
  fi
else
  echo "==> $AUTH_KEYS not found (skipped SSH cleanup)"
fi

if [[ -L "$LOCAL_BIN" || -f "$LOCAL_BIN" ]]; then
  rm -f "$LOCAL_BIN"
  echo "==> Removed $LOCAL_BIN"
else
  echo "==> $LOCAL_BIN not present (already removed)"
fi

if [[ "$PURGE_LOGS" -eq 1 ]]; then
  rm -rf "$PROJECT_DIR/logs"
  echo "==> Purged $PROJECT_DIR/logs"
else
  echo "==> Kept $PROJECT_DIR/logs and $BACKUP_DIR (pass --purge-logs to remove logs)"
fi

echo "==> Uninstall complete."
