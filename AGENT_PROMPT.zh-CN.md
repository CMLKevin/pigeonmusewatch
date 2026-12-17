<p align="right">
  <a href="AGENT_PROMPT.md">English</a> | <strong>简体中文</strong> | <a href="README.zh-CN.md">README</a>
</p>

# AI Agent 一键安装提示词（可直接粘贴）

将下方代码块复制并粘贴给你的 AI Agent（例如 Muse、Claude Code、Codex，或任何拥有你本机 Shell/SSH 权限的 Agent）。仓库地址已预先填好，你唯一需要替换的是 `<MY_AGENT_KEY_COMMENT>`：将其替换为你的 Agent 公钥在 `~/.ssh/authorized_keys` 中的备注关键字（如果不确定，也可以原样保留，Agent 会先列出公钥让你确认）。

---

```text
请帮我在本机安装并配置 pigeonmusewatch，让我能够实时查看你通过 SSH 执行的每一条命令；安装完成后，请开始在你的 SSH 命令上使用 AGENT_CTX 标签。

仓库地址：https://github.com/CMLKevin/pigeonmusewatch
目标安装目录：~/pigeonmusewatch
预期匹配的 Agent SSH 公钥标识（如不确定请先列出让我确认）：<MY_AGENT_KEY_COMMENT>

请严格按以下顺序执行，并遵守全部安全红线：

1. 检查前置环境
   - 检查目标机器是否已安装 `go`、`python3` 和 `sshd`。
   - 如有缺失，请先停下来告诉我需要安装什么，不要继续。

2. 克隆、编译并运行单元测试（此时不要修改 ~/.ssh/authorized_keys）
   - 将仓库克隆到 ~/pigeonmusewatch（如已存在则更新）。
   - 在 ~/pigeonmusewatch 中运行 `go test ./...`。
   - 运行 `./scripts/install.sh`（不要加 `--enable-ssh`），编译包装器与 TUI 二进制并创建权限为 0700 的 `logs/` 目录。

3. 运行隔离的端到端 SSH 测试套件
   - 运行 `./scripts/test_battery.sh`（默认隔离模式，会启动临时非特权 sshd，绝不触碰 `~/.ssh/authorized_keys`）。
   - 确认全部 12 项测试均为 `[PASS]`。若有任意一项失败，立即停止并向我汇报，不要修改 `~/.ssh/authorized_keys`。

4. 检查公钥并在修改 ~/.ssh/authorized_keys 前征求我的明确确认
   - 运行 `./scripts/install.sh --list-keys`。
   - 找到仅属于你（AI Agent）的那一行 SSH 公钥（绝对不要包装我个人日常使用的 SSH 密钥）。
   - 运行 `./scripts/install.sh --enable-ssh --key-match "<选定的匹配串>" --dry-run`。
   - 将 dry-run 结果与将被包装的完整公钥备注展示给我，等我明确同意后再实际写入。

5. 安全应用并完成冒烟验证
   - 获得我确认后，运行 `./scripts/install.sh --enable-ssh --key-match "<选定的匹配串>"`。
   - 确认 `~/pigeonmusewatch/backups/` 下已生成权限为 `0600` 的时间戳备份文件。
   - 使用下方的 `AGENT_CTX` 标签执行一条无害的 SSH 冒烟测试命令（例如 `echo pigeonmusewatch-ok`），并验证 `~/pigeonmusewatch/logs/commands.jsonl` 中出现了对应的 `start` 与 `end` 事件。
   - 告诉我一行回滚命令，以及如何启动 TUI（`pigeonmusewatch`）。

6. 从现在开始为所有后续 SSH 命令添加 AGENT_CTX 标签
   之后你发往我本机的每一条非交互式 SSH 命令，请按以下格式加上 `AGENT_CTX` 前缀：
   - 单条命令：
     AGENT_CTX="agent=<你的Agent名称>;session=<简短会话ID>;label=<简短中文或英文说明>" <命令>
   - 复合命令（包含 `&&`、`;`、管道或子 Shell）：
     export AGENT_CTX="agent=<你的Agent名称>;session=<简短会话ID>;label=<简短中文或英文说明>"; <命令>

   打标规范：
   - 始终填写 `agent=`（例如 `agent=muse-main` 或 `agent=worker-tests`）；如果你派生了子 Agent，请为每个子 Agent 使用不同的 `agent=` 名称。
   - 填写 `session=`，以便同一任务的命令在 TUI 中自动聚合到同一卡片与时间线。
   - 填写简洁准确的 `label=`，用自然语言说明这条命令在做什么。
   - 严禁在 `AGENT_CTX` 中放入任何密钥、Token 或密码。

安全红线：
- 绝不删除或覆盖 `~/.ssh/authorized_keys` 中已有的其他公钥或已有的 `command=...` 选项。
- 绝不修改系统 sshd 配置或重启 sshd。
- 绝不在输出中打印私钥、`.env` 内容或任何敏感凭据。
```
