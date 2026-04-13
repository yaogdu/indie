# indie 企业级 AI Agent 安全网关 PRD (V4.0-Enterprise)

版本说明：
- 本文档作为 `v1-v3` 之后的连续版本，统一定义为 `v4.0` 企业版基线。

## 1. 产品定位

`indie` 是一款面向企业开发环境的分布式 AI Agent 安全网关。通过部署在开发者本地的 Sidecar（执行面）与内网 Control Plane（控制面），实现对 AI Agent（Claude Code、Cursor、MCP Server 等）行为的实时审计、风险拦截、成本治理与合规控制。

## 2. 核心架构与通信（Agent-Side Mesh）

### 2.1 V4.0 控制面边界

V4.0 首版控制面只做三件事：
- 策略下发。
- 审计汇总。
- 资产同步（内网域名/网段清单）。

不在 V4.0 范围：
- 审批中转。
- 组织权限与 SSO。

### 2.2 连接模型

- Sidecar 主动长连 Control Plane。
- 通信协议：`WebSocket + TLS 1.3`。
- 目标：兼容企业内网防火墙并支持双向实时通知。
- 鉴权形态：`Token + TLS`（不采用 mTLS 作为 V4.0 默认）。
- Token 生命周期：
  - Access Token：短期票据，默认 24 小时自动刷新。
  - Refresh Token：首次注册下发，长期保存于系统安全存储（如 Keychain）。

### 2.3 离线模式

- 控制面不可用时进入本地缓存模式。
- 使用最近一次有效策略继续运行（无限期离线可用）。
- 审计先本地缓冲，恢复后异步补传。
- 资产清单冲突规则：Control Plane 版本绝对优先覆盖本地缓存。
- 资产清单 TTL：默认 12 小时；重连后若版本不一致，立即触发增量同步。

## 3. 身份与策略体系

### 3.1 身份主键

- User：Email（来自本地配置或 SSO 映射）。
- Device：Hardware UUID（具备稳定持久化）。
- Repo：Git Remote URL。
- Agent：Binary Hash + Name。

Subject 定义：`User + Device` 联合体。

### 3.2 Device UUID 生成与持久化

- 首选：基于稳定硬件指纹生成设备标识。
- Fallback：硬件指纹不可用或在容器/虚机环境不稳定时，首次安装生成随机 UUID。
- 持久化：加密保存到系统受保护路径（如 Keychain 或受限系统目录），确保重装/升级后保持一致。

### 3.3 策略优先级

固定为：
- `Global Deny > Local Deny > Global Approve > Local Approve`。

### 3.4 策略包签名与版本控制

- Sidecar 在启动与热更新时必须先验签再加载策略。
- 支持策略版本号与回滚。
- V4.0 强制签名校验；灰度发布能力放到 V4.5。
- 防重放要求：
  - 时钟漂移容忍：`±30s`。
  - 若漂移超过阈值，记录 `CLOCK_SKEW_WARN` 并上报控制面异常。
  - 每个策略包必须包含唯一 `jti`（或等价递增序列号），Sidecar 仅接受新版本，拒绝降级重放。

策略包元数据采用固定签名 Schema（JWS-like）：
- `alg`
- `kid`
- `version`
- `issued_at`
- `expire_at`
- `payload`
- `signature`

## 4. 风险判定与合规管控

### 4.1 Triad 风险引擎

- P0：硬黑名单（反弹 shell、破坏命令、已知 exploit）即刻熔断。
- P1：Triad 三角模型。
- A（Payload）：危险载荷特征。
- B（Resource）：敏感资源（`.env`、`/etc`、Keychain、核心数据库等）。
- C（Egress）：异常出口（未知域名、非标准端口、隐蔽隧道）。

判定规则：
- 120 秒窗口内 `2/3` 命中 => `R4 Deny`。
- 120 秒窗口内 `1/3` 命中 => `R3 Approve`。

### 4.2 Egress 归一化

- 采用内嵌公共后缀库（PSL）做 eTLD+1 归一化。
- 离线时使用本地缓存 PSL 版本。
- PSL 更新随 Sidecar 版本或策略包升级。

### 4.3 Pre-flight 静态扫描

- 模式：同步阻断（针对关键写操作）。
- 超时阈值：`2000ms`。
- 默认超时策略：`fail-open`，并记录高危审计事件。

