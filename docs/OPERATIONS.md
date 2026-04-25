# indie 运行手册

适用版本：`0.1.0`

这份文档聚焦运行、验收、回滚与发布门禁。

推荐阅读顺序：

- 产品总述先看 [README.md](../README.md)
- 日常使用先看 [USAGE.md](../USAGE.md)
- 文档导航总览看 [文档导航](DOCS.md)

## 1. 启动方式

### 1.1 普通模式（本地二进制 / 非 Docker）

```bash
go build -o ./bin/indie ./cmd/indie
go build -o ./bin/demo-mcp ./cmd/demo-mcp
./bin/indie exec --config ./indie.yaml -- ./bin/demo-mcp
```

### 1.2 Docker 模式

```bash
docker compose up -d --build
docker compose logs -f indie
```

默认映射：

- Dashboard/API: `http://127.0.0.1:17800`

### 1.3 一键真机走查（推荐验收）

```bash
make walkthrough-p0
```

说明：

- 该脚本会自动构建 `indie/demo-mcp`、启动 sidecar、发送 MCP 流量、校验审计拦截与放行、校验审计哈希链、校验 `/metrics` 输出。

### 1.4 一键自动化场景回归（推荐）

日常快速门禁（quick）：

```bash
make check-scenarios-quick
```

发布前全量门禁（full）：

```bash
make check-scenarios
```

`full` 会自动覆盖 Dashboard 控制面链路（无需人工点页面）：

- token 登录 + cookie 鉴权
- Settings 热更/重启字段回执
- Pending approval 自动 resolve
- 审批 webhook 回调（本地 mock）
- traffic/audit/cost/system/approval-history API 数据校验

可选脚本参数：

```bash
# 全量，失败后继续跑并保留日志
bash ./scripts/check_all_scenarios.sh --continue-on-fail --keep-logs

# quick 套件
bash ./scripts/check_all_scenarios.sh --quick --continue-on-fail --keep-logs

# 包含本地 SLM 场景
bash ./scripts/check_all_scenarios.sh --with-slm --continue-on-fail --keep-logs
```

输出说明：

- 每个场景都会输出 `PASS/FAIL`、耗时、日志文件路径。
- 末尾 `summary` 表是最终门禁结果。
- `--keep-logs` 时日志目录会保留，便于排查失败步骤。

### 1.5 发布门禁（release gate）

标准入口：

```bash
make check-release
```

集群 E2E 选择逻辑：

- `auto`：优先使用 Docker Compose；若 Docker daemon 不可用，则回退到 local cluster 模式
- `docker`：强制 `deploy/cluster/docker-compose.yaml`
- `local`：强制 non-Docker local runner，需要真实共享 Postgres/Redis

示例：

```bash
# Docker 模式，可额外指定镜像源
export INDIE_BUILD_GO_IMAGE='your-registry/library/golang:1.23-alpine'
export INDIE_RUNTIME_IMAGE='your-registry/library/alpine:3.20'
export POSTGRES_IMAGE='your-registry/library/postgres:16-alpine'
export REDIS_IMAGE='your-registry/library/redis:7-alpine'
export NGINX_IMAGE='your-registry/library/nginx:1.27-alpine'
export MOCK_ECHO_IMAGE='your-registry/mendhak/http-https-echo:31'
bash ./scripts/check_release.sh --cluster-mode docker

export CLUSTER_SHARED_POSTGRES_DSN='postgres://indie:indie@127.0.0.1:5432/indie?sslmode=disable'
export CLUSTER_COORD_REDIS_URL='redis://127.0.0.1:6379/0'
bash ./scripts/check_release.sh --cluster-mode local
```

`check-release` 默认包含：

- `check_all_scenarios.sh`
- `test_perf_baseline_report.sh`
- cluster E2E（docker 或 local 二选一，覆盖 L-HTTP、single-entry、C-HTTPS 和 worker failover）

