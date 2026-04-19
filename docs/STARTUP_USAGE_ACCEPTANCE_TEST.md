# indie 启动到验收操作手册

适用版本：`indie 0.6.0`（执行 `indie version` 可确认）。

## 步骤 0：准备环境

- Go `1.23.x`
- 项目目录：`/Users/tobyd/Documents/agents/indie`
- 默认配置：`./indie.yaml`
- 默认 Dashboard：`http://127.0.0.1:17800/`

先检查端口冲突：

```bash
lsof -nP -iTCP:17800 -sTCP:LISTEN
```

如果有旧进程占用，先停止：

```bash
kill <PID>
# 必要时
kill -9 <PID>
```

## 步骤 1：构建并启动

```bash
mkdir -p ./bin
go build -o ./bin/indie ./cmd/indie
go build -o ./bin/demo-mcp ./cmd/demo-mcp
./bin/indie exec --config ./indie.yaml -- ./bin/demo-mcp
```

接入你的 MCP Server 时，把最后一行替换为：

```bash
./bin/indie exec --config ./indie.yaml -- <your-mcp-server> [args...]
```

如需单实例同时支持 OpenAI-compatible 与 Claude Code stdio 载荷，可显式启用混合协议：

```bash
./bin/indie exec --config ./indie.yaml --protocol auto -- <your-mcp-server> [args...]
```

也可直接用脚本快捷启动：

```bash
bash ./scripts/indie_start.sh --wait-ready 10 -- ./bin/demo-mcp
```

脚本启动成功后会直接打印：

- `Dashboard token: <token>`

默认最多等待 3 秒读取 token 文件，可用 `--token-wait <sec>` 调整。

`fish-shell` 用户同样使用这套命令，前缀保持 `bash` 即可。

停止/重启/状态/日志：

```bash
bash ./scripts/indie_stop.sh --all
bash ./scripts/indie_restart.sh --wait-ready 10 -- ./bin/demo-mcp
bash ./scripts/indie_status.sh
bash ./scripts/indie_logs.sh
```

codex 通过 indie 代理启动（推荐）：

```bash
bash ./scripts/codex_via_indie.sh
```

说明：当 `channels.c_https.mitm_enabled=true` 时，脚本会自动设置 `NODE_EXTRA_CA_CERTS=<ca_cert_path>`，降低 Node 客户端 TLS 断流概率。

macOS 系统级代理开关（可选）：

```bash
bash ./scripts/macos_proxy_on.sh
bash ./scripts/macos_proxy_off.sh
```

脚本语义：

- 默认单实例：同一份 `--config` 已有实例时，不重复拉起。
- `--replace`：替换同 config 旧实例。
- `--allow-multi`：显式允许多实例（高级模式，仅在你明确需要时使用）。
- 多实例不是集群/HA，只是本机多个独立进程。
- `C-HTTPS` 当前是显式 CONNECT 代理，不是透明 TLS 捕获；要采集 codex 流量，仍需代理接入（环境变量或系统代理）。

## 步骤 2：登录 Dashboard

当 `console.auto_generate_token=true` 时，读取 token：

```bash
cat ./.indie_dashboard_token
```

说明：仅在 Dashboard 监听成功后才会写入该文件；在 Dashboard 点击 `Rotate Access Token` 后，该文件会同步更新为新 token。

浏览器访问：

```text
http://127.0.0.1:17800/
```

在登录页输入 token 进入控制台。

可选：点击顶部 `Restart Service` 按钮可在 Dashboard 内触发服务重启，无需回终端手动重启。

当前版本的重启模型是平滑接管：

- 新 worker 会先绑定 Dashboard 与各 gateway listener
- 新 worker `ready` 之后，旧 worker 才进入 `draining`
- 当前通过 `indie` 转发的 Codex / OpenAI-compatible / Claude Code 会话不会因为重启立刻断开
- 若 `console.auto_generate_token=true`，Dashboard 发起的重启会继承当前 token，不会强制重新登录

注意：该按钮只重启“当前实例”，不会自动清理同 config 的其他残留实例。

## 步骤 3：完成一次基础使用验证

左侧菜单确认可见：

- `Overview`
- `Operations`
- `Pending Approvals`
- `Audit Timeline`
- `Traffic Logs`
- `Semantic Alerts`
- `Approval History`
- `Policy Ops`
- `Settings`

执行基础 API 检查（token 换成你的值）：

```bash
curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/livez
curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/readyz
curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/api/overview
curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/api/system
```

