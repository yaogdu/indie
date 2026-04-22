# Control Plane Operations Runbook

本文档描述 indie control-plane 的公开部署与运维方式。当前能力包括：

- Sidecar inventory / detail 过滤与 drill-down
- Policy 模板 catalog + draft workbench + validate / test / publish
- 跨 sidecar Audit 查询与导出
- 控制面 Dashboard 七大视图：Overview / Contract / Sidecars / Policies / Audit / Settings / Control HA
- 多实例 control-plane HA：leader lease、instance/session presence、remote publish handoff、write gating

说明：

- 当前同时支持单实例与多实例 control-plane 部署；多租户 / RBAC 仍不在范围内。
- 继续使用 Go 服务端渲染 HTML + inline JS，不引入额外前端构建链路。
- Sidecar 端 enterprise client、policy 签名、公用 shared-state 与审计 ACK 语义已经纳入当前实现。
- 单机模式下 `Redis` 仍可选；cluster / control-plane HA 支持口径中应视为必备前提。

## 1. 启动控制面

仓库根目录：

```bash
make build
```

启动控制面：

```bash
./bin/control-plane --config ./indie.yaml
```

如需显式覆盖监听和 token：

```bash
./bin/control-plane \
  --config ./indie.yaml \
  --listen 127.0.0.1:17820 \
  --access-token <CONTROL_PLANE_TOKEN> \
  --cluster-id local-dev
```

## 2. Sidecar 接入控制面

sidecar 侧需要开启 enterprise client，并让控制链路指向 control-plane：

- `enterprise.enabled: true`
- `enterprise.control_plane.url: ws://127.0.0.1:17820/ws/control`
- `enterprise.tokens.access_token: <CONTROL_PLANE_TOKEN>`

接入成功后，控制面会看到：

- `node_id / deployment_mode / version / listen_addrs / channels`
- 当前 control-link session
- 最近策略发布状态
- 最近审计活动与成本上下文

## 3. 多实例 HA 部署

当需要 control-plane HA 时，推荐拓扑为：

`LB(Nginx/APISIX/Envoy) -> control-plane-a / control-plane-b / ... -> shared Postgres + shared Redis`

部署要点：

- 所有 control-plane 实例共享同一 `deployment.cluster_id`、`control_plane.access_token`、`policy signing` 资产与 runtime SQL store。
- `storage.shared_state.driver=postgres` 是推荐的 HA durable state；`sqlite` 仅适合单机或本地联调。
- `storage.coordination.driver=redis` 是多实例 control-plane HA 的支持前提；`memory` 仅适合单实例。
- 每个实例应设置唯一的 `INDIE_CONTROL_PLANE_INSTANCE_ID`，否则会退回 `hostname-listen-pid` 派生值。

运行语义：

- 单实例且未配置 coordinator 时，当前实例默认可写。
- 多实例时，coordinator 负责 leader lease、instance presence、control-link session ownership 与 remote publish handoff。
- mutating API 在非 leader 节点上会返回 `409 Conflict`，并带上 `writable_instance`。
- sticky session 只用于优化 websocket/HTTP 连接命中率，不是 ownership source of truth。

快速示例：

```bash
INDIE_CONTROL_PLANE_INSTANCE_ID=cp-a ./bin/control-plane --config ./indie.yaml --listen 127.0.0.1:17820
INDIE_CONTROL_PLANE_INSTANCE_ID=cp-b ./bin/control-plane --config ./indie.yaml --listen 127.0.0.1:17821
```

## 4. 健康检查与登录

健康接口：

```bash
curl -s http://127.0.0.1:17820/livez
curl -s http://127.0.0.1:17820/readyz
```

Dashboard：

- `http://127.0.0.1:17820/`
- 推荐使用本地账号登录；`CONTROL_PLANE_TOKEN` 仅作为兼容鉴权方式

API 鉴权：

- `Authorization: Bearer <CONTROL_PLANE_TOKEN>`
- `X-Access-Token: <CONTROL_PLANE_TOKEN>`

## 5. 节点 / Sidecar 运维接口

基础总览：

- `GET /api/v1/cluster/overview`
- `GET /api/v1/cluster/contract`
- `GET /api/v1/cluster/nodes`
- `GET /api/v1/cluster/nodes/:id`
- `GET /api/v1/control-plane/ha`

运营面 sidecar 视图：

