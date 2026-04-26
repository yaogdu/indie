# 文档导航

[English](DOCS.en.md) | [中文](DOCS.md)

适用版本：`0.1.0`

这份文档不是功能说明书，而是“怎么读这套文档”的导航页。

## 1. 先看什么

### 如果你第一次接触 indie

按这个顺序读：

1. [README.md](../README.md)
2. [USAGE.md](../USAGE.md)
3. [docs/FAQ.md](FAQ.md)

### 如果你想理解设计

按这个顺序读：

1. [README.md](../README.md)
2. [docs/ARCHITECTURE.md](ARCHITECTURE.md)
3. [docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)

### 如果你已经开始运维

按这个顺序读：

1. [USAGE.md](../USAGE.md)
2. [docs/OPERATIONS.md](OPERATIONS.md)
3. [docs/FAQ.md](FAQ.md)

## 2. 文档分层

### 产品总述

- [README.md](../README.md)

回答：

- `indie` 是什么
- 适合什么场景
- 两种稳定接入方式是什么
- 如何快速开始

### 使用方法

- [USAGE.md](../USAGE.md)

回答：

- 本机怎么启动
- Codex 怎么接入
- OpenAI-compatible 客户端怎么接入
- 显式代理怎么接入
- Dashboard 各页面怎么用

### 设计与边界

- [docs/ARCHITECTURE.md](ARCHITECTURE.md)

回答：

- 为什么产品表面只推荐 `base_url` 和 `explicit_proxy`
- `single_entry` 与 `upstream_governance` 的职责区别
- 什么配置放 YAML，什么配置放 DB
- 单机与集群的设计边界

### 集群与部署

- [docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)
- [docs/CONTROL_PLANE.md](CONTROL_PLANE.md)

回答：

- 如何从单机演进到 active-active cluster
- shared-state、control plane、LB 的职责是什么

### 运维与验收

- [docs/OPERATIONS.md](OPERATIONS.md)
- [docs/PERFORMANCE_BASELINE.md](PERFORMANCE_BASELINE.md)

回答：

- 如何做启动、健康检查、重启、回滚
- 如何做性能基线和 release gate

### 常见问题

- [docs/FAQ.md](FAQ.md)

回答：

- 为什么 Dashboard 是空的
- 为什么出现 `UPSTREAM_GOVERNANCE_ROUTE_NOT_FOUND`
- 单机和集群是否需要 Redis / Postgres

## 3. 当前公开版本的设计重点

### 3.1 设计目标

`indie 0.1.0` 当前公开版本主要服务于这几类目标：

- 把 Agent / LLM 流量统一纳入治理
- 给单机工作站一个可直接落地的接入方式
- 让团队共享治理状态从 YAML 迁到 Dashboard + shared DB
- 给后续 cluster 化保留演进空间

### 3.2 稳定公开路径

当前公开稳定入口只有两种：

- `base_url`
- `explicit_proxy`

`transparent_interception` 不再作为公开稳定路径说明。

### 3.3 路由设计

路由分成两层：

- `single_entry.protocol_routes`
  适合简单、稳定、单上游转发
- `routing.upstream_governance`
  适合多上游、多凭证、多模型路由治理

单上游场景，通常先用前者即可。

## 4. 典型使用场景

### 场景 A：本机用 Codex，经由自定义 OpenAI-compatible 上游

推荐：

- `scripts/codex_via_indie.sh`
- `L-HTTP`
- `single_entry.protocol_routes.openai_compatible`

不需要先开启：

- `upstream_governance`

### 场景 B：OpenAI-compatible 客户端统一接入

推荐：

- 客户端 `base_url -> http://127.0.0.1:17780/v1`
- `L-HTTP`
- `single_entry`

### 场景 C：需要保留客户端原 provider 语义

推荐：

- `explicit_proxy`
- `C-HTTPS`

### 场景 D：团队治理 / 多上游 / 集群

推荐：

- `Upstream Governance`
- `Access Control`
- shared-state backend
- cluster 部署文档

## 5. 常见阅读误区

### “有 Upstream Governance，就应该默认开启”

不对。

对于单上游场景，它通常不是第一步，而是后续多上游治理能力。

### “Dashboard 热点卡片就是当前配置”

不对。

很多热点卡片是基于当前筛选窗口内的历史流量聚合，不等于当前生效配置。

### “Settings 页面就等于全部治理入口”

不对。

当前文档口径下，Dashboard 主要入口应分开理解：

- `Access Control`
- `Upstream Governance`
- `Settings`
- `Operations`
- `Policy Ops`

## 6. 推荐阅读顺序

### 单机第一次使用

1. [README.md](../README.md)
2. [USAGE.md](../USAGE.md)
3. [FAQ.md](FAQ.md)

### 想理解设计

1. [README.md](../README.md)
2. [ARCHITECTURE.md](ARCHITECTURE.md)
3. [CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)

### 想落地运维流程

1. [USAGE.md](../USAGE.md)
2. [OPERATIONS.md](OPERATIONS.md)
3. [PERFORMANCE_BASELINE.md](PERFORMANCE_BASELINE.md)