在 `Settings` 改一个热更新项后点 `Save Settings`，返回中应看到：

- `applied_runtime_fields`（热生效字段）
- `restart_required_fields`（需要重启字段）

## 步骤 3.0b：验证策略工具、配置历史与回滚

先跑本地策略 CLI：

```bash
./bin/indie policy validate --file ./policy.default.yaml
./bin/indie policy test --file ./policy.default.yaml
./bin/indie policy test --file ./policy.default.yaml --payload 'rm -rf /tmp'
```

通过标准：

- `policy validate` 返回 `OK` 或等价成功信息
- `policy test` 能输出场景通过结果
- 单 payload 测试能打印匹配规则与最终决策

再核对 Dashboard：

- `Policy Ops` 面板可看到 `Suggested Rules / Config Versions / Rollback` 三块内容
- 从 `Traffic Logs` 或 `Audit Timeline` 触发 `GUARD` / `RELAX` 后，会生成 draft suggestion，而不是自动生效
- 在 `Config Versions` 中能看到刚才 `Settings` 保存生成的新版本记录
- 点击 `Rollback` 后，版本历史新增一条 `rollback` 来源记录，且配置回到目标版本

API 侧可补充核对：

```bash
curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/api/config/versions
curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/api/policy/suggestions
```

## 步骤 3.0：验证平滑重启接管


在 Dashboard 顶部点击 `Restart Service`，或者直接调用：

```bash
curl -X POST   -H "Authorization: Bearer <ACCESS_TOKEN>"   -H "Content-Type: application/json"   -d '{"reason":"acceptance_restart"}'   http://127.0.0.1:17800/api/restart
```

期望行为：

- API 返回 `{"ok":true,"message":"restart scheduled"...}`
- 页面短暂刷新后仍能进入 Dashboard，不需要重新读取 token
- `Operations -> Process & Reload` 中可以看到：
  - `worker_pid` 已切换为新 pid
  - `handoff_status` 显示为 `replacement active`
  - `previous_worker_pid` 显示旧 pid
  - `replacement_worker_pid` 显示当前新 pid
  - `Recent handoffs` 出现本次接管记录
- `curl -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/readyz` 在重启前后都返回 `{"ok":true}`
- 若重启前已有真实流量，`Cost Analytics` 中对应的 `session_id / api_key / repo` 聚合在重启后仍可见，不会因为 worker 切换直接清空

若重启失败：

- 旧 worker 会继续留在原地服务
- `Process & Reload` 中会显示 `handoff_status=restart failed`
- `handoff_error` 会带出失败原因（例如端口绑定失败）

## 步骤 3.1：验证三通道（L-IPC / L-HTTP / C-HTTPS）可开关与可视

在 Dashboard `Operations` 页确认存在 `Gateway Channels` 卡片，并可看到：

- `L-IPC enabled / qps / deny_rate / processed_24h`
- `L-HTTP enabled / qps / deny_rate / processed_24h`
- `C-HTTPS enabled / qps / deny_rate / processed_24h`
- `MITM enabled`

在该卡片点按钮测试开关：

- `Enable/Disable L-IPC`
- `Enable/Disable L-HTTP`
- `Enable/Disable C-HTTPS`
- `Enable/Disable MITM`

期望结果：

- 页面提示 `Restart required to take effect`
- `Settings` 返回里对应字段进入 `restart_required_fields`
- 左侧 Runtime Snapshot 的 `L-IPC/L-HTTP/C-HTTPS/MITM` 状态同步更新

用 API 二次确认通道可视数据（需要先产生实际流量，空流量时值可为 0）：

```bash
curl -s -H "Authorization: Bearer <ACCESS_TOKEN>" \
  http://127.0.0.1:17800/api/overview | jq '.metrics.channels'
```

期望返回包含键：

- `"L-IPC"`
- `"L-HTTP"`
- `"C-HTTPS"`

在 Dashboard `Operations` 页确认存在 `Cost Sessions` 卡片，并可看到：

- `session_id`
- `protocol`（`openai_compatible` / `claude_code` / `other`）
- `provider`
- `api_key`
- `input/output tokens`
- `total_usd`

同时确认存在 `Cost API Keys` 卡片，并可看到：

- `provider`
- `api_key`
- `sessions`
- `input/output tokens`
- `total_usd`

说明：`provider` 识别并不只依赖目标 URL。当前会综合 `X-LLM-Provider/X-Provider`、`Authorization/API key` 前缀、模型名（如 `codex-*` / `gpt-*` / `claude-*`）与协议信号进行归类；因此自定义网关域名同样可统计。

