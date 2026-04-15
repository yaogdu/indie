# indie 已实现功能清单（当前代码基线）

范围说明：
- 基于当前仓库代码状态整理（CLI 版本字符串：`0.4.0-p0`）。
- 只列“已实现且可用”的能力，不把 roadmap 当成已交付。

## 1. 产品与运行形态

- 二进制 sidecar：`indie exec --config ... -- <child command>`。
- 子进程生命周期托管：退出联动终止下游进程（进程组级）。
- 协议适配：`auto`（单实例混合识别 OpenAI-compatible + Claude Code）、`openai_compatible`、`claude_code`。
- 通道支持：`L-IPC`（stdio）、`L-HTTP`（`/rpc`、`/v1/tools/call`）、`C-HTTPS`（CONNECT，可选 MITM）、`HOST-GUARD`（`/v1/host-guard/event`）。

## 2. 策略与拦截引擎

- YAML 策略规则 + ABAC 风格字段匹配（subject/resource/action/context/effect）。
- 决策结果：`ALLOW` / `DENY` / `APPROVE`（HITL）。
- P0 硬黑名单优先（如 `rm -rf`、`drop table`、反弹 shell、管道执行等）。
- P1 Triad（三角）聚合：A 高危载荷、B 敏感目标、C 未知外连；120 秒窗口内 `2/3 => R4 deny`，`1/3 => R3 approve`。
- Session 聚合防切片：高频多工具/敏感命中会提升风险。
- 失败策略：全局与通道级 `fail_open` / `fail_closed`。

## 3. HITL 审批与缓存

- `APPROVE` 请求进入 pending，可在 dashboard 上执行 `ALLOW/DENY`。
- 幂等保护：nonce 校验，避免重复审批/重放。
- 超时策略：`approval.timeout_seconds`；`0` 表示不自动超时，仅人工决策。
- 审批缓存：默认 5 分钟 TTL，键包含 `repo_path + tool + target_class + risk_signature`。
- R4 命中后会撤销该 session 的静默授权缓存。
- 审批状态持久化到 SQLite，重启后可恢复 pending/history。

## 4. 审计与本地存储

- 本地 SQLite（WAL）审计落盘，异步缓冲写入，避免阻塞主链路。
- 审计字段包含 channel/direction、decision/reason、mask/unmask、mapping refs 等。
- 哈希链完整性：`prev_hash + event_hash`，支持验链。
- 审计导出：NDJSON。
- 保留策略：按 retention + 最大容量自动清理。
- Symbol map（可逆脱敏映射）已入库并提供统计。
- 默认不存模型“原始 thought trace”，仅存可审计事件与摘要信息。

## 5. 成本熔断与费率系统

- 成本累计口径：session/task 链。
- 预算超限阻断：`COST_BUDGET_EXCEEDED`。
- 可选超限后终止下游进程：`cost.terminate_on_exceed`。
- 费率来源：本地 `pricing.json` + 可选远程同步（HMAC 校验、周期拉取、stale 检测）。
- Dashboard 与 `/metrics` 都能看到成本相关指标。

## 6. 语义漂移与本地 SLM

- 异步语义引擎（不阻塞主请求链路）。
- 静态规则评分 + 会话窗口聚合，超阈值封禁 session 后续请求。
- `semantic` 告警列表与 blocked session 统计已接入 dashboard。
- 可选本地 LLM/SLM 加权评分（OpenAI-compatible endpoint）；调用失败自动降级启发式评分。

## 7. SSE 流式分析器

- 对流式输出按阈值聚合分析（`threshold_bytes` / `max_buffer_bytes`）。
- 规则动作支持：`ALLOW` / `ALERT` / `DENY`。
- 支持 analyzer timeout 与 `sse.fail_strategy`（open/closed）。
- 分析结果可回灌语义封禁并写入审计。

## 8. C-HTTPS 网关与 MITM body 检查

