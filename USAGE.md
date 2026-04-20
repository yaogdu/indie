# indie 本地使用与验收说明

补充参考：
- `docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`（拦截链路、Dashboard 可见性、为什么某些命令不会进 pending/cost 的对照表）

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

## 2.1 启动速查

日常使用优先看这一段，不用先翻部署文档。

### Cluster 启动

1. Docker 全量 cluster：

```bash
make cluster-docker-up
make cluster-docker-status
```

2. 本地 cluster 一键启动：

```bash
make cluster-local-ready
make cluster-local-status
```

这会自动完成：

- 启动 Docker 共享依赖 `Postgres / Redis`
- 本地启动两份 `indie` worker
- 本地启动 `L-HTTP / C-HTTPS` LB 和 mock upstream

3. 停止本地 cluster 一键入口：

```bash
make cluster-local-ready-stop
```

4. 如果你只想给本地 cluster 提供共享依赖：

```bash
make cluster-docker-deps-up
make cluster-docker-deps-stop
```

默认地址：

- Docker cluster dashboard: `http://127.0.0.1:27801/?token=cluster-demo-token` / `http://127.0.0.1:27802/?token=cluster-demo-token`
- Docker cluster ingress: `http://127.0.0.1:27780` / `http://127.0.0.1:27781`
- 本地 cluster dashboard: `http://127.0.0.1:28801/?token=cluster-demo-token` / `http://127.0.0.1:28802/?token=cluster-demo-token`
- 本地 cluster ingress: `http://127.0.0.1:28780` / `http://127.0.0.1:28781`
- 本地 cluster 默认共享依赖: `postgres://indie:indie@127.0.0.1:25432/indie_local?sslmode=disable` 和 `redis://127.0.0.1:26379/1`

需要更完整的 cluster/HA 说明时，再看 `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`。

### Cluster 页面灌数

如果你希望 dashboard 打开就有明显数据：

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

说明：

- `seed-dashboard-data`：基础 `ALLOW / DENY / APPROVE / Host Guard` 样例
- `seed-dashboard-demo`：基础样例 + 单入口 `OpenAI / Claude` 混合流量，覆盖 `repo / session / api_key / model / protocol`
- Docker cluster 常见用法：

```bash
bash ./scripts/dashboard_seed_demo.sh \
  --dashboard http://127.0.0.1:27801 \
  --lhttp http://127.0.0.1:27780 \
  --token cluster-demo-token
```


## 2.2 Runtime 配置一次性迁移

如果你已经把一部分 runtime 配置迁到 DB，推荐先执行一次迁移，再启动 sidecar：

```bash
./bin/indie runtime migrate --config ./indie.yaml --strip-yaml=true
```

这个命令会做两件事：
- 把已迁移的 runtime 字段写入 SQLite `runtime_documents`
- 从 `indie.yaml` 中剔除这些字段，避免后续继续维护两份来源

迁移完成后，正常启动即可：

```bash
./bin/indie exec --config ./indie.yaml -- cat
```

说明：
- 这是一次性迁移，不是每次启动都执行。
- `indie.yaml` 仍然保留 bootstrap / restart-required 配置，例如监听地址、证书路径、policy 文件、dashboard token 等。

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

### 4.1 常用脚本（推荐）

为减少手敲命令，已提供常用脚本：

```bash
# 启动（默认 child=cat）
bash ./scripts/indie_start.sh --wait-ready 10 -- ./bin/demo-mcp

# 停止（当前 config 的全部实例）
bash ./scripts/indie_stop.sh --all

# 重启
bash ./scripts/indie_restart.sh --wait-ready 10 -- ./bin/demo-mcp

# 查看状态
bash ./scripts/indie_status.sh

# 查看日志
bash ./scripts/indie_logs.sh

# 以代理方式启动 codex（默认注入 HTTP(S)_PROXY，不注入 ALL_PROXY）
bash ./scripts/codex_via_indie.sh

# 如需强制同时注入 ALL_PROXY（不推荐默认使用）
bash ./scripts/codex_via_indie.sh --with-all-proxy

# macOS 系统级代理开关（更接近“非侵入”，会影响系统网络服务）
bash ./scripts/macos_proxy_on.sh
bash ./scripts/macos_proxy_off.sh
```

