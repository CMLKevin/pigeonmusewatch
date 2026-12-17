#!/usr/bin/env bash
# Builds and installs pigeonmusewatch (TUI + SSH forced-command wrapper),
# creates private log directories, and optionally wires the wrapper into a
# chosen key line in ~/.ssh/authorized_keys.
#
# Safe and idempotent: running without --enable-ssh never touches SSH config.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
BIN_DIR="$PROJECT_DIR/bin"
LOG_DIR="$PROJECT_DIR/logs"
BACKUP_DIR="$PROJECT_DIR/backups"
LOCAL_BIN="${PMW_BIN_DIR:-$HOME/.local/bin}"
AUTH_KEYS="${PMW_AUTHORIZED_KEYS:-$HOME/.ssh/authorized_keys}"
WRAPPER_BIN="$BIN_DIR/pigeonmusewatch-wrap"
TUI_BIN="$BIN_DIR/pigeonmusewatch"

ENABLE_SSH=0
LIST_KEYS=0
DRY_RUN=0
KEY_MATCH="${PMW_KEY_MATCH:-}"

usage() {
  cat <<EOF
Usage: $0 [options]

Options:
  (no flags)                  Build binaries, create logs dir (0700), symlink TUI to ~/.local/bin.
                              Does NOT modify ~/.ssh/authorized_keys.
  --list-keys                 List key entries in authorized_keys to help pick --key-match.
  --enable-ssh                Back up authorized_keys and prefix matching key line(s) with the wrapper.
  --key-match <pattern>       Substring matching the target key line (e.g. key comment or fingerprint fragment).
                              Required with --enable-ssh (or set PMW_KEY_MATCH).
  --dry-run                   Preview authorized_keys changes without writing anything.
  --bin-dir <dir>             Directory for the TUI symlink (default: \$HOME/.local/bin).
  --authorized-keys <path>    Path to authorized_keys (default: \$HOME/.ssh/authorized_keys).
  -h, --help                  Show this help message.

Examples:
  $0
  $0 --list-keys
  $0 --enable-ssh --key-match "my-agent-key" --dry-run
  $0 --enable-ssh --key-match "my-agent-key"
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --enable-ssh)
      ENABLE_SSH=1
      shift
      ;;
    --list-keys)
      LIST_KEYS=1
      shift
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    --key-match)
      [[ $# -ge 2 ]] || { echo "ERROR: --key-match requires a value." >&2; exit 2; }
      KEY_MATCH="$2"
      shift 2
      ;;
    --key-match=*)
      KEY_MATCH="${1#*=}"
      shift
      ;;
    --bin-dir)
      [[ $# -ge 2 ]] || { echo "ERROR: --bin-dir requires a value." >&2; exit 2; }
      LOCAL_BIN="$2"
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

if [[ "$LIST_KEYS" -eq 1 ]]; then
  if [[ ! -f "$AUTH_KEYS" ]]; then
    echo "No authorized_keys file found at: $AUTH_KEYS" >&2
    exit 1
  fi
  echo "Keys in $AUTH_KEYS:"
  python3 - "$AUTH_KEYS" << 'PYEOF'
import sys

path = sys.argv[1]
found = 0
with open(path, "r", encoding="utf-8") as f:
    for idx, raw in enumerate(f, 1):
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        found += 1
        parts = line.split()
        # Find key type token (ssh-*, ecdsa-*, sk-*)
        key_idx = None
        for i, tok in enumerate(parts):
            if tok.startswith(("ssh-", "ecdsa-", "sk-")):
                key_idx = i
                break
        if key_idx is not None:
            opts = " ".join(parts[:key_idx])
            ktype = parts[key_idx]
            kblob = parts[key_idx + 1] if key_idx + 1 < len(parts) else ""
            comment = " ".join(parts[key_idx + 2:]) if key_idx + 2 < len(parts) else "(no comment)"
            short_blob = (kblob[:12] + "..." + kblob[-8:]) if len(kblob) > 24 else kblob
            opt_tag = f" [options: {opts}]" if opts else ""
            print(f"  line {idx}: {ktype} {short_blob}  comment={comment}{opt_tag}")
        else:
            print(f"  line {idx}: {line[:72]}")
if found == 0:
    print("  (no active key lines found)")
PYEOF
  exit 0
fi

if ! command -v go >/dev/null 2>&1; then
  echo "ERROR: 'go' is not installed or not in PATH. Install Go first (https://go.dev/dl/)." >&2
  exit 1
fi

echo "==> Building pigeonmusewatch binaries..."
mkdir -p "$BIN_DIR" "$LOG_DIR/payloads" "$BACKUP_DIR" "$LOCAL_BIN"
chmod 700 "$LOG_DIR" "$LOG_DIR/payloads"

(
  cd "$PROJECT_DIR"
  go build -o "$WRAPPER_BIN" ./cmd/pigeonmusewatch-wrap
  go build -o "$TUI_BIN" ./cmd/pigeonmusewatch
)
chmod 755 "$WRAPPER_BIN" "$TUI_BIN"

echo "==> Installing TUI symlink at $LOCAL_BIN/pigeonmusewatch..."
ln -sf "$TUI_BIN" "$LOCAL_BIN/pigeonmusewatch"

PATH_HINT=0
case ":${PATH}:" in
  *":${LOCAL_BIN}:"*) ;;
  *) PATH_HINT=1 ;;
esac

