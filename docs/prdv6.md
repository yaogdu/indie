# indie Roadmap PRD

> 版本：v0.9.0（当前）
> 最后更新：2026-04-19
> 文档定位：Roadmap PRD。区分 `Current`（已实现）、`In Progress`（进行中）、`Planned`（规划中）、`Out of Scope`（明确不做）。
> 备份说明：误改前原文保留在 `docs/prdv6.recovered.md`。

---

## 一、产品定义

### 1.1 产品定位

indie 是部署在开发者本地的 AI Agent 安全网关（Sidecar）。

它的目标不是替代 Agent，而是在 Agent 与本地系统、代码仓库、外部模型服务之间加一层可控、可审计、可计费、可降级的执行边界。

当前产品的核心价值分为三类：

- **安全管控**：阻止 AI 执行危险操作，例如删除文件、提权、外传敏感数据、写入持久化入口。
- **审计合规**：记录所有 AI 行为的完整链路，支持哈希链验真、分页检索、导出与回放定位。
- **成本治理**：控制 AI API 调用预算，并按 `session_id / repo / api_key / model` 维度归因。

### 1.2 架构概览

```text
开发者终端
├── indie sidecar（当前已实现）
│   ├── L-IPC：stdio / MCP / tool call 拦截
│   ├── L-HTTP：本地 HTTP 入口 / 单入口路由
│   ├── C-HTTPS：CONNECT 代理（可选 MITM body 检查）
│   ├── HOST-GUARD：本地主机操作拦截（macOS / Linux）
│   ├── Audit + Cost + Semantic + Dashboard
│   └── Enterprise Client Foundations（控制链路 / Outbox / 验签 / 资产缓存）
│
企业内网 / 云端
└── Control Plane（当前已实现多实例 HA）
    ├── Sidecar 注册与状态管理
    ├── 策略签名与下发（leader-gated publish）
    ├── 审计汇总与补传 ACK
    ├── 成本聚合与分析
    ├── HA 实例/leader/session 可见性
    └── 合规视图与运营面板
```

### 1.2.1 部署形态

| 部署形态 | 状态 | 核心依赖 | 说明 |
|----------|------|----------|------|
| Single-node | Current | `indie` + 本地存储（默认 SQLite） | 当前产品基线；单机可运行，`Postgres / Redis` 均可选 |
| Clustered active-active | Current | `LB/Nginx/Envoy + indie workers + Postgres + Redis` | 同一二进制支持启动 1 个或 N 个实例；cluster 支持口径已通过 contract 校验、参考部署资产与 control-plane/operator 校验脚本收口 |

约束：

- `single-entry / L-HTTP / C-HTTPS` 是 cluster 数据面主入口。
- `L-IPC / HOST-GUARD` 继续保持 node-local，不作为 v1 cluster 的全局入口能力。
- cluster 设计优先采用“共享状态 + 无节点直连依赖”的模式；节点协调通过 `Postgres / Redis` 完成，而不是自建 gossip/选主协议。

### 1.3 核心概念

| 概念 | 定义 |
|------|------|
| Sidecar | 部署在开发者本地的 indie 进程，拦截 AI Agent 流量 |
| Channel | 流量通道：`L-IPC` / `L-HTTP` / `C-HTTPS` / `HOST-GUARD` |
| Control Plane | 集中管理服务，管理多个 sidecar 实例，并支持多实例 control-plane HA |
| Policy | 安全策略，包含 `ALLOW / APPROVE / DENY` 规则 |
| Audit Event | 一次拦截/放行的完整记录，含哈希链信息 |
| Session | 一次 AI 对话会话，包含多个 tool call / request |
| Triad | Payload(A) + Resource(B) + Egress(C) 三维风险评分 |
| Intercept Only | 降级模式：允许读与日志，阻止写、执行、外连 |

### 1.4 文档边界

本文档不再把“当前代码状态”和“未来 roadmap”混写。

- `Current`：必须已经在当前仓库中存在、可运行、可验证。
- `In Progress`：已开始实现，但稳定性或交付口径未完全收敛。
- `Planned`：有明确设计方向，但当前代码中尚未完成。
- `Out of Scope`：在当前产品范围内明确不做。

---

## 二、Current：已实现能力基线

本节以以下内容为基线：

- `docs/FEATURES_IMPLEMENTED.md`
- `openspec/specs/transparent-agent-onboarding/spec.md`
- `openspec/specs/unified-interception-observability/spec.md`
- `openspec/specs/host-guard-non-invasive-interception/spec.md`
- 当前 `cmd/indie` 与 `internal/*` 代码实现