## 步骤 3.2：验证 Host-Guard 与三通道共存（macOS/Linux）

平台范围：

- 支持：macOS / Linux
- Windows：当前版本不支持（会显示 `HOST-GUARD unsupported`）

1. 打开 host-guard（可在 Settings 改 `host_guard.enabled=true`，或直接改配置）：

```yaml
host_guard:
  enabled: true
  listen: 127.0.0.1:17782
  mode: enforce
  tier: auto
```

2. 触发 host-guard 事件（同时保留 L-IPC/L-HTTP/C-HTTPS 均为 enabled）：

```bash
bash ./scripts/host_guard_exec.sh --session-id coexist-s1 -- ls
bash ./scripts/host_guard_exec.sh --session-id coexist-s1 -- rm -rf ./tmp/indie-host-guard-check
```

3. 验证共存可视：

- `Operations > Gateway Channels` 显示 `L-IPC/L-HTTP/C-HTTPS/HOST-GUARD` 独立状态
- `Traffic Logs` 可筛选 `channel=HOST-GUARD`
- `Audit Timeline` 可筛选 `channel=HOST-GUARD` 且看到 `ALLOW/DENY` 决策
- 不应影响 L-HTTP/C-HTTPS 的已有流量接入

4. 快速回滚 host-guard（保留网关三通道）：

```bash
# Settings: host_guard.enabled=false
# 如启用系统代理，按平台关闭
bash ./scripts/macos_proxy_off.sh      # macOS
bash ./scripts/linux_proxy_off.sh      # Linux
```

## 步骤 4：执行验收

先跑全量验收：

```bash
make check-full
```

再跑真实链路走查：

```bash
make walkthrough-p0
make walkthrough-host-guard
make walkthrough-dashboard-full
make walkthrough-control-plane-ha
make walkthrough-cluster-compose   # Docker 模式 cluster E2E
make walkthrough-cluster-local     # 普通模式 cluster E2E，需要真实 Postgres + Redis
```

推荐直接使用一键场景矩阵（覆盖测试 + 烟测 + 走查 + enterprise fault）：

```bash
make check-scenarios
```

该矩阵全量模式会额外执行 `walkthrough_dashboard_full` 与 `walkthrough_control_plane_ha`，自动校验：

- Dashboard token 登录与 cookie 鉴权
- `Settings` 热更新字段/重启字段回执
- `Pending Approvals` 自动发现 + API 自动审批
- 审批 webhook 回调投递（本地 mock）
- `Traffic Logs` / `Audit Timeline` / `Approval History` / `Cost` / `System` 数据完整性
- `Policy Ops / Config Versions / Rollback` API 数据完整性
- 审计哈希链校验 `ok=true`
- 多实例 control-plane HA 的真实启动、leader 可见性、非 leader 拒写、leader failover 后接管成功

日常快速门禁（跳过 walkthrough 与部分 enterprise fault）：

```bash
make check-scenarios-quick
```

发布前推荐再跑一次统一 release gate：

```bash
make check-release
```

如果 Docker daemon 可用但拉镜像慢或经常超时，也可以先指定 Docker 镜像源：

```bash
export INDIE_BUILD_GO_IMAGE='your-registry/library/golang:1.23-alpine'
export INDIE_RUNTIME_IMAGE='your-registry/library/alpine:3.20'
export POSTGRES_IMAGE='your-registry/library/postgres:16-alpine'
export REDIS_IMAGE='your-registry/library/redis:7-alpine'
export NGINX_IMAGE='your-registry/library/nginx:1.27-alpine'
export MOCK_ECHO_IMAGE='your-registry/mendhak/http-https-echo:31'

make walkthrough-cluster-compose
```

无 Docker daemon 时，可切到普通模式（local cluster）：

```bash
export CLUSTER_SHARED_POSTGRES_DSN='postgres://indie:indie@127.0.0.1:5432/indie?sslmode=disable'
export CLUSTER_COORD_REDIS_URL='redis://127.0.0.1:6379/0'

bash ./scripts/check_release.sh --cluster-mode local
```

需要额外调试信息时可直接运行脚本参数：

```bash
bash ./scripts/check_all_scenarios.sh --continue-on-fail --keep-logs
bash ./scripts/check_all_scenarios.sh --quick --continue-on-fail --keep-logs
bash ./scripts/check_all_scenarios.sh --with-slm --continue-on-fail --keep-logs
```

