# indie M1->M2->M3 分阶段发布与回滚

## 目标

在单机场景下逐步启用 `L-IPC -> C-HTTPS -> SSE/semantic`，每个阶段都能独立回滚。

## 阶段定义

1. M1（基础网关）
- 启用：`channels.l_ipc.enabled=true`
- 关闭：`channels.l_http.enabled=false`、`channels.c_https.enabled=false`、`sse.enabled=false`、`semantic.enabled=false`
- 验收：L-IPC 请求可拦截、默认策略命中正常。

2. M2（C-HTTPS 与 egress）
- 在 M1 基础上启用：`channels.c_https.enabled=true`
- 必需配置：`ca_cert_path`、`ca_key_path`、`allowlist/allowlist_yaml`、`max_body_bytes`
- 验收：
  - localhost CONNECT 通道可建立
  - 非白名单 egress 返回 `C_HTTPS_UNKNOWN_EGRESS`

3. M3（SSE/语义准入）
- 在 M2 基础上启用：`sse.enabled=true`、`semantic.enabled=true`
- 验收：
  - SSE analyzer 可触发 ALLOW/ALERT/DENY
  - timeout 按 fail strategy 退化

## 回滚开关

- 从 M3 回滚到 M2：`sse.enabled=false`、`semantic.enabled=false`
- 从 M2 回滚到 M1：`channels.c_https.enabled=false`
- 全局紧急降级：`mode=observation`（保留审计，关闭阻断）

## 已自动化验证项

通过测试覆盖阶段化启停与回滚：

- `internal/runner/preflight_test.go::TestRunStartupPreflightRolloutStagesAndRollbackToggles`
- `internal/integration/channel_flow_test.go`
- `internal/integration/fault_injection_test.go`

执行：

```bash
go test ./internal/runner ./internal/integration -count=1
```
