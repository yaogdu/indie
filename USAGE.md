# indie 本地使用与验收说明

## 1. 环境要求

- Go `1.23.x`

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

启动后若 `console.auto_generate_token=true`，stderr 会打印 dashboard token。

## 5. 打开 Dashboard

- 浏览器：

```text
http://127.0.0.1:17800/?token=MCDVeCUzyl_7-KveBYy-5KT9E1QohUFvK9azTya0acQ
```

- API 示例：

```bash
curl "http://127.0.0.1:17800/api/metrics?token=<ACCESS_TOKEN>"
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