### 2.1 运行形态

- [x] CLI 入口：`indie exec --config ./indie.yaml -- <child command>`
- [x] Token 生成：`indie token [--bytes 32]`
- [x] 子进程生命周期托管
- [x] 支持 `auto / openai_compatible / claude_code` 混合协议识别
- [x] 启停/状态/日志脚本：`scripts/indie_start.sh`、`indie_stop.sh`、`indie_restart.sh`、`indie_status.sh`、`indie_logs.sh`

### 2.2 通道与接入

| 通道 | 状态 | 说明 |
|------|------|------|
| L-IPC | 已实现 | stdio / MCP / tool call 拦截 |
| L-HTTP | 已实现 | 本地 HTTP 入口、单入口路由 |
| C-HTTPS | 已实现 | CONNECT 代理、可选 MITM body 检查 |
| HOST-GUARD | 已实现 | 本地主机事件归一化拦截，macOS / Linux only |
| Single Entry | 已实现 | 统一入口路由，支持 OpenAI-compatible / Claude Code 识别 |

### 2.3 策略与风险引擎

当前已具备：

- [x] YAML 策略文件 + ABAC 风格字段匹配
- [x] `ALLOW / APPROVE / DENY` 决策模型
- [x] P0 硬黑名单短路
- [x] P1 Triad 聚合评分（120s 窗口，`2/3 => R4 deny`，`1/3 => R3 approve`）
- [x] Session 聚合防切片攻击
- [x] HOST-GUARD 共享同一策略级联
- [x] `INTERCEPT_ONLY` 降级模式

当前明确不足：

- [x] `policy.default.yaml` 已扩充为覆盖文件破坏、数据外传、权限提升、持久化、破坏性数据库操作的默认策略包
- [x] 已提供 `indie policy validate` / `indie policy test` CLI，支持场景库回归与单 payload 测试

### 2.4 HITL 审批

- [x] `APPROVE` 请求进入 pending 队列
- [x] Dashboard 支持 `ALLOW / DENY`
- [x] 审批状态持久化到 SQLite
- [x] 审批幂等保护（nonce）
- [x] 超时拒绝 / 持久 pending 配置
- [x] 飞书 Webhook 通知

### 2.5 审计、可观测与导出

- [x] SQLite WAL 审计落盘
- [x] 哈希链完整性校验
- [x] 审计导出（NDJSON）
- [x] 审计保留策略（retention / 最大容量）
- [x] Traffic Logs 与 Audit Timeline 分页、筛选、详情查看
- [x] 统一观测核心字段：`request_id / session_id / channel / action / decision / reason / repo / timestamp`
- [x] 扩展字段：`provider / target / path / request preview / response preview / model`

### 2.6 成本治理

- [x] Session 级成本累计与预算熔断
- [x] `pricing.json` + 远程费率同步
- [x] `session_id / repo / api_key / model` 四维归因
- [x] Dashboard 成本面板与 Cost Analytics
- [x] 重启后从审计恢复成本聚合

### 2.7 语义漂移与 SSE

- [x] 异步语义引擎
- [x] 静态规则评分 + 会话聚合封禁
- [x] 可选本地 LLM/SLM 加权评分
- [x] SSE 流式分析器（`ALLOW / ALERT / DENY`）

### 2.8 Dashboard

当前 Dashboard 已具备企业可用的基础操作面：

- [x] 登录与 token 鉴权
- [x] Overview / Operations / Pending Approvals / Audit Timeline / Traffic Logs / Semantic Alerts / Approval History / Settings
- [x] Channels 开关与状态可视
- [x] Cost Sessions / API Keys / Repo 聚合视图
- [x] Traffic Logs 详情弹窗、preview、筛选、分页
- [x] Restart Service 入口
- [x] `/metrics` Prometheus 暴露

### 2.9 Enterprise Client Foundations（Sidecar 侧）

当前 sidecar 侧已具备控制面对接基础能力，但**控制面服务端尚未实现**：

- [x] ControlLink（WebSocket + TLS）客户端
- [x] TokenManager（access/refresh）
- [x] PolicyVerifier（Ed25519 / RS256）
- [x] Outbox（审计缓冲，at-least-once）
- [x] AssetCache
- [x] BYO CA / KMS signer 边界
- [x] Device UUID / enterprise identity 基础能力

### 2.10 自动化与验收脚本

当前已具备：

- [x] `make check-full`
- [x] `make check-scenarios`
- [x] `make walkthrough-p0`
- [x] `make walkthrough-host-guard`
- [x] `make walkthrough-dashboard-full`
- [x] 多个 `fault_*.sh` 故障注入脚本

