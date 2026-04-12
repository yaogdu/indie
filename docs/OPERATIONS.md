# indie P0 运行手册

## 1. 启动方式

### 1.1 本地二进制

```bash
go build -o ./bin/indie ./cmd/indie
go build -o ./bin/demo-mcp ./cmd/demo-mcp
./bin/indie exec --config ./indie.yaml -- ./bin/demo-mcp
```

### 1.2 Docker Compose

```bash
docker compose up -d --build
docker compose logs -f indie
```

默认映射：

- Dashboard/API: `http://127.0.0.1:17800`

### 1.3 一键真机走查（推荐验收）

```bash
make walkthrough-p0
```

说明：

- 该脚本会自动构建 `indie/demo-mcp`、启动 sidecar、发送 MCP 流量、校验审计拦截与放行、校验审计哈希链、校验 `/metrics` 输出。

## 2. 鉴权访问

- 若 `console.auto_generate_token=true` 且 `console.access_token` 为空：
  - 日志仅输出 token 指纹
  - 真实 token 会写入配置同目录 `.indie_dashboard_token`（`0600`）
- 首次打开 dashboard 可使用：
  - `http://127.0.0.1:17800/?token=<ACCESS_TOKEN>`
- 首次访问后会写入 HttpOnly cookie，后续 API 不需要 query token。
- API 也支持 Header：
  - `Authorization: Bearer <ACCESS_TOKEN>`
  - `X-Access-Token: <ACCESS_TOKEN>`

审批状态说明：

- `Pending Approvals` 与 `Approval History` 持久化存储在本地 SQLite（与审计同库）
- 进程重启后会自动恢复未处理审批与近期审批历史

## 3. 健康检查

- liveness: `GET /livez`
- readiness: `GET /readyz`
- backward compatibility: `GET /healthz`（等价 readiness）

示例：

```bash
curl -s http://127.0.0.1:17800/livez
curl -s http://127.0.0.1:17800/readyz
```

## 4. 监控指标

- Prometheus endpoint: `GET /metrics`
- JSON snapshot: `GET /api/metrics`
- 聚合面板数据: `GET /api/overview`
- UI schema: `GET /api/ui/schema`

示例（带 token）：

```bash
curl -s -H "Authorization: Bearer <ACCESS_TOKEN>" http://127.0.0.1:17800/metrics
```

## 5. 审计导出与验链

- 导出审计：`GET /api/audits/export?limit=50000`
- 校验链路：`GET /api/audits/verify?limit=50000`
- 审批历史查询：`GET /api/approvals/history?status=APPROVED|DENIED|EXPIRED&window=1h|24h|7d|all&limit=200`
- 审批历史导出：`GET /api/approvals/history/export?status=DENIED&window=7d&limit=50000`

示例：

```bash
curl -s -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/audits/verify?limit=50000"

curl -s -H "Authorization: Bearer <ACCESS_TOKEN>" \
  "http://127.0.0.1:17800/api/approvals/history?status=DENIED&window=24h&limit=200"
```

## 6. 常见告警与处置

### 6.1 readiness 失败

- 现象：`/readyz` 返回 503
- 常见原因：SQLite 文件不可写、损坏或路径权限错误
- 处置：
  1. 检查 `audit.sqlite_path` 目录权限
  2. 若文件损坏，备份后重建
  3. 重新启动并确认 `/readyz` 恢复 200

### 6.3 审批太快超时（HITL_TIMEOUT）

- 调整 `approval.timeout_seconds`（例如 `300`）
- 如需完全由人工决定，可配置 `approval.timeout_seconds: 0`（不自动超时）
- 配置支持热更新，修改 `indie.yaml` 后可触发 reload（`SIGUSR1` 或 fsnotify）

### 6.2 审计链校验失败

- 现象：`/api/audits/verify` 返回 `ok=false`
- 含义：检测到篡改或链断裂
- 处置：
  1. 立即导出审计快照保全
  2. 记录 `broken_id` 并对比备份
  3. 检查运行环境是否存在非授权写入

## 7. 建议的生产最小配置

1. `console.listen` 仅对内网暴露。
2. 设置固定 `console.access_token`，禁用自动打印敏感 token。
3. 将 `audit.sqlite_path` 指向持久化磁盘。
4. 接入 `/metrics` 并设置告警（deny_rate、pending_queue、blocked_sessions）。
