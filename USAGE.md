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

- Docker cluster dashboard: use `make cluster-docker-status` to print the current URLs and access token
- Docker cluster ingress: use `make cluster-docker-status` to print the current `L-HTTP / C-HTTPS` addresses
- 本地 cluster dashboard: use `make cluster-local-status` to print the current URLs and access token
- 本地 cluster ingress: use `make cluster-local-status` to print the current `L-HTTP / C-HTTPS` addresses
- 本地 cluster 默认共享依赖: use `make cluster-local-status` to print the active Postgres DSN and Redis URL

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
  --dashboard <dashboard-url> \
  --lhttp <l-http-url> \
  --token <dashboard-token>
```


## 2.2 Runtime 配置一次性迁移

如果你已经把一部分 runtime 配置迁到 DB，推荐先执行一次迁移，再启动 sidecar：

```bash
./bin/indie runtime migrate --config ./indie.yaml --strip-yaml=true
```

这个命令会做三件事：
- 把已迁移的 runtime 字段写入当前 shared-state backend 的 `runtime_documents`
- 把当前 `policy_file` 指向的 policy YAML 导入 shared DB 的 `policy.active`
- 从 `indie.yaml` 中剔除这些 runtime 字段，避免后续继续维护两份来源

当前建议迁移到 DB 的运行时内容包括：
- `dashboard.runtime_settings` 对应的 live 配置
- `channels.single_entry`
- `routing.upstream_governance`
- `onboarding.transparent_interception`
- `policy.active`

迁移完成后，正常启动即可：

```bash
./bin/indie exec --config ./indie.yaml -- cat
```

说明：
- 这是一次性迁移，不是每次启动都执行。
- 迁移写入的是当前配置选中的 shared-state backend；单机通常为 `sqlite`，集群推荐 `postgres`。
- 运行期优先读取 DB 中的 `policy.active`；`policy_file` 留在 YAML 中，仅作为 bootstrap fallback / import source。
- `indie.yaml` 仍然保留 bootstrap / restart-required 配置，例如监听地址、证书路径、policy 文件、dashboard token 等。

### 2.3 Postgres 一次性初始化

如果你要把 shared-state 放到 Postgres，仓库已经带了可发布的初始化产物：

- schema SQL: `deploy/postgres/00_runtime_shared_state_schema.sql`
- default runtime seed SQL: `deploy/postgres/05_runtime_defaults_seed.sql`
- default policy seed SQL: `deploy/postgres/10_policy_active_default_seed.sql`

推荐使用脚本：

```bash
# 只做 schema + 默认 runtime/policy 基线
bash ./scripts/bootstrap_runtime_postgres.sh --dsn "$CLUSTER_SHARED_POSTGRES_DSN"

# 用某份 worker 配置把运行时 baseline 同步到 Postgres
bash ./scripts/bootstrap_runtime_postgres.sh   --dsn "$CLUSTER_SHARED_POSTGRES_DSN"   --config /path/to/worker-a.yaml
```

说明：
- `--config` 模式会执行 `indie runtime migrate --strip-yaml=false`，把当前 worker config 中的 runtime baseline 同步进 Postgres。
- 没带 `--config` 时，脚本会应用 schema、默认 `dashboard.runtime_settings`、默认 `channels.single_entry` 和默认 `policy.active` seed，不会覆盖环境特定的 runtime 设置。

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

启动后：

- Dashboard 默认地址通常是 `http://127.0.0.1:17800/`
- 空库首启时，优先使用 `admin / admin` 登录，然后立即修改密码
- 若同时启用了兼容 access token，日志只输出 token 指纹，真实 token 会写入配置同目录下的 `.indie_dashboard_token`（权限 `0600`）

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

- `indie_start.sh` 会打印 Dashboard 地址、首启登录提示，以及兼容 token 文件位置。
- 如果启用了兼容 access token，可通过 `--token-wait <sec>` 调整脚本等待 token 文件的时长。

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

浏览器访问：

```text
http://127.0.0.1:17800/
```

推荐登录顺序：