说明：

- `indie_start.sh` 启动成功后会直接打印 `Dashboard token: <token>`，默认最多等待 3 秒读取 token 文件。
- 可通过 `--token-wait <sec>` 调整等待时长。

说明：

- 脚本是 `bash` 脚本；你使用 `fish-shell` 也没问题，只要前缀写 `bash ./scripts/...`。
- 后台启动脚本会自动维护一个 stdin keepalive 进程，避免 stdio 型 MCP 子进程因 stdin 关闭而瞬间退出。
- `indie_start.sh` 默认是“单实例语义”（同一份 `--config` 只保留一个实例）：
  - 默认启动：若已有实例，直接复用并退出，不再重复拉起。
  - `--replace`：先停止同 config 旧实例，再启动新实例。
  - `--allow-multi`：显式允许多实例（高级模式）。
- 如提示端口被占用，启动时可加 `--replace` 自动替换：

```bash
bash ./scripts/indie_start.sh --replace --wait-ready 10 -- ./bin/demo-mcp
```

显式多实例示例（不推荐常态使用）：

```bash
bash ./scripts/indie_start.sh --allow-multi -- ./bin/demo-mcp
```

注意：多实例不等于集群/HA。只是本机多个独立进程，不共享状态、不做流量接管。

关于“非侵入式”说明：

- 当前 `C-HTTPS` 是显式 CONNECT 代理，不是透明 TLS 捕获器。
- 因此必须让流量先经过代理（环境变量或系统代理）；仅配置 allowlist 不会自动接管流量。
- `scripts/codex_via_indie.sh` 是 codex CLI 的推荐接入方式。
- 脚本默认只注入 `HTTP_PROXY/HTTPS_PROXY`，避免 `ALL_PROXY` 导致客户端绕过 `NO_PROXY`。
- `scripts/codex_via_indie.sh` 默认会把 `auth.openai.com` 加入 `NO_PROXY`，避免 OAuth 刷新走代理触发地域 403；如需覆盖可手动设置 `NO_PROXY_VALUE`。
- 当 `channels.c_https.mitm_enabled=true` 时，`scripts/codex_via_indie.sh` 会自动注入 `NODE_EXTRA_CA_CERTS`（使用 `ca_cert_path`），避免 Node 客户端因 MITM 证书不受信导致的断流。

也可直接使用 Makefile 快捷入口：

```bash
make start
make stop
make restart
make status
make logs
```

建议把 `stop` 别名改成：

```bash
bash ./scripts/indie_stop.sh --all
```

## 5. 打开 Dashboard

先读取 token（如启用了自动生成）：

```bash
cat ./.indie_dashboard_token
```

说明：Dashboard 启动成功后会回写当前 token 到该文件；在页面执行 `Rotate Access Token` 后也会同步更新该文件。

- 浏览器访问：

```text
http://127.0.0.1:17800/
```

- 页面会先显示登录框，输入 token 后进入 dashboard（cookie 鉴权）。
- 兼容旧方式：仍支持 `?token=<ACCESS_TOKEN>` 一次性引导。
- Dashboard 现在是左侧菜单多面板：`Overview / Operations / Pending Approvals / Audit Timeline / Traffic Logs / Semantic Alerts / Approval History / Settings`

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
- `Traffic Logs` 提供独立流量列表与多条件筛选（`window/decision/channel/protocol/provider/repo/session/api_key/request/keyword`）
- `Traffic Logs` 里 `API Key` 为空时显示 `N/A (not observable)`（表示该请求链路无法观测到 key）
- `Traffic Logs` 新增 `Target` 列：`CONNECT` 显示 `host:port`；MITM 场景显示 `host/path?query`
- `Traffic Logs` 新增 `Request Preview / Response Preview` 列（截断预览，默认不展示全量请求体）
- `CONNECT` 协议本身不携带 HTTP 路径；如需看连接层原始信息，日志会输出 `c_https_connect_received`（含 target/host/port/header keys）
- 新增 `Cost Analytics` 页面：支持按 `session_id`、`repo`、时间窗口（`5m/15m/1h/24h/7d/all`）筛选消费统计
- 可导出审批历史（NDJSON）：`GET /api/approvals/history/export`
- `Processed (24h)` 表示最近 24 小时累计处理量
- 审批超时可配置：`approval.timeout_seconds`（当前默认示例为 `300` 秒，`0` 表示不超时，直到手工审批）
- 审批状态会持久化到本地 SQLite；重启后 `Pending Approvals` 与 `Approval History` 会恢复