- `GET /api/v1/sidecars`
- `GET /api/v1/sidecars/:id`

`/api/v1/sidecars` 当前支持的常用过滤参数：

- `query`
- `health`
- `version`
- `repo`
- `policy_status`
- `connected`
- `hours`

`/api/v1/sidecars/:id` 当前返回：

- 节点基础信息
- 最近 audit query 结果与 summary
- 最近 cost session / repo / model 上下文

快速检查：

```bash
curl -s -H "Authorization: Bearer <CONTROL_PLANE_TOKEN>" \
  'http://127.0.0.1:17820/api/v1/sidecars?health=healthy&hours=24'

curl -s -H "Authorization: Bearer <CONTROL_PLANE_TOKEN>" \
  'http://127.0.0.1:17820/api/v1/sidecars/worker-a?hours=24'
```

## 6. Policy Workbench 与模板

草稿 / 校验 / 测试 / 发布：

- `POST /api/v1/policies/drafts`
- `GET /api/v1/policies/drafts`
- `GET /api/v1/policies/drafts/:id`
- `POST /api/v1/policies/validate`
- `POST /api/v1/policies/test`
- `POST /api/v1/policies/publish`
- `GET /api/v1/policies/versions`
- `GET /api/v1/policies/deliveries`

模板 catalog：

- `GET /api/v1/policies/templates`
- `GET /api/v1/policies/templates/:id`
- `POST /api/v1/policies/templates/:id/drafts`

当前内置模板来自仓库内的 `internal/cp/policy/templates/`：

- `internet-low-friction`
- `internet-standard`
- `finance-locked-down`

直接发布本地 `policy.default.yaml`：

```bash
curl -s \
  -H "Authorization: Bearer <CONTROL_PLANE_TOKEN>" \
  -H "Content-Type: application/json" \
  -d "$(jq -n --rawfile yaml ./policy.default.yaml '{yaml_content:$yaml,source:"manual"}')" \
  http://127.0.0.1:17820/api/v1/policies/publish
```

从模板创建 draft：

```bash
curl -s \
  -H "Authorization: Bearer <CONTROL_PLANE_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"draft_id":"ops-template-draft"}' \
  http://127.0.0.1:17820/api/v1/policies/templates/internet-standard/drafts
```

预期：

- `published.version=policy-vNNN`
- 在线 sidecar 的 delivery 初始为 `SENT`
- sidecar ACK 后，delivery / node detail 进入 `APPLIED` 或相应失败状态
- 所有模板都可直接走同一套 validate / test / publish 服务端逻辑

## 7. Audit Ingest / Query / Export

接收 sidecar outbox 的批量补传：

- `POST /api/v1/audit/ingest`
- `POST /ws/api/v1/audit/ingest`

运营面查询与导出：

- `GET /api/v1/audits/query`
- `GET /api/v1/audits/export?format=ndjson|csv|json`

`/api/v1/audits/query` 当前支持的常用过滤参数：

- `hours`
- `node_id`
- `decision`
- `channel`
- `provider`
- `protocol`
- `repo`
- `session_id`
- `keyword`

示例：

```bash
curl -s -H "Authorization: Bearer <CONTROL_PLANE_TOKEN>" \
  'http://127.0.0.1:17820/api/v1/audits/query?decision=DENY&repo=/srv/app-a&hours=24'

curl -s -H "Authorization: Bearer <CONTROL_PLANE_TOKEN>" \
  'http://127.0.0.1:17820/api/v1/audits/export?repo=/srv/app-a&format=csv&hours=24'
```

预期语义：

- `acked_hashes[]` 仍用于 outbox 删除确认
- 同一 `event_hash` 重试不会重复入库，但仍会 ACK
- query / export 复用 shared audit store，不需要手工查库
- sidecar detail 会内嵌最近 audit summary 便于排障

## 8. Dashboard 视图

当前 Dashboard 已升级为 7 个主视图：

- `Overview`
  - 节点健康 / state 分布
  - 24h audit 摘要
  - 最近 cost rollup
  - 最近 publish deliveries
- `Contract`
  - cluster deployability / supported topology
  - config convergence / policy convergence
  - active worker warnings 与 node-level contract 明细
- `Sidecars`
  - inventory 过滤
  - sidecar detail
  - 最近 audit / cost drill-down
- `Policies`
  - template catalog
  - draft workbench
  - version / delivery 可视化
