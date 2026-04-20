# indie

本地优先的 Agent 流量治理网关，负责把 Agent CLI、MCP 子进程、HTTP 单入口、代理/反向代理和主机侧事件收敛到一套统一的策略、审计、审批、成本与观测链路。

补充文档：
- `USAGE.md`
- `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- `docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`
- `docs/CONTROL_PLANE_MVP.md`

## 架构图

```mermaid
flowchart TB
  subgraph Entry["入口层 / Entry Layer"]
    E1["Agent CLI / MCP Child"]
    E2["Single-Entry HTTP"]
    E3["Forward Proxy / Reverse Proxy"]
    E4["Host Guard Events"]
  end

  subgraph Channels["拦截通道 / Interception Channels"]
    C1["L-IPC\nstdio / MCP"]
    C2["L-HTTP\nTools API / Single Entry"]
    C3["C-HTTPS\nCONNECT / MITM"]
    C4["HOST-GUARD\n本机安全事件"]
  end

  subgraph Runtime["indie Runtime Core"]
    R1["Protocol Classifier\nprovider / protocol / model 识别"]
    R2["Policy Engine\nYAML rules + defaults + suggestions"]
    R3["Session Window\n会话聚合 / 上下文窗口"]
    R4["Approval Runtime\nHITL pending / resolve / timeout"]
    R5["Cost Engine\nsession / repo / api_key / model"]
    R6["Semantic Engine\n漂移检测 / block / unblock"]
    R7["Audit Logger\nSQLite + hash chain"]
    R8["Dashboard API / UI\nOverview / Traffic / Cost / Policy Ops"]
    R9["Hot Reload / Restart\nsettings / config / worker lifecycle"]
  end

  subgraph Security["安全边界 / Security Boundaries"]
    S1["AUTH\nDashboard Token"]
    S2["SCAN\nPreflight / Policy Match"]
    S3["APPROVAL\nHITL / Feishu"]
    S4["FILTER\nallow / deny / intercept-only"]
    S5["MEMORY\nAudit / Cost / Semantic State"]
  end

  subgraph Shared["状态与共享层 / State & Persistence"]
    P1["Local State\nSQLite / JSONL / files"]
    P2["Shared SQL\nPostgres cluster analytics"]
    P3["Coordination\nRedis locks / heartbeat / rollout"]
    P4["Config Assets\nindie.yaml / policy.default.yaml / pricing.json / certs"]
  end

  subgraph Upstream["执行与上游 / Execution & Upstream"]
    U1["Child MCP Process"]
    U2["OpenAI-Compatible"]
    U3["Claude / Anthropic"]
    U4["Custom Upstreams / Internal Gateways"]
  end

  Entry --> Channels
  Channels --> R1
  R1 --> R2
  R2 --> R3
  R2 --> R4
  R2 --> R5
  R2 --> R6
  R2 --> R7
  R8 --> R4
  R8 --> R5
  R8 --> R6
  R8 --> R7
  R9 --> R2
  R9 --> R8

  R4 --> S3
  R2 --> S2
  R8 --> S1
  R2 --> S4
  R7 --> S5
  R5 --> S5
  R6 --> S5

  R7 --> P1
  R5 --> P1
  R8 --> P1
  R7 --> P2
  R5 --> P2
  R4 --> P2
  R9 --> P3
  R4 --> P3
  R2 --> P4
  R9 --> P4

  Channels --> U1
  R1 --> U2
  R1 --> U3
  R1 --> U4
```

## 分层说明

- 入口层：支持 stdio 型 MCP、单入口 HTTP、代理/反向代理和主机侧事件输入。
- 拦截通道：统一收敛到 `L-IPC`、`L-HTTP`、`C-HTTPS`、`HOST-GUARD` 四条主链路。
- Runtime Core：协议识别、策略决策、审批、成本、语义漂移、审计、Dashboard、热更新都在这一层完成。
- 状态层：单机可只用本地状态；集群推荐 `Postgres + Redis`，其中 Redis 用于协调与可见性收敛。
- 上游层：可以继续代理到 OpenAI-compatible、Claude、内部网关，或本地子进程。

## Dashboard

- Dashboard 现在支持中英切换展示，提供 `Auto / English / 中文` 三种模式；默认 `Auto` 跟随浏览器语言。
- 单入口流量的 `repo_path / repo_root / repo_remote` 现在会优先从 header 或 payload 提取，不再统一塌成 worker 当前目录。

## 演示数据脚本

1. 基础数据：`ALLOW / DENY / APPROVE / Host Guard`

```bash
make seed-dashboard-data
```

2. 全量 demo 数据：基础数据 + 单入口 `OpenAI / Claude` 混合流量，覆盖 `repo / session / api_key / model / protocol`

```bash
make seed-dashboard-demo
```

典型使用场景：
- Docker cluster 启动后，直接灌入一批页面可见数据
- 演示 `Traffic Logs / Audit Timeline / Cost Analytics`
- 快速验证 `repo / session / api_key / model` 聚合是否正常

## 启动入口

- Docker cluster：`make cluster-docker-up`
- 本地 cluster：`make cluster-local-ready`
- 查看状态：`make cluster-docker-status` / `make cluster-local-status`

更完整的启动、验收与发布说明看 `USAGE.md`。
