<p align="right">
  <a href="LOG_SCHEMA.md">English</a> | <strong>简体中文</strong> | <a href="../README.zh-CN.md">README</a>
</p>

# 日志结构与打标规范

`pigeonmusewatch` 的全部数据都仅保存在本机 `log_dir` 下（默认 `<安装目录>/logs/`，权限 `0700`）：

- `commands.jsonl`：仅追加写入的换行分隔 JSON 事件日志（权限 `0600`）。
- `payloads/<id>.stdin`、`payloads/<id>.stdout`、`payloads/<id>.stderr`：按需懒创建的单命令流捕获文件，仅在内容非空且开启捕获时生成（权限 `0600`）。
- `exports/`：在 TUI 中按 `E` 键导出的 Markdown 与 JSONL 报告。

## 事件生命周期

每一条单次 SSH 命令都会写入两条共享同一个 `id` 的记录：

1. 命令执行前写入 `start` 事件（用于实时显示 "Running Now" 以及卡死/无输出超时检测）。
2. 命令结束后立即写入 `end` 事件，包含退出码、毫秒耗时、字节统计与载荷路径。

交互式登录会话（`SSH_ORIGINAL_COMMAND` 未设置或为空）会先写入一条带 `interactive: true` 与 `pid` 的 `start` 事件，随后通过 `execve` 直接切换为用户的登录 Shell。TUI 在检测到对应 PID 退出后会自动将其标记为 `closed`。

## JSONL 事件字段

| 字段 | 类型 | 出现时机 | 说明 |
| :--- | :--- | :--- | :--- |
| `ts` | string | start, end | 带本地时区偏移的 RFC3339Nano 时间戳 |
| `event` | string | start, end | `"start"` 或 `"end"` |
| `id` | string | start, end | 可排序唯一 ID（`YYYYMMDDTHHMMSS-<8位十六进制>`） |
| `command` | string | start | 原始 `$SSH_ORIGINAL_COMMAND` 字符串（交互会话为 `""`） |
| `interactive` | bool | start（为 true 时） | `$SSH_ORIGINAL_COMMAND` 未设置或为空时为 `true` |
| `pid` | int | start | 包装器 PID（交互式 `execve` 后即登录 Shell PID） |
| `tty` | bool | start, end | stdin 是否为终端 TTY（`isatty(0)`） |
| `remote_ip` | string | start, end | 从 `$SSH_CONNECTION` 或 `$SSH_CLIENT` 提取的远端 IP |
| `agent` | string | start, end | 解析出的上下文标签 `agent` 名称，未打标为 `"untagged"` |
| `session` | string | start, end | 解析出的 `session` 会话 ID（为空时省略） |
| `label` | string | start, end | 解析出的简短可读 `label`（为空时省略） |
| `stream` | string | start, end | 未打标命令的兜底工作流分组 |
| `stdin_bytes` | int64 | end | stdin 透传总字节数（即使关闭捕获或触发截断也始终记录） |
| `stdin_file` | string | end（有捕获时） | 相对 `log_dir` 的路径（如 `payloads/<id>.stdin`） |
| `stdin_truncated` | bool | end（为 true 时） | stdin 超过 `max_stdin_bytes` 时为 `true` |
| `stdout_bytes` | int64 | end | stdout 观测到的总字节数 |
| `stdout_file` | string | end（有捕获时） | 相对 `log_dir` 的路径（如 `payloads/<id>.stdout`） |
| `stdout_truncated` | bool | end（为 true 时） | stdout 超过 `max_stdout_bytes` 时为 `true` |
| `stderr_bytes` | int64 | end | stderr 观测到的总字节数 |
| `stderr_file` | string | end（有捕获时） | 相对 `log_dir` 的路径（如 `payloads/<id>.stderr`） |
| `stderr_truncated` | bool | end（为 true 时） | stderr 超过 `max_stderr_bytes` 时为 `true` |
| `exit_code` | int | end | 命令精确退出码（被信号终止时为 `128 + signal`） |
| `duration_ms` | int64 | end | 墙钟执行耗时（毫秒） |

### 示例事件对

```json
{"ts":"2026-12-17T10:15:02.180452+00:00","event":"start","id":"20261217T101502-70f6af2d","command":"AGENT_CTX=\"agent=coder;session=pr-42;label=check git status\" git status -sb","pid":42105,"tty":false,"remote_ip":"192.0.2.10","agent":"coder","session":"pr-42","label":"check git status"}
{"ts":"2026-12-17T10:15:02.285676+00:00","event":"end","id":"20261217T101502-70f6af2d","tty":false,"remote_ip":"192.0.2.10","agent":"coder","session":"pr-42","label":"check git status","stdin_bytes":0,"stdout_bytes":128,"stdout_file":"payloads/20261217T101502-70f6af2d.stdout","stderr_bytes":0,"exit_code":0,"duration_ms":105}
```

当捕获流超过上限时，本地捕获文件末尾会追加清晰标记：

```text
--- [pigeonmusewatch: truncated at <cap> bytes; total stream was <total> bytes] ---
```

## 上下文打标规范（`AGENT_CTX`）

支持两种命令前缀形式：

1. **行内环境变量**（单条命令）：
   ```sh
   AGENT_CTX="agent=coder;session=pr-42;label=check git status" git status -sb
   ```
2. **`export` 形式**（包含 `&&`、`;`、管道或子 Shell 的复合命令）：
   ```sh
   export AGENT_CTX="agent=worker-1;session=run-7;label=build and test"; cd ~/project && go test ./...
   ```

规则说明：

- 采用分号分隔的 `key=value`：`agent`（必填）、`session`（可选）、`label`（可选）。
- 值可用双引号、单引号包裹，或无空格时直接书写。
- 任意大写的 `<名称>_CTX=` 前缀（例如 `MUSE_CTX=`）只要载荷包含合法的 `agent=...`，都会被同样识别；不含 `agent=` 的无关 `*_CTX=` 变量会自动 fail-open 归为 `untagged`。
- 包装器会原封不动执行 `$SSH_ORIGINAL_COMMAND`，标签前缀仅在 TUI 展示和命令分类时剥离。

## 兜底工作流与命令分类

未打标命令按自上而下顺序匹配兜底工作流（定义在 `internal/ctxtag/ctxtag.go`）：

| 命令匹配模式 | 推导出的 `stream` |
| :--- | :--- |
| `pigeonmusewatch` | `pigeonmusewatch` |
| `tmux` | `tmux` |
| `git` 或 `gh` | `git` |
| `docker` 或 `docker-compose` | `docker` |
| 其他命令 | `general` |

命令还会自动归入 11 种徽章类别（定义在 `internal/classifier/classifier.go`）：
`file-write`、`file-read`、`python`、`shell-script`、`git`、`network`、`process-control`、`package`、`gui`、`tmux`、`other`。