## 2. 鉴权访问

- 空库首启时，优先使用 `admin / admin` 登录 Dashboard，并立即修改密码。
- 若 `console.auto_generate_token=true` 且 `console.access_token` 为空：
  - 日志仅输出 token 指纹
  - 真实 token 会写入配置同目录 `.indie_dashboard_token`（`0600`）
- Dashboard 推荐访问：`http://127.0.0.1:17800/`
- `?token=<ACCESS_TOKEN>` 仍可作为一次性兼容引导，但不建议作为主操作方式。
- 首次访问后会写入 HttpOnly cookie，后续 API 不需要 query token。
- API 也支持 Header：
  - `Authorization: Bearer <ACCESS_TOKEN>`
  - `X-Access-Token: <ACCESS_TOKEN>`

审批状态说明：

- `Pending Approvals` 与 `Approval History` 持久化存储在本地 SQLite（与审计同库）
- 进程重启后会自动恢复未处理审批与近期审批历史

## 3. 健康检查

- liveness: `GET /livez`
- readiness: `GET /readyz`
- backward compatibility: `GET /healthz`（等价 readiness）
- graceful restart: `POST /api/restart`

### 3.1 平滑重启语义

`/api/restart` 采用单机 Nginx 式 handoff：

1. replacement worker 先启动并绑定 Dashboard / gateway listener
2. replacement worker 回传 `READY <pid>`
3. 旧 worker 进入 `draining`，停止接收新请求
4. 旧 worker 回收自身 child 与 listener，replacement worker 成为 active worker

关键点：

- 重启失败时旧 worker 不会主动退出
- Dashboard 发起的重启会透传当前 access token，避免自动生成 token 场景下的登录丢失
- Cost Analytics 会在新 worker 启动时从近期 audit 事件重放 session/api_key/repo/model/token/金额聚合，避免重启后统计面板清空
- 早于该持久化变更写入的旧 audit 行如果没有 token/model 字段，无法被完整回放
- 这不是集群 HA，只是单机双进程短时并存切换

运行期可通过 `GET /api/system` 的 `process` 字段观察：

- `worker_pid`
- `worker_started_at`
- `handoff_status`
- `handoff_reason`
- `previous_worker_pid`
- `replacement_worker_pid`
- `handoff_requested_at`
- `handoff_completed_at`
- `handoff_error`
- `handoff_events[]`

示例：

```bash
curl -s http://127.0.0.1:17800/livez
curl -s http://127.0.0.1:17800/readyz
```

## 4. 监控指标

- Prometheus endpoint: `GET /metrics`
- JSON snapshot: `GET /api/metrics`
- 聚合面板数据: `GET /api/overview`
- UI schema: `GET /api/ui/schema`

示例（带 token）：

```bash
curl -s -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/metrics
```

## 5. 审计导出与验链

- 导出审计：`GET /api/audits/export?limit=50000`
- 校验链路：`GET /api/audits/verify?limit=50000`
- 审批历史查询：`GET /api/approvals/history?status=APPROVED|DENIED|EXPIRED&window=1h|24h|7d|all&limit=200`
- 审批历史导出：`GET /api/approvals/history/export?status=DENIED&window=7d&limit=50000`

示例：

```bash
curl -s -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/audits/verify?limit=50000"

curl -s -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/approvals/history?status=DENIED&window=24h&limit=200"
```

## 5.1 策略工具、建议规则与配置历史

本版本已支持本地策略校验/测试、建议规则草稿、配置版本历史与回滚。

常用 CLI：

```bash
indie policy validate --file ./policy.default.yaml
indie policy test --file ./policy.default.yaml
indie policy test --file ./policy.default.yaml --payload 'rm -rf /tmp'
```

Dashboard / API 入口：

