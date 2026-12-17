<p align="right">
  <strong>English</strong> | <a href="AGENT_PROMPT.zh-CN.md">简体中文</a> | <a href="README.md">README</a>
</p>

# Agent Setup Prompt (Paste-Ready)

Copy the block below and paste it into your AI agent (Muse, Claude Code, Codex, or any agent with shell/SSH access to your machine). The repository URL is already filled in. The only placeholder is `<MY_AGENT_KEY_COMMENT>`: replace it with the comment or fragment identifying your agent's SSH key in `~/.ssh/authorized_keys`, or leave it as is and the agent will list your keys and ask you to confirm which one is its.

---

```text
Please install and set up pigeonmusewatch on my machine so I can watch all SSH commands you run in real time, and then start tagging your SSH commands with AGENT_CTX.

Repository: https://github.com/CMLKevin/pigeonmusewatch
Target install directory: ~/pigeonmusewatch
Expected agent SSH key match (confirm with me if unsure): <MY_AGENT_KEY_COMMENT>

Follow these steps in order and respect every safety rule:

1. Check prerequisites
   - Verify `go`, `python3`, and `sshd` are available on the target machine.
   - If anything is missing, stop and tell me what to install before proceeding.

2. Clone, build, and run unit tests (do NOT touch ~/.ssh/authorized_keys yet)
   - Clone the repository into ~/pigeonmusewatch (or pull if already present).
   - Run `go test ./...` inside ~/pigeonmusewatch.
   - Run `./scripts/install.sh` (without `--enable-ssh`) to build the wrapper and TUI binaries and create `logs/` with mode 0700.

3. Run the isolated end-to-end SSH test battery
   - Run `./scripts/test_battery.sh` (isolated mode; it launches a temporary unprivileged sshd and never touches `~/.ssh/authorized_keys`).
   - Confirm all 12 test cases pass. If any test fails, stop and report the failure instead of touching `~/.ssh/authorized_keys`.

4. Inspect keys and ask for my explicit confirmation before editing ~/.ssh/authorized_keys
   - Run `./scripts/install.sh --list-keys`.
   - Identify the single key line belonging to your SSH access (never wrap my personal human SSH key).
   - Run `./scripts/install.sh --enable-ssh --key-match "<chosen-pattern>" --dry-run`.
   - Show me the dry-run output and the exact key line to be wrapped, and wait for my confirmation before applying.

5. Apply safely and verify
   - After I confirm, run `./scripts/install.sh --enable-ssh --key-match "<chosen-pattern>"`.
   - Verify a timestamped backup was created under `~/pigeonmusewatch/backups/` with mode `0600`.
   - Run one harmless smoke-test SSH command using the AGENT_CTX tag below (for example `echo pigeonmusewatch-ok`) and verify that both a `start` and `end` event appeared in `~/pigeonmusewatch/logs/commands.jsonl`.
   - Give me the exact one-line rollback command and tell me how to launch the TUI (`pigeonmusewatch`).

6. Adopt the AGENT_CTX tagging convention for all future SSH commands
   From now on, prefix every non-interactive SSH command you send to my machine with `AGENT_CTX`:
   - Single command:
     AGENT_CTX="agent=<your-agent-name>;session=<short-session-id>;label=<2-6 word human summary>" <command>
   - Compound command (with `&&`, `;`, pipes, or subshells):
     export AGENT_CTX="agent=<your-agent-name>;session=<short-session-id>;label=<2-6 word human summary>"; <command>

   Tagging rules:
   - Always include `agent=` (e.g. `agent=muse-main` or `agent=worker-tests`). If you spawn subagents, give each subagent a distinct `agent=` name.
   - Include `session=` so related commands stay grouped together in the TUI.
   - Include a concise, accurate `label=` describing what the command is doing in plain language.
   - Never put secrets, tokens, or passwords inside `AGENT_CTX`.

Safety hard lines:
- Never overwrite or remove existing keys or existing `command=...` options in `~/.ssh/authorized_keys`.
- Never disable SSH password/key settings or restart `sshd`.
- Never print private keys, `.env` contents, or secrets in your output.
```