if [[ "$ENABLE_SSH" -eq 0 ]]; then
  echo ""
  echo "Build and install complete (authorized_keys NOT modified)."
  echo "  TUI:     $LOCAL_BIN/pigeonmusewatch -> $TUI_BIN"
  echo "  Wrapper: $WRAPPER_BIN"
  echo "  Logs:    $LOG_DIR/commands.jsonl"
  if [[ "$PATH_HINT" -eq 1 ]]; then
    echo ""
    echo "Note: $LOCAL_BIN is not in your PATH. Add this to your shell profile:"
    echo "  export PATH=\"$LOCAL_BIN:\$PATH\""
  fi
  echo ""
  echo "Next steps:"
  echo "  1. Run the isolated test battery (does not modify ~/.ssh/authorized_keys):"
  echo "       $PROJECT_DIR/scripts/test_battery.sh"
  echo "  2. List keys in your authorized_keys to find your agent key comment:"
  echo "       $PROJECT_DIR/scripts/install.sh --list-keys"
  echo "  3. Preview and apply the SSH forced-command wrapper:"
  echo "       $PROJECT_DIR/scripts/install.sh --enable-ssh --key-match \"<your-agent-key>\" --dry-run"
  echo "       $PROJECT_DIR/scripts/install.sh --enable-ssh --key-match \"<your-agent-key>\""
  exit 0
fi

if [[ -z "$KEY_MATCH" ]]; then
  echo "ERROR: --enable-ssh requires --key-match <pattern> (or PMW_KEY_MATCH env var)." >&2
  echo "Run '$0 --list-keys' to inspect your authorized_keys entries." >&2
  exit 2
fi

if [[ ! -f "$AUTH_KEYS" ]]; then
  echo "ERROR: $AUTH_KEYS does not exist." >&2
  exit 1
fi

if ! command -v python3 >/dev/null 2>&1; then
  echo "ERROR: python3 is required to safely edit $AUTH_KEYS." >&2
  exit 1
fi

PREFIX="command=\"${WRAPPER_BIN}\""
TMP_OUT="$(mktemp "${AUTH_KEYS}.install.XXXXXX")"
trap 'rm -f "$TMP_OUT"' EXIT

RESULT="$(python3 - "$AUTH_KEYS" "$TMP_OUT" "$KEY_MATCH" "$PREFIX" << 'PYEOF'
import sys

src_path, dst_path, key_match, prefix = sys.argv[1:5]
matched = 0
updated = 0
already = 0
skipped_other_cmd = 0
out_lines = []

with open(src_path, "r", encoding="utf-8") as f:
    for raw in f:
        line = raw.rstrip("\r\n")
        stripped = line.lstrip()
        if stripped and not stripped.startswith("#") and key_match in line:
            matched += 1
            if stripped.startswith(prefix + " "):
                already += 1
            else:
                # Inspect any options preceding the key type token.
                key_pos = -1
                for tok in ("ssh-", "ecdsa-", "sk-"):
                    p = stripped.find(tok)
                    if p != -1 and (key_pos == -1 or p < key_pos):
                        key_pos = p
                opts_part = stripped[:key_pos] if key_pos > 0 else ""
                if "command=" in opts_part:
                    skipped_other_cmd += 1
                else:
                    line = f"{prefix} {stripped}"
                    updated += 1
        out_lines.append(line + "\n")

with open(dst_path, "w", encoding="utf-8") as f:
    f.writelines(out_lines)

print(f"{matched} {updated} {already} {skipped_other_cmd}")
PYEOF
)"

read -r MATCHED UPDATED ALREADY SKIPPED_OTHER <<< "$RESULT"

if [[ "$MATCHED" -eq 0 ]]; then
  echo "ERROR: no key line matching '$KEY_MATCH' found in $AUTH_KEYS; no changes made." >&2
  echo "Run '$0 --list-keys' to see available key lines." >&2
  exit 1
fi

if [[ "$SKIPPED_OTHER" -gt 0 ]]; then
  echo "WARNING: $SKIPPED_OTHER matching line(s) already have a different command= option and were left untouched." >&2
fi

if [[ "$UPDATED" -eq 0 ]]; then
  if [[ "$ALREADY" -gt 0 ]]; then
    echo "==> Already configured: $ALREADY matching line(s) in $AUTH_KEYS already use $PREFIX"
    echo "==> Launch the TUI anytime with: pigeonmusewatch"
    exit 0
  fi
  echo "ERROR: no lines updated in $AUTH_KEYS." >&2
  exit 1
fi

if [[ "$DRY_RUN" -eq 1 ]]; then
  echo "==> Dry run: would update $UPDATED of $MATCHED matching line(s) in $AUTH_KEYS with:"
  echo "    $PREFIX"
  echo "==> No files were modified."
  exit 0
fi

STAMP="$(date +%Y%m%d-%H%M%S)"
BACKUP_FILE="$BACKUP_DIR/authorized_keys.pre-install.${STAMP}.bak"
cp -p "$AUTH_KEYS" "$BACKUP_FILE"
chmod 600 "$BACKUP_FILE"
echo "==> Backed up $AUTH_KEYS -> $BACKUP_FILE"

chmod 600 "$TMP_OUT"
mv "$TMP_OUT" "$AUTH_KEYS"
trap - EXIT

echo "==> Updated $UPDATED matching line(s) in $AUTH_KEYS with $PREFIX"
if [[ "$ALREADY" -gt 0 ]]; then
  echo "    ($ALREADY matching line(s) were already wrapped)"
fi
echo ""
echo "Done! Launch the TUI anytime with:"
echo "  pigeonmusewatch"
if [[ "$PATH_HINT" -eq 1 ]]; then
  echo "  (or $TUI_BIN until $LOCAL_BIN is in your PATH)"
fi
echo ""
echo "Rollback anytime with:"
echo "  $PROJECT_DIR/scripts/uninstall.sh"
