<p align="right">
  <a href="SETUP.md">English</a> | <strong>简体中文</strong> | <a href="../README.zh-CN.md">README</a>
</p>

# 安装与排错指南

本指南带你完成 `pigeonmusewatch` 的编译、离线隔离验证，以及安全接入 `~/.ssh/authorized_keys` 的完整流程，确保不会影响你现有的 SSH 登录。

## 1. 前置要求

- **操作系统**：macOS 或 Linux。
- **Go**：已安装 Go 工具链（终端可直接运行 `go version`）。
- **OpenSSH**：目标机器已开启 `sshd`（macOS 路径：**系统设置 > 通用 > 共享 > 远程登录**）。
- **Python 3**：`scripts/install.sh`、`scripts/uninstall.sh` 与 `scripts/test_battery.sh` 使用 Python 3 做原子文件写入与测试断言。
- **强烈建议**：为你的 AI Agent 分配一把独立的 SSH 密钥对（例如备注为 `my-agent-key`），不要与你个人日常登录的 SSH 密钥混用。这样 `pigeonmusewatch` 只会包装 Agent 流量，你的个人登录完全不受影响。

## 2. 克隆与编译

```sh
git clone https://github.com/CMLKevin/pigeonmusewatch.git ~/pigeonmusewatch
cd ~/pigeonmusewatch
./scripts/install.sh
```

不带 `--enable-ssh` 运行 `./scripts/install.sh` 时只会做四件事：

1. 编译 `bin/pigeonmusewatch-wrap` 和 `bin/pigeonmusewatch`。
2. 创建 `logs/` 与 `logs/payloads/`（权限 `0700`，仅当前用户可读）。
3. 将 `~/.local/bin/pigeonmusewatch` 软链到 `bin/pigeonmusewatch`。
4. **绝不修改 `~/.ssh/authorized_keys`。**

如果 `~/.local/bin` 尚未加入 `PATH`，请在 `~/.zshrc` 或 `~/.bashrc` 中加入：

```sh
export PATH="$HOME/.local/bin:$PATH"
```

## 3. 运行隔离端到端测试套件

在修改 `~/.ssh/authorized_keys` 之前，先运行 12 项端到端测试：

```sh
./scripts/test_battery.sh
```

默认情况下，`test_battery.sh` 会在 `mktemp -d` 临时目录中启动一个非特权私有 `sshd`（监听 `127.0.0.1` 的随机空闲端口），使用临时主机密钥、临时客户端密钥和临时日志目录。它**绝不会触碰你的 `~/.ssh/authorized_keys`**，退出时自动清理全部临时文件。

测试覆盖的 12 项场景：

1. 普通单条命令 + JSONL `start`/`end` 事件记录
2. 复杂 Shell 引号与 Unicode 字符透传
3. 通过 stdin 写入文件（`cat > file`），校验远端文件与本地捕获载荷字节级完全一致
4. 非零退出码（`42`）与 stderr 精确透传和捕获
5. 长耗时命令在结束前即可实时看到运行状态与增量 stdout
6. 交互式 PTY 登录 Shell 无缝交接
7. 大输出（`1.5 MB`）无损透传 + `1 MB` 本地捕获上限与截断标记
8. 行内 `AGENT_CTX` 打标
9. `export` 形式复合命令 `AGENT_CTX` 打标
10. 非法标签的 fail-open 行为（照常执行，记为 `untagged`）
11. 自定义大写 `*_CTX` 前缀兼容性
12. 日志目录不可写时的 fail-open 行为（绝不阻断或污染命令输出）

全部 12 项都应显示 `[PASS]`。

*（可选：如果你希望直接针对系统 22 端口的 `sshd` 测试，可运行 `./scripts/test_battery.sh --live-sshd`。脚本会先备份 `~/.ssh/authorized_keys`，追加临时测试密钥，并在退出时仅删除该临时行。）*

## 4. 安全接入 `authorized_keys`

修改 `authorized_keys` 时，建议保持第二个本地终端（或已连通的 SSH 会话）打开。

先列出 `~/.ssh/authorized_keys` 中的活跃公钥行：

```sh
./scripts/install.sh --list-keys
```

挑选一个**仅匹配** AI Agent 公钥行的唯一子串（通常是该密钥的备注，例如 `my-agent-key`），先用 `--dry-run` 预览：

```sh
./scripts/install.sh --enable-ssh --key-match "my-agent-key" --dry-run
```

确认匹配行数无误（通常为 `1`）后正式应用：

