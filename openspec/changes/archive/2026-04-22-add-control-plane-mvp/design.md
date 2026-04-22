## Context

- 当前仓库已经存在 `cmd/control-plane`, `internal/cp`, `internal/enterprise`, `internal/clusterstate` 的初始代码，但它们主要停留在 cluster overview / node inventory 的雏形。
- sidecar 侧已经具备：
  - `ControlLink` WebSocket 客户端
  - `TokenManager`
  - `PolicyVerifier`
  - `Outbox` 审计补传与 ACK 语义
- `docs/prdv6.md` 中 `v0.6.0` 的目标已经明确：sidecar 注册/心跳、策略 CRUD + 签名 + 版本管理、审计批量接收 + ACK、WebSocket 网关、健康检查与指标。
- 现有约束：
  - 本 change 聚焦 single-node control-plane MVP，而不是 multi-tenant 平台。
  - 要尽量复用 sidecar 侧已落地协议和存储抽象，避免重新发明一套不兼容协议。
  - 后续 cluster/HA 需要继续可演进，因此 API、消息模型、状态存储不能写死在 demo 级实现上。

## Goals / Non-Goals

**Goals:**
- 交付一个可运行的单机 control-plane 入口，能被 sidecar 通过 WebSocket 连接并维持心跳。
- 提供 sidecar registry、nodes inventory/detail、基本健康/就绪 API。
- 交付服务端策略版本闭环：draft -> validate/test -> sign -> publish -> sidecar ACK。
- 交付审计批量接收 + event-hash ACK，匹配 sidecar outbox 的 at-least-once 语义。
- 交付最小可用的 operations dashboard / API，支撑节点状态与最近发布动作可视。

**Non-Goals:**
- 不在本 change 内实现 RBAC、SSO、多租户治理。
- 不在本 change 内完成 cluster active-active rollout orchestration。
- 不在本 change 内做策略模板市场、复杂组织级审批流。
- 不要求 first release 同时做完整 PostgreSQL migration UX；只要求复用现有 shared-state 抽象并跑通 MVP。

## Decisions

1. **沿用 `cmd/control-plane` 单二进制入口，而不是新拆服务组合**
   - 决策：control-plane MVP 继续以单进程 HTTP + WebSocket server 交付。
   - 原因：更利于先收口协议和状态模型，避免“平台先拆碎、功能却没闭环”。
   - 备选：拆成独立 API server / WS gateway / ingest worker。
   - 放弃原因：当前规模不需要，且会放大部署复杂度。

2. **复用 sidecar 现有 enterprise 协议，而不是重新定义 control-link**
   - 决策：服务端围绕 `internal/enterprise` 当前的 token、control message、policy verifier、outbox ACK 语义补齐对应端实现。
   - 原因：sidecar 已经有可用 client foundations，服务端应与之对接而不是重新发明协议。
   - 备选：重新设计一套 control-plane 专属协议。
   - 放弃原因：会增加双边重构成本和不兼容风险。

3. **策略发布采用“服务端 validate/test + 版本化签名 + publish”闭环**
   - 决策：control-plane 维护策略草稿和发布版本；publish 前必须通过服务端 validate/test，产出签名版本后再下发。
   - 原因：本地 `indie policy validate/test` 已可复用，服务端应把它变成统一治理入口。
   - 备选：允许未校验策略直接发布。
   - 放弃原因：会把错误策略传播到所有 sidecar，违背治理目标。

4. **审计接收采用批量 ingest + event-hash ACK，而不是 request-level 同步确认**
   - 决策：control-plane 提供批量审计接收接口，ACK 粒度与 sidecar outbox 的 `event_hash` 对齐。
   - 原因：与现有 outbox 设计一致，天然支持幂等和补传。
   - 备选：逐条写入、逐条 ACK。
   - 放弃原因：效率差，且与现有 outbox 模型不匹配。

5. **MVP Dashboard 先聚焦 operations，而不是完整平台工作台**
   - 决策：control-plane UI 只覆盖节点 inventory/detail、最近策略版本、最近审计 ingest 状态、健康/就绪状态。
   - 原因：先满足运维闭环，再逐步扩展到 marketplace / org governance。
   - 备选：一开始做大而全 dashboard。
   - 放弃原因：会拖慢 MVP 收口，且当前用户最需要的是服务端闭环而不是大平台壳子。

## Risks / Trade-offs

- [协议两端理解不一致] → 先以现有 `internal/enterprise` 类型和测试为准，服务端实现必须复用同一消息语义。
- [策略发布链路过长导致 MVP 延误] → 明确只做 draft/validate/test/sign/publish/ack 最小闭环，不引入审批编排。
- [审计 ingest 与 shared-state 存储耦合过重] → 把 ingest API 和存储接口分层，先以 store abstraction 对接。
- [单机 control-plane UI 膨胀] → 只做 operations-focused 页面，复杂控制面能力延后。
- [已有雏形代码与新 spec 冲突] → 把现有实现视为起点，后续 `/opsx:apply` 按 spec 补齐或重构，不以现状为最终契约。

## Migration Plan

1. 先完成 OpenSpec proposal/design/specs/tasks，形成 apply-ready 的 milestone。
2. 在 `cmd/control-plane` 和 `internal/cp` 中补齐 HTTP API、WS endpoint、policy publish、audit ingest 入口。
3. 让 sidecar enterprise runtime 在配置指向 control-plane 时，可以完成注册/心跳/策略同步/审计 ACK。
4. 添加 control-plane 单元与集成测试，再补文档与启动示例。
5. 后续在 cluster/HA 变更中继续扩展为多节点 control-plane / shared-state 部署模型。

## Open Questions

- control-plane first release 的 access token 是沿用静态 token，还是补一层最小 refresh/token issue API？
- policy publish ACK 是按 node 维度确认，还是只要求“至少一个接收成功”即可标记已发布？
- control-plane Dashboard 是嵌入轻量静态 HTML，还是直接复用现有 dashboard 前端片段？
- audit ingest 是否需要 first release 就支持压缩批量上传，还是先保持普通 JSON batch？
