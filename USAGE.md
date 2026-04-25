# indie 使用指南

[English](USAGE.en.md) | [中文](USAGE.md)

适用版本：`0.1.0`

这份文档回答三个问题：

- 我应该用哪种接入方式
- 我应该怎么在本机真正跑起来
- Dashboard 里各个页面分别拿来做什么

## 1. 推荐路径

对当前公开版本，推荐按下面顺序选型：

1. `Codex CLI / OpenAI-compatible 客户端`
   优先使用 `base_url -> L-HTTP`
2. `Claude Code / 保持原 provider 语义的 HTTPS 客户端`
   使用 `explicit_proxy -> C-HTTPS`
3. `需要多上游、多团队、多凭证绑定`
   在前两种入口稳定后，再启用 `Upstream Governance`

当前不再把 `transparent_interception` 作为公开稳定路径。

## 2. 单机启动

最短路径：

```bash
make build
make start
make status
```

默认 Dashboard：`http://127.0.0.1:17800/`

如果你更习惯脚本：

```bash
bash ./scripts/indie_start.sh --wait-ready 10 -- ./bin/demo-mcp
bash ./scripts/indie_status.sh
```

停止与日志：

```bash
make stop
make logs
```

或：

```bash
bash ./scripts/indie_stop.sh --all
bash ./scripts/indie_logs.sh
```

说明：

- 脚本是 `bash` 脚本；你在 `fish-shell` 下也可以直接执行 `bash ./scripts/...`
- 空库首启时，Dashboard 默认账号是 `admin / admin`
- 登录后应立即修改密码

## 3. Codex CLI 接入

这是当前最推荐的本机使用方式。

### 3.1 新开会话

```bash
bash ./scripts/codex_via_indie.sh --bootstrap
```

这条命令会做几件事：

- 确保 `indie` 已启动
- 启用 `L-HTTP`
- 启用 `single_entry`
- 把当前 Codex provider 的真实上游同步到 `channels.single_entry.protocol_routes.openai_compatible`
- 仅对这次 Codex 进程临时改成 `http://127.0.0.1:17780`

它不会再像旧方案那样给整个 Codex 进程导出全局 `HTTP_PROXY/HTTPS_PROXY`。

### 3.2 恢复已有会话

```bash
bash ./scripts/codex_via_indie.sh resume --last
```

指定会话：

```bash
bash ./scripts/codex_via_indie.sh resume <SESSION_ID>
```

### 3.3 只启动服务，不立刻进入 Codex

```bash
bash ./scripts/codex_via_indie.sh --bootstrap-only
```

### 3.4 如果你明确要走显式代理

```bash
bash ./scripts/codex_via_indie.sh --via-proxy
```

适用场景：

- 你想保留客户端原本的 provider 语义
- 你明确要让请求经过 `C-HTTPS`
- 你愿意处理 MITM 证书信任

## 4. OpenAI-compatible 客户端接入

如果不是 Codex，而是一般 OpenAI-compatible SDK / 客户端，推荐用 `L-HTTP`。

### 4.1 运行侧配置

简单单上游时，推荐这样配置：

- `channels.l_http.enabled = true`
- `channels.single_entry.enabled = true`
- `channels.single_entry.protocol_routes.openai_compatible = <真实上游 base_url>`

对于单上游场景，通常不需要先开启 `routing.upstream_governance`。

### 4.2 客户端侧配置

一般把客户端 `base_url` 指向：

```text
http://127.0.0.1:17780/v1
```

示例：

```bash
curl -s http://127.0.0.1:17780/healthz

curl -s -X POST http://127.0.0.1:17780/v1/responses \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer sk-demo' \
  -d '{"model":"gpt-5.4","input":"hello"}'
```

说明：

- 对 Codex，推荐仍然用包装脚本，不要自己手配
- 对一般 OpenAI SDK，`/v1` 路径通常更符合客户端默认行为

## 5. 显式代理客户端接入

如果你要治理的是通用 HTTPS 客户端，而不是单纯的 OpenAI-compatible `base_url`，可以走 `C-HTTPS`。

典型配置：

```bash
export HTTP_PROXY=http://127.0.0.1:17781
export HTTPS_PROXY=http://127.0.0.1:17781
```

