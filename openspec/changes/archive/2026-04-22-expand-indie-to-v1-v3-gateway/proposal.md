## Why

当前 indie 已具备本地 sidecar 的 MCP 工具调用治理能力，但 `prd.v1-v3.md` 定义的是更完整的全链路网关：L-IPC（stdio/MCP）、L-HTTP（本地正向代理）和 C-HTTPS（云 API 反向脱敏）。如果不把这三条链路纳入统一策略与审计，Agent 风险会在“未被接管的通道”上外溢，导致安全边界不完整。

## What Changes

- 新增三通道流量接入能力：支持 `stdio MCP`、`本地 HTTP/SSE`、`HTTPS CONNECT MITM` 的统一拦截与审计。
- 新增 `SSE 增量解析 + 代码准入` 流水线：对 AI 增量输出做片段拼接、规则检测与可配置阻断。
- 新增 `反向隐私脱敏`：在上游请求前做标识符混淆，下游响应后做可逆还原，并维护会话级映射表。
- 统一扩展配置与运行模型：证书管理、代理监听、最大报文限制、映射存储、审计字段扩展。
- 扩展交付里程碑为 `M1(v1) -> M2(v3) -> M3(v2)` 的渐进式落地路径与验收口径。

## Capabilities

### New Capabilities
- `multi-channel-traffic-interception`: 支持 L-IPC/L-HTTP/C-HTTPS 三类流量的统一接入、路由与策略评估。
- `sse-code-admission-control`: 支持 text/event-stream 增量捕获、片段缓冲、规则扫描与代码准入决策。
- `reverse-proxy-privacy-obfuscation`: 支持 CONNECT/TLS MITM、双向符号映射、请求脱敏与响应还原。

### Modified Capabilities
- None.

## Impact

- Affected code:
  - 新增/扩展 `internal/proxy`, `internal/mitm`, `internal/obfuscator`, `internal/interceptor/http`, `internal/interceptor/mcp`。
  - 扩展 `internal/policy`, `internal/audit`, `internal/config`, `internal/runner` 的多通道能力。
- APIs & protocol:
  - 增加本地 HTTP 代理入口与 HTTPS CONNECT 隧道处理；扩展 dashboard 审计维度（channel、direction、mask/unmask 状态）。
- Storage:
  - SQLite 新增/扩展 `symbol_maps` 与多通道审计字段；需要迁移策略与保留策略。
- Dependencies:
  - 引入解析与分析组件（如 tree-sitter 绑定或等价方案）以及证书签发/缓存依赖。
- Ops & security:
  - 新增本地 CA 信任引导、证书轮换、MaxBodySize 限制与异常降级策略（Fail-Closed/Fail-Open）。