- CONNECT 入口拦截与目标判定。
- Egress 判定支持静态 allowlist + `allowlist.yaml`（fsnotify 热更新）。
- localhost 例外、非标准端口拒绝。
- `mitm_enabled=true` 时进行 TLS 终止、请求 body 检查、再转发上游。
- 敏感 token 可做上游前脱敏、回包后还原。
- 启动时包含 CA 预检查（证书/私钥/叶子证书探测）。

## 9. Dashboard 能力

- 鉴权模型：登录页输入 token（`POST /api/auth/login`）后写入 HttpOnly cookie；兼容 `?token=` 引导。
- 左侧菜单：`Overview`、`Operations`、`Pending Approvals`、`Audit Timeline`、`Traffic Logs`、`Semantic Alerts`、`Approval History`、`Settings`。
- `Operations` 可视项：Pricing Sync、Egress Trust Store、Symbol Maps（内存+SQLite）、Process/Reload、SSE 计数器。
- `Operations/Gateway Channels` 支持 `L-IPC`、`L-HTTP`、`C-HTTPS`、`MITM` 的启停操作（写回配置，重启生效）。
- 通道级观测：`L-IPC/L-HTTP/C-HTTPS/HOST-GUARD` 的 `qps`、`deny_rate`、`processed_24h` 与 `last_error`。
- `Operations/Cost Sessions` 支持 `session_id` 级成本可视，包含 `protocol(openai_compatible/claude_code/other)`、provider、api_key、tokens 与金额。
- `Operations/Cost API Keys` 支持 `api_key` 级成本可视，包含 provider、sessions、tokens 与金额。
- provider 归类支持多信号：显式 provider header、API key 前缀、模型名前缀与协议信号；不要求必须使用官方 `openai.com/anthropic.com` 域名。
- `Audit Timeline` 现已包含 `session_id + protocol + provider + api_key + channel + decision`，用于按会话和供应商追踪拦截/放行行为。
- `Traffic Logs` 独立页面：支持 `window/decision/channel/protocol/provider/repo/session_id/api_key/request_id/keyword` 筛选；`api_key` 不可观测时显示 `N/A (not observable)`。
- `Traffic Logs` 增加 `Target` 列：CONNECT 级别显示 `host:port`，MITM 场景显示 `host/path?query`。
- `Traffic Logs` 增加 `Request Preview / Response Preview` 列（截断+脱敏预览，不展示全量 body）。
- C-HTTPS 接入观测日志：`c_https_connect_received`（request_id/session_id/target/host/port/header keys），用于排查“为什么看不到 path/provider”。
- 新增 `Cost Analytics` 页面：按 `session_id/repo/时间窗口` 过滤，提供 `By Session ID` 与 `By Repo` 两张统计表。
- 顶部工具栏支持 `Restart Service`（触发受鉴权的服务重启接口）。
- 审计与审批历史支持筛选与 NDJSON 导出。
- Prometheus 指标接口：`/metrics`（需要 token）。

## 10. Settings 可写与热更新模型

- Settings 是可编辑表单，不是只读 JSON。
- `Save Settings` 包含：字段类型校验、`Config.Validate()`、原子写回 `indie.yaml`、运行时重载。
- 返回字段级结果：`applied_runtime_fields`、`restart_required_fields`、`ignored_fields`。
- 重载触发源：`fsnotify`（配置/策略文件变化）与 `SIGUSR1`。
- 热生效白名单：`mode/fail_strategy/policy_file`、`approval.timeout_seconds`、`cost.*`、`semantic.*`、`sse.*`、`console.access_token/auto_generate_token`。
- 需要重启：`channels.*`、`protocol`、`audit.*`、`sessions.*`、`pricing.*`、`console.listen`。

## 11. 自动化验证与脚本