- `Policy Ops`：审核 `GUARD / RELAX` 建议、编辑 draft、执行 `validate / test / apply / dismiss`
- 配置版本列表：`GET /api/config/versions`
- 配置回滚：`POST /api/config/rollback`
- 建议规则列表：`GET /api/policy/suggestions`
- 建议规则动作：`POST /api/policy/suggestions/action`
- 建议规则升级为新版本：`POST /api/policy/suggestions/promote`

运行建议：

1. 先 `validate`，再 `test`，最后 `apply`；不要跳过校验直接生效。
2. 所有建议规则默认只会停留在 draft/pending，不会自动生效。
3. 每次 `Settings` 保存后，到 `Config Versions` 核对 `version/source/applied_kind`。
4. 执行回滚后，核对 `applied_runtime_fields`、`restart_required_fields` 与 `handoff_status` 是否符合预期。

快速示例：

```bash
curl -s -H "Authorization: Bearer <ACCESS_TOKEN>" \
  http://127.0.0.1:17800/api/config/versions

curl -s -X POST \
  -H "Authorization: Bearer <ACCESS_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"version":2,"reason":"rollback acceptance"}' \
  http://127.0.0.1:17800/api/config/rollback
```

## 5.2 性能基线

标准入口：

```bash
make perf-baseline
```

输出：

- 时间戳目录：默认 `/tmp/indie-perf-baseline-*`
- 汇总报告：`report.md`
- 原始结果：`policy_bench.txt`、`audit_bench.txt`、`session_bench.txt`、`sidecar_bench.txt`、`memory_footprint.txt`

当前基线关注 6 项：

- `P0 intercept latency`
- `Triad association latency`
- `Audit write latency`
- `Concurrent session support`
- `Sidecar pass-through latency`
- `Memory footprint`

详细格式与目标阈值见 `docs/PERFORMANCE_BASELINE.md`。

## 6. 常见告警与处置


### 6.1 readiness 失败

- 现象：`/readyz` 返回 503
- 常见原因：SQLite 文件不可写、损坏或路径权限错误
- 处置：
  1. 检查 `audit.sqlite_path` 目录权限
  2. 若文件损坏，备份后重建
  3. 重新启动并确认 `/readyz` 恢复 200

### 6.2 审计链校验失败

- 现象：`/api/audits/verify` 返回 `ok=false`
- 含义：检测到篡改或链断裂
- 处置：
  1. 立即导出审计快照保全
  2. 记录 `broken_id` 并对比备份
  3. 检查运行环境是否存在非授权写入

### 6.3 审批太快超时（HITL_TIMEOUT）

- 调整 `approval.timeout_seconds`（例如 `300`）
- 如需完全由人工决定，可配置 `approval.timeout_seconds: 0`（不自动超时）
- 配置支持热更新，修改 `indie.yaml` 后可触发 reload（`SIGUSR1` 或 fsnotify）

## 7. 建议的生产最小配置

1. `console.listen` 仅对内网暴露。
2. 设置固定 `console.access_token`，禁用自动打印敏感 token。
3. 将 `audit.sqlite_path` 指向持久化磁盘。
4. 接入 `/metrics` 并设置告警（deny_rate、pending_queue、blocked_sessions）。

## 8. 分阶段发布

推荐按以下顺序逐步启用，并保证每一阶段都能独立回滚：

1. 基础网关阶段
   - 启用：`channels.l_ipc.enabled=true`
   - 保持关闭：`channels.l_http.enabled=false`、`channels.c_https.enabled=false`、`sse.enabled=false`、`semantic.enabled=false`
2. C-HTTPS 阶段
   - 在基础网关阶段上启用：`channels.c_https.enabled=true`
   - 补齐 `ca_cert_path`、`ca_key_path`、`allowlist`、`max_body_bytes`
3. SSE / semantic 阶段
   - 在前一阶段上启用：`sse.enabled=true`、`semantic.enabled=true`

回滚开关：

