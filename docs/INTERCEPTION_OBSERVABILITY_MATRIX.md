# indie 历史拦截与可观测说明

> 这份文档保留为历史问题排障参考，不属于 `indie 0.1.0` 的公开推荐接入路径。
> 当前公开稳定入口以 `base_url` 和 `explicit_proxy` 为准；透明拦截相关能力仅作为兼容遗留说明存在。

## 1) 请求路径与是否可拦截

| 场景 | 是否经过 indie 策略引擎 | 是否可被拦截 | 典型结果 |
| --- | --- | --- | --- |
| Agent 通过 MCP/JSON-RPC 调用工具（`tools/call`） | 是（L-IPC 或 L-HTTP） | 是 | `ALLOW` / `DENY` / `APPROVE` |
| Agent 经 C-HTTPS 代理访问外部 LLM（CONNECT） | 是（C-HTTPS） | 是（域名/端口/策略） | `ALLOW` / `DENY`（常见 `C_HTTPS_UNKNOWN_EGRESS`） |
| C-HTTPS 开启 MITM 后的 HTTP 请求体/响应体 | 是（C-HTTPS + MITM） | 是（含 body 级策略） | 可见 path、preview，可基于内容判定 |
| Agent 本地命令通过 `host_guard_exec.sh` 上报 | 是（HOST-GUARD） | 是 | `ALLOW` / `DENY`（共享同一策略级联） |
| 平台执行器直接在本机执行命令（如“你批准后直接 `rm -rf`”） | 否 | 否 | 不会触发 indie 的 pending/deny |

## 2) Dashboard 各面板看什么

| 面板 | 数据来源 | 主要用途 | 不会出现什么 |
| --- | --- | --- | --- |
| `Traffic Logs` | 审计事件（通道流量视角） | 看流量轨迹（channel/target/path/provider） | 不保证有 token 成本 |
| `Audit Timeline` | 审计事件（决策视角） | 看拦截/放行/审批结果与原因 | 不做消费聚合 |
| `Pending Approvals` | `APPROVE` 队列 | 人工审批（R3/HITL） | `DENY` 不会进该列表 |
| `Cost Analytics` | 成本引擎快照 | 按 `session_id/repo/时间` 看 token 与金额 | 不统计本地 shell 直执（无 token） |
| `Operations > Cost Sessions/API Keys/Repos` | 成本引擎快照 | 运维侧总览（Top 会话/Key/Repo） | 不是完整审计明细 |

## 3) 你这次“rm 没拦截”的原因对照

| 现象 | 解释 |
| --- | --- |
| `rm -rf ./token` 执行成功 | 该命令走的是平台执行器直连 shell，不是经 indie 的 `tools/call` |
| `Pending Approvals` 没记录 | 只有 `APPROVE`（待人工确认）才会出现 |
| `Cost Analytics` 没记录 | 本地 `rm` 不产生模型 token 消耗 |
| `Traffic Logs / Audit Timeline` 有其它记录 | 多数是 C-HTTPS CONNECT 事件，与本地直执不是同一链路 |

## 4) C-HTTPS 下 Target/Path/Preview 的可见性

| 模式 | Target | Path | Request/Response Preview |
| --- | --- | --- | --- |
| CONNECT（MITM 关闭） | 有（`host:port`） | 无（协议本身无 path） | 无 |
| MITM 开启 | 有 | 有（`/path?query`） | 有（截断+脱敏 preview，不存全量） |

## 5) 常见“看起来不对”的点

| 现象 | 实际原因 | 处理建议 |
| --- | --- | --- |
| `Session ID` 看起来泛化 | 请求没带 session header 时会走 fallback 生成 | 优先在接入侧显式传 `X-Session-ID` |
| `provider` 为空或 `-` | CONNECT 层拿不到足够信号（无 header/key/model） | 开 MITM 或补充 provider header |
| `model` 看不到 | CONNECT 层无 body；MITM 才能读请求体模型字段 | 开 MITM 后观察 `https_request` 记录 |
| 明明 DENY 但 pending 为空 | 该请求是直接 DENY（R4/P0/P1）非 APPROVE | 去 `Audit Timeline` 查 deny reason |

## 6) 如何验证“确实经过 indie”

| 验证动作 | 期望 |
| --- | --- |
| 向 `L-HTTP` 发送 `tools/call`（例如 `shell_exec`） | 返回 `ALLOW/DENY/APPROVE`，并写入审计 |
| 在 `Traffic Logs` 看到对应 `request_id/session_id/channel` | 证明请求经过 sidecar |
| `Audit Timeline` 出现同 `request_id` 决策项 | 证明策略引擎已评估 |

示例（走 L-HTTP）：

```bash
curl -s -X POST http://127.0.0.1:17780/v1/tools/call \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":"t1","method":"tools/call","params":{"session_id":"s-test","name":"shell_exec","arguments":{"cmd":"rm -rf ./token"}}}'
```

## 7) 当前版本边界（和你这次问题最相关）

| 边界 | 当前状态 |
| --- | --- |
| 对“平台执行器直连 shell”的强制接管 | 未实现（需平台侧接入 indie 才可拦截） |
| CONNECT 下读取完整 HTTP path/body | 不支持（需 MITM） |
| 本地 shell 命令计入 token 成本 | 不适用（无模型调用） |
