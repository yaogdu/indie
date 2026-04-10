

# 产品需求文档 (PRD)：indie 企业级安全网关

| **版本** | **日期**   | **状态**                   | **负责人**        |
| -------- | ---------- | -------------------------- | ----------------- |
| v1.0     | 2026-04-10 | 详细设计 (Detailed Design) | Backend Architect |

------

## 1. 项目概述 (Project Overview)

### 1.1 愿景

indie 旨在成为 AI Agent 时代的“零信任网关”。它通过在自主代理 (Autonomous Agents) 与物理系统 (MCP Servers) 之间建立一个高性能的**可编程安全层**，确保 AI 的每一个动作都**可预测、可审计、可止损**。

### 1.2 目标用户

- **企业 CTO/CIO：** 需要确保员工使用的 AI 工具不泄露商业机密且符合合规审计。
- **独立开发者：** 需要监控自己开发的 Agent 是否存在逻辑死循环或高额 Token 消耗。
- **安全运维 (DevSecOps)：** 需要像管理 API Gateway 一样管理 Agent 的权限。

------

## 2. 业务场景与价值 (Business Case)

### 2.1 核心场景

1. **隐私保护 (Privacy Guard)：** 自动识别并脱敏剪贴板 (CodePaste)、日志或数据库中的敏感数据。
2. **动作鉴权 (Action Authorization)：** 拦截 Agent 试图执行的危险指令（如：生产环境的 `DROP TABLE`）。
3. **人机协同 (HITL)：** 高风险操作自动挂起，并通过移动端（Webhook）申请人工确认。
4. **成本熔断 (Cost Circuit Breaker)：** 当任务消耗超过预设阈值（如 $1.00）时自动强杀。

### 2.2 核心价值

- **从“不敢给权限”到“受控给权限”。**
- **将 AI 的黑盒决策转化为结构化的审计记录。**

------

## 3. 功能设计 (Functional Requirements)

### 3.1 部署拓扑（固定）

- **形态：** 独立二进制 Sidecar（不做 SDK，不做云端网关）。
- **接入方式：** `indie exec -- [original_server_command]`。
- **接入成本：** 零代码侵入，仅替换 Agent 配置中的 MCP Server 启动命令。
- **数据边界：** 审计日志、策略文件、脱敏规则默认 100% 本地存储。

### 3.2 核心架构：三级防御流水线（动静分离）

| 层级 | 处理方式 | 核心逻辑 | 默认动作 |
| --- | --- | --- | --- |
| L1 静态层 | **同步阻断** | 命令黑名单、危险 SQL 关键词、路径白名单 | 命中即 `DENY` |
| L2 逻辑层 | **同步阻断** | 限流、DLP、RBAC/ABAC 鉴权、会话级累积行为分析 | 违规即 `DENY/APPROVE` |
| L3 语义层 | **异步审计** | 本地 SLM 意图偏离检测、风险打分 | 默认不阻塞主链路 |

- **L3 准实时熔断：** L1/L2 放行后，L3 在后台分析；若判定 Drift，立即撤销该 Session 后续权限并推送紧急告警。
- **切片攻击防护：** L2 评估必须结合最近 `5 分钟` SessionContext 累积特征（调用频次、工具序列、资源触达模式），防止通过多次小请求绕过检测。

### 3.3 策略模型（ABAC）

策略字段采用 `subject/resource/action/context/effect`：

- `subject`：Agent ID、用户角色、会话标签。
- `resource`：MCP Server 标识、Tool Name、路径范围。
- `action`：`READ/WRITE/EXECUTE/DELETE`。
- `context`：预算阈值、调用深度、时间窗口、环境标签（dev/prod）。
- `effect`：`ALLOW/DENY/APPROVE`。

冲突优先级：`DENY > APPROVE > ALLOW`（Deny-First）。

### 3.4 人机协同（HITL）

- 当策略返回 `APPROVE` 时，请求进入 `PENDING_APPROVAL`。
- 审批超时固定为 `60s`，超时策略为 `Default Deny`。
- 审批幂等要求：必须携带 `request_id + nonce`，重复点击只允许第一次生效。
- 时效性要求：审批到达时若请求已超时或已完成，返回“审批已过期”。

------

## 4. 关键技术指标 (Non-Functional Requirements)

### 4.1 性能与稳定性

