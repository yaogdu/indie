# Clustered Active-Active Deployment

适用范围：`deployment.mode=clustered-active-active`

## 1. 支持口径

| 项目 | single-node | clustered active-active |
| --- | --- | --- |
| `indie` 二进制 | 同一套 | 同一套 |
| Load Balancer | 可选 | 必需 |
| Shared Postgres | 可选 | 必需 |
| Redis coordination | 可选 | 必需 |
| `L-IPC / HOST-GUARD` | node-local | 仍然 node-local |
| `L-HTTP / C-HTTPS / single-entry` | 可启用 | 作为 cluster 数据面入口 |

说明：

- 当前代码不会把 `Redis / Postgres` 缺失一律 hard fail 成“不可启动”。
- 但在 `clustered-active-active` 模式下，Dashboard `Operations -> Cluster Support` 和 `/api/system.cluster_support` 会明确把非 `Postgres + Redis` 拓扑标记为 unsupported。
- 单机模式下 `Redis` 仍然是可选项。

## 2. 参考资产

参考部署文件：

- `deploy/cluster/docker-compose.yaml`
- `deploy/cluster/nginx.conf`
- `deploy/cluster/worker-a.yaml`
- `deploy/cluster/worker-b.yaml`
- `scripts/check_cluster_support.sh`
- `scripts/walkthrough_cluster_compose.sh`
- `scripts/walkthrough_cluster_local.sh`
- `scripts/cluster_docker.sh`
- `scripts/cluster_local.sh`

该参考拓扑为：

`LB(Nginx stream) -> indie-a / indie-b -> shared Postgres + shared Redis`

其中：

- `mock-openai` / `mock-claude` 仅用于本地联调 single-entry 路由；生产环境应替换成企业自己的 OpenAI-compatible / Claude 上游。
- 任意一个 worker 的 Dashboard 都能展示 cluster 级 inventory、rollout、approval coordination、traffic rollup 和 cost analytics。

## 3. 启动方式

### 3.1 Docker 模式（自带共享依赖）

推荐直接使用一键脚本：

```bash
bash ./scripts/cluster_docker.sh up
# 或
make cluster-docker-up
```

常用辅助命令：

```bash
bash ./scripts/cluster_docker.sh status
bash ./scripts/cluster_docker.sh logs -f
bash ./scripts/cluster_docker.sh stop
bash ./scripts/cluster_docker.sh down --purge
```

如果你只是想给本地 non-Docker runner 提供共享依赖，可以只起 Postgres / Redis：

```bash
bash ./scripts/cluster_docker.sh up --deps-only
make cluster-docker-deps-up

# 停掉依赖
bash ./scripts/cluster_docker.sh stop --deps-only
make cluster-docker-deps-stop
```

如果你仍然想直接使用 compose 原命令，也可以执行：

```bash
docker compose -f deploy/cluster/docker-compose.yaml up -d --build
# 或直接跑自动化走查
make walkthrough-cluster-compose
```

默认暴露端口：

- LB `L-HTTP`: `http://127.0.0.1:27780`
- LB `C-HTTPS`: `http://127.0.0.1:27781`
- worker-a dashboard: `http://127.0.0.1:27801`
- worker-b dashboard: `http://127.0.0.1:27802`
- shared Postgres: `postgres://indie:indie@127.0.0.1:25432/indie?sslmode=disable`
- shared Redis: `redis://127.0.0.1:26379/0`

Dashboard token：

- `cluster-demo-token`

### 3.2 普通模式（本地 / Non-Docker，外部共享依赖）

日常使用推荐直接跑本地一键脚本：

```bash
bash ./scripts/cluster_local.sh up
# 或
make cluster-local-up
```

默认情况下，如果你没有显式传入 DSN / Redis URL，脚本会自动复用 Docker 侧暴露的共享依赖：

- Postgres: `postgres://indie:indie@127.0.0.1:25432/indie_local?sslmode=disable`
- Redis: `redis://127.0.0.1:26379/1`

这组默认值和 Docker demo cluster 隔离，不会和 `cluster-docker-up` 使用的 `indie` / Redis DB `0` 冲突。

最轻量的复用方式是：

```bash
make cluster-local-ready
```

如果你已经有企业内网提供的 Postgres / Redis，也可以显式指定：

```bash
export CLUSTER_SHARED_POSTGRES_DSN='postgres://indie:indie@127.0.0.1:5432/indie?sslmode=disable'
export CLUSTER_COORD_REDIS_URL='redis://127.0.0.1:6379/0'
bash ./scripts/cluster_local.sh up
```

该模式会：

- 本地启动两份 `indie` worker
- 本地启动一个轻量 L-HTTP LB 和一个轻量 C-HTTPS TCP LB
- 本地启动 mock upstream 验证 single-entry 路由
- 继续使用真实共享 `Postgres + Redis` 作为 cluster shared-state / coordination

常用辅助命令：

```bash
bash ./scripts/cluster_local.sh status
bash ./scripts/cluster_local.sh logs -f
bash ./scripts/cluster_local.sh stop
```

说明：

- local runner 自己不会单独拉起数据库或 Redis；如果你想从零开始一条命令完成，可直接使用 `make cluster-local-ready`。
- `make check-release` / `bash ./scripts/check_release.sh --cluster-mode local` 仍会复用独立的 local cluster 走查脚本。

### 3.3 Docker 镜像源可配置

如果宿主机访问 `docker.io` 不稳定，可直接通过环境变量切换到可达的镜像源或企业私有 registry：

