## Context

- 当前 indie 的产品基线是本地 sidecar / 单机安全网关：核心能力集中在 `cmd/indie`, `internal/runner`, `internal/dashboard`, `internal/policy`, `internal/audit`。
- `docs/prdv6.md` 现已明确两类部署模型：
  - `single-node`：当前基线，`Redis` 可选。
  - `clustered active-active`：规划中，支持口径要求 `LB + Postgres + Redis`。
- 现有 enterprise foundations 已经包含 control link、token manager、policy verifier、outbox 等 sidecar 基础，但没有真正的 control-plane server，也没有 shared-state cluster runtime。
- 已知约束：
  - `L-IPC / HOST-GUARD` 是 node-local 能力，不能被误设计成 cluster 全局入口。
  - 用户希望“像普通业务服务一样”，即同一二进制启动 1 个可用、启动 N 个也可用，尽量不依赖节点间直连通信。
  - `Redis` 在代码中不必第一阶段硬性强校验，但 cluster 设计和支持矩阵必须把它视为 required prerequisite。

## Goals / Non-Goals

**Goals:**
- 定义 single-node 与 clustered active-active 的统一运行模型和边界。
- 定义 cluster 模式下的共享状态 contract：审批、审计、成本、配置版本、节点心跳、rollout / drain 状态。
- 定义 control-plane / dashboard 在 multi-node 环境中的职责和观测面。
- 为后续实现提供分阶段任务拆解，确保 cluster/HA 在 control-plane 和 storage groundwork 之后落地。

**Non-Goals:**
- 本 change 不直接交付完整 cluster 实现代码。
- 不把 `L-IPC / HOST-GUARD` 变成跨节点透明入口。
- 不引入 SSO / RBAC / 多租户治理。
- 不在本 change 内承诺 Windows host-guard / transparent onboarding。

## Decisions

1. **采用“同一二进制 + 两类部署模型”而不是拆分产品线**
   - 决策：保持 `indie` 一个主二进制，支持 `single-node` 和 `clustered active-active` 两类拓扑。
   - 原因：降低运维复杂度，符合“启动 1 个可用、启动 N 个也可用”的目标。
   - 备选：拆成独立 gateway / control-plane / node-agent 三套不同产品。
   - 放弃原因：会抬高发布复杂度和认知成本，并打散现有 sidecar 产品基线。

2. **cluster 数据面采用 active-active workers + LB，而不是节点直连集群协议**
   - 决策：数据面统一通过 `LB/Nginx/Envoy -> indie workers`，节点之间不依赖自建 gossip、选主或 peer-to-peer 通信。
   - 原因：更接近企业常规业务服务部署方式，可靠性和可运维性更强。
   - 备选：自建节点通信与主从/成员协议。
   - 放弃原因：复杂度高，且不符合用户要求的“像业务服务一样部署”。

3. **cluster shared state 采用 `Postgres` 为权威存储、`Redis` 为协调与实时态前提**
   - 决策：`Postgres` 保存审批、审计、成本聚合、配置版本、节点注册等权威状态；`Redis` 承担 fanout、短期协调、缓存和分布式锁语义。
   - 原因：权威状态和实时协调用途不同，拆分后更稳定。
   - 备选：仅用 `Postgres`。
   - 放弃原因：实时 fanout、drain / approval / config invalidation 等协调路径会过度依赖轮询，无法达到 cluster 支持口径。

4. **`L-IPC / HOST-GUARD` 明确保持 node-local 边界**
   - 决策：v1 cluster 只把 `single-entry / L-HTTP / C-HTTPS` 作为 cluster ingress；`L-IPC / HOST-GUARD` 继续在节点本地拦截和观察。
   - 原因：这两条链路天然依赖本机 agent/runtime 与 OS 上下文。
   - 备选：强行做成 cluster 全局入口或跨节点聚合执行链路。
   - 放弃原因：会破坏原始执行语义，并显著提升跨节点一致性和安全复杂度。

5. **cluster 生命周期采用 `readiness -> drain -> exit`，而不是把本机 pid handoff 直接放大为 cluster 语义**
   - 决策：节点升级/重启在 cluster 中以 readiness 摘流、连接 drain、最终退出为主；本机 worker handoff 仅作为单节点平滑重启补充能力。
   - 原因：这是 active-active 服务在 LB 后更可靠的运维模型。
   - 备选：依赖本机 listener handoff 作为 cluster 主要升级机制。
   - 放弃原因：无法解决跨节点流量调度和 rollout 语义。

6. **cluster dashboard / control-plane 采用中心化运维面，而不是复用单机 dashboard 为唯一入口**
   - 决策：cluster 需要 dedicated control-plane / multi-node dashboard；单机 dashboard 继续保留，用于 node-local troubleshooting。
   - 原因：多节点状态、审批、统计、rollout 需要统一视图。
   - 备选：每个 worker 暴露自身 dashboard，再由人工拼装。
   - 放弃原因：运维不可扩展，也无法提供 cluster 级治理口径。

7. **观测模型扩展 `node_id / deployment_mode / cluster scope`，但保留原有 session/repo/api_key/model 主维度**
   - 决策：traffic / audit / cost 继续保留现有核心维度，同时增加 cluster 维度，支持跨节点汇总与节点级下钻。
   - 原因：用户已经围绕 `session_id / repo / api_key / model` 建立使用习惯，cluster 不应破坏这些主维度。
   - 备选：为 cluster 重新设计独立 analytics 模型。
   - 放弃原因：会割裂单机与集群产品体验。

## Risks / Trade-offs

- [Cluster 设计过早侵入单机路径] → 通过 deployment class 明确区分 single-node 与 cluster code path，保持单机默认行为不变。
- [`Postgres` / `Redis` 责任不清导致状态漂移] → 在 spec 中明确权威状态与协调状态边界，并为关键对象定义单一 source of truth。
- [把 node-local 能力错误纳入 cluster ingress] → 在 capability requirements 中明确 `L-IPC / HOST-GUARD` 边界，避免后续实现越界。
- [rollout / restart 语义与现有单机 graceful restart 冲突] → 把 cluster drain 作为更高层生命周期，单机 handoff 仅保留为节点内部优化。
- [multi-node dashboard 过早膨胀成重量级平台] → 先聚焦节点 inventory、审批、审计/成本汇总和 rollout status，延后租户/组织治理。

## Migration Plan

1. 更新 PRDv6 与状态矩阵，把 cluster/HA 从 out-of-scope 调整为 planned，并明确 single-node / cluster 两类支持口径。
2. 定义 capability specs：部署模型、shared-state contract、control-plane operations、observability delta。
3. 先实施 control-plane MVP、storage abstraction、Postgres support，为 cluster 打基础。
4. 在 shared-state groundwork 稳定后，再实现 cluster runtime：Redis coordination、node registry、drain/rollout、multi-node dashboard。
5. cluster 首版提供参考部署（LB + Postgres + Redis + N workers）和 rollback 路径；single-node 继续可独立运行。

## Open Questions

- cluster 首版是否只提供 `Nginx` 参考部署，还是同时给出 `Envoy` 样例？
- 审批实时 fanout 采用 `Redis pub/sub`、`Redis streams` 还是 `Postgres LISTEN/NOTIFY` 作为第一阶段实现？
- multi-node dashboard 是直接复用现有前端片段，还是在 `cmd/control-plane` 下单独整理静态资源？
- cluster 首版是否要求 request-level sticky session，还是只保证单连接落点不迁移？