防滥用熔断：
- 10 分钟内连续超时 5 次触发熔断。
- 熔断后临时切换 `fail-closed` 持续 300 秒，再尝试恢复。

### 4.4 语义漂移监测

- 本地 SLM 推理为主，控制面采样为辅。
- 不全量上报 Thought Trace。
- 本地推理延迟预算：`< 50ms`，超时则跳过本次语义评估。

### 4.5 MITM 与证书模型

- 采用 BYO CA（企业现有 PKI）模式。
- 支持导入企业根/中间证书链，避免自建 CA 信任成本。
- 私钥托管红线：
  - 禁止在开发者磁盘以明文或可逆加密形式落地 CA 私钥。
  - 私钥操作必须通过企业 KMS/HSM 或受限签名接口完成。
  - 如需 Sidecar 临时签发能力，仅允许内存态短生命周期密钥。

## 5. 协同审批（HITL）

### 5.1 协同通道

- 本地 Dashboard 提供开发者一级决策。
- 飞书/钉钉 Webhook 用于通知与交互审批（V4.1）。

### 5.2 Mirror Approval 状态机

- 关键操作采用双人审批。
- 规则：开发者与安全员都必须同意；任一方拒绝即拒绝。
- 超时默认：5 分钟后 `Deny`。

## 6. 存储与审计

### 6.1 本地热数据存储

- SQLite（WAL）存储审计日志、窗口状态、Symbol 映射。
- 默认保留 14 天热数据。
- 审计事件链使用 Prev-Hash 完整性校验。

### 6.2 企业审计上报口径

必须上报字段：
- `timestamp`
- `subject`
- `action`
- `target_class`
- `decision`
- `reason_hash`
- `risk_score`

本地留存字段：
- 原始参数快照（Raw Arguments）。
- Symbol Map。
- Thought Trace。

### 6.3 离线补传与磁盘保护

- 本地补传队列使用 SQLite 独立表。
- 配额限制：按记录数与磁盘容量双阈值（如 100000 条或 500MB）。
- 队列满时优先丢弃 `ALLOW` 普通记录。
- 若仍超限，再按时间顺序丢弃最旧记录，并在 Dashboard 发出“审计溢出”告警。
- 补传语义：`At-least-once`。
  - Sidecar 仅在收到控制面 ACK 后删除本地缓冲记录。
  - 控制面按 `event_hash`（或事件 UUID）做幂等去重入库。

## 7. 成本治理

### 7.1 治理层级

统一口径：`Tenant -> Project -> User`。

### 7.2 硬阈值动作

达到 100% 预算阈值后进入 `INTERCEPT_ONLY` 模式。

`INTERCEPT_ONLY` 定义：
- 拦截：`WRITE`、`EXEC`、`EGRESS`，且目标属于 `CLOUD` 或 `SYSTEM` 类。
- 放行：`READ`（本地源代码读取）、`LOG`（内部日志写入）。

`INTERCEPT_ONLY` 退出机制：
- 预算超限触发：默认需人工解除（控制面调整预算或下发解除指令）。
- 误触发熔断：可配置 30 分钟自动回退。
- 状态变化必须通过 WebSocket 实时推送到 Sidecar，并在 Dashboard 显著提示。

## 8. 运维与安全红线

- `eTLD+1` 白名单约束必须启用。
- 配置写回必须原子化，文件权限 `0600`。
- 关键链路支持可配置 `fail-closed`。

## 9. V4.0 验收标准（DoD）

- 误报率：`< 5%`（针对标准开发流程）。
- 拦截时延：P0/P1 计算 `< 10ms`。
- 策略生效时延：控制面修改后 `< 5s` 全网生效。
- 可用性：Sidecar 故障率 `< 0.01%`（不可导致开发环境崩溃）。

## 10. 路线图（Roadmap）

- V4.0（Current）：Triad、本地 Dashboard、SQLite 审计、本地策略管理、控制面最小三能力（策略/审计/资产）。
- V4.1：飞书交互审批、eTLD+1 归一化增强、热重载优化、审批中转与组织权限。
- V4.5：控制面能力扩展、审计上报强化、资产标签体系。
- V5.0：代码合规强阻断、影子审批完善、企业级 CA 自动化分发。