- **转发延迟 (Latency)：** 同步路径（仅 L1/L2）核心处理时长 $P_{99} < 10ms$。
- **吞吐量 (Throughput)：** 单机部署支持每秒并发处理 $> 1000$ 个 MCP Tool Calls。
- **故障策略：** 默认 `Fail-Closed`（失败即拒绝），并在 `indie.yaml` 提供 `Fail-Open` 可配置开关。
- **降级策略：** 当 L3 或监控组件异常时，系统自动退化至 L1/L2 最小安全闭环。

### 4.2 安全与隐私

- **数据驻留：** 所有的审计日志、脱敏规则、策略文件必须支持 100% 本地存储，不得强制上云。
- **审计完备性：** 记录包含：Request ID, Timestamp, Agent Identity, Tool Name, Params, Gateway Decision。
- **Thought Trace 策略：** 默认不存全量推理，仅记录 DLP 脱敏后的意图摘要。
- **审计自清理：** 支持按保留时间（默认 `30 天`）或存储容量上限（默认 `5GB`）触发滚动清理；达到任一阈值即执行归档/删除。

### 4.3 监控开销约束

- **滚动窗口实现：** 采用分段计数（Striped/Sliding Counter）+ `atomic`，避免全局锁竞争。
- **采样步长：** 1 秒。
- **约束目标：** 指标计算对主链路 `P99` 额外开销 < 1ms。

------

## 5. 控制面板设计 (Admin Console)

### 5.1 策略管理器 (Policy Editor)

提供声明式配置界面：

- **模式切换：** `Observation Only` (只审计) / `Strict Mode` (严格拦截) / `Manual Approval` (人工审批)。
- **资源配额：** 设定单个 Session 的最大 Token 额度。

### 5.2 实时追踪视图 (The Timeline)

- **架构流图：** 自动渲染 `User -> Agent -> indie -> Target` 的调用时序图。
- **决策详情：** 点击任一被拦截的请求，展示具体的触发规则（例如：`Rule ID: SEC-001, Reason: Forbidden Path Access`）。
- **实时安全态势：** 展示 Tool Calls QPS、拦截率（每分钟）、待审批队列长度、平均审批响应时间（MTTA）。

指标口径（M1）：

1. **Tool Calls QPS：** `过去 10 秒窗口内进入 indie 的 Tool Call 总数 / 10`。  
   口径包含放行、拦截、待审批三类请求。
2. **拦截率（每分钟）：** `过去 60 秒窗口内被 DENY 的请求数 / 过去 60 秒窗口内 Tool Call 总数 * 100%`。  
   不包含超时取消的审批请求。
3. **待审批队列长度：** 当前时刻状态为 `PENDING_APPROVAL` 且未过期（未超过 60s 审批超时）的请求数。
4. **平均审批响应时间（MTTA）：** `过去 15 分钟内已完成审批请求的平均(approved_at - created_at)`，仅统计状态为 `APPROVED` 的请求。

刷新策略（M1）：

- **采样步长：** 1 秒。
- **前端刷新频率：** 1 秒（SSE 或 WebSocket 推送）。
- **窗口计算方式：** 使用滚动窗口（Rolling Window），避免整分钟跳变。

### 5.3 控制面板访问控制（Zero-Trust 默认）

- **默认监听：** Admin Console 仅监听 `127.0.0.1`。
- **远程访问：** 必须通过 `Access Token`（由 indie 本地签发）或 `SSH Tunnel`。
- **最小暴露原则：** 未显式配置前，禁止绑定 `0.0.0.0`。

------

## 6. 技术落地建议 (Technical Implementation)

- **后端语言：** **Golang** (利用协程处理高并发长连接)。
- **通信协议：** 完全兼容 **Model Context Protocol (MCP)** 规范。
- **本地存储：** SQLite（WAL 模式）记录审计流。
- **配置管理：** `indie.yaml` 支持热更新（`fsnotify` 或 `SIGUSR1` 触发重载）。

### 6.1 核心接口（internal/engine，M1 起步）

