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

## 2. 三种接入方式该先用哪个？

推荐顺序：

1. `base_url`
   适合最简单、最确定的单入口接法。
2. `explicit_proxy`
   适合 Codex / Claude Code / 通用 HTTPS 治理，不用改原本 provider 语义。
3. `transparent_interception`
   适合明确需要“客户端无感”接入，且愿意管理平台重定向规则的场景。

## 3. Codex 接 indie 时，到底要不要配置 `base_url` 或 proxy？

取决于你选哪种入口：

- `base_url`：需要，把客户端 `base_url` 指到 indie 的 `L-HTTP`
- `explicit_proxy`：需要，把代理指到 indie 的 `C-HTTPS`，或直接用：

```bash
bash ./scripts/codex_via_indie.sh
```

- `transparent_interception`：客户端侧不需要改 endpoint，但宿主机上仍然需要下发透明重定向规则

## 4. transparent interception 现在算完成了吗？

算已实现，但不等于“默认适合所有环境一键开启”。

当前已包含：
- runtime 文档
- dashboard 状态与版本历史
- platform helper
- transparent TLS data plane
- fail-open 行为
- 自动化测试

当前边界：
- 仅支持 macOS / Linux
- 需要平台权限
- 更适合作为受控 rollout 能力逐步启用
- 集群中透明规则应指向节点本地 `C-HTTPS`，不是 LB

所以：
- “transparent data plane 未完成” 这句不应再出现在公开文档里
- 更准确的对外表述应是“已实现，但运维要求较高，建议受控 rollout”

## 5. Dashboard 启动后为什么是空的？

通常只是因为还没有流量或样例数据。

可以直接灌数：

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

## 6. 开启 MITM 后，Codex 或其它 Node 客户端连不上怎么办？

最常见原因是证书不受信。

优先用仓库自带脚本：

```bash
bash ./scripts/codex_via_indie.sh
```

它会在 `MITM` 开启且配置了 CA 证书路径时，自动注入 `NODE_EXTRA_CA_CERTS`。

## 7. transparent helper 校验失败，一般先查什么？

优先看这几项：
- `listener` 是否指向当前节点本地 `C-HTTPS`
- listener 是否健康
- target host 在当前机器上是否能解析
- 当前平台是否是 macOS / Linux
- 当前用户是否有足够权限安装重定向规则

常用排查命令：

```bash
bash ./scripts/transparent_interception.sh validate --mode auto --listener <c-https-listener> --targets <llm-domain> --json
bash ./scripts/transparent_interception.sh render --mode auto --listener <c-https-listener> --targets <llm-domain> --dry-run --json
```

## 8. 为什么 cluster 节点之间没有共享同一份 runtime 状态？

通常是这些问题之一：
- 没有连到同一套 shared-state backend
- Postgres 配置错误或缺失
- Redis 配置错误或缺失
- 改动发生在某个节点本地，但没有真正写入 shared DB

对于 active-active 集群，推荐基线是：
- `Postgres` 负责 shared runtime / version / baseline
- `Redis` 负责协调与可见性收敛

## 9. 单机能不能不用 Redis？集群呢？

可以。

建议口径：
- 单机：Redis 可选
- 集群：Redis 应作为标准依赖

代码上可以不强制死卡，但在公开文档和部署基线中，集群模式应明确写成 `Postgres + Redis`。

## 10. 哪里看更详细的使用文档？

- 日常使用：`USAGE.md`
- 集群部署：`docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- 观测矩阵：`docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`
- control plane：`docs/CONTROL_PLANE_MVP.md`
