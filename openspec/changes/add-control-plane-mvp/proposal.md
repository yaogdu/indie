## Why

`indie` 已经具备 sidecar、本地 dashboard、enterprise client foundations 和 cluster/shared-state 的底座，但 `PRDv6` 里 `v0.6.0` 的 control-plane MVP 仍没有形成独立、可执行的变更闭环。现在需要把“已有零散雏形 + 已有 sidecar client 能力”收敛成正式 milestone，避免服务端 API、WebSocket 控制链路、策略发布、审计回传各自演进后再次失配。

## What Changes

- 补齐 `cmd/control-plane` 的 MVP 交付范围：认证、健康检查、节点注册/心跳、节点 inventory/detail、控制链路 WebSocket、策略版本发布、审计批量接收与 ACK。
- 复用现有 `internal/enterprise` 的 control-link、policy verifier、outbox 语义，定义 control-plane 侧对应协议与 API。
- 把“策略 validate/test -> 版本化 -> 签名 -> 发布 -> sidecar ACK”变成明确的服务端闭环，而不是仅停留在本地 CLI。
- 提供单机 control-plane Dashboard / API 视图，面向 sidecar 注册状态、健康、最近配置/策略版本、审计接收状态做统一运维。
- 为后续 cluster/HA 留出边界：本 change 聚焦单机 control-plane MVP，不在这里完成多租户、模板市场、完整 cluster rollouts。

## Capabilities

### New Capabilities
- `control-plane-websocket-control-link`: control-plane 接收并维护 sidecar 的鉴权 WebSocket 控制链路，支持心跳、断线重连和消息下发。
- `control-plane-sidecar-registry`: control-plane 维护 sidecar 注册/心跳/在线状态，并提供 inventory/detail API。
- `control-plane-policy-publish`: control-plane 支持策略草稿、校验/测试、版本化、签名和向 sidecar 发布。
- `control-plane-audit-ack-ingest`: control-plane 接收 sidecar 批量审计回传，并按 event hash ACK，支撑 at-least-once outbox 补传。
- `control-plane-operations-dashboard`: control-plane 提供单机 Dashboard / API，用于统一查看节点、策略发布状态和审计接收状态。

### Modified Capabilities
- None.

## Impact

- Affected code:
  - `cmd/control-plane`
  - `internal/cp/*`
  - `internal/enterprise/*`
  - `internal/clusterstate/*`
  - `internal/config/*`
- APIs & protocol:
  - new control-plane HTTP APIs for nodes, policies, audit ingest, and health
  - new/expanded WebSocket contract for sidecar control link
- Storage:
  - uses shared-state abstractions already present in repository, with single-node MVP able to run against configured shared-state backend
- Ops & security:
  - introduces control-plane access token handling, policy signing/publish flow, and audit ingest ACK semantics