```go
type FailStrategy string

const (
    FailClosed FailStrategy = "fail_closed" // default
    FailOpen   FailStrategy = "fail_open"
)

type Decision string

const (
    Allow   Decision = "ALLOW"
    Deny    Decision = "DENY"
    Approve Decision = "APPROVE"
)

type PolicyEngine interface {
    Evaluate(ctx context.Context, req *ToolCall, session *SessionContext) (Decision, string, error) // reason/rule_id
}

type ApprovalEngine interface {
    CreatePending(ctx context.Context, req *ToolCall) (requestID string, nonce string, err error)
    WaitDecision(ctx context.Context, requestID string, timeout time.Duration) (Decision, error)
}

type SemanticEngine interface {
    SubmitAsync(ctx context.Context, req *ToolCall, resp *ToolResult) error
}

type MetricsEngine interface {
    Observe(event EventType)
}

type Interceptor struct {
    Policy       PolicyEngine
    Approval     ApprovalEngine
    Semantic     SemanticEngine
    Metrics      MetricsEngine
    FailStrategy FailStrategy
}

type SessionContext struct {
    SessionID          string
    WindowSeconds      int
    RecentToolCalls    int
    DistinctTools      int
    SensitiveHitCount  int
    ResourceTouchCount int
}
```

### 6.2 故障与逃生策略（Fail-Safe）

- `PolicyEngine` 异常：默认 `Fail-Closed`，按配置可切到 `Fail-Open`。
- `ApprovalEngine` 异常：按 `FailStrategy` 执行；默认拒绝。
- `SemanticEngine` 超时/异常：不阻塞当前请求，记录告警并可触发 Session 紧急熔断。
- 指标组件异常：降级为轻量计数，不阻断主链路。
- 生命周期协同：indie 退出时必须同步终止其托管的下游 MCP Server 进程，避免孤儿/僵尸进程；Linux 使用 `PR_SET_PDEATHSIG`，Windows 使用 `Job Objects`。

### 6.3 成本熔断（M2）

- **计量维度：** Task 级。
- **费率来源：** 启动后异步拉取 Price List；失败回退内置静态费率表。
- **触发公式：** `TotalCost = input_tokens * input_rate + output_tokens * output_rate`。
- **执行动作：** 超过预算阈值后，优先优雅终止下游；超时未退出则强制终止。

------

## 7. 路线图 (Roadmap)

1. **Phase 1 (M1)：** Sidecar 透明代理 + L1/L2 同步阻断（含 5 分钟会话累积特征）+ ABAC 基础策略 + SQLite WAL 审计（含自清理）+ 实时安全态势看板（QPS/拦截率/待审批队列/MTTA）+ 配置热更新 + Console 本地默认鉴权。
2. **Phase 2 (M2)：** HITL 审批流（幂等审批、60s 超时默认拒绝）+ 成本熔断 + 规则管理增强。
3. **Phase 3 (M3)：** 本地 SLM 异步语义审计 + Drift 准实时紧急熔断 + 多租户权限治理能力。

------

## 8. 本地 SLM 启动与验收（M3 补充）

### 8.1 推荐默认（OpenAI-Compatible）

- `semantic.llm_enabled=true` 时，默认通过 OpenAI-Compatible Chat Completions 协议访问本地 SLM。
- 示例配置：
  - `llm_endpoint: http://127.0.0.1:11434/v1/chat/completions`
  - `llm_model: qwen2.5:3b-instruct`
  - `llm_timeout_ms: 800~1200`
  - `llm_min_heuristic_score: 2`
  - `llm_score_weight: 1`

### 8.2 快速验收命令

- 基础冒烟（不依赖本地 SLM）：
  - `make smoke-all`
- 启用本地 SLM 的语义冒烟：
  - `make smoke-slm`
  - 可选环境变量：`SLM_ENDPOINT`、`SLM_MODEL`、`SLM_API_KEY`

说明：

- `smoke-slm` 会先探测本地 SLM endpoint 可用性；若不可达或协议不兼容，脚本输出 `SKIP` 并退出，不影响其他 CI 校验项。
- `smoke-slm` 通过“首个高风险调用 + 后续调用被 Session 熔断”验证 L3 异步审计链路。

------

**[Backend Architect 批注]：**

这份 PRD 避开了过于虚幻的 AI 概念，回归到**拦截器、网关、权限控制、状态机**这些硬核后端理念。这种“卖铲子”的思路在企业生产环境中最容易落地，因为任何 CTO 都无法拒绝一个能让他们“睡得着觉”的 Agent 监控系统。