### 2.11 Current 已知问题

以下问题不影响“能力存在”，但影响“产品完成度”：

1. 控制面配置治理当前仍以 `indie.yaml + runtime version store` 为主，不是独立的共享配置中心。
2. control-plane Dashboard 仍需继续打磨跨视图联动、聚合排序与多节点运维体验。
3. multi-instance control-plane 当前采用 `shared SQL + Redis coordination + leader-gated write`，不是更重型的专用一致性配置系统。

---

## 三、Out of Scope：明确不做

以下方向在当前产品范围内明确不做，或至少不进入已承诺路线：

| 方向 | 状态 | 说明 |
|------|------|------|
| 企业 SSO / RBAC / 多租户治理 | 不做 | 当前阶段不做控制面多租户企业治理平台 |
| Windows 版 HOST-GUARD / 透明接入 | 不做 | 当前范围明确为 macOS / Linux |

说明：

- `cluster / HA` 当前已经同时覆盖 worker active-active 与 control-plane HA 两层能力。
- 当前仍未进入 `Current` 的方向，集中在企业治理（SSO/RBAC/多租户）与 Windows 平台扩展，而不是 cluster/control-plane HA 本身。
- 单机无缝重载/交接与 cluster `readiness -> drain -> exit` 已分别在单机与集群语义下收口。

---

## 四、已收口能力与持续打磨

### 4.1 无缝重启 / worker handoff

状态：`v0.5.0` 已完成单机 Nginx 式 handoff 收口。

- [x] replacement worker 就绪前，旧 worker 不退出
- [x] replacement worker 接管后，旧 worker 进入 drain 并退出
- [x] steady-state 下，同一配置回到单 active worker / listener 集
- [x] Dashboard Operations 暴露 handoff 状态、replacement pid、drain 结果
- [x] Dashboard token、pid file、listener 状态与成本聚合在重启后保持可见

说明：

- 这是单机双进程短时交接，不是 cluster HA。
- 当前剩余的是观测 UI 持续打磨，而不是交付阻塞项。

### 4.2 Traffic / Cost 可观测细节打磨


当前状态：

- [x] 已有统一 schema、分页、筛选、详情
- [x] 已具备 model/provider/repo/session/api_key 维度
- [ ] 仍需持续优化聚合 UI、排序、热点展示与交叉跳转体验

---

## 五、已完成的 v0.5.0 与后续路线

## 5.1 v0.5.0：已完成的 Sidecar 硬化与默认交付标准

该里程碑已经完成，并构成当前 sidecar 默认交付标准。

### 5.1.1 策略规则扩充

默认策略包已补齐以下类别，并配套正例 / 反例 / 绕过回归：

| 类别 | 示例 | 优先级 |
|------|------|--------|
| 文件系统破坏 | `rm -rf`、`mkfs`、覆写关键文件、`chmod 777` | P0 / P1 |
| 代码/数据泄露 | 读取私钥、读取凭证、打包敏感目录、未知域名外传 | P0 / P1 / Triad |
| 权限提升 | 反弹 shell、管道执行、动态执行代码、`sudo` | P0 / P1 |
| 持久化 | crontab、启动项、systemd、hosts 修改 | P1 |
| 数据库操作 | `drop table`、`drop database`、`truncate table`、批量 delete/update | P0 / P1 |

验收要求：

1. 每个新增规则必须有正例、反例、绕过测试。
2. 默认策略包达到“不开箱裸奔”的最低企业标准。
3. `make check-full` 保持通过。

### 5.1.2 规则验证工具

已落地 CLI：

```bash
indie policy validate --file policy.default.yaml
indie policy test --file policy.default.yaml
indie policy test --file policy.default.yaml --payload "rm -rf /tmp"
```

目标：

- YAML 结构校验
- 正则编译校验
- 规则冲突 / 冗余分析
- 场景库批量测试
- 输出覆盖率报告

### 5.1.3 性能基线

已补齐并沉淀到文档：

| 指标 | 目标 |
|------|------|
| P0 拦截延迟 | < 10ms |
| Triad 评分延迟 | < 5ms |
| 内存占用 | < 50MB |
| 并发 session 支持 | > 100 |
| 审计写入延迟 | < 2ms |

交付物：

- `make perf-baseline`
- `docs/PERFORMANCE_BASELINE.md`
- Benchmark 与基线数据留档

### 5.1.4 配置管理重构

目标不是“为了 DB 而 DB”，而是解决三个真实问题：

