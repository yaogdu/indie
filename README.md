# indie

[English](README.en.md) | [中文](README.md)

![Go 1.23](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)
![Platforms macOS/Linux](https://img.shields.io/badge/Platforms-macOS%20%7C%20Linux-1f6feb)
![Version 0.1.0](https://img.shields.io/badge/Version-0.1.0-111827)
![Ingress base_url-proxy](https://img.shields.io/badge/Ingress-base__url%20%7C%20proxy-0f766e)
![Runtime DB-backed](https://img.shields.io/badge/Runtime-DB--backed-7c3aed)
![Cluster active-active](https://img.shields.io/badge/Cluster-active--active-b45309)

indie `0.1.0` 是一个面向 Agent / LLM 客户端的流量治理网关。它把 `base_url`、显式代理、MCP 子进程和主机侧事件统一收敛到同一套策略、审批、审计、成本归因和 Dashboard 里，并支持从单机工作站平滑演进到 `Postgres + Redis` 的 active-active 集群。

## 适合什么场景

- 想把 Codex、Claude Code、MCP 工具调用和通用 LLM HTTP 流量纳入统一治理
- 想同时支持 `base_url` 与 `explicit_proxy` 两种稳定接入方式
- 想把运行时配置从多份 YAML 升级成 Dashboard + shared DB 的团队共享模型
- 想先单机使用，再扩到带负载均衡的 active-active 集群
- 想统一做访问控制、凭证资产管理、准入治理、审计和成本看板

## 主要能力

- 多入口接入：`L-IPC`、`L-HTTP`、`C-HTTPS`、`HOST-GUARD`
- 多接入模式：`base_url`、`explicit_proxy`
- 统一路由：协议自动识别、upstream profiles、route rules、default profile
- 统一治理：策略引擎、HITL 审批、语义漂移检测、fail strategy
- 统一观测：Traffic Logs、Audit Timeline、Cost Analytics、Approvals、Operations
- 访问控制：本地账号、角色、凭证资产、ingress admission 治理
- DB-backed runtime：Dashboard-first，运行时治理文档优先进入 DB
- 团队基线：Runtime Baseline 导出 / 迁移 / 推广
- 单机与集群：单机可直接运行；集群可做 active-active + shared state

## 架构说明

- 文档总览：[docs/DOCS.md](docs/DOCS.md)
- 架构说明页：[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- 英文版本：[docs/ARCHITECTURE.en.md](docs/ARCHITECTURE.en.md)

## 仓库规范

- 许可证：[Apache-2.0](LICENSE)
- 安全报告：[SECURITY.md](SECURITY.md)
- 贡献方式：[CONTRIBUTING.md](CONTRIBUTING.md)
- 社区行为：[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)

## 快速开始

### 1. 单机启动

```bash
make build
make start
make status
```

默认 Dashboard：`http://127.0.0.1:17800/`

首次在空库启动时：
- 使用 `admin / admin` 登录
- 登录后立即修改密码
- 兼容 access token 仍可用，但已降级为兼容兜底能力，不是主操作方式

常用命令：

```bash
make stop
make restart
make logs
```

如果你更习惯直接用脚本：

```bash
bash ./scripts/indie_start.sh --wait-ready 10 -- ./bin/demo-mcp
bash ./scripts/indie_status.sh
bash ./scripts/indie_stop.sh --all
```

### 2. 让 Dashboard 里先有数据

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

适合用于：
- 快速确认 `Traffic Logs / Audit Timeline / Cost Analytics` 页面不是空的
- 验证 `repo / session / api_key / model` 聚合是否正常
- 演示 Access Control、Approvals、Settings 等管理面

### 3. 集群启动

Docker 方式：

```bash
make cluster-docker-up
make cluster-docker-status
```

本地进程方式：

```bash
make cluster-local-ready
make cluster-local-status
```

部署建议：
- 单机：`Redis` 可选，`Postgres` 可选
- 集群：推荐 `Postgres + Redis` 都具备

## 两种接入方式

| 模式 | 适用场景 | 接入点 | 特点 |
| --- | --- | --- | --- |
| `base_url` | OpenAI-compatible 客户端、统一单入口 | `L-HTTP` | 最直接、最稳定，推荐优先使用 |
| `explicit_proxy` | Codex、Claude Code、通用 HTTPS 流量 | `C-HTTPS` | 保留客户端原有 provider 语义，便于治理 CONNECT / MITM |

### `base_url`

把客户端 `base_url` 指向 indie 的 `L-HTTP`。默认由 `single_entry.protocol_routes` 决定真实上游；需要多上游治理时，再由 `routing.upstream_governance` 做覆盖。

Codex CLI 默认也推荐走这一条稳定路径，直接用仓库自带包装脚本即可：

```bash
bash ./scripts/codex_via_indie.sh --bootstrap
```

它会把当前 Codex provider 的 `base_url` 同步到 indie 的 `single_entry openai_compatible` 路由，并只对这次 Codex 进程临时改成 `http://127.0.0.1:17780`，不会再导出全局 `HTTP_PROXY/HTTPS_PROXY`。如果之前残留了透明拦截时代的 `upstream_governance` 配置，脚本也会默认关闭它，避免 `api_key route not found`。

### `explicit_proxy`

把客户端代理指向 indie 的 `C-HTTPS`，让 indie 负责 CONNECT、MITM、上游路由和审计。

如果你明确要让 Codex 走显式代理模式，再用：

```bash
bash ./scripts/codex_via_indie.sh --via-proxy
```

下面两个命令对包装脚本通用，默认仍走 `L-HTTP base_url override`：

只想先拉起服务、不立即进入 Codex 时，可用：

```bash
bash ./scripts/codex_via_indie.sh --bootstrap-only
```

已有 Codex 会话可直接恢复：

```bash
bash ./scripts/codex_via_indie.sh resume --last
```

## Dashboard-first 治理模型

indie 现在的推荐操作路径是先登录 Dashboard，而不是先改 YAML。

主要入口：
- `Access Control`：用户、角色、凭证资产、ingress admission 治理
- `Upstream Governance`：upstream profiles、route rules、default profile
- `Settings`：runtime docs、policy.active、常规运行时设置
- `Runtime Baseline`：把当前共享治理状态导出为可推广的 SQL bundle
- `Operations`：cluster support、coordination、node inventory、版本状态

设计边界：
- `indie.yaml` 保留 bootstrap / restart-required 配置，例如监听地址、证书路径、child 启动方式
- 适合热更新和团队共享的治理文档进入 DB
- 运行期优先读取 DB 中的 active runtime documents 和 policy document

## 访问控制与准入治理

当前推荐的登录与权限模型：

- 空库首启自动提供一个 `admin / admin` bootstrap 账号
- 首次登录后必须立即改密
- `admin` 可以管理所有用户、所有凭证、所有治理文档
- `member` 只能管理自己的凭证，只能看到自己归属的数据
- 兼容 access token 仍保留，但它是兼容机制，不是主登录方式

ingress admission 支持两种典型模式：
- `allow_all`：允许任意凭证先接入，再做观测/治理
- `registered_only`：只允许 Dashboard 中登记过的凭证接入

你也可以把凭证资产与真实上游绑定，例如：
- 某个 `api_key` 只能走某个 profile
- 不同团队成员维护不同上游地址
- 管理员看全量数据，普通成员只看自己名下的凭证数据

## 上游治理

`Upstream Governance` 页面是多接入模式共享的主路由层。

推荐配置顺序：

1. 创建 upstream profiles
2. 配置 route rules
3. 设置 default profile
4. 用真实流量验证 `route_source`、`upstream_profile_id`、`ingress_mode`

常见起点：
- `api_key + model -> profile`
- `repo + provider -> profile`
- 只有简单单上游时，优先只配置 `single_entry.protocol_routes`
- 已经进入多上游治理时，再引入 `default_profile`

## 运行时迁移与发布产物

如果你已有老版本 YAML runtime 配置，推荐做一次性迁移：

```bash
./bin/indie runtime migrate --config ./indie.yaml --strip-yaml=true
./bin/indie exec --config ./indie.yaml -- cat
```

Postgres shared-state 所需发布产物已内置：
- schema SQL：`deploy/postgres/00_runtime_shared_state_schema.sql`
- runtime defaults：`deploy/postgres/05_runtime_defaults_seed.sql`
- policy defaults：`deploy/postgres/10_policy_active_default_seed.sql`
- bootstrap script：`scripts/bootstrap_runtime_postgres.sh`

## 自动化验证

日常建议：

```bash
make check
make check-scenarios
make perf-baseline-test
```

发布前建议：

```bash
make check-release
```

常用 walkthrough：

```bash
make walkthrough-p0
make walkthrough-host-guard
make walkthrough-dashboard-full
make walkthrough-access-control
make walkthrough-cluster-compose
make walkthrough-cluster-local
```

## 文档导航

README 已覆盖主功能和主使用路径，以下文档按“总览 -> 使用 -> 设计 -> 运维”继续展开：

- 文档总览：[docs/DOCS.md](docs/DOCS.md)
- 日常使用与验证：[USAGE.md](USAGE.md)
- 发布说明：[CHANGELOG.md](CHANGELOG.md)
- 架构图与结构说明：[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- 集群部署：[docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)
- 运维手册：[docs/OPERATIONS.md](docs/OPERATIONS.md)
- 常见问题：[docs/FAQ.md](docs/FAQ.md)
- 性能基线：[docs/PERFORMANCE_BASELINE.md](docs/PERFORMANCE_BASELINE.md)

## 开源发布说明

为了适合公开仓库使用，当前仓库文档遵循以下约定：

- 文档中的地址、token、key 均使用占位示例，不代表真实生产值
- Dashboard 推荐使用本地账号登录；URL query token 仅作为兼容引导手段
- 运行时产物不应提交到 Git，例如 `bin/`、`audit.db*`、`.indie_dashboard_token`、本地 CA 证书与私钥

## 当前边界

- 当前平台范围：macOS / Linux
- Windows 不在当前范围内
- `L-IPC` 与 `HOST-GUARD` 仍然是 node-local 通道