- 从 SSE / semantic 回滚到 C-HTTPS：`sse.enabled=false`、`semantic.enabled=false`
- 从 C-HTTPS 回滚到基础网关：`channels.c_https.enabled=false`
- 全局紧急降级：`mode=observation`

建议同时用以下自动化检查回归：

```bash
go test ./internal/runner ./internal/integration -count=1
```

## 9. Enterprise Runbook（V4）

### 9.1 启用前检查

1. `enterprise.enabled=true`
2. `enterprise.control_plane.url` 使用 `ws://` 或 `wss://`
3. `enterprise.tokens.refresh_token_path` 文件权限为 `0600`
4. `enterprise.policy.public_keys_path` 存在且为可信 key 集
5. 若启用 BYO-CA：`enterprise.byoca.enabled=true`
   - `enterprise.byoca.trust_chain_path` 可被解析
   - `enterprise.byoca.private_key_mode` 为 `kms|hsm|ephemeral`
   - `enterprise.byoca.allow_local_private_keys=false`
   - 禁止配置本地可恢复私钥路径

### 9.2 运行期观测点

- `GET /api/system`:
  - `enterprise.control_link.*`
  - `enterprise.policy.*`
  - `enterprise.outbox.*`
  - `enterprise.intercept.*`
  - `enterprise.preflight.*`
- `GET /metrics` 新增：
  - `indie_enterprise_outbox_depth`
  - `indie_enterprise_outbox_pending_bytes`
  - `indie_enterprise_outbox_retries_total`
  - `indie_enterprise_outbox_overflow_total`
  - `indie_preflight_timeout_streak`
  - `indie_preflight_fail_closed_active`

### 9.3 回滚路径（Rollback）

1. 将 `enterprise.enabled` 置为 `false`
2. 保留本地 `audit.sqlite_path` 不变，确保审计链连续
3. 重启 `indie` 进程，回到单机本地策略模式
4. 观察 `/readyz`、`/api/system` 与 `/metrics` 是否恢复稳定

### 9.4 故障注入脚本

- Token 刷新失败：`bash ./scripts/fault_token_refresh_failure.sh`
- 时钟偏差（策略包）：`bash ./scripts/fault_clock_skew.sh`
- Outbox 溢出淘汰：`bash ./scripts/fault_outbox_overflow.sh`
- 控制面断连：`bash ./scripts/fault_control_disconnect.sh`

### 9.5 Control Plane Runbook

控制面运行与运维说明见：

- `docs/CONTROL_PLANE.md`

最小操作顺序：

```bash
go build -o ./bin/control-plane ./cmd/control-plane
./bin/control-plane --config ./indie.yaml
./bin/indie exec --config ./indie.yaml -- ./bin/demo-mcp
```

控制面常用入口：

- Dashboard：`http://127.0.0.1:17820/`
- 登录优先使用本地账号；`CONTROL_PLANE_TOKEN` 仅作为兼容鉴权方式
- Overview：`GET /api/v1/cluster/overview`
- Nodes：`GET /api/v1/cluster/nodes`
- Publish：`POST /api/v1/policies/publish`
- Deliveries：`GET /api/v1/policies/deliveries`
- Audit ingest：`POST /api/v1/audit/ingest`（兼容 `/ws/api/v1/audit/ingest`）

## 10. DoD 验收清单（V4 Enterprise）

- [ ] 控制链路：WebSocket+TLS 能连接并断线重连
- [ ] 鉴权：access token 可轮换，refresh 失败降级为本地模式并审计
- [ ] 策略包：签名、反重放（jti/version/clock-skew）有效
- [ ] 身份：`subject=user+device` 稳定且写入审计
- [ ] Outbox：ACK 后删除；超限先淘汰 `ALLOW`
- [ ] 资产同步：控制面版本优先，TTL 过期标记 degraded
- [ ] INTERCEPT_ONLY：预算触发、手动 clear、自动恢复生效
- [ ] BYO-CA：拒绝本地可恢复私钥，支持 KMS/HSM 或 ephemeral
- [ ] 预检熔断：`5/10m` 超时触发 `300s fail-closed`，恢复可观测

