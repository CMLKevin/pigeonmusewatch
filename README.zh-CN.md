<p align="right">
  <a href="README.md">English</a> | <strong>简体中文</strong>
</p>

# pigeonmusewatch

[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Linux-lightgrey)](#快速安装)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**一个 OpenSSH forced-command 包装器与实时终端监控界面（TUI），用来实时查看你的 AI Agent 在本机执行的每一条 SSH 命令。**

当你把 Mac 或 Linux 工作站的 SSH 权限交给远程 AI Agent（例如 Muse、云端编程 Agent 或运行在虚拟机里的多 Agent 编排器）时，命令往往在后台静默执行。`pigeonmusewatch` 透明地驻留在 SSH 入口处，将每一条命令和输入输出流保存在本地，并提供一个清爽的实时 TUI，让你随时看到此刻正在跑什么、哪一步失败了，以及发出了什么内容、返回了什么结果。

---

## 适合谁用

- 你在另一台主机或虚拟机上运行 AI Agent，并通过 SSH 连接到自己的 Mac 或 Linux 机器。
- 多个子 Agent 或会话共用同一把 SSH 密钥，你想一眼区分它们各自的进度。
- 你希望获得完整的本地审计记录（包括通过 stdin 管道写入的文件内容和实时 stdout/stderr），同时不拖慢也不破坏 Agent 的正常工作流。

## 核心特性

- **SSH 边界零侵入监控**：通过 OpenSSH `~/.ssh/authorized_keys` 中针对单把密钥的 `command="..."` 选项介入，远程 Agent 无需任何改动即可开始记录。
- **清爽总览 + 完整真相 TUI**：
  - **总览视图（`1`）**：按 `agent/session`（未打标流量按工作流）分组的实时 Agent 卡片，展示近 1 小时活跃度迷你折线图、失败计数与可读摘要。
  - **全局实时流（`2`）**：汇总所有命令，顶部常驻 **Running Now** 运行中横幅，并在命令长时间无输出时触发卡死/静默告警（默认阈值 `15s`）。
  - **单 Agent 时间线（`3`-`9`）**：单个 Agent 会话的纵向步骤时间线，支持按 `x` 原地展开预览。
  - **完整详情检视器（`Enter`）**：展示永不截断的完整命令、实时追尾的 stdout/stderr、stdin 载荷（二进制内容自动转十六进制预览）、毫秒级耗时，以及原始 JSONL 开始/结束事件。
- **协作式身份标记（`AGENT_CTX`）**：Agent 可在命令前加上 `AGENT_CTX="agent=...;session=...;label=..."`，让并发执行的多个工作线程自动分流到各自的卡片和标签页。
- **自动命令分类**：自动将命令归入 11 种带颜色徽章的类别（`file-write`、`file-read`、`python`、`shell-script`、`git`、`network`、`process-control`、`package`、`gui`、`tmux`、`other`）。
- **高阶过滤搜索与导出**：支持按 `agent:`、`session:`、`stream:`、`class:`、`status:`、正则（`/pattern/`）或自由关键词同时搜索命令与已捕获输出；支持一键复制（`y`/`Y`）以及将当前视图导出为 Markdown + JSONL（`E`）。
- **默认安全**：内置隔离运行的 12 项端到端 SSH 测试套件、备份优先的安装脚本，以及一行回滚命令。

## 工作原理

```text
  远程 AI Agent（虚拟机 / 云端）
       │
       │  ssh you@your-machine 'AGENT_CTX="agent=coder;session=s1;label=run tests" go test ./...'
       ▼
  OpenSSH 服务端 (sshd)
       │  匹配 ~/.ssh/authorized_keys 中对应的 Agent 公钥行：
       │  command="/Users/you/pigeonmusewatch/bin/pigeonmusewatch-wrap" ssh-ed25519 ...
       ▼
  pigeonmusewatch-wrap（Go 二进制）
       ├──► 调用真实登录 Shell，字节级透传 stdin / stdout / stderr 与精确退出码
       └──► 以 fail-open 方式向本地 logs/ (0700) 追加 JSONL 事件和带上限的流捕获文件
                                                                             │
                                                                             ▼
                                                                pigeonmusewatch（实时 TUI）
```

对于交互式登录（不带远程命令的 `ssh you@your-machine`），包装器会记录一条 `interactive: true` 的开始事件，随后直接通过 `execve` 交接给你的登录 Shell。

## 安全模型

`pigeonmusewatch` 围绕一条底线设计：**日志记录绝不能阻断你的 SSH 连接，也绝不能篡改 Agent 的任何输入输出。**

- **字节级无损透传**：stdin、stdout、stderr、二进制数据、Unicode、信号（`SIGINT`、`SIGTERM`、`SIGHUP`、`SIGQUIT`、`SIGWINCH`）和精确退出码（被信号终止时为 `128 + signal`）均原样透传。
- **故障开放（Fail-Open）**：即使 `config.json` 格式错误、磁盘写满或 `logs/` 无写权限，包装器也会静默跳过日志并正常执行命令。
- **纯本地存储**：零遥测、零外发网络请求、无需常驻后台进程。所有日志仅保存在本机 `logs/`（权限 `0700`），`commands.jsonl` 与 `payloads/*` 权限均为 `0600`。
- **有上限的流捕获**：默认对单条命令的捕获上限为 stdin **2 MB**、stdout **1 MB**、stderr **1 MB**。超过上限时，实际 SSH 数据流依然 100% 完整透传，本地捕获文件末尾会写入清晰的截断标记。
- **仅作用于指定密钥**：只会包装你在 `~/.ssh/authorized_keys` 中明确选中的那一行 Agent 公钥，你个人使用的 SSH 密钥完全不受影响。

## TUI 界面预览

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

## 快速安装

**前置要求**：已安装 Go（`PATH` 中有 `go`）、OpenSSH（`sshd`）以及 `python3`（供安装与测试脚本使用）。

```sh
# 1. 克隆仓库到 ~/pigeonmusewatch（或任意你喜欢的目录）
git clone https://github.com/CMLKevin/pigeonmusewatch.git ~/pigeonmusewatch
cd ~/pigeonmusewatch

# 2. 编译二进制并软链到 ~/.local/bin/pigeonmusewatch
#    （不会修改 ~/.ssh/authorized_keys）
./scripts/install.sh

# 3. 运行隔离的 12 项端到端 SSH 测试套件
#    （在 localhost 启动临时 sshd，绝不触碰 ~/.ssh/authorized_keys）
./scripts/test_battery.sh

# 4. 列出 authorized_keys 中的公钥，找到你的 AI Agent 密钥备注
./scripts/install.sh --list-keys

# 5. 先预览，再仅对这一把 Agent 密钥启用 SSH 包装器
./scripts/install.sh --enable-ssh --key-match "my-agent-key" --dry-run
./scripts/install.sh --enable-ssh --key-match "my-agent-key"
```

> **提示**：修改 `~/.ssh/authorized_keys` 时请保留第二个终端会话，并建议为 AI Agent 使用单独的 SSH 密钥，与个人日常密钥隔离。完整步骤请看 [安装与排错指南](docs/SETUP.zh-CN.md)。

想让你的 AI Agent 自己完成安装并立刻开始给命令打标？直接把 [AGENT_PROMPT.zh-CN.md](AGENT_PROMPT.zh-CN.md) 粘贴给你的 Agent 即可。

## 基本用法

### 启动 TUI

```sh
pigeonmusewatch
```

常用命令行参数：

```sh
pigeonmusewatch --log-dir ~/pigeonmusewatch/logs --stale-after 15s
pigeonmusewatch --lang zh
pigeonmusewatch --version
```

- `--log-dir`：存放 `commands.jsonl` 和 `payloads/` 的目录（默认读取 `config.json`，否则为 `<安装目录>/logs`）。
- `--stale-after`：运行中命令连续无输出达到此时长后显示静默告警徽章（默认 `15s`）。
- `--lang`：界面语言（支持 `en`、`zh`、`zh-CN`，大小写不敏感）。优先级顺序：`--lang` > `PMW_LANG` 环境变量 > `config.json` 中的 `lang` 字段 > 系统区域设置（`LC_ALL`/`LC_MESSAGES`/`LANG`，任意 `zh*` 均自动选择简体中文）> 英文回退。非法值会自动顺延回退，不会报错崩溃。

### 协作式命令打标（`AGENT_CTX`）

当多个 Agent 或子任务共用一把 SSH 密钥时，在命令前加上 `AGENT_CTX`，即可在 TUI 中自动拆分为独立的卡片与时间线：

```sh
# 行内环境变量形式（单条命令）
AGENT_CTX="agent=coder;session=pr-42;label=check git status" git status -sb

# export 形式（复合命令与子 Shell）
export AGENT_CTX="agent=worker-1;session=run-7;label=build and test"; cd ~/project && go test ./...
```

- 值格式：分号分隔的 `key=value` 键值对，包含 `agent`（必填）、`session`（可选）、`label`（可选简短中文或英文说明）。
- 支持双引号、单引号或无空格的裸值。
- 同样兼容任意大写的 `<名称>_CTX=` 前缀（只要载荷包含合法的 `agent=...`），方便自定义 Agent 名称或兼容旧配置。
- 未打标或格式错误的标签会自动 fail-open：命令照常执行，并归入 `untagged/<stream>`。

### 快捷键与鼠标操作

| 按键 / 操作 | 功能 |
| :--- | :--- |
| `1` / `2` / `3`-`9` | 切换到总览（Overview）、全局流（All）或指定 Agent 面板 |
| `Tab` / `Shift+Tab` | 循环切换面板（在详情页中循环切换子标签页） |
| `j` / `k` 或 `↑` / `↓` | 上下移动选中项 / 滚动详情页内容 |
| `g` / `G` | 跳到顶部 / 底部 |
| `Enter` | 从总览进入单 Agent 时间线，或打开完整详情检视器 |
| `x` / `→` | 在时间线或全局流中展开/折叠行内预览 |
| `Esc` / `Backspace` | 关闭详情页、清除过滤条件，或返回总览 |
| `/` 或 `f` | 打开搜索过滤栏（支持 `agent:`、`session:`、`stream:`、`class:`、`status:`、`/正则/` 或关键词） |
| `s` / `c` | 快速轮换状态过滤 / 命令类别过滤 |
| `n` / `N` | 跳到下一条 / 上一条失败命令（或有失败记录的 Agent） |
| `p` | 暂停 / 恢复实时日志与输出追尾 |
| `F` | 开关自动跟随（Follow）模式 |
| `o` / `d` / `t` | 切换排序方式 / 显示密度（舒适或紧凑）/ 时间格式（相对或绝对） |
| `y` / `Y` | 复制选中命令 / 已捕获输出到系统剪贴板 |
| `E` | 将当前视图导出为 Markdown + JSONL，保存在 `logs/exports/` |
| `?` / `q` | 显示快捷键帮助浮层 / 退出 |
| 鼠标 | 滚轮滚动；点击顶部标签页切换；双击卡片或命令打开 |

## 配置文件

`pigeonmusewatch` 开箱即用，无需配置。如需调整捕获开关或大小上限，可复制 `config.example.json` 为 `config.json`：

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

环境变量覆盖：`PIGEONMUSEWATCH_HOME`、`PIGEONMUSEWATCH_CONFIG`、`PIGEONMUSEWATCH_LOG_DIR`、`PMW_LANG`（支持 `en`、`zh`、`zh-CN`）。

## 卸载与回滚

干净移除 SSH 钩子与 `~/.local/bin/pigeonmusewatch` 软链（默认保留 `logs/` 和 `backups/`，传入 `--purge-logs` 才会删除日志）：

```sh
~/pigeonmusewatch/scripts/uninstall.sh
```

**紧急一行回滚**（无需运行任何脚本）：

```sh
sed -i.rollback 's|^command="[^"]*pigeonmusewatch-wrap" ||' ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys
```

或直接恢复 `backups/` 中的带时间戳备份：

```sh
cp -p ~/pigeonmusewatch/backups/authorized_keys.pre-install.*.bak ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys
```

## 更多文档

- [安装与排错指南](docs/SETUP.zh-CN.md) ([English](docs/SETUP.md))
- [日志结构与打标规范](docs/LOG_SCHEMA.zh-CN.md) ([English](docs/LOG_SCHEMA.md))
- [可直接粘贴给 AI Agent 的安装提示词](AGENT_PROMPT.zh-CN.md) ([English](AGENT_PROMPT.md))

## 开源协议

[MIT](LICENSE)
