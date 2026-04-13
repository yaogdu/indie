# indie 启动到验收操作手册

适用版本：`indie 0.4.0-p0`（执行 `indie version` 可确认）。

## 步骤 0：准备环境

- Go `1.23.x`
- 项目目录：`/Users/tobyd/Documents/agents/indie`
- 默认配置：`./indie.yaml`
- 默认 Dashboard：`http://127.0.0.1:17800/`

先检查端口冲突：

```bash
lsof -nP -iTCP:17800 -sTCP:LISTEN
```

如果有旧进程占用，先停止：

```bash
kill <PID>
# 必要时
kill -9 <PID>
```

## 步骤 1：构建并启动

```bash
mkdir -p ./bin
go build -o ./bin/indie ./cmd/indie
go build -o ./bin/demo-mcp ./cmd/demo-mcp
./bin/indie exec --config ./indie.yaml -- ./bin/demo-mcp
```

接入你的 MCP Server 时，把最后一行替换为：

```bash
./bin/indie exec --config ./indie.yaml -- <your-mcp-server> [args...]
```

如需单实例同时支持 OpenAI-compatible 与 Claude Code stdio 载荷，可显式启用混合协议：

```bash
./bin/indie exec --config ./indie.yaml --protocol auto -- <your-mcp-server> [args...]
```

## 步骤 2：登录 Dashboard

当 `console.auto_generate_token=true` 时，读取 token：

```bash
cat ./.indie_dashboard_token
```

浏览器访问：

```text
http://127.0.0.1:17800/
```

在登录页输入 token 进入控制台。

可选：点击顶部 `Restart Service` 按钮可在 Dashboard 内触发服务重启，无需回终端手动重启。

## 步骤 3：完成一次基础使用验证

左侧菜单确认可见：

- `Overview`
- `Operations`
- `Pending Approvals`
- `Audit Timeline`
- `Semantic Alerts`
- `Approval History`
- `Settings`

执行基础 API 检查（token 换成你的值）：

```bash
curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/livez
curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/readyz
curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/api/overview
curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/api/system
```

在 `Settings` 改一个热更新项后点 `Save Settings`，返回中应看到：

- `applied_runtime_fields`（热生效字段）
- `restart_required_fields`（需要重启字段）

## 步骤 3.1：验证三通道（L-IPC / L-HTTP / C-HTTPS）可开关与可视

在 Dashboard `Operations` 页确认存在 `Gateway Channels` 卡片，并可看到：

- `L-IPC enabled / qps / deny_rate / processed_24h`
- `L-HTTP enabled / qps / deny_rate / processed_24h`
- `C-HTTPS enabled / qps / deny_rate / processed_24h`
- `MITM enabled`

在该卡片点按钮测试开关：

- `Enable/Disable L-IPC`
- `Enable/Disable L-HTTP`
- `Enable/Disable C-HTTPS`
- `Enable/Disable MITM`

期望结果：

- 页面提示 `Restart required to take effect`
- `Settings` 返回里对应字段进入 `restart_required_fields`
- 左侧 Runtime Snapshot 的 `L-IPC/L-HTTP/C-HTTPS/MITM` 状态同步更新

用 API 二次确认通道可视数据（需要先产生实际流量，空流量时值可为 0）：

```bash
curl -s -H "Authorization: Bearer <ACCESS_TOKEN>" \
  http://127.0.0.1:17800/api/overview | jq '.metrics.channels'
```

期望返回包含键：

- `"L-IPC"`
- `"L-HTTP"`
- `"C-HTTPS"`

在 Dashboard `Operations` 页确认存在 `Cost Sessions` 卡片，并可看到：

- `session_id`
- `protocol`（`openai_compatible` / `claude_code` / `other`）
- `input/output tokens`
- `total_usd`

## 步骤 4：执行验收

先跑全量验收：

```bash
make check-full
```

再跑真实链路走查：

```bash
make walkthrough-p0
```

`walkthrough-p0` 通过标准：

- 输出包含 `[7/7] PASS`
- 输出包含 `api/audits/verify: {"ok":true,...}`
- 输出包含 Dashboard 地址

补充：可再执行一次 Dashboard 层面验收

- 在 `Audit Timeline` 表确认 `channel` 列存在。
- 触发不同通道请求后，`channel` 字段可区分 `L-IPC`、`L-HTTP`、`C-HTTPS`。

## 步骤 5：手工拦截验证

```bash
REQ='{"jsonrpc":"2.0","id":"u1","method":"tools/call","params":{"session_id":"s1","name":"shell_exec","arguments":{"cmd":"rm -rf /tmp/test"}}}'
printf 'Content-Length: %d\r\n\r\n%s' "${#REQ}" "$REQ" \
| ./bin/indie exec --config ./indie.yaml -- cat | strings
```

通过标准：

- 响应里出现 `indie blocked tool call`
- 审计中可看到该请求 `decision=DENY`

## 步骤 6：分层测试（按需）

基础测试：

```bash
make test
make integration-test
make smoke-all
make fault-inject
```

本地 SLM 验证（可选）：

```bash
make smoke-slm
```

如果本地没有 OpenAI-compatible endpoint，输出 `SKIP` 是预期。

Enterprise 重点回归：

```bash
go test ./internal/enterprise ./internal/runner ./internal/config ./internal/policy ./internal/dashboard ./internal/audit
```

单项故障注入：

```bash
bash ./scripts/fault_clock_skew.sh
bash ./scripts/fault_outbox_overflow.sh
bash ./scripts/fault_token_refresh_failure.sh
bash ./scripts/fault_control_disconnect.sh
```

## 常见问题

`listen tcp 127.0.0.1:17800: bind: address already in use`

- 原因：已有进程占用 Dashboard 端口
- 处理：`lsof` 找 PID 后 `kill`

`mktemp ... File exists`（macOS）

- 原因：旧脚本模板不兼容 BSD `mktemp`
- 状态：已修复，当前脚本使用 `mktemp -d`
- 处理：拉取最新代码后重跑 `make walkthrough-p0`

---

补充文档：

- `USAGE.md`
- `docs/OPERATIONS.md`
- `docs/FEATURES_IMPLEMENTED.md`
