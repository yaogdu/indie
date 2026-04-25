# 架构说明

[English](ARCHITECTURE.en.md) | [中文](ARCHITECTURE.md)

适用版本：`0.1.0`

这份文档关注的是当前公开版本的设计思路，不是把所有内部实现细节都摊开。

## 1. 设计目标

`indie 0.1.0` 当前主要解决四类问题：

1. 给 Agent / LLM 客户端提供统一接入网关
2. 把 routing、policy、approval、audit、cost 收敛到同一运行时
3. 让团队共享治理配置从本地 YAML 迁到 Dashboard + shared DB
4. 保留从单机工作站演进到 active-active cluster 的路径

## 2. 当前公开产品边界

当前公开稳定表面只强调两种接入方式：

- `base_url`
- `explicit_proxy`

当前不再把 `transparent_interception` 作为公开稳定路径。

这意味着：

- 文档与 onboarding 优先围绕 `L-HTTP` 和 `C-HTTPS`
- 单机工作站的推荐路径应足够简单
- 多上游治理能力继续存在，但不应干扰单上游默认使用

## 3. 系统分层

### 3.1 接入层

`indie` 当前主要暴露四类数据面通道：

- `L-HTTP`
- `C-HTTPS`
- `L-IPC`
- `HOST-GUARD`

其中公开稳定路径主要围绕：

- `L-HTTP`：承接 `base_url`
- `C-HTTPS`：承接 `explicit_proxy`

### 3.2 路由层

路由层分成两层能力：

#### `single_entry`

这是简单、稳定、确定性的默认路由层。

适合：

- 单上游
- 单协议
- 想先把客户端稳定接入

典型配置是：

- `channels.single_entry.enabled = true`
- `channels.single_entry.protocol_routes.openai_compatible = <real upstream>`

#### `routing.upstream_governance`

这是多上游治理层，而不是基础转发层。

适合：

- 多个 upstream profile
- 不同 `api_key` 走不同上游
- 不同模型走不同 provider
- 某个 credential 固定绑定某个 profile

所以二者关系是：

- 简单场景：先用 `single_entry`
- 多上游场景：再叠加 `upstream_governance`

## 4. 治理层

治理层主要包括：

- `Access Control`
- `Ingress Admission`
- `Policy Engine`
- `Approvals`
- `Policy Ops`

它们分别解决：

- 谁可以登录 Dashboard
- 哪些凭证能进入数据面
- 哪些请求可以直接放行 / 拒绝 / 待审批
- 如何在真实证据基础上迭代策略

## 5. 观测层

观测层主要包括：

- `Traffic Logs`
- `Audit Timeline`
- `Cost Analytics`
- `Operations`

分别回答：

- 请求是否真的经过 indie
- 某次策略决策是怎么来的
- 成本归因到了哪个 repo / key / model
- 当前进程、listener、runtime 状态是否健康

## 6. 运行时配置模型

### 6.1 `indie.yaml` 的职责

YAML 仍然保留 bootstrap / restart-required 配置，例如：

- 监听地址
- 证书路径
- shared-state backend
- child 启动方式
- policy 文件 bootstrap

### 6.2 DB-backed runtime 的职责

适合热更新和团队共享的运行时治理文档，优先进入 DB，例如：

- `single_entry`
- `upstream_governance`
- `policy.active`
- access governance
- runtime baseline

当前推荐模型是：

- YAML 负责“把进程拉起来”
- DB 负责“让团队共享治理状态”

## 7. Dashboard 设计

Dashboard 不是单页配置编辑器，而是按职责拆开的治理面板。

当前应从这些页面理解系统：

- `Overview`
- `Traffic Logs`
- `Audit Timeline`
- `Cost Analytics`
- `Access Control`
- `Upstream Governance`
- `Settings`
- `Operations`
- `Policy Ops`

其中：

- `Upstream Governance` 负责多上游路由治理
- `Settings` 负责常规运行时设置与 runtime baseline

## 8. 典型使用场景

### 场景 A：本机用 Codex，经由单一 OpenAI-compatible 上游

推荐：

- `scripts/codex_via_indie.sh`
- `L-HTTP`
- `single_entry.protocol_routes.openai_compatible`

不建议一开始就启用：

- `routing.upstream_governance`

### 场景 B：普通 OpenAI-compatible 客户端统一接入

推荐：

- 客户端 `base_url -> L-HTTP`
- 使用 `single_entry`

### 场景 C：需要保留客户端现有 provider 语义

推荐：

- `explicit_proxy`
- `C-HTTPS`

### 场景 D：多团队、多上游、共享治理

推荐：

- `Access Control`
- `Upstream Governance`
- shared-state backend
- cluster 部署路径

## 9. 单机与集群

### 9.1 单机

重点是：

- 快速接入
- 单机可观测
- Dashboard-first 治理

### 9.2 集群

重点是：

- shared-state backend
- runtime documents 共享
- coordination / visibility 收敛
- active-active worker 与 LB

如果你已经进入这个阶段，继续阅读：

- [docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)
- [docs/OPERATIONS.md](OPERATIONS.md)

## 10. 一个关键边界

当前实现里，`upstream_governance` 开启后，对带 API key 的请求是严格匹配模式。

这意味着：

- 它不是“有 default_profile 就兜底一切”
- 如果请求带了 API key，但没有命中 route，可能直接拒绝

所以对单上游场景，推荐默认路径仍然是：

- `single_entry.protocol_routes`

而不是：

- 一上来就启用 `upstream_governance`

## 11. 继续阅读

- 总览与定位：[README.md](../README.md)
- 使用方法：[USAGE.md](../USAGE.md)
- 文档导航：[DOCS.md](DOCS.md)
- 常见问题：[FAQ.md](FAQ.md)
