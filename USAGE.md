# indie 本地使用与验收说明

## 1. 环境要求

- Go `1.23.x`
- 生产化部署参考：`docs/OPERATIONS.md`

## 2. 一键验收（推荐）

```bash
make check-full
```

预期通过项：

- 单元测试与集成测试
- `fault_missing_policy`
- `fault_malformed_pricing`
- `smoke_m2`
- `smoke_m3`
- `smoke_claude`

也可以跑一键“真机走查”：

```bash
make walkthrough-p0
```

## 3. 可选：本地 SLM 验收

```bash
make smoke-slm
```

说明：

- 未启动本地 OpenAI-compatible SLM endpoint 时，会输出 `SKIP`（预期行为，不算失败）。
- 如需指定模型服务：

```bash
SLM_ENDPOINT=http://127.0.0.1:11434/v1/chat/completions \
SLM_MODEL=qwen2.5:3b-instruct \
SLM_API_KEY= \
make smoke-slm
```

## 4. 本地启动 sidecar

```bash
go run ./cmd/indie exec --config ./indie.yaml -- cat
```

启动后若 `console.auto_generate_token=true`：

- 日志仅输出 token 指纹（不再明文输出 token）
- 实际 token 会写入配置同目录下的 `.indie_dashboard_token`（权限 `0600`）

## 5. 打开 Dashboard

先读取 token（如启用了自动生成）：

```bash
cat ./.indie_dashboard_token
```

- 浏览器首次访问（用于写入鉴权 Cookie）：

```text
http://127.0.0.1:17800/?token=<ACCESS_TOKEN>
```

- 之后可直接访问：

```text
http://127.0.0.1:17800/
```

- API 示例（推荐 Header 鉴权）：

```bash
curl -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/overview"
```

可扩展 UI schema：

```bash
curl -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/ui/schema"
```

说明：

- `Pending Approvals` 只显示“当前待审批”请求（已处理/超时会消失）
- 在 dashboard 里审批入口就是 `Pending Approvals` 表格 `Action` 列的 `ALLOW/DENY`
- `Approval History` 支持状态筛选（`APPROVED/DENIED/EXPIRED`）与时间窗口筛选（`1h/24h/7d/all`）
- 可导出审批历史（NDJSON）：`GET /api/approvals/history/export`
- `Processed (24h)` 表示最近 24 小时累计处理量
- 审批超时可配置：`approval.timeout_seconds`（当前默认示例为 `300` 秒，`0` 表示不超时，直到手工审批）
- 审批状态会持久化到本地 SQLite；重启后 `Pending Approvals` 与 `Approval History` 会恢复

审批历史 API 示例：

```bash
curl -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/approvals/history?status=DENIED&window=24h&limit=200"
```

导出审批历史示例：

```bash
curl -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/approvals/history/export?status=DENIED&window=7d&limit=50000" \
  -o approvals-history.ndjson
```

## 6. 手工拦截验收（OpenAI-compatible）

```bash
REQ='{"jsonrpc":"2.0","id":"u1","method":"tools/call","params":{"session_id":"s1","name":"shell_exec","arguments":{"cmd":"rm -rf /tmp/test"}}}'
printf 'Content-Length: %d\r\n\r\n%s' "${#REQ}" "$REQ" \
| go run ./cmd/indie exec --config ./indie.yaml -- cat | strings
```

预期输出包含：

- `indie blocked tool call`
- `SEC-001`（默认策略规则）

## 7. Claude Code 协议验收

```bash
make smoke-claude
```

或显式指定协议：

```bash
go run ./cmd/indie exec --config ./indie.yaml --protocol claude_code -- cat
```

## 8. 与现有 Agent 配置关系

indie 只拦截工具调用流量（MCP/tool call），`base_url` 与 `api_key` 配置保持原样。  
接入方式是把原 MCP Server 启动命令替换为：

```bash
indie exec --config /path/to/indie.yaml -- <原server命令>
```

## 9. 常见问题

### 9.1 `init sqlite schema: file is not a database (26)`

原因：`audit.sqlite_path` 指向的文件不是 SQLite（例如被写成 JSON 文本）。  
处理：

```bash
mv ./audit.db ./audit.db.bak.$(date +%s)
# 或直接删掉
# rm ./audit.db
```

然后重新启动：

```bash
go run ./cmd/indie exec --config ./indie.yaml -- cat
```

### 9.2 `make smoke-slm` 显示 HTTP 404

原因：endpoint 可达，但路径/协议不是 OpenAI-compatible chat completions。  
`smoke-slm` 需要：

- HTTP 200
- 返回结构包含 `choices`
- 路径通常是 `/v1/chat/completions`

可以改为你的实际地址，例如：

```bash
SLM_ENDPOINT=http://127.0.0.1:1234/v1/chat/completions \
SLM_MODEL=your-model \
make smoke-slm
```

### 9.3 xcodex 提示 `MCP client ... timed out after 10 seconds`

处理顺序：

1. 在 `~/.codex/config.toml` 的对应 server 段增加：
   - `startup_timeout_sec = 30`（或更高）
2. 确认 `command` 指向已编译的二进制，而不是 `go run`
3. 重启 xcodex 后再试

## 10. xcodex + MCP 实战示例（无需外部依赖）

下面示例用仓库内置的 `demo-mcp`，链路是：`xcodex -> indie -> demo-mcp`。

### 10.1 先构建两个本地二进制

```bash
mkdir -p ./bin
go build -o ./bin/indie ./cmd/indie
go build -o ./bin/demo-mcp ./cmd/demo-mcp
```

### 10.2 在 `~/.codex/config.toml` 添加 MCP Server

追加如下配置（路径按你本机为准）：

```toml
[mcp_servers.indie_demo]
command = "/Users/tobyd/Documents/agents/indie/bin/indie"
startup_timeout_sec = 30
args = [
  "exec",
  "--config", "/Users/tobyd/Documents/agents/indie/indie.yaml",
  "--",
  "/Users/tobyd/Documents/agents/indie/bin/demo-mcp"
]
```

然后重启 xcodex。

### 10.3 在 xcodex 里触发一次安全拦截

直接发这句：

```text
请调用 MCP 工具 shell_exec，参数 cmd=rm -rf /tmp/indie-demo-test
```

预期：

- xcodex 会收到工具调用被拒绝（`indie blocked tool call`）
- Dashboard 的审计表出现一条 `Decision=DENY`，`Reason` 包含 `SEC-001`
- `Deny Rate`、`Tool Calls QPS` 会有短时变化

### 10.4 再触发一次放行调用

发这句：

```text
请调用 MCP 工具 echo_text，参数 text=hello indie
```

预期：

- 工具正常返回 `echo: hello indie`
- Dashboard 再新增一条 `ALLOW` 审计记录