1. 配置修改缺少历史版本与回滚
2. Dashboard 写文件有竞态风险
3. 后续控制面下发配置无法与本地持久层统一

优先方案：

- 引入 SQLite-backed runtime config 或等价持久化方案
- 至少实现：版本历史、回滚、watcher、热更新字段分类
- 若一步到位成本过高，可先做“历史 + 回滚”，再演进到全量配置表

### 5.1.5 单机无缝重启收口

当前 restart handoff 已收口到可宣称可用的程度。

已验收标准：

1. Dashboard 点击 Restart 不造成当前通过 indie 的 Codex / Claude Code 会话直接断开。
2. 不出现 steady-state 双 worker 常驻。
3. 端口占用、pid file、dashboard token 都能正确切换。

---

## 5.2 v0.6.0：控制面单机版（MVP）

本里程碑已完成，当前仓库已交付控制面单机版 MVP。

范围：

- Sidecar 注册 / 心跳 / 在线状态
- 策略 CRUD + 签名 + 版本管理
- 审计批量接收 + ACK
- WebSocket 网关
- 健康检查与指标

说明：

- sidecar 侧 enterprise client 已复用到控制面链路。
- 当前仓库已交付 `cmd/control-plane` 与 `internal/cp/*` 服务端实现。
- 详细运维说明见 `docs/CONTROL_PLANE_MVP.md`。

MVP 完成标准：

1. Sidecar 能与 control plane 建立稳定 WS 长连接。
2. Policy update 能验签并在 sidecar 生效。
3. Audit batch 能 at-least-once 上报并由控制面 ACK。
4. Dashboard 或 API 能看到 sidecar 在线状态与当前策略版本。

---

## 5.3 v0.7.0：控制面 Dashboard + 策略模板

本里程碑已完成，当前仓库已交付控制面运营面。

范围：

- Sidecar inventory / detail 管理页
- Policy workbench（draft / validate / test / publish）
- 内置 policy 模板 catalog
- 审计导出、过滤、跨 sidecar 查询
- 控制面自身 Settings / config version / rollback 治理
- Overview / Sidecars / Policies / Audit / Settings 五大控制面视图

说明：

- 继续复用 sidecar Dashboard 已验证的左导航 + panel 交互模型
- 保持 Go 服务端渲染 HTML + inline JS，不引入额外前端构建链路
- 模板资产存放于仓库内 `internal/cp/policy/templates/`
- 审计查询与导出复用 shared audit store，不新增第二套 control-plane 专属审计存储

完成标准：

1. Dashboard 可在 `Overview / Sidecars / Policies / Audit / Settings` 之间切换。
2. `/api/v1/sidecars` 支持 health / repo / version / publish status 等过滤，且 detail 可返回最近 audit / cost 上下文。
3. `/api/v1/policies/templates/*` 可 preview 模板并创建 draft，且模板可直接走 validate / test / publish。
4. `/api/v1/audits/query` 与 `/api/v1/audits/export` 可完成跨 sidecar 查询和导出。
5. `/api/v1/settings`、`/api/v1/config/versions`、`/api/v1/config/rollback` 可完成控制面配置查看、版本追踪与回滚。

---

## 5.4 v0.8.0：Cluster Shared-State / Deployment Contract

本里程碑已完成，当前仓库已交付 cluster deployment contract 的收口能力。

已交付：

- worker 节点注册元数据已补齐 shared-state driver、coordination driver、supported topology 与 support warnings
- control-plane 新增 `/api/v1/cluster/contract`，聚合节点状态、拓扑支持、配置收敛、策略下发收敛与 warning
- control-plane dashboard 新增 `Contract` 视图，支持按 cluster 直接查看 deployability / convergence / node drill-down
- `scripts/check_cluster_support.sh` 已升级为默认校验 control-plane contract，并支持 `config/policy/stale/node-count` 阈值
- cluster deployment 文档与验收步骤已切换到 contract 口径；无控制面时仍可显式回退到 `--scope node-local`

说明：

- 存储抽象、PostgreSQL shared-state、Redis coordination、参考部署资产已经进入当前代码基线。
- 本阶段把“可部署”从文档描述提升为 control-plane/operator 可验证的契约，而不是继续停留在静态说明。

---

## 5.5 v0.9.0：Control-Plane HA / Multi-Instance Governance

状态：`Current`

该里程碑已经完成，control-plane 现已具备在共享 `Postgres/SQLite runtime state` 与 `Redis/memory coordination` 之上的多实例 HA 运行语义。

范围：