```sh
./scripts/install.sh --enable-ssh --key-match "my-agent-key"
```

脚本会执行以下保护动作：

- 自动保存权限 `0600` 的时间戳备份至 `backups/authorized_keys.pre-install.<timestamp>.bak`。
- 仅在匹配行前添加 `command="/Users/you/pigeonmusewatch/bin/pigeonmusewatch-wrap"`。
- 若匹配行已存在其他 `command=...` 选项，脚本会拒绝覆盖并给出警告。
- 支持幂等重复运行：已包装的行不会被重复添加前缀。

## 5. 冒烟验证并启动 TUI

在一个终端中打开 TUI：

```sh
pigeonmusewatch
```

从你的远程 Agent（或使用该 Agent 的私钥）执行一条验证命令：

```sh
ssh you@your-machine 'AGENT_CTX="agent=coder;session=setup;label=verify logging" echo hello'
```

此时总览视图会实时出现 `coder/setup` 卡片，按 `Enter` 可看到 `verify logging` 与捕获到的 `hello` 输出。

## 6. 可选配置

默认日志存放在 `<安装目录>/logs/`（例如 `~/pigeonmusewatch/logs/`），默认捕获上限为 stdin 2 MB、stdout/stderr 各 1 MB。

如需自定义，可复制 `config.example.json` 为 `config.json`：

```sh
cp config.example.json config.json
```

`config.json` 支持的字段：

| 字段 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `log_dir` | `<安装目录>/logs` | 存放 `commands.jsonl`、`payloads/`、`exports/` 的目录（支持 `~`） |
| `lang` | `""`（自动检测） | TUI 界面语言：`en`、`zh` 或 `zh-CN`（大小写不敏感；留空则按系统区域设置自动检测） |
| `capture_stdin` | `true` | 是否将非空 stdin 保存到 `payloads/<id>.stdin` |
| `capture_output` | `true` | 是否将非空 stdout/stderr 保存到 `payloads/<id>.{stdout,stderr}` |
| `max_stdin_bytes` | `2097152`（2 MB） | 单条命令 stdin 本地捕获上限（实际透传永不截断） |
| `max_stdout_bytes` | `1048576`（1 MB） | 单条命令 stdout 本地捕获上限 |
| `max_stderr_bytes` | `1048576`（1 MB） | 单条命令 stderr 本地捕获上限 |

环境变量（优先级高于 `config.json`）：

- `PIGEONMUSEWATCH_HOME`：覆盖默认基础目录
- `PIGEONMUSEWATCH_CONFIG`：指定配置文件路径
- `PIGEONMUSEWATCH_LOG_DIR`：直接覆盖日志目录
- `PMW_LANG`：指定 TUI 界面语言（`en`、`zh`、`zh-CN`）；完整优先级为 `--lang` > `PMW_LANG` > `config.json` 的 `lang` > `LC_ALL`/`LC_MESSAGES`/`LANG`（任意 `zh*` 选择简体中文）> 英文回退

## 7. 常见排错

### 提示 `pigeonmusewatch: command not found`
确认 `~/.local/bin` 已加入 `PATH`，或直接运行 `~/pigeonmusewatch/bin/pigeonmusewatch`。

### TUI 一直停在“等待 SSH 命令...” / "Waiting for SSH commands..."
1. 确认 Agent 连接确实使用了已包装的那把密钥（运行 `./scripts/install.sh --list-keys` 检查该行是否包含 `[options: command="...pigeonmusewatch-wrap"]`）。
2. 确认 TUI 监听的目录与包装器写入的日志目录一致（检查 `config.json` 或传入 `--log-dir`）。
3. 确认包装器具备可执行权限（`ls -l ~/pigeonmusewatch/bin/pigeonmusewatch-wrap`）。

### `test_battery.sh` 无法启动隔离 `sshd`
在部分 Linux 发行版上需要已安装 `openssh-server`（或存在 `/run/sshd`）。如果系统自带的 22 端口 `sshd` 已在运行，也可以改用 `./scripts/test_battery.sh --live-sshd`。

### Linux 上按 `y` / `Y` 复制剪贴板报错
macOS 自带 `pbcopy` 开箱即用；Linux 请安装 `wl-copy`（Wayland）或 `xclip` / `xsel`（X11）。

### 需要立刻撤销全部改动？
运行 `./scripts/uninstall.sh`，或直接恢复 `backups/authorized_keys.pre-install.*.bak`。
