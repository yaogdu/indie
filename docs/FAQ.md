# FAQ

[English](FAQ.en.md) | [中文](FAQ.md)

## 1. 是否必须把所有配置都迁到 DB？

不需要。

`indie.yaml` 仍然负责 bootstrap / restart-required 配置，例如：
- 监听地址
- 证书路径
- dashboard token bootstrap
- policy file bootstrap / import source
- shared-state backend 选择

DB-backed runtime 主要用于需要热更新、需要团队共享、需要在集群节点间同步的治理配置。

## 2. 两种接入方式该先用哪个？

推荐顺序：

1. `base_url`
   适合最简单、最确定的单入口接法。
2. `explicit_proxy`
   适合 Codex / Claude Code / 通用 HTTPS 治理，不用改原本 provider 语义。

## 3. Codex 接 indie 时，到底要不要配置 `base_url` 或 proxy？

取决于你选哪种入口：

- `base_url`：需要，把客户端 `base_url` 指到 indie 的 `L-HTTP`
- `explicit_proxy`：需要，把代理指到 indie 的 `C-HTTPS`

Codex 推荐直接用仓库脚本，它默认走临时 `L-HTTP base_url override`，不会给整个 Codex 进程导出全局代理环境；如果还残留透明拦截时代的 `upstream_governance` 文档，也会默认关闭：

```bash
bash ./scripts/codex_via_indie.sh --bootstrap
```

恢复已有会话：

```bash
bash ./scripts/codex_via_indie.sh resume --last
```

## 4. Dashboard 启动后为什么是空的？

通常只是因为还没有流量或样例数据。

可以直接灌数：

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

## 5. 开启 MITM 后，Codex 或其它 Node 客户端连不上怎么办？

最常见原因是证书不受信。

优先用仓库自带脚本：

```bash
bash ./scripts/codex_via_indie.sh --bootstrap
```

默认路径不依赖 `MITM`。

如果你明确要走显式代理模式，再用：

```bash
bash ./scripts/codex_via_indie.sh --via-proxy
```

这时脚本会在 `MITM` 开启且配置了 CA 证书路径时，自动注入 `NODE_EXTRA_CA_CERTS`。

## 6. 为什么 cluster 节点之间没有共享同一份 runtime 状态？

通常是这些问题之一：
- 没有连到同一套 shared-state backend
- Postgres 配置错误或缺失
- Redis 配置错误或缺失
- 改动发生在某个节点本地，但没有真正写入 shared DB

对于 active-active 集群，推荐基线是：
- `Postgres` 负责 shared runtime / version / baseline
- `Redis` 负责协调与可见性收敛

## 7. 单机能不能不用 Redis？集群呢？

可以。

建议口径：
- 单机：Redis 可选
- 集群：Redis 应作为标准依赖

代码上可以不强制死卡，但在公开文档和部署基线中，集群模式应明确写成 `Postgres + Redis`。

## 8. 哪里看更详细的使用文档？

- 文档总览：`docs/DOCS.md`
- 日常使用：`USAGE.md`
- 架构设计：`docs/ARCHITECTURE.md`
- 集群部署：`docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- 观测矩阵：`docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`
- control plane：`docs/CONTROL_PLANE.md`