- `Audit`
  - query filters
  - summary counters
  - NDJSON / CSV / JSON 导出
- `Settings`
  - 控制面配置字段编辑
  - hot / restart 分类提示
  - config version history / rollback
- `Control HA`
  - writable leader / self instance 状态
  - instance inventory / heartbeat age / session totals
  - no leader / split-brain / stale presence warnings

## 9. 控制面配置治理接口

控制面自身配置治理接口（多实例 HA 下由 leader 节点负责写入）：

- `GET /api/v1/settings`
- `POST /api/v1/settings`
- `GET /api/v1/config/versions`
- `POST /api/v1/config/rollback`

常见语义：

- hot 字段会在当前 control-plane 进程内立即生效
- restart 字段会写入配置与版本历史，但保留为下次重启生效
- rollback 会恢复历史快照，并返回 `applied_runtime_fields / restart_required_fields` 结果
- 非 leader 实例会返回显式 `409 Conflict`，提示当前 `writable_instance`

示例：

```bash
curl -s -H "Authorization: Bearer <CONTROL_PLANE_TOKEN>" \
  http://127.0.0.1:17820/api/v1/settings

curl -s \
  -H "Authorization: Bearer <CONTROL_PLANE_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"deployment.cluster_id":"cluster-prod-a","control_plane.websocket_path":"/ws/control-next"}' \
  http://127.0.0.1:17820/api/v1/settings

curl -s -H "Authorization: Bearer <CONTROL_PLANE_TOKEN>" \
  http://127.0.0.1:17820/api/v1/config/versions
```

## 10. 自动化验证

当前控制面运营面自动化回归命令：

```bash
GOCACHE=/tmp/indie-go-cache go test ./internal/clusterstate ./internal/cp ./internal/config ./internal/runner ./internal/enterprise -count=1
GOCACHE=/tmp/indie-go-cache go test ./internal/integration -count=1
GOCACHE=/tmp/indie-go-cache go test ./...
bash ./scripts/walkthrough_control_plane_ha.sh
```

当前覆盖的关键链路：

- control-link 鉴权、注册、重连替换
- publish -> websocket delivery -> `policy.ack`
- audit ingest ACK + `event_hash` 去重
- template catalog 加载、preview、draft creation
- sidecar inventory filter + detail recent audit/cost context
- audit query / export
- control-plane dashboard 渲染
- control-plane settings update / config version history / rollback
- HA leader gating / instance presence / session ownership
- remote publish handoff / `/api/v1/control-plane/ha` dashboard rendering
- `bash ./scripts/walkthrough_control_plane_ha.sh` 的多进程 leader/failover acceptance

## 11. 故障排查

`/readyz` 非 200：

- 检查 `storage.shared_state.*` 是否可访问
- 检查 `control_plane.policy_signing_key_path` 与 `enterprise.policy.public_keys_path` 是否可写
- 若使用 PostgreSQL，检查 `storage.shared_state.postgres_dsn`

节点不在线：

- 检查 sidecar `enterprise.enabled=true`
- 检查 `enterprise.control_plane.url` 是否指向控制面 `websocket_path`
- 检查 token 是否有效
- 通过 `Sidecars` 视图查看 `control_last_seen_at / session_id / policy_publish_status`

发布后一直 `OFFLINE` 或 `SENT`：

- 说明控制面已记录节点，但 sidecar 当前未连上或未 ACK
- 先看节点 detail 和 `/api/v1/policies/deliveries`

Audit 没有查询结果：

- 检查 sidecar outbox 是否成功补传
- 检查 `audit_ingest_path` 与 sidecar 推导路径是否一致
- 检查 `hours / repo / decision / keyword` 过滤条件是否过窄

mutating API 返回 `409 Conflict`：

- 调用 `GET /api/v1/control-plane/ha` 查看当前 `writable_instance`
- 检查 `storage.coordination.driver=redis` 是否连通
- 检查实例是否共享相同 `deployment.cluster_id`

`Control HA` 视图提示 `no writable leader` 或 `multiple writable control-plane leaders`：

- 先检查 Redis/coordination 前缀是否一致
- 检查实例时钟偏差与 `coordination.lock_ttl` 配置
- 检查是否有旧实例残留但未正确移除 presence

## 12. 当前不在范围内

- 多租户 / RBAC / SSO
- 外部模板市场同步
- 重量级前端构建链路