### 5.1 Settings 页面热更新（可写）

`Settings` 页不再是 JSON 只读快照，而是可编辑表单。点击 `Save Settings` 后会发生：

1. 将变更字段回写到 `indie.yaml`（原子写入）
2. 在进程内立即触发一次配置重载
3. 返回字段级结果：
   - `Applied live`：已热生效（无需重启）
   - `Need restart`：已写入配置，但当前进程不会立即生效

页面上每个配置项右上角都有标记：

- `live`：支持热更新
- `restart`：需要重启 sidecar

示例（API 直调）：

```bash
curl -X POST \
  -H "Authorization: Bearer <ACCESS_TOKEN>" \
  -H "Content-Type: application/json" \
  "http://127.0.0.1:17800/api/settings" \
  -d '{
    "changes": {
      "approval.timeout_seconds": 600,
      "semantic.risk_threshold": 12,
      "channels.c_https.mitm_enabled": true
    }
  }'
```

返回里会明确哪些字段 `applied_runtime_fields`，哪些 `restart_required_fields`。

### 5.2 Operations 面板（运维态势）

`Operations` 面板用于可视化之前仅在日志里出现的系统状态，包含：

- `Pricing Sync`：费率来源、是否 stale、最近同步时间、warning 计数。
- `Egress Trust Store`：静态/持久/临时 allowlist 数量与临时放行 TTL。
- `Symbol Maps`：SQLite `symbol_maps` 行数与内存混淆映射占用。
- `Process & Reload`：子进程 PID/退出状态、配置重载次数与最近重载事件。
- `SSE Analyzer`：队列深度、已处理总量、alert/deny/timeout/drop 计数与最近结果。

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

单实例混合协议（同时识别 OpenAI-compatible 与 Claude Code）：

```bash
go run ./cmd/indie exec --config ./indie.yaml --protocol auto -- cat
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

### 9.4 Dashboard 点 `Restart Service` 后出现多 PID/端口分裂

现象：

- `17780 / 17781 / 17800` 由不同 PID 占用
- Dashboard 状态看起来“有些开关已启用，但流量没统计”

原因：

- `Restart Service` 只重启“当前实例”，不会清理其他旧实例

处理：

```bash
bash ./scripts/indie_stop.sh --all
bash ./scripts/indie_start.sh --build --replace --wait-ready 10 -- ./bin/demo-mcp
lsof -nP -iTCP:17780 -iTCP:17781 -iTCP:17800 -sTCP:LISTEN
pgrep -fl "bin/indie exec"
```

预期：三个端口都落在同一个 PID。

### 9.3 xcodex 提示 `MCP client ... timed out after 10 seconds`

处理顺序：

1. 在 `~/.codex/config.toml` 的对应 server 段增加：
   - `startup_timeout_sec = 30`（或更高）
2. 确认 `command` 指向已编译的二进制，而不是 `go run`
3. 重启 xcodex 后再试

## 11. 启用 C-HTTPS MITM body 解密（可选）

在 `indie.yaml` 中开启：

```yaml
channels:
  c_https:
    enabled: true
    listen: 127.0.0.1:17781
    mitm_enabled: true
    upstream_insecure_skip_verify: false # 本地自签 upstream 测试可临时设 true
    allowlist:
      - api.openai.com
    ca_cert_path: ./certs/indie_ca.crt
    ca_key_path: ./certs/indie_ca.key
```

说明：

- `mitm_enabled=true` 时，CONNECT 将进入 TLS 终止与 HTTP body 检查链路。
- request 会先做策略评估，再转发上游。
- 命中敏感 token（如 `sk-...`）时会进行上游前脱敏、下游回包再还原。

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

