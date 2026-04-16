# indie Roadmap PRD

> 版本：v0.4.x（当前） -> v0.8.0（已承诺路线）
> 最后更新：2026-04-16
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
└── Control Plane（规划中，当前未实现服务端）
    ├── Sidecar 注册与状态管理
    ├── 策略签名与下发
    ├── 审计汇总与补传 ACK
    ├── 成本聚合与分析
    └── 合规视图与运营面板
```

### 1.3 核心概念

| 概念 | 定义 |
|------|------|
| Sidecar | 部署在开发者本地的 indie 进程，拦截 AI Agent 流量 |
| Channel | 流量通道：`L-IPC` / `L-HTTP` / `C-HTTPS` / `HOST-GUARD` |
| Control Plane | 集中管理服务，管理多个 sidecar 实例（当前仅规划） |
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

- [ ] `policy.default.yaml` 仍只有 4 条基础规则，不足以称为“企业级默认策略包”
- [ ] 尚无独立的 `indie policy validate` / `indie policy test` CLI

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

1. 默认策略包过薄，尚未达到企业默认可交付标准。
2. 策略验证 CLI 尚未落地。
3. Dashboard Settings 仍基于 `indie.yaml` 写回与重载，不是 SQLite 配置中心。
4. 控制面服务端尚未实现。
5. Nginx 式无缝双进程重载已进入实现，但当前仍有旧 worker 不退出、双实例残留风险，尚不能宣称完全完成。

---

## 三、Out of Scope：明确不做

以下方向在当前产品范围内明确不做，或至少不进入已承诺路线：

| 方向 | 状态 | 说明 |
|------|------|------|
| 集群化 / HA | 不做 | 当前产品以开发者本地 sidecar 与单机控制面为主，不引入多节点 HA 复杂度 |
| 企业 SSO / RBAC / 多租户治理 | 不做 | 当前阶段不做控制面多租户企业治理平台 |
| Windows 版 HOST-GUARD / 透明接入 | 不做 | 当前范围明确为 macOS / Linux |

说明：

- “不做集群/HA” 不等于“不做稳定重启”。
- 当前仍需要完成单机进程内的无缝重载/交接能力，以避免本地 Agent 会话被中断。

---

## 四、In Progress：正在收口的能力

### 4.1 无缝重启 / worker handoff

目标：实现类似 Nginx 的本机无缝交接模型。

当前状态：

- [x] 已有 restart API、handoff 状态跟踪与 replacement worker 启动逻辑
- [x] 已有相关测试与生命周期状态暴露
- [ ] 仍需解决旧 worker 退出不彻底、监听端口双实例残留问题

完成标准：

1. replacement worker 就绪前，旧 worker 不退出。
2. replacement worker 就绪后，旧 worker 进入 drain 并在可控时间内退出。
3. steady-state 下，同一配置只保留一个 active worker。
4. Dashboard Operations 明确展示 handoff 状态、replacement pid、drain 结果。

### 4.2 Traffic / Cost 可观测细节打磨

当前状态：

- [x] 已有统一 schema、分页、筛选、详情
- [x] 已具备 model/provider/repo/session/api_key 维度
- [ ] 仍需持续优化聚合 UI、排序、热点展示与交叉跳转体验

---

## 五、Planned：下一阶段路线

## 5.1 v0.5.0：Sidecar 硬化与默认交付标准

这是最近阶段的主目标。优先级高于控制面服务端。

### 5.1.1 策略规则扩充

当前仅 4 条 YAML 规则，不足以支撑企业默认交付。下一阶段需要补齐以下类别：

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

新增 CLI：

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

需补齐并沉淀到文档：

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

`v0.5.0` 必须把当前 restart handoff 收到可宣称可用的程度。

验收：

1. Dashboard 点击 Restart 不造成当前通过 indie 的 Codex / Claude Code 会话直接断开。
2. 不出现 steady-state 双 worker 常驻。
3. 端口占用、pid file、dashboard token 都能正确切换。

---

## 5.2 v0.6.0：控制面单机版（MVP）

在 sidecar 基座稳定后，进入控制面服务端实现。

范围：

- Sidecar 注册 / 心跳 / 在线状态
- 策略 CRUD + 签名 + 版本管理
- 审计批量接收 + ACK
- WebSocket 网关
- 健康检查与指标

说明：

- 当前 sidecar 侧 enterprise client 可以复用。
- 当前仓库中尚无 `cmd/control-plane` 与 `internal/cp/*` 服务端实现，需从零开始。

MVP 完成标准：

1. Sidecar 能与 control plane 建立稳定 WS 长连接。
2. Policy update 能验签并在 sidecar 生效。
3. Audit batch 能 at-least-once 上报并由控制面 ACK。
4. Dashboard 或 API 能看到 sidecar 在线状态与当前策略版本。

---

## 5.3 v0.7.0：控制面 Dashboard + 策略模板

在控制面 MVP 可用后，补齐运营面。

范围：

- Sidecar 管理页
- Policy 管理页
- Policy 模板 / 模板市场
- 服务端版 policy validate / test API
- 审计导出、过滤、跨 sidecar 查询

要求：

- 尽量复用 sidecar Dashboard 已验证的交互模型
- 不引入重量级前端构建链路，继续保持部署简单

---

## 5.4 v0.8.0：存储抽象与外部存储支持

目标：在不改变业务语义的前提下，抽象控制面存储层。

范围：

- SQLite 接口抽象
- PostgreSQL 实现
- 迁移脚本
- 数据一致性与回放策略

说明：

- 当前阶段不以“高并发控制面”作为目标
- 该阶段是为了增强可运维性与数据容量，不是为了做集群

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
| v0.4.x | 当前 | Sidecar 企业基线：拦截、审计、成本、Dashboard、HOST-GUARD、enterprise client foundations |
| v0.5.0 | 下一阶段 | Sidecar 硬化：策略扩充、策略 CLI、性能基线、配置治理、无缝重启收口 |
| v0.6.0 | 规划中 | 控制面单机版 MVP |
| v0.7.0 | 规划中 | 控制面 Dashboard + 策略模板 |
| v0.8.0 | 规划中 | 存储抽象 + PostgreSQL 支持 |

说明：

- 当前不再承诺“v1.0 = 集群 + HA + 多租户治理”。
- `v1.0` 的定义留待单机控制面与 sidecar 交付稳定后再定。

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

### 8.2 v0.5.0 额外验收要求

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