`walkthrough-p0` 通过标准：

- 输出包含 `[7/7] PASS`
- 输出包含 `api/audits/verify: {"ok":true,...}`
- 输出包含 Dashboard 地址

补充：执行一次性能基线留档

```bash
make perf-baseline
```

通过标准：

- 输出包含 `Performance baseline report saved to:`
- `report.md` 的 Summary 中 6 个指标都有结果
- Raw Outputs 部分包含 5 个 fenced code blocks（policy/audit/session/sidecar/memory）

补充：可再执行一次 Dashboard 层面验收

- 在 `Audit Timeline` 表确认列存在：`session_id`、`protocol`、`provider`、`api_key`、`channel`、`decision`。
- 在 `Traffic Logs` 页验证多条件筛选：`window/decision/channel/protocol/provider/repo/session/api_key/request/keyword`。
- `Traffic Logs` 的 `API Key` 为空时应显示 `N/A (not observable)`（表示该请求无法观测到 key）。
- `Traffic Logs` 应显示 `Target` 列：
  - `CONNECT` 请求显示 `host:port`（协议层本身没有 HTTP path）。
  - MITM 请求显示 `host/path?query`（可观测到上层 HTTP 路径时）。
- `Traffic Logs` 应显示 `Request Preview / Response Preview` 列（截断预览，不是全量 body）。
- 触发不同通道请求后，`channel` 字段可区分 `L-IPC`、`L-HTTP`、`C-HTTPS`。
- 若使用自定义 LLM URL，仍应在 `Audit Timeline` / `Operations` 列表看到正确 `provider`（来自 header/key/model 协同识别）。
- 在 `Cost Analytics` 页验证支持按 `session_id`、`repo`、时间窗口筛选，并可看到 `By Session ID / By Repo` 统计表。
- 若是升级前遗留的旧 audit 数据，部分历史 session 可能无法回放到 `Cost Analytics`，原因是旧行没有持久化 `model/input_tokens/output_tokens`。新产生的数据会随重启保留。

如需排查 CONNECT 原始可观测字段，可直接看日志事件 `c_https_connect_received`：

```bash
bash ./scripts/indie_logs.sh | rg c_https_connect_received
```

## 步骤 5：手工拦截验证

```bash
REQ='{"jsonrpc":"2.0","id":"u1","method":"tools/call","params":{"session_id":"s1","name":"shell_exec","arguments":{"cmd":"rm -rf /tmp/test"}}}'
printf 'Content-Length: %d\r\n\r\n%s' "${#REQ}" "$REQ" \
| ./bin/indie exec --config ./indie.yaml -- cat | strings
```

通过标准：

- 响应里出现 `indie blocked tool call`
- 审计中可看到该请求 `decision=DENY`

## 步骤 5.1：给当前运行实例“灌可见数据”（不清理）

如果你希望 Dashboard 上持续有可见痕迹（而不是脚本跑完自动清理临时实例），直接对你当前运行的 sidecar 注入样本流量：

```bash
make seed-dashboard-data
```

可选带 host-guard：

```bash
HOST_GUARD_URL=http://127.0.0.1:17782 make seed-dashboard-data
```

说明：

- 该脚本不会重启或停止你的当前实例。
- 会生成 `ALLOW / DENY / APPROVE(自动审批)` 三类记录，`request_id` 前缀为 `seed-`。
- 可在 Dashboard 的 `Traffic Logs / Audit Timeline / Approval History / Cost` 直接按 `seed-` 过滤查看。

## 步骤 6：分层测试（按需）

基础测试：

```bash
make test
make integration-test
make smoke-all
make fault-inject
```

一键矩阵（推荐替代手工拼接命令）：

```bash
make check-scenarios
make check-scenarios-quick
```

本地 SLM 验证（可选）：

```bash
make smoke-slm
```

如果本地没有 OpenAI-compatible endpoint，输出 `SKIP` 是预期。

Enterprise 重点回归：

```bash
go test ./internal/enterprise ./internal/runner ./internal/config ./internal/policy ./internal/dashboard ./internal/audit
```

单项故障注入：

```bash
bash ./scripts/fault_clock_skew.sh
bash ./scripts/fault_outbox_overflow.sh
bash ./scripts/fault_token_refresh_failure.sh
bash ./scripts/fault_control_disconnect.sh
```

## 常见问题

`listen tcp 127.0.0.1:17800: bind: address already in use`