- 空库首启：使用 `admin / admin` 登录，然后立即修改密码
- 已有本地账号：直接使用账号密码登录
- 兼容模式：若仍启用 access token，可从 `./.indie_dashboard_token` 读取当前 token
- 兼容旧方式：仍支持 `?token=<ACCESS_TOKEN>` 一次性引导，但不建议作为主操作方式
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
- `Traffic Logs` 提供独立流量列表与多条件筛选（`window/decision/channel/protocol/provider/repo/ingress_mode/upstream_profile_id/route_source/original_target/session/api_key/request/keyword`）
- `Traffic Logs` 里 `API Key` 为空时显示 `N/A (not observable)`（表示该请求链路无法观测到 key）
- `Traffic Logs` 新增 `Target` 列：`CONNECT` 显示 `host:port`；MITM 场景显示 `host/path?query`
- `Traffic Logs` 新增 `Request Preview / Response Preview` 列（截断预览，默认不展示全量请求体）
- `CONNECT` 协议本身不携带 HTTP 路径；如需看连接层原始信息，日志会输出 `c_https_connect_received`（含 target/host/port/header keys）
- 新增 `Cost Analytics` 页面：支持按 `api_key`、`repo`、`node`、`deployment_mode`、`ingress_mode` 与时间窗口（`5m/15m/1h/24h/7d/all`）筛选消费统计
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

### 5.2 Upstream Governance（上游治理）

`Settings -> Upstream Governance` 面板对应 shared DB 文档 `routing.upstream_governance`，用于统一管理：

- 命名 upstream profile（`id / provider / base_url / api_key / enabled`）
- 路由规则（如 `api_key + model`、`protocol + provider + model`、默认 profile）
- 三种入口共享的治理优先级

说明：

- governance 启用后，single-entry 与 MITM 代理都会优先走该文档决策。
- `channels.single_entry.protocol_routes` 仍保留为兼容 fallback，不再是主治理层。
- 保存后会写入 config version 历史，并触发节点热重载。

对应 API：

```bash
curl -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/upstream/governance"
```

### 5.3 Transparent Interception（透明接入状态面）

`Settings -> Transparent Interception` 面板对应 shared DB 文档 `onboarding.transparent_interception`，当前用于：

- 管理目标 host、平台模式、fail-open 策略、状态提示
- 展示平台支持情况、helper 是否存在、MITM 监听是否 ready、CA 材料是否齐备
- 展示 `rules_active`、`last_health_result`、`helper_message` 等运维状态
- 给 rollout 提供显式健康门禁，而不是隐式假设透明接入可用

当前状态：

- 已实现 runtime 文档、Dashboard 状态、版本历史、平台 readiness 评估。
- 已实现平台 helper、真实透明 TLS 数据面接入、fail-open 策略与自动化测试。
- 当前仍建议作为受控 rollout 能力使用：需要 macOS / Linux、平台权限，以及节点本地透明规则配置。
- 集群场景下，透明接入规则应指向当前节点自身的 `C-HTTPS` 监听地址，而不是 LB 地址。

对应 API：

```bash
curl -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/transparent/interception"
```

### 5.4 Runtime Baseline 导出 / Team Baseline 推广

`Settings` 页顶部新增了 `Runtime Baseline` 卡片，可直接：

- 查看当前 shared DB 中的 `dashboard.runtime_settings` / `channels.single_entry` / `routing.upstream_governance` / `onboarding.transparent_interception` / `policy.active`
- 查看当前环境使用的默认 seed 来源
- 复制或下载 `schema + runtime seed + policy seed` 的完整 SQL bundle
- 将当前 dashboard 中已经调好的 runtime baseline 同步到其它环境或团队成员，作为 team baseline 推广

对应 API：

```bash
curl -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/runtime/baseline"
```

### 5.5 Operations 面板（运维态势）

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
      - <llm-domain>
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


### Docker Cluster Bootstrap 与 Runtime 配置

默认 Docker cluster 启动现在只做 bootstrap：

```bash
make cluster-docker-up
```

等价显式写法：

```bash
make cluster-docker-up-real
```

如果你只是做演示、灌数或 E2E，需要把 mock upstream 容器也拉起来：

```bash
make cluster-docker-up-mock
```

启动后：
- `single_entry` 的开关、协议路由、provider/model alias 都应在 Dashboard `Settings` 中配置。
- 这些值会写入 shared DB，而不是写死在启动脚本里。
- worker 启动时从 DB 读取 runtime overlay；control-plane 修改后会通过 cluster invalidation 推送到其它节点热生效。