- 单测与包级测试：`go test ./...`。
- 集成测试：`go test ./internal/integration -count=1`。
- 故障注入脚本：`scripts/fault_missing_policy.sh`、`scripts/fault_malformed_pricing.sh`。
- 烟测脚本：`scripts/smoke_m2.sh`、`scripts/smoke_m3.sh`、`scripts/smoke_claude.sh`。
- 可选本地 SLM 烟测：`scripts/smoke_slm.sh`（端点不可达时 `SKIP` 属预期）。
- 一键场景矩阵：`scripts/check_all_scenarios.sh`（支持 `--quick`、`--with-slm`、`--no-enterprise`、`--continue-on-fail`、`--keep-logs`）。
- Host-guard 走查脚本：`scripts/walkthrough_host_guard.sh`（校验 host-guard 决策、traffic/audit 入库、筛选与分页元数据、审计链验证）。
- Dashboard 全链路走查：`scripts/walkthrough_dashboard_full.sh`（登录、settings、auto-approval、webhook、traffic/audit/cost/system/verify 全自动验收）。
- 运维脚本：
  - `scripts/indie_start.sh`：默认单实例（同 config）；`--replace` 可替换旧实例；`--allow-multi` 才允许多实例。
  - `scripts/indie_stop.sh --all`：清理同 config 的所有实例，避免端口分裂。
  - `scripts/indie_restart.sh`：内部先 `stop --all`，再启动。
  - `scripts/codex_via_indie.sh`：一键注入代理环境并启动 codex，支持 allowlist 诊断。
- `scripts/macos_proxy_on.sh` / `scripts/macos_proxy_off.sh`：macOS 系统级代理开关（全局网络服务）。
- `scripts/linux_proxy_on.sh` / `scripts/linux_proxy_off.sh`：Linux 代理接入与回滚脚本（支持 readiness 检查）。
- `scripts/host_guard_exec.sh`：Host-guard 非侵入命令包装脚本（命令级事件上报 + 决策执行）。

## 12. Dashboard 可视覆盖矩阵（简版）

| 能力 | 后端实现 | Dashboard 可视 | 备注 |
| --- | --- | --- | --- |
| 策略拦截（ALLOW/DENY） | 已实现 | 是（Audit Timeline） | 含 reason/channel |
| HITL 审批 | 已实现 | 是（Pending + History） | 支持 ALLOW/DENY 操作 |
| 成本熔断 | 已实现 | 是（Overview 卡片 + Cost API） | Prometheus 同步可观测 |
| 语义漂移 | 已实现 | 是（Semantic Alerts） | blocked_sessions 可见 |
| SSE 分析 | 已实现 | 是（Operations/SSE） | 计数器与最近结果 |
| 三通道开关（L-IPC/L-HTTP/C-HTTPS） | 已实现 | 是（Operations/Gateway Channels） | 配置写回成功后需重启生效 |
| 三通道统计（qps/deny_rate/processed） | 已实现 | 是（Operations/Gateway Channels） | 需产生流量后可见非零值 |
| Session 成本 + 协议标记 | 已实现 | 是（Operations/Cost Sessions） | 展示 top30 成本会话 |
| Egress allowlist 判定 | 已实现 | 是（Operations/Egress） | 当前以监控可视为主 |
| MITM body 检查 | 已实现 | 部分可见（审计 + Operations） | 暂无独立抓包页 |
| 配置热更新 | 已实现 | 是（Settings 回显） | live/restart 字段级分类 |

## 13. 当前未完成/未产品化项（边界）

- 集群化与多实例 HA（当前为单机版本）。
- 虽支持脚本级 `--allow-multi`，但仅是本机多进程并行，不属于集群或高可用能力。
- Windows 不在 Host-guard 与透明接入范围内（当前明确 out of scope）。
- 类 Nginx 的“零中断双进程接力重载”（当前为进程内热更 + 静态项重启）。
- Dashboard 直接操作 egress 临时/持久放行（底层 store 能力已在，UI/API 操作入口未完整产品化）。
- 企业级鉴权（SSO/RBAC/多租户控制面）。
- MITM 证书安装向导与企业终端自动分发流程。