- 原因：已有进程占用 Dashboard 端口
- 处理：`lsof` 找 PID 后 `kill`

若你看到 `17780/17781/17800` 分别被不同 PID 占用，说明已有多实例并存，先清理再重启：

```bash
bash ./scripts/indie_stop.sh --all
bash ./scripts/indie_start.sh --build --replace --wait-ready 10 -- ./bin/demo-mcp
```

`mktemp ... File exists`（macOS）

- 原因：旧脚本模板不兼容 BSD `mktemp`
- 状态：已修复，当前脚本使用 `mktemp -d`
- 处理：拉取最新代码后重跑 `make walkthrough-p0`

---

补充文档：

- `USAGE.md`
- `docs/OPERATIONS.md`
- `docs/FEATURES_IMPLEMENTED.md`

## 步骤 8：Clustered active-active 验收

日常手动启动可直接使用：

```bash
make cluster-docker-up
make cluster-docker-status

# 只起共享依赖，给本地 cluster 复用
make cluster-local-ready
make cluster-local-status
```

如果要验收 cluster / HA 路线，现在有两种自动化路径：

1. Docker Compose（自带 Postgres / Redis / LB）

```bash
make walkthrough-cluster-compose
```

2. Non-Docker local runner（本地起 worker/LB/mock upstream，外部提供真实 Postgres / Redis）

```bash
export CLUSTER_SHARED_POSTGRES_DSN='postgres://indie:indie@127.0.0.1:5432/indie?sslmode=disable'
export CLUSTER_COORD_REDIS_URL='redis://127.0.0.1:6379/0'
make walkthrough-cluster-local
```

统一 release gate：

```bash
make check-release
bash ./scripts/check_release.sh --cluster-mode docker
bash ./scripts/check_release.sh --cluster-mode local
```

Cluster 参考入口：

- Docker Compose：固定端口 `27780 / 27781 / 27801 / 27802`，共享依赖端口 `25432 / 26379`
- Docker deps-only：`make cluster-docker-deps-up` 后暴露 `25432 / 26379`
- local runner：固定端口 `28780 / 28781 / 28801 / 28802`
- local 默认共享依赖：`postgres://indie:indie@127.0.0.1:25432/indie_local?sslmode=disable` 和 `redis://127.0.0.1:26379/1`
- Token: `cluster-demo-token`

验收重点：

- `Operations -> Cluster Support` 显示 `supported_topology=true`
- `Operations -> Cluster Coordination` 显示至少 2 个 worker
- `Traffic Logs` / `Audit Timeline` 可以按 `node`、`deployment` 过滤
- `Cost Analytics` 可按 `repo / api_key / model` 聚合，并显示 `node breakdown`
- worker 重启或 drain 后，cluster 视图能看到 `ready / draining / stale` 转换
- cluster 自动化会额外校验 `C-HTTPS CONNECT` 允许与 unknown egress 拒绝

详细步骤见：

- `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`

## 附录：Control Plane MVP 启动与验收

如果本次验收要同时覆盖控制面单机版 MVP，按下面顺序执行：

```bash
mkdir -p ./bin
go build -o ./bin/control-plane ./cmd/control-plane
go build -o ./bin/indie ./cmd/indie
go build -o ./bin/demo-mcp ./cmd/demo-mcp
./bin/control-plane --config ./indie.yaml
./bin/indie exec --config ./indie.yaml -- ./bin/demo-mcp
```

最小核对项：

- `curl -s http://127.0.0.1:17820/readyz` 返回 `{"ok":true}`
- `curl -s -H "Authorization: Bearer <CONTROL_PLANE_TOKEN>" http://127.0.0.1:17820/api/v1/cluster/overview` 能看到 `connected_nodes`
- 发布策略后，`/api/v1/policies/deliveries` 能看到 `SENT / APPLIED / TIMEOUT` 状态之一
- 控制面 Dashboard `http://127.0.0.1:17820/?token=<CONTROL_PLANE_TOKEN>` 能看到 Nodes / Policy Versions / Policy Deliveries / Audit ingest 摘要

更完整的控制面操作说明见：

- `docs/CONTROL_PLANE_MVP.md`

推荐自动化门禁：

```bash
GOCACHE=/tmp/indie-go-cache go test ./internal/cp ./internal/config ./internal/runner ./internal/enterprise -count=1
GOCACHE=/tmp/indie-go-cache go test ./internal/integration -count=1
GOCACHE=/tmp/indie-go-cache go test ./...
```