说明：

- 入口是 `C-HTTPS`
- 适合 Codex / Claude Code / 通用 HTTPS 客户端
- 如果开启 MITM，需要处理证书信任
- 对 Codex 本机使用，仍优先使用 `scripts/codex_via_indie.sh`

## 6. Upstream Governance 什么时候用

`Upstream Governance` 不是“基础转发开关”，而是“多上游路由治理层”。

适合这些场景：

- 不同 API key 走不同上游
- 不同模型走不同 provider
- 某个 credential 绑定固定上游
- 团队成员维护不同上游资产

不适合这些场景：

- 只有一个真实上游
- 只是想把 Codex 转发到 `cc.aihezu.dev/openai`
- 还没有明确的多上游治理规则

一个常见误区是：

- 开启了 `routing.upstream_governance`
- 但没有给当前 API key 配 route
- 结果请求先被 governance 拦住，出现
  `UPSTREAM_GOVERNANCE_ROUTE_NOT_FOUND`

所以对单上游场景，推荐先只用 `single_entry.protocol_routes.openai_compatible`。

## 7. Dashboard 页面说明

### 7.1 Overview

看整体运行状态、近况卡片、热点聚合。

适合：

- 快速确认服务有没有流量
- 看最近活跃会话 / 仓库 / 模型 / API key

### 7.2 Traffic Logs

看请求级别流量记录、筛选条件、热点聚合。

适合：

- 看某个请求到底有没有经过 indie
- 看 ingress mode、route source、upstream profile

### 7.3 Audit Timeline

看审计决策时间线。

适合：

- 看 ALLOW / DENY / APPROVE 的策略结果
- 看某次阻断的原因

### 7.4 Cost Analytics

看按 API key / repo / model 聚合的成本。

适合：

- 看真实经过 indie 的模型流量成本
- 看 repo / key / model 的归因

### 7.5 Access Control

管理：

- 本地账号
- 凭证资产
- ingress admission

### 7.6 Upstream Governance

管理：

- upstream profiles
- route rules
- default profile
- 多上游治理文档

### 7.7 Settings

管理：

- 常规运行时设置
- runtime baseline
- hot-reloadable 字段

### 7.8 Operations

看：

- 进程 / listener / restart 状态
- cluster 支持信息
- 运行期内部状态

### 7.9 Policy Ops

管理：

- 策略建议
- draft 编辑
- validate / test / apply / rollback

## 8. 让 Dashboard 先有数据

如果你刚启动 Dashboard 看到是空的，通常只是因为还没有流量。

可以直接灌样例数据：

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

适合：

- 演示 Dashboard 页面
- 验证聚合逻辑
- 检查 repo / session / api_key / model 维度

## 9. 验证与验收

日常验证：

```bash
make check
make check-scenarios
make perf-baseline-test
```

走查：

```bash
make walkthrough-p0
make walkthrough-dashboard-full
make walkthrough-access-control
```

发布前：

```bash
make check-release
```

## 10. 集群与运维

如果你已经不是单机使用，而是要做 shared-state / active-active：

- 集群部署看：[docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)
- 运维看：[docs/OPERATIONS.md](docs/OPERATIONS.md)
- control plane 看：[docs/CONTROL_PLANE.md](docs/CONTROL_PLANE.md)

## 11. 常见问题

### Dashboard 里是空的

通常只是没有流量，先跑：

```bash
make seed-dashboard-data
```

### Codex 出现 `UPSTREAM_GOVERNANCE_ROUTE_NOT_FOUND`

说明当前启用了 `routing.upstream_governance`，但没有给这把 API key 配 route。

对单上游场景：

- 关闭 `upstream_governance`
- 只保留 `single_entry.protocol_routes.openai_compatible`

### 热点卡片里出现旧的 `transparent_interception`

那是历史数据，不代表当前仍在使用透明拦截。

当前公开稳定路径仍然是：

- `base_url`
- `explicit_proxy`

## 12. 文档继续阅读

- 文档总览：[docs/DOCS.md](docs/DOCS.md)
- README 总述：[README.md](README.md)
- 架构说明：[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- FAQ：[docs/FAQ.md](docs/FAQ.md)