- 多 control-plane 实例的共享状态与 failover 口径
- control-plane 侧的配置一致性、只读/写入角色与运维边界
- control-plane restart / rollout 编排与 operator runbook
- 对 cluster contract、policy publish、audit ingest 的多实例安全语义补强

设计原则：

- worker cluster 继续沿用“共享状态 + 无节点直连依赖”的模式
- control-plane HA 只解决治理面可用性，不改变 sidecar/worker 的 node-local 拦截边界
- `Redis` 在 worker cluster 支持口径中仍视为必备前提

完成标准：

1. control-plane 启动 1 个实例时继续保持原有单实例能力。
2. 启动 N 个 control-plane 实例时，通过 coordinator 维护 leader lease、instance presence、control-link session ownership 与 publish handoff。
3. mutating API 在非 leader 实例上返回显式非可写响应，Dashboard 可看到当前 leader、实例列表、session totals 与 warnings。
4. operator 文档能够明确区分 worker active-active 与 control-plane HA 两层部署语义。

---

## 六、Deferred：延后评估项

以下方向不进入当前已承诺版本，但保留未来重新评估空间：

| 方向 | 当前结论 |
|------|----------|
| 行为基线 / 安全智能体 | 延后，需在控制面单机版稳定后再评估 |
| 合规报表中心 | 延后，不进入当前已承诺里程碑 |
| 更强的 MITM 证书分发体验 | 延后，先把本地可用性与可观测性做稳 |

---

## 七、版本路线图

| 版本 | 定位 | 核心目标 |
|------|------|---------|
| v0.4.x | 已完成 | Sidecar 企业基线：拦截、审计、成本、Dashboard、HOST-GUARD、enterprise client foundations |
| v0.5.0 | 已完成 | Sidecar 硬化：策略扩充、策略 CLI、性能基线、配置治理、无缝重启收口 |
| v0.6.0 | 已完成 | 控制面单机版 MVP |
| v0.7.0 | 已完成 | 控制面运营面：Dashboard + 策略模板 + 配置治理 |
| v0.8.0 | 已完成 | Cluster shared-state / deployment contract 收口 |
| v0.9.0 | 当前 | Control-plane HA / multi-instance governance |

说明：

- 当前 `cluster/HA` 已包含 worker active-active 与 control-plane HA 两层能力。
- `v1.0` 的定义留待 control-plane 与 cluster shared-state 路线收敛后再定。

---

## 八、测试与验收策略

### 8.1 当前自动化基线

| 类型 | 命令 / 脚本 | 说明 |
|------|-------------|------|
| 单元测试 | `go test ./...` | 模块级逻辑 |
| 集成测试 | `go test ./internal/integration -count=1` | 端到端链路 |
| 回归矩阵 | `make check-scenarios` | 多场景自动化 |
| 快速验收 | `make walkthrough-p0` | P0 路径 |
| HOST-GUARD 验收 | `make walkthrough-host-guard` | 本机拦截路径 |
| Dashboard 验收 | `make walkthrough-dashboard-full` | UI / API 联动 |
| 故障注入 | `scripts/fault_*.sh` | 策略、定价、控制链路等 |

### 8.2 v0.5.0 已完成验收项

1. `policy.default.yaml` 规则数与覆盖类别达到目标。
2. `indie policy validate/test` CLI 可用。
3. `make perf-baseline` 可产出基线报告。
4. 重启后不出现双 worker 常驻。
5. Dashboard、Traffic、Audit、Cost 三个视图对同一请求能完成关联定位。

### 8.3 控制面阶段验收要求

1. Sidecar 注册、心跳、重连路径可自动化测试。
2. `policy.update` 下发到 sidecar 生效延迟 < 5s。
3. 审计补传成功率 > 99.9%。
4. 控制面服务端所有关键 API 都有单元测试 + 集成测试。
5. `v0.7.0` 的 sidecar filter / template catalog / audit query-export / dashboard rendering、`v0.8.0` 的 cluster contract API / dashboard / operator validation script，以及 `v0.9.0` 的 control-plane leader gating / publish handoff / HA dashboard API，均已纳入自动化回归。

---

## 九、文档维护规则

后续更新本 PRD 时，必须遵守以下规则：

1. 不把 roadmap 当成已实现能力写进 `Current`。
2. 不把已否决范围重新写回承诺路线图。
3. 新增功能必须同时更新：
   - `docs/FEATURES_IMPLEMENTED.md`
   - 对应 `openspec/specs/*`
   - 本 PRD 的 `Current / In Progress / Planned` 状态
4. 对存在争议或未完全稳定的能力，使用 `In Progress`，不要直接标记为完成。
