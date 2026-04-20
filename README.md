# indie

本地优先的 Agent 流量治理网关，负责把 Agent CLI、MCP 子进程、HTTP 单入口、代理/反向代理和主机侧事件收敛到一套统一的策略、审计、审批、成本与观测链路。

补充文档：
- `USAGE.md`
- `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- `docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`
- `docs/CONTROL_PLANE_MVP.md`

## 架构图

![indie Agent 整体架构图](docs/indie-architecture-overview.svg)

图例说明：版式参考你提供的示例图，但图中模块名称与能力点按 indie 当前真实实现整理，对应现有源码包与已落地文档能力。

## 分层说明

- 入口层：支持 stdio 型 MCP、单入口 HTTP、代理/反向代理和主机侧事件输入。
- 拦截通道：统一收敛到 `L-IPC`、`L-HTTP`、`C-HTTPS`、`HOST-GUARD` 四条主链路。
- Runtime Core：协议识别、策略决策、审批、成本、语义漂移、审计、Dashboard、热更新都在这一层完成。
- 状态层：单机可只用本地状态；集群推荐 `Postgres + Redis`，其中 Redis 用于协调与可见性收敛。
- 上游层：可以继续代理到 OpenAI-compatible、Claude、内部网关，或本地子进程。

## Dashboard

- Dashboard 现在支持中英切换展示，提供 `Auto / English / 中文` 三种模式；默认 `Auto` 跟随浏览器语言。
- 单入口流量的 `repo_path / repo_root / repo_remote` 现在会优先从 header 或 payload 提取，不再统一塌成 worker 当前目录。

## 演示数据脚本

1. 基础数据：`ALLOW / DENY / APPROVE / Host Guard`

```bash
make seed-dashboard-data
```

2. 全量 demo 数据：基础数据 + 单入口 `OpenAI / Claude` 混合流量，覆盖 `repo / session / api_key / model / protocol`

```bash
make seed-dashboard-demo
```

典型使用场景：
- Docker cluster 启动后，直接灌入一批页面可见数据
- 演示 `Traffic Logs / Audit Timeline / Cost Analytics`
- 快速验证 `repo / session / api_key / model` 聚合是否正常

## 启动入口

- Docker cluster：`make cluster-docker-up`
- 本地 cluster：`make cluster-local-ready`
- 查看状态：`make cluster-docker-status` / `make cluster-local-status`

更完整的启动、验收与发布说明看 `USAGE.md`。

## Runtime 配置迁移

对于已经迁到 DB 的 runtime 配置，不再建议继续留在 `indie.yaml` 中。
推荐的一次性流程：

```bash
# 1. 把已迁移 runtime 字段写入 SQLite runtime_documents
# 2. 同时从 indie.yaml 中剔除这些字段
./bin/indie runtime migrate --config ./indie.yaml --strip-yaml=true

# 3. 然后正常启动
./bin/indie exec --config ./indie.yaml -- cat
```

当前这批 DB-backed runtime 字段包括：
- `mode`
- `fail_strategy`
- `approval.*`
- `cost.*`
- `semantic.*`
- `sse.*`
- `channels.l_ipc.enabled`
- `channels.l_ipc.fail_strategy`
- `channels.l_http.enabled`
- `channels.l_http.fail_strategy`
- `host_guard.enabled`
- `host_guard.mode`
- `host_guard.tier`
- `host_guard.fail_strategy`
- `channels.single_entry.*`

说明：
- 这是一次性迁移动作，不是启动时自动种子化。
- 迁移后，启动阶段会从 DB 读取这些 runtime 字段；`indie.yaml` 只保留 bootstrap / restart-required 配置。
