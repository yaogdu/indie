# indie

[English](README.en.md) | [中文](README.md)

![Go 1.23](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white) ![Platforms macOS/Linux](https://img.shields.io/badge/Platforms-macOS%20%7C%20Linux-1f6feb) ![Ingress 3 modes](https://img.shields.io/badge/Ingress-3%20modes-0f766e) ![Runtime DB-backed](https://img.shields.io/badge/Runtime-DB--backed-7c3aed) ![Cluster active-active](https://img.shields.io/badge/Cluster-active--active-b45309)

indie 是一个本地优先、可扩展到集群的 Agent 流量治理网关。它把 Agent CLI、MCP 子进程、HTTP 单入口、显式代理、透明接入和主机侧事件统一收敛到一套策略、审批、审计、成本与观测链路里。

一句话理解：
- 让 Agent 流量不再散落在 `base_url`、代理、本机网络规则和子进程调用里，而是统一进入 indie 做治理、归因和观测。

适合的团队：
- 想把 Codex、Claude Code、MCP 工具调用纳入统一安全与审计平面
- 想同时支持 `base_url`、`explicit_proxy`、`transparent_interception` 三种接入方式
- 想把运行时治理配置从多份 YAML 升级为 DB + Dashboard 的共享模式
- 想先单机落地，再逐步演进到 `Postgres + Redis` 的 active-active 拓扑

快速导航：
- 快速上手：看“快速开始”
- 接入客户端：看“三种接入方式”
- 团队治理：看“上游治理”“团队基线推广方式”“运行时迁移”
- 集群部署：看 `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- 常见问题：看 `docs/FAQ.md`

补充文档：
- `USAGE.md`
- `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- `docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`
- `docs/CONTROL_PLANE_MVP.md`
- `docs/FAQ.md`
- `docs/FAQ.en.md`
- `docs/ARCHITECTURE.md`
- `docs/ARCHITECTURE.en.md`

## 架构图

![indie Agent 整体架构图（预览）](docs/rendered/indie-architecture-overview.zh.preview.svg)

查看大图：
- 中文高清 PNG：`docs/rendered/indie-architecture-overview.zh.hd.png`
- 中文 SVG 源图：`docs/indie-architecture-overview.zh.svg`

图例说明：版式参考示例图，但图中模块名称与能力点按 indie 当前真实实现整理，对应现有源码包与已落地文档能力。

## 核心能力

- 统一入口：`L-IPC`、`L-HTTP`、`C-HTTPS`、`HOST-GUARD`
- 统一治理：策略决策、人工审批、成本归因、语义漂移、审计链、Dashboard
- 统一上游路由：`routing.upstream_governance` 支持命名 upstream profile、route rule、默认 profile
- DB-backed runtime：运行时治理优先写入 shared DB，而不是长期维护多份 YAML
- 单机/集群双形态：单机可直接运行；集群推荐 `Postgres + Redis`
- Dashboard 中英切换：`Auto / English / 中文`

## 功能清单

README 现在覆盖的主功能与主使用路径包括：

- 产品形态：单机 sidecar、Docker cluster、本地 cluster runner
- 接入通道：`L-IPC`、`L-HTTP`、`C-HTTPS`、`HOST-GUARD`
- 接入模式：`base_url`、`explicit_proxy`、`transparent_interception`
- 协议与路由：协议识别、命名 upstream profile、route rules、default profile
- 策略体系：Triad、fail strategy、审批门控、规则发布种子
- 审批与通知：HITL approval、超时控制、webhook 通知链路
- 审计与归因：audit chain、request lineage、`repo / session / api_key / model` 归因
- 成本与语义：cost analytics、semantic drift、SSE analyzer
- Dashboard：Traffic Logs、Audit Timeline、Cost Analytics、Approvals、Operations、Settings
- 运行时管理：DB-backed runtime、Runtime Baseline、runtime migrate、Postgres bootstrap
- 自动化：`go test`、smoke、walkthrough、`check-full`、`check-release`
- 集群治理：Postgres shared state、Redis coordination、cluster support / coordination 视图

## 部署矩阵

| 维度 | 单机 | Cluster active-active |
| --- | --- | --- |
| 启动方式 | `make start` | `make cluster-docker-up` / `make cluster-local-ready` |
| 运行时治理 | 本地 shared state | shared DB + shared coordination |
| Dashboard | 单实例 | 多实例，可由 LB 暴露 |
| `L-HTTP / C-HTTPS` | 本机入口 | 集群入口 |
| `L-IPC / HOST-GUARD` | node-local | 仍然 node-local |
| Postgres | 可选 | 推荐必备 |
| Redis | 可选 | 推荐必备 |
| 透明接入 | 可用 | 可用，但规则必须落到每个节点本机 |
| 典型场景 | 本地开发、个人使用、PoC | 团队治理、HA、统一基线 |

## 安全与治理模型

indie 的核心不是“再加一个代理”，而是把请求从接入到审计的治理链打通：

1. 接入层
   通过 `L-IPC`、`L-HTTP`、`C-HTTPS`、`HOST-GUARD` 接收不同来源的流量与事件。
2. 路由层
   通过 `routing.upstream_governance` 在 shared DB 中维护 upstream profiles、route rules 与默认 profile。
3. 策略层
   统一执行策略决策、审批门控、fail strategy、语义漂移检测。
4. 观测层
   将 traffic、audit、cost、approval、cluster coordination 统一展示到 Dashboard。
5. 推广层
   通过 `Runtime Baseline` 导出当前基线，推广到其它环境或团队成员机器。

边界说明：
- Windows 当前不在范围内。
- transparent interception 已实现，但对宿主机权限、证书信任、网络规则要求更高，更适合作为受控 rollout 能力逐步启用。
- `indie.yaml` 保留 bootstrap / restart-required 配置；适合热更新与团队共享的 runtime 文档优先进入 DB。

## 快速开始

### 1. 单机启动

适合本地开发、单人使用、先体验 Dashboard：

```bash
make start
make status
```

默认脚本会：
- 启动 `./bin/indie`
- 读取 `indie.yaml`
- 自动维护 stdio keepalive
- 输出当前 Dashboard 访问方式与 token 信息

常用配套命令：

```bash
make logs
make stop
make restart
```

如果你需要显式等待服务 ready：

```bash
bash ./scripts/indie_start.sh --wait-ready 10 -- cat
```

### 2. Docker 集群启动

适合团队演示、HA 验证、共享 DB runtime 治理：

```bash
make cluster-docker-up
make cluster-docker-status
```

说明：
- `make cluster-docker-up` 默认按真实集群模式启动 worker、dashboard、Postgres、Redis 与 LB
- `make cluster-docker-up-mock` 只用于演示或 E2E，额外拉起 mock upstream
- `make cluster-docker-status` 会输出当前 Dashboard URL、ingress 地址、shared-state 连接信息与访问 token

常用集群命令：

```bash
make cluster-docker-logs
make cluster-docker-down
```

### 3. 本地 cluster 一键启动

适合本机跑多实例 worker，但继续复用共享依赖：

```bash
make cluster-local-ready
make cluster-local-status
```

说明：
- `make cluster-local-ready` 会先拉起共享依赖，再启动本地 worker 与本地 LB
- `make cluster-local-ready-stop` 会把本地 worker 与依赖一起停掉
- 如果你已经有现成的 Postgres / Redis，也可以直接用 `make cluster-local-up`

### 4. 灌入可见数据

如果你希望 Dashboard 一打开就有内容：

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

适合：
- 演示 `Traffic Logs / Audit Timeline / Cost Analytics`
- 验证 `repo / session / api_key / model / protocol` 聚合
- 快速确认页面有可见痕迹

## 自动化验收

README 里直接给出主验收入口：

- 开发期基础回归：`make check`
- 完整本地回归：`make check-full`
- 逐场景回归：`make check-scenarios`
- 快速场景回归：`make check-scenarios-quick`
- 发布门禁：`make check-release`
- 单机场景走查：`make walkthrough-p0`
- 集群走查：`make walkthrough-cluster-compose` / `make walkthrough-cluster-local`
- Host Guard / Dashboard / Control Plane HA 专项走查：`make walkthrough-host-guard`、`make walkthrough-dashboard-full`、`make walkthrough-control-plane-ha`
- 透明接入 helper 校验：`make transparent-helper-test`
- 性能基线：`make perf-baseline` / `make perf-baseline-test`

如果你只想判断“当前版本能不能交付”，优先跑：

```bash
make check-release
```

## 怎么使用

公开开源视角下，推荐的顺序是：

1. 启动 indie
2. 打开 Dashboard
3. 在 Dashboard 配置 runtime 治理文档
4. 选择一种入口方式接入客户端流量
5. 在 `Traffic Logs / Audit Timeline / Cost Analytics` 中观察结果

### Dashboard First

你会主要使用 `Settings` 页面中的三块内容：
- `Runtime Settings`
- `Upstream Governance`
- `Transparent Interception`

其中：
- `Upstream Governance` 对应 shared DB 文档 `routing.upstream_governance`
- `Transparent Interception` 对应 shared DB 文档 `onboarding.transparent_interception`
- `Runtime Baseline` 可导出当前 `schema + runtime seed + policy seed`

### Dashboard 里看什么

README 主路径里最重要的面板有：

- `Traffic Logs`：看请求入口、路由命中、preview、request lineage
- `Audit Timeline`：看策略决策、审批链路、request_id、审计事件
- `Cost Analytics`：看 `repo / api_key / model / ingress_mode` 聚合与节点分布
- `Approvals`：看 pending approval、审批结果、超时与 webhook 触发
- `Operations`：看 cluster support、cluster coordination、node inventory、版本收敛状态
- `Settings`：维护 runtime docs、上游治理、透明接入、Runtime Baseline

如果你只想确认系统是否真的在工作，优先看：
1. `Traffic Logs` 有没有新记录
2. `Audit Timeline` 有没有对应 request_id
3. `Cost Analytics` 有没有聚合到 `repo / api_key / model`

## 常见问题速查

- 配置到底放 YAML 还是 DB：bootstrap / restart-required 留在 YAML；live runtime governance 进 DB。详见 `docs/FAQ.md`
- 应该先选哪种接入方式：优先 `base_url`，其次 `explicit_proxy`，最后再考虑 `transparent_interception`
- Codex / Claude Code 怎么接：支持 `base_url`、显式代理和透明接入三条路径
- transparent interception 是否已实现：已实现，但运维要求更高，建议受控 rollout
- 单机和集群是否都需要 Redis：单机可选，集群推荐必备

## 三种接入方式

### 1. `base_url`

这是最直接、最稳定的接入方式。

做法：
- 把客户端的 `base_url` 指到 indie 的 `L-HTTP`
- 让 `routing.upstream_governance` 决定真实上游

示意：
- 单机：指向你的 `channels.l_http.listen`
- 集群：使用 `make cluster-docker-status` 或 `make cluster-local-status` 输出的 `L-HTTP` 地址

适合：
- OpenAI-compatible 客户端
- 统一单入口治理
- 不想碰系统代理和透明接入规则的场景

### 2. `explicit_proxy`

这是 Codex / Claude Code / 通用 HTTPS 代理治理的推荐方式。

做法：
- 把客户端代理指到 indie 的 `C-HTTPS`
- 由 indie 做 CONNECT / MITM / 上游治理 / 审计

如果你在用 Codex CLI，仓库里已经带了推荐包装脚本：

```bash
bash ./scripts/codex_via_indie.sh
```

这个脚本会自动：
- 注入 `HTTP_PROXY` / `HTTPS_PROXY`
- 默认不启用 `ALL_PROXY`
- 管理 `NO_PROXY`
- 在启用 MITM 时自动注入 `NODE_EXTRA_CA_CERTS`

适合：
- 不想改客户端原始 provider 语义
- 想保留客户端原有 `base_url` 习惯
- 想让通用 HTTPS 流量统一过治理入口

### 3. `transparent_interception`

这是客户端最少侵入的接入方式，但也是运维要求最高的一种。

当前已实现：
- DB-backed runtime 文档
- Dashboard 状态与版本历史
- platform helper 脚本
- 透明 TLS data plane
- fail-open 行为与自动化测试

当前边界：
- 仅支持 macOS / Linux
- 需要平台权限与本机重定向规则
- 更适合作为受控 rollout 能力逐步启用
- 集群场景下规则应指向节点本地 `C-HTTPS` listener，而不是 LB

### 透明接入启用示例

先在 Dashboard 的 `Settings -> Transparent Interception` 中配置：
- `enabled`
- `platform_mode`
- `fail_open_policy`
- `listener`
- `target_hosts`

先做 helper readiness 校验：

```bash
bash ./scripts/transparent_interception.sh validate \
  --mode auto \
  --listener <c-https-listener> \
  --targets <llm-domain-1>,<llm-domain-2> \
  --json
```

只预览规则、不真正下发：

```bash
bash ./scripts/transparent_interception.sh render \
  --mode auto \
  --listener <c-https-listener> \
  --targets <llm-domain-1>,<llm-domain-2> \
  --dry-run \
  --json
```

确认通过后再真实启用：

```bash
sudo bash ./scripts/transparent_interception.sh enable \
  --mode auto \
  --listener <c-https-listener> \
  --targets <llm-domain-1>,<llm-domain-2>
```

禁用：

```bash
sudo bash ./scripts/transparent_interception.sh disable --mode auto
```

查看当前状态：

```bash
bash ./scripts/transparent_interception.sh status \
  --mode auto \
  --listener <c-https-listener> \
  --targets <llm-domain-1>,<llm-domain-2> \
  --json
```

## 上游治理

`Settings -> Upstream Governance` 是三种入口共享的主治理层。

推荐配置顺序：

1. 创建 upstream profiles
   - `id`
   - `provider`
   - `base_url`
   - `enabled`
2. 添加 route rules
   - 常见起点是 `api_key + model -> profile`
   - 简单场景可先只配置 `default_profile`
3. 用真实流量验证
   - 看 `Traffic Logs`
   - 看 `route_source`
   - 看 `upstream_profile_id`
   - 看 `ingress_mode`

路由优先级：
- 优先使用 `routing.upstream_governance`
- `channels.single_entry.protocol_routes` 仅作为兼容层 fallback

## 团队基线推广方式

推荐的团队工作流是 Dashboard-first，而不是“多台机器手改多份 YAML”：

1. 在 `Settings` 中调好：
   - `dashboard.runtime_settings`
   - `routing.upstream_governance`
   - `onboarding.transparent_interception`
   - `policy.active`
2. 在 `Runtime Baseline` 中导出当前 SQL bundle
3. 把这份 bundle 应用到其它环境或同事机器

## 运行时迁移

对于已经迁到 DB 的 runtime 配置，不建议继续在 `indie.yaml` 中长期维护。

推荐一次性迁移：

```bash
./bin/indie runtime migrate --config ./indie.yaml --strip-yaml=true
./bin/indie exec --config ./indie.yaml -- cat
```

当前已进入 DB-backed runtime 的内容包括：
- `mode`
- `fail_strategy`
- `approval.*`
- `cost.*`
- `semantic.*`
- `sse.*`
- `channels.l_ipc.enabled`
- `channels.l_ipc.fail_strategy`
- `channels.l_http.enabled`
- `channels.l_http.fail_strategy`
- `host_guard.enabled`
- `host_guard.mode`
- `host_guard.tier`
- `host_guard.fail_strategy`
- `channels.single_entry.*`
- `routing.upstream_governance`
- `onboarding.transparent_interception`

迁移命令还会把当前 `policy_file` 导入 shared DB 的 `policy.active`。运行期优先读取 DB 中的 active policy 版本。

## 发布与初始化产物

如果你要把 shared-state 放到 Postgres，仓库已经带了可发布的初始化产物：
- schema SQL：`deploy/postgres/00_runtime_shared_state_schema.sql`
- default runtime seed SQL：`deploy/postgres/05_runtime_defaults_seed.sql`
- default policy seed SQL：`deploy/postgres/10_policy_active_default_seed.sql`
- bootstrap script：`bash ./scripts/bootstrap_runtime_postgres.sh --dsn <postgres-dsn> [--config <worker-config>]`

## Roadmap

当前更适合继续增强的方向：
- 集群 rollout / restart / 运维链路继续硬化
- 更丰富的策略模板、校验、测试与发布工作流
- 更完整的团队基线导入导出与环境提升工具
- 更细粒度的自动化验收、性能基线与回归门禁

## 更多文档

README 已覆盖核心功能、启动方式、接入方式、Dashboard 使用、自动化验收与运行时治理主路径；下面这些文档主要用于更深入的专项说明。

- 日常使用与验收：`USAGE.md`
- active-active 部署：`docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- 拦截/观测矩阵：`docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`
- control plane 说明：`docs/CONTROL_PLANE_MVP.md`
- 常见问题：`docs/FAQ.md`