## 11. Host-Guard 与系统代理接入（仅 macOS/Linux）

平台边界：

- 支持：`darwin`、`linux`
- 不支持：`windows`（本版本显式 out of scope，运行态会显示 `unsupported`）

推荐配置：

```yaml
host_guard:
  enabled: true
  listen: 127.0.0.1:17782
  mode: enforce
  tier: auto
  probe_backend: noop
  poll_interval_seconds: 2
  fail_strategy: fail_closed
```

macOS 系统代理接入：

```bash
bash ./scripts/macos_proxy_on.sh --ready-url http://127.0.0.1:17781/healthz
# 回滚
bash ./scripts/macos_proxy_off.sh
```

Linux 系统代理接入：

```bash
bash ./scripts/linux_proxy_on.sh --ready-url http://127.0.0.1:17781/healthz
# 回滚
bash ./scripts/linux_proxy_off.sh
```

Host-guard 命令接入（无仓库改造，按命令包装）：

```bash
bash ./scripts/host_guard_exec.sh --session-id s-demo -- rm -rf ./tmp
```

常见故障与排查：

1. `host_guard unsupported on this platform`：当前不是 macOS/Linux，或平台能力受限。
2. `host_guard endpoint unreachable`：确认 `host_guard.listen` 与 `/v1/host-guard/event` 可访问。
3. 代理接入无流量：确认 `C-HTTPS` 监听已就绪，且客户端确实通过代理发送请求。

## 12. Host-Guard 回滚方案（保留网关三通道）

目标：只关闭 host-guard，不影响 `L-IPC/L-HTTP/C-HTTPS` 继续工作。

1. 关闭 host-guard（可热更新）：
   - `host_guard.enabled=false`
2. 保持三通道开关：
   - `channels.l_ipc.enabled=true`
   - `channels.l_http.enabled=true`
   - `channels.c_https.enabled=true`
3. 撤销系统代理：
   - macOS：`bash ./scripts/macos_proxy_off.sh`
   - Linux：`bash ./scripts/linux_proxy_off.sh`
4. Dashboard 校验：
   - `HOST-GUARD` 状态为 `disabled`
   - `L-IPC/L-HTTP/C-HTTPS` 状态仍为 `ready` 或 `starting`

## 13. Cluster Active-Active Runbook

支持口径：

- `single-node`: `Redis` 可选
- `clustered-active-active`: 支持拓扑要求 `LB + Postgres + Redis`

运维入口：

- 参考部署：`deploy/cluster/docker-compose.yaml`
- 详细说明：`docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- 状态检查脚本：`scripts/check_cluster_support.sh`

建议的 cluster 启动后核对命令：

```bash
bash ./scripts/check_cluster_support.sh \
  --url http://127.0.0.1:27801 \
  --token <COMPAT_ACCESS_TOKEN> \
  --expect-supported true \
  --require-node-count 2
```

如果输出 warning，优先检查：

1. `storage.shared_state.driver` 是否为 `postgres`
2. `storage.shared_state.postgres_dsn` 是否可连通
3. `storage.coordination.driver` 是否为 `redis`
4. `storage.coordination.redis_url` 是否可连通
5. worker 是否都注册到同一个 `deployment.cluster_id`

Cluster 运维面板重点字段：

- `cluster_support.supported_topology`
- `cluster_support.warnings[]`
- `cluster_operations.node_count`
- `cluster_operations.stale_nodes`
- `cluster_operations.state_counts`
- `cluster_operations.pending_approval_count`
- `cluster_operations.recent_config_versions[]`

说明：`L-IPC / HOST-GUARD` 继续保持 node-local；即使 cluster 已启用，也不应作为 LB 后的共享入口来理解。
