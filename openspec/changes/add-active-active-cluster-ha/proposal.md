## Why

indie 的当前产品基线已经从本地 sidecar 原型走向可交付的单机安全网关，但 `PRDv6` 仍把 `cluster / HA` 作为 out-of-scope，这和企业内网部署、统一治理、可靠性扩展的目标不再一致。现在需要把 `cluster / HA` 从隐性需求提升为显式 roadmap 和可执行 spec，避免控制面、存储抽象、审批/审计/成本能力各自演进后难以收敛。

## What Changes

- 把 `PRDv6` 中的 `cluster / HA` 由 out-of-scope 调整为 planned，并补齐 `single-node` 与 `clustered active-active` 两类部署模型。
- 定义 active-active 数据面拓扑：`LB + indie workers + Postgres + Redis`，同一二进制支持启动 1 个或 N 个实例。
- 定义 shared-state cluster contract：审批、审计、成本分析、配置版本、节点心跳、drain 状态统一落在共享状态层。
- 定义 cluster boundary：`L-IPC / HOST-GUARD` 继续保持 node-local；cluster ingress 聚焦 `single-entry / L-HTTP / C-HTTPS` 与 control-plane / dashboard。
- 定义多节点 control-plane / dashboard 运维能力、部署前提和 phased rollout 计划。

## Capabilities

### New Capabilities
- `active-active-gateway-clustering`: 支持单二进制的 `single-node` 与 `clustered active-active` 两类部署模型，以及 LB / readiness / drain 语义。
- `shared-cluster-state`: 支持 cluster 模式下基于 `Postgres + Redis` 的共享审批、审计、成本、配置和节点状态存储/协调。
- `cluster-control-plane-operations`: 支持 multi-node control-plane 视图、节点注册/心跳、cluster 运维状态和 rollout / drain 操作语义。

### Modified Capabilities
- `unified-interception-observability`: 扩展统一观测模型，使 traffic / audit / cost 查询支持 `node_id`、deployment mode 和跨节点聚合。

## Impact

- Affected code:
  - `cmd/indie`, `internal/runner`, `internal/dashboard`, `internal/enterprise`, `internal/audit`, `internal/approval`, `internal/cost`, `internal/config`
  - planned new modules such as `cmd/control-plane`, `internal/cp/*`, and cluster-aware store abstractions
- APIs & protocol:
  - 新增/扩展 cluster registration、readiness / drain、approval propagation、multi-node dashboard APIs
- Storage:
  - 从本地 SQLite 为主扩展到 `single-node local mode + clustered shared-state mode`
  - `Postgres` 作为共享主存储，`Redis` 作为 cluster 协调与实时态前提
- Ops & security:
  - 需要 LB 参考部署、节点 identity、drain / restart 流程、cluster prerequisites 文档
