# pigeonmusewatch

[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Linux-lightgrey)](#60-second-setup)
[![UI](https://img.shields.io/badge/TUI-English%20%7C%20%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87-7AA2F7)](#bilingual-tui)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

<p align="center">
  <strong><a href="#english">English</a></strong> &nbsp;·&nbsp; <strong><a href="#简体中文">简体中文</a></strong> &nbsp;·&nbsp; <a href="docs/SETUP.md">Setup Guide</a> &nbsp;·&nbsp; <a href="docs/SETUP.zh-CN.md">安装指南</a> &nbsp;·&nbsp; <a href="AGENT_PROMPT.md">Agent Prompt</a> / <a href="AGENT_PROMPT.zh-CN.md">中文提示词</a>
</p>

**Real-time terminal mission control for every SSH command your AI agents run on your machine.**  
**专为 AI Agent 打造的实时 SSH 监控终端（TUI），让你一眼看清本机正在执行的每一条远程命令。**

![pigeonmusewatch Overview showing 9 concurrent agent threads over one SSH key](docs/assets/demo-overview-en.png)

---

## English

### Why pigeonmusewatch?

When you grant a remote AI agent (such as **Muse**, a cloud coding agent, or a multi-agent VM orchestrator) SSH access to your Mac or Linux workstation, commands happen silently in the background. You cannot tell which thread is running, whether a command is hung, or what bytes were written to disk.

`pigeonmusewatch` sits transparently at the OpenSSH `authorized_keys` boundary and turns silent SSH traffic into a calm, real-time dashboard:

- **Built for multi-agent workflows like Muse**: When an orchestrator spawns parallel workers (`muse-main/workspace`, `coder/pr-42`, `ops/deploy`, `researcher/benchmarks`) over a single SSH key, `AGENT_CTX` automatically splits every thread into its own live card, 1-hour sparkline, and step timeline. Untagged commands still group cleanly by workflow (`untagged/git`, `untagged/python`) with zero agent changes.
- **Instant hung & failure detection**: A pinned **Running Now** banner tracks elapsed timers, live output bytes, and `STALE` silence alerts (default `15s` without output). Press `n` / `N` to jump straight to failures.
- **Full-truth local auditability**: Every command, piped stdin payload (e.g. `cat > file`), stdout, stderr, exit code, and raw JSONL event is recorded locally in `logs/` (`0700` / `0600`) with zero telemetry or daemon.
- **Safe and effortless by default**: Scoped to one SSH key line, byte-identical passthrough (binary, Unicode, signals, exact exit codes), fail-open logging that never blocks SSH, and an isolated 12-case end-to-end SSH test battery before touching `~/.ssh/authorized_keys`.

### Demo Tour

#### 1. Multi-Thread Overview (`1`)
Shown in the hero screenshot above: 9 concurrent agent sessions sharing one SSH key, with live streaming output (`muse-main/workspace`), an amber `STALE 22.2s no output` hung-command alert (`ops/deploy`), red failure badges (`coder/pr-42`), 1-hour activity sparklines, and automatic `untagged/git` grouping.

#### 2. Per-Agent Timeline + Inline Preview (`3`-`9`, `x`)
Press `Enter` on any card (or `3`-`9`) to drill into that thread's chronological steps with automatic command classification (`[git]`, `[python]`, `[file-write]`, `[shell-script]`, `[network]`) and `IN` / `OUT` / `ERR` badges. Press `x` to expand live output right inline.

![Per-Agent Timeline with inline live test output preview](docs/assets/demo-timeline-en.png)

#### 3. Global Live Feed (`2`)
See every command across every agent in one column-aligned stream, with the pinned **Running Now** banner keeping active and stale commands visible at the top.

![Global Live Feed with Running Now banner and aligned columns](docs/assets/demo-feed-en.png)

#### 4. Full-Truth Inspector (`Enter`)
Press `Enter` on any command for the untruncated command text, stdin payload (with automatic hex dump for binary data), live-tailing stdout and stderr, millisecond timing, and raw JSONL start/end events. Copy with `y` / `Y` or export any view to Markdown + JSONL with `E`.

![Full-Truth Detail Inspector showing command, stdin, stdout, and stderr](docs/assets/demo-detail-en.png)

### 60-Second Setup

**Prerequisites**: Go, OpenSSH (`sshd`), and `python3`.

```sh
# 1. Clone and build binaries (does NOT modify ~/.ssh/authorized_keys)
git clone https://github.com/CMLKevin/pigeonmusewatch.git ~/pigeonmusewatch
cd ~/pigeonmusewatch
./scripts/install.sh

# 2. Verify with the isolated 12-case SSH test battery (uses a throwaway localhost sshd)
./scripts/test_battery.sh

# 3. Preview and wrap ONLY your AI agent's dedicated SSH key
./scripts/install.sh --list-keys
./scripts/install.sh --enable-ssh --key-match "my-agent-key" --dry-run
./scripts/install.sh --enable-ssh --key-match "my-agent-key"

# 4. Launch the live TUI
pigeonmusewatch
```

> **Want your AI agent to set this up for you?** Paste [AGENT_PROMPT.md](AGENT_PROMPT.md) into Muse or your coding agent. It installs `pigeonmusewatch`, runs the isolated test battery, and starts tagging commands automatically.
>
> **Instant rollback**: Run `~/pigeonmusewatch/scripts/uninstall.sh`, or restore the automatic pre-install backup in `backups/`.

### Cooperative Thread Tagging (`AGENT_CTX`)

Zero changes are required on your agent to start logging (`untagged/<stream>` works automatically). To split concurrent threads into dedicated cards and tabs over one SSH key, prefix commands with `AGENT_CTX`:

```sh
# Inline (single command)
AGENT_CTX="agent=muse-main;session=workspace;label=run unit tests" go test -v ./...

# Export form (compound commands and subshells)
export AGENT_CTX="agent=coder;session=pr-42;label=build release"; cd ~/app && python3 build.py
```

Any uppercase `<NAME>_CTX=` variable containing a valid `agent=...` payload is also accepted. Malformed tags fail open and run normally.

### Bilingual TUI

`pigeonmusewatch` speaks both English and Simplified Chinese natively (including CJK display-width column alignment and localized `--help`).

```sh
pigeonmusewatch --lang zh      # Simplified Chinese
pigeonmusewatch --lang en      # English
```

**Language precedence**: `--lang` > `PMW_LANG` env var > `lang` in `config.json` > system locale (`LC_ALL`/`LC_MESSAGES`/`LANG`; any `zh*` selects Simplified Chinese) > English fallback. Accepted values: `en`, `zh`, `zh-CN` (case-insensitive).

<details>
<summary><strong>Key Bindings, CLI Flags &amp; Configuration</strong></summary>

#### CLI Flags
- `--log-dir`: directory containing `commands.jsonl` and `payloads/` (defaults to `config.json`, or `<install-dir>/logs`)
- `--stale-after`: silence threshold before a running command shows a `STALE` alert (default `15s`)
- `--lang`: UI language (`en`, `zh`, or `zh-CN`)
- `--version`: print version and exit

#### Key Bindings
| Key / Input | Action |
| :--- | :--- |
| `1` / `2` / `3`-`9` | Switch to Overview, All Feed, or an Agent Timeline |
| `Tab` / `Shift+Tab` | Cycle panes (or sub-tabs inside Detail View) |
| `j` / `k` or `↑` / `↓` | Move selection / scroll viewport |
| `Enter` | Open Agent Timeline (from Overview) or Full-Truth Detail View |
| `x` / `→` | Toggle inline preview in Timeline or All Feed |
| `/` or `f` | Search/filter (`agent:`, `session:`, `stream:`, `class:`, `status:`, `/regex/`, or text across commands & output) |
| `s` / `c` | Quick-cycle status filter / command class filter |
| `n` / `N` | Jump to next / previous failed command (or failed agent) |
| `p` / `F` | Pause live tailing / toggle Follow mode |
| `o` / `d` / `t` | Toggle sort order / density (comfortable vs compact) / timestamps (relative vs absolute) |
| `y` / `Y` / `E` | Copy command / copy output / export view to Markdown + JSONL in `logs/exports/` |
| `Esc` / `?` / `q` | Back or clear filter / Help overlay / Quit |

#### Configuration (`config.json`)
Copy `config.example.json` to `config.json` to customize (zero config needed by default):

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

Environment overrides: `PIGEONMUSEWATCH_HOME`, `PIGEONMUSEWATCH_CONFIG`, `PIGEONMUSEWATCH_LOG_DIR`, `PMW_LANG`.

</details>

**More documentation**: [Setup & Troubleshooting](docs/SETUP.md) · [Log Schema & Tagging](docs/LOG_SCHEMA.md) · [AI Agent Setup Prompt](AGENT_PROMPT.md) · [MIT License](LICENSE)

---

## 简体中文

![pigeonmusewatch 简体中文总览界面：单把 SSH 密钥实时分流展示 9 个并发 Agent 会话](docs/assets/demo-overview-zh.png)

### 为什么使用 pigeonmusewatch？

当你把 Mac 或 Linux 工作站的 SSH 权限交给远程 AI Agent（例如 **Muse**、云端编程 Agent，或虚拟机里的多 Agent 编排器）时，命令都在后台静默执行。你很难一眼知道此刻哪个线程在跑、有没有卡死、或者往磁盘写了什么文件。

`pigeonmusewatch` 透明驻留在 OpenSSH `authorized_keys` 入口处，把黑盒 SSH 流量变成清爽的实时控制台：

- **天然契合 Muse 等多 Agent 工作流**：当编排器共用一把 SSH 密钥同时拉起多个子线程（`muse-main/workspace`、`coder/pr-42`、`ops/deploy`、`researcher/benchmarks`）时，通过 `AGENT_CTX` 自动拆分为独立卡片、近 1 小时活跃折线图与专属时间线；未打标的流量也会零配置归入 `untagged/git` 等工作流分组。
- **卡死与失败一眼可见**：顶部常驻**正在运行**横幅，实时计时并追踪最新输出字节；命令长时间无输出自动亮起 `静默` 告警（默认 `15s`），按 `n` / `N` 一键跳转失败命令。
- **完整本地审计真相**：每条命令、管道写入的 stdin 载荷（如 `cat > file`）、实时 stdout/stderr、精确退出码与原始 JSONL 事件全部纯本地保存在 `logs/`（权限 `0700` / `0600`），零遥测、无需后台常驻进程。
- **开箱即安全、极简接入**：仅包装你指定的那一把 Agent 公钥，字节级无损透传（二进制、Unicode、信号与退出码原样透传），故障开放（fail-open）永不阻断 SSH；接入前自带 12 项隔离 SSH 端到端测试套件与备份优先回滚机制。

### 实机界面演示

#### 1. 多线程总览看板（`1`）
如上方简体中文主图所示：同一把 SSH 密钥下同时监控 9 个 Agent 会话，实时展示正在流式输出的测试任务（`muse-main/workspace`）、琥珀色 `静默 22.2s 无输出` 卡死告警（`ops/deploy`）、红色失败计数（`coder/pr-42`）、1 小时活跃折线图，以及零配置自动分组（`untagged/git`）。

#### 2. 单 Agent 时间线 + 行内预览（`3`-`9`，`x`）
在任意卡片按 `Enter`（或直接按 `3`-`9`）进入该线程的纵向步骤时间线，自动标注命令类别（`[git]`、`[python]`、`[file-write]`、`[shell-script]`、`[network]`）与 `入`/`出`/`错` 流徽章；按 `x` 原地展开实时输出预览。

![单 Agent 时间线与行内实时输出预览](docs/assets/demo-timeline-zh.png)

#### 3. 全局实时流（`2`）
将所有 Agent 的命令汇总在同一张列对齐的实时流中，顶部**正在运行**横幅始终置顶高亮活跃任务与静默告警。

![全局实时流与正在运行横幅](docs/assets/demo-feed-zh.png)

#### 4. 完整详情检视器（`Enter`）
按 `Enter` 打开永不截断的完整命令、标准输入载荷（二进制自动转十六进制预览）、实时追尾的标准输出与标准错误、毫秒级耗时，以及原始 JSONL 日志事件。按 `y`/`Y` 一键复制，按 `E` 导出当前视图为 Markdown + JSONL。

![完整详情检视器：完整命令、标准输入、标准输出与标准错误](docs/assets/demo-detail-zh.png)

### 60 秒安全安装

**前置要求**：已安装 Go、OpenSSH（`sshd`）与 `python3`。

```sh
# 1. 克隆仓库并编译（绝不修改 ~/.ssh/authorized_keys）
git clone https://github.com/CMLKevin/pigeonmusewatch.git ~/pigeonmusewatch
cd ~/pigeonmusewatch
./scripts/install.sh

# 2. 运行隔离的 12 项端到端 SSH 测试套件（本地临时 sshd，不触碰真实密钥配置）
./scripts/test_battery.sh

# 3. 预览并仅对 AI Agent 专用公钥启用包装器
./scripts/install.sh --list-keys
./scripts/install.sh --enable-ssh --key-match "my-agent-key" --dry-run
./scripts/install.sh --enable-ssh --key-match "my-agent-key"

# 4. 启动实时 TUI（自动跟随系统中文环境，或用 --lang zh 指定）
pigeonmusewatch
```

> **想让 AI Agent 自己装好并自动打标？** 直接把 [AGENT_PROMPT.zh-CN.md](AGENT_PROMPT.zh-CN.md) 粘贴给 Muse 或你的编程 Agent 即可。
>
> **一键回滚**：运行 `~/pigeonmusewatch/scripts/uninstall.sh`，或直接恢复 `backups/` 中的自动备份。

### 多线协作打标（`AGENT_CTX`）

Agent 无需任何改动即可立即开始记录（自动归入 `untagged/<stream>`）。若希望多个并发任务在 TUI 中分流到各自的卡片与标签页，只需在命令前加上 `AGENT_CTX`：

```sh
# 行内形式（单条命令）
AGENT_CTX="agent=muse-main;session=workspace;label=运行单元测试" go test -v ./...

# export 形式（复合命令与子 Shell）
export AGENT_CTX="agent=coder;session=pr-42;label=构建发布包"; cd ~/app && python3 build.py
```

同样兼容任意大写的 `<名称>_CTX=` 前缀（包含合法 `agent=...` 即可）；标签格式异常时自动 fail-open，不影响命令执行。

### 原生双语 TUI

界面原生支持简体中文与英文（完整适配 CJK 字符显示宽度对齐与双语 `--help`）：

```sh
pigeonmusewatch --lang zh      # 简体中文
pigeonmusewatch --lang en      # English
```

**语言优先级**：`--lang` > `PMW_LANG` 环境变量 > `config.json` 中的 `lang` 字段 > 系统区域设置（`LC_ALL`/`LC_MESSAGES`/`LANG`，任意 `zh*` 均自动选择简体中文）> 英文回退。支持值：`en`、`zh`、`zh-CN`（大小写不敏感）。

<details>
<summary><strong>常用参数、快捷键与配置文件说明</strong></summary>

#### 命令行参数
- `--log-dir`：存放 `commands.jsonl` 与 `payloads/` 的目录（默认读取 `config.json`，否则为 `<安装目录>/logs`）
- `--stale-after`：运行中命令连续无输出达到此时长后触发静默告警（默认 `15s`）
- `--lang`：指定界面语言（`en`、`zh` 或 `zh-CN`）
- `--version`：打印版本号并退出

#### 快捷键速查
| 按键 / 操作 | 功能 |
| :--- | :--- |
| `1` / `2` / `3`-`9` | 切换到总览、全局流或指定 Agent 时间线 |
| `Tab` / `Shift+Tab` | 循环切换面板（详情页内循环切换子标签页） |
| `j` / `k` 或 `↑` / `↓` | 上下移动选中项 / 滚动视图 |
| `Enter` | 从总览进入单 Agent 时间线，或打开完整详情检视器 |
| `x` / `→` | 在时间线或全局流中展开/折叠行内预览 |
| `/` 或 `f` | 搜索过滤（支持 `agent:`、`session:`、`stream:`、`class:`、`status:`、`/正则/` 或同时搜索命令与输出） |
| `s` / `c` | 快速轮换状态过滤 / 命令类别过滤 |
| `n` / `N` | 跳到下一条 / 上一条失败命令（或有失败记录的 Agent） |
| `p` / `F` | 暂停实时追尾 / 开关自动跟随模式 |
| `o` / `d` / `t` | 切换排序方式 / 显示密度（舒适或紧凑）/ 时间格式（相对或绝对） |
| `y` / `Y` / `E` | 复制命令 / 复制输出 / 导出为 Markdown + JSONL 至 `logs/exports/` |
| `Esc` / `?` / `q` | 返回或清除过滤 / 快捷键帮助 / 退出 |

#### 配置文件（`config.json`）
开箱即用无需配置；如需自定义，可复制 `config.example.json` 为 `config.json`：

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

环境变量覆盖：`PIGEONMUSEWATCH_HOME`、`PIGEONMUSEWATCH_CONFIG`、`PIGEONMUSEWATCH_LOG_DIR`、`PMW_LANG`。

</details>

**更多文档**：[安装与排错指南](docs/SETUP.zh-CN.md) · [日志结构与打标规范](docs/LOG_SCHEMA.zh-CN.md) · [AI Agent 安装提示词](AGENT_PROMPT.zh-CN.md) · [MIT 协议](LICENSE)

Community / 社区： [LINUX DO](https://linux.do)