```bash
export INDIE_BUILD_GO_IMAGE='your-registry/library/golang:1.23-alpine'
export INDIE_RUNTIME_IMAGE='your-registry/library/alpine:3.20'
export POSTGRES_IMAGE='your-registry/library/postgres:16-alpine'
export REDIS_IMAGE='your-registry/library/redis:7-alpine'
export NGINX_IMAGE='your-registry/library/nginx:1.27-alpine'
export MOCK_ECHO_IMAGE='your-registry/mendhak/http-https-echo:31'

make walkthrough-cluster-compose
```

这些变量同样会被 `make check-release` 和 `bash ./scripts/check_release.sh --cluster-mode docker` 继承。

## 4. 启动后核对

优先使用 control-plane contract 口径进行校验：

```bash
bash ./scripts/check_cluster_support.sh \
  --url http://127.0.0.1:17800 \
  --token <control-plane-token> \
  --expect-supported true \
  --require-node-count 2 \
  --require-config-converged true
```

期望输出包含：

- `status: healthy`
- `supported: True`
- `config_converged: True`
- `node_count: 2`

如果当前只有本地 cluster demo（`deploy/cluster/docker-compose.yaml` 仅启动 workers + LB，没有额外 control-plane 实例），则显式回退到 node-local 口径：

```bash
bash ./scripts/check_cluster_support.sh \
  --url http://127.0.0.1:27801 \
  --token cluster-demo-token \
  --scope node-local \
  --expect-supported true \
  --require-node-count 2
```

如果把 worker 配置改回：

- `storage.shared_state.driver=sqlite`
- 或 `storage.coordination.driver=memory`

则同一命令会打印 warning，并在 `--expect-supported true` 时返回非 0。

## 5. 使用方式

### 5.1 OpenAI-compatible / Codex 类客户端

把客户端 `base_url` 指向 LB 的 `L-HTTP` 端口，例如：

```text
http://127.0.0.1:27780
```

single-entry 会根据请求协议、provider alias、model alias 做路由识别，再转发到配置里的 `protocol_routes`。

### 5.2 Claude Code / C-HTTPS 代理接入

把 `HTTPS_PROXY` 或显式代理配置指向：

```text
http://127.0.0.1:27781
```

若开启了 MITM，客户端还需要信任 `channels.c_https.ca_cert_path` 对应的 CA。

### 5.3 Dashboard 观测

任一 worker dashboard 中应可看到：

- `Operations -> Cluster Support`: 当前拓扑是否受支持，是否缺 Postgres / Redis
- `Operations -> Cluster Coordination`: 节点数、stale 节点、最近 config versions、审批协调信号
- `Traffic Logs`: 可按 `node`、`deployment` 过滤
- `Audit Timeline`: 可按 `node`、`deployment` 过滤
- `Cost Analytics`: 按 `repo / api_key / model` 聚合，并保留 `node breakdown`

## 6. 验收建议

最少执行以下 5 类检查：

1. 节点 inventory

```bash
curl -s -H 'Authorization: Bearer cluster-demo-token' \
  http://127.0.0.1:27801/api/system
```

确认：

- `cluster_operations.node_count >= 2`
- `cluster_operations.state_counts.ready >= 1`

2. single-entry 路由

```bash
curl -s -X POST http://127.0.0.1:27780/responses \
  -H 'Content-Type: application/json' \
  -d '{"model":"gpt-5.4","input":"hello from cluster"}'
```

3. traffic / audit / cost 是否入库

在 worker dashboard 中确认：

- `Traffic Logs` 有新记录
- `Audit Timeline` 有对应 request_id
- `Cost Analytics` 中 `repo / api_key / model` 有聚合数据

4. `C-HTTPS` proxy connect

- 通过 LB 的 `C-HTTPS` 入口发起 `CONNECT` 到 allowlist 目标，应返回 `200` 并可完成隧道转发。
- 对不在 allowlist 中的目标发起 `CONNECT`，应返回 `403`，reason 包含 `C_HTTPS_UNKNOWN_EGRESS`。
- `scripts/walkthrough_cluster_compose.sh` 与 `scripts/walkthrough_cluster_local.sh` 已自动覆盖这两条校验。

5. unsupported topology warning

把 worker 配置临时改成非 `postgres + redis` 组合后重启，再执行：

```bash
bash ./scripts/check_cluster_support.sh \
  --url http://127.0.0.1:27801 \
  --token cluster-demo-token \
  --scope node-local \
  --expect-supported false
```

## 7. 运维说明

- 集群模式下，shared analytics / approvals / config versions / node registry 依赖 shared-state 层。
- worker 重启遵循 `readiness -> drain -> exit`；cluster 视图会把 draining/stale 状态暴露到 dashboard、control-plane `/api/v1/cluster/contract` 与 `/api/system`。
- `L-IPC / HOST-GUARD` 仍是 node-local，不能通过 LB 直接变成 cluster 全局入口。
- 若 control-plane 也做 HA，建议使用 `Nginx / APISIX / Envoy -> control-plane instances -> shared Postgres + shared Redis`；实例之间不依赖直连 RPC。
- control-plane HA 下，sticky 仅用于提升 websocket/HTTP 命中率；session ownership 与 write leader 以 coordinator 为准，而不是以 ingress 命中实例为准。
- 单机模式下 `Redis` 仍可选；worker cluster 与 multi-instance control-plane HA 的支持口径中都应视为必备依赖。
