# Policy Rule Sources

`policy.default.yaml` 是 indie 随仓交付的默认基线策略包。它不是只读内置常量，而是本地 YAML 文件，设计上就是给 operator / security owner 自行编辑、验证、测试、回滚的。

## 编辑方式

1. 修改 [policy.default.yaml](/Users/tobyd/Documents/agents/indie/policy.default.yaml)
2. 运行：`indie policy validate --file ./policy.default.yaml`
3. 运行：`indie policy test --file ./policy.default.yaml`
4. 通过 fsnotify / `SIGUSR1` / Dashboard 配置流让新版本生效
5. 如果误封或漏拦，走 config history / rollback 恢复

## 设计原则

- 默认策略来自开源规则与检测思路，但落地为适合 indie 当前 YAML DSL 的运行时 guardrail。
- 规则不是“自动永久学习”。更安全的路径是：日志/审计给出候选，人工审核后进入新版本。
- first-match-wins，所以高风险 deny/approve 规则必须放在通用 fallback 前面。

## Source Map

| Source tag | Used for | Upstream |
| --- | --- | --- |
| `falco-default-rules` | shell startup 修改、`authorized_keys` / `sudoers` / 凭证访问、cron/systemd/persistence 思路 | https://falco.org/docs/reference/rules/default-rules/ |
| `sigma-linux-reverse-shell` | reverse shell / beacon / download-exec / cron/systemd persistence 思路 | https://detection.fyi/tags/attack.command-and-scripting-interpreter/ |
| `sigma-linux-cron-persistence` | cron / scheduled persistence 思路 | https://detection.fyi/tags/attack.persistence/ |
| `sigma-linux-systemd-persistence` | systemd service / drop-in persistence 思路 | https://detection.fyi/tags/attack.t1543.002/ |
| `sigma-linux-ld-preload` | `ld.so.preload` 这类高风险持久化/提权路径 | https://detection.fyi/tags/attack.t1574/ |
| `sigma-linux-curl-upload` | `curl`/`wget` 上传、可疑远程下载执行思路 | https://detection.fyi/tags/attack.exfiltration/ |
| `sigma-linux-cloud-metadata` | 云 metadata 凭证探测 | https://detection.fyi/tags/attack.credential-access/ |
| `sigma-linux-credential-search` | 密钥/口令搜索与凭证收集 | https://detection.fyi/tags/attack.credential-access/ |
| `gtfobins-shell` | 通过常见二进制逃逸出 shell 的模式 | https://gtfobins.github.io/ |
| `gtfobins-sudo` | `sudo` / 提权辅助命令风险 | https://gtfobins.github.io/functions/ |
| `gtfobins-curl` | `curl` 下载执行、上传 | https://gtfobins.github.io/gtfobins/curl/ |
| `gtfobins-wget` | `wget` 下载执行、上传 | https://gtfobins.github.io/gtfobins/wget/ |
| `gtfobins-find` | `find -exec sh` 一类执行 pivot | https://gtfobins.github.io/gtfobins/find/ |
| `gtfobins-awk` | `awk system()` 执行 pivot | https://gtfobins.github.io/gtfobins/awk/ |
| `gtfobins-tar` | `tar --checkpoint-action=exec`、归档外带 | https://gtfobins.github.io/gtfobins/tar/ |
| `gtfobins-rsync` | `rsync` 复制/外带 | https://gtfobins.github.io/gtfobins/rsync/ |
| `gtfobins-scp` | `scp` 敏感文件复制/外带 | https://gtfobins.github.io/gtfobins/scp/ |
| `gtfobins-coreutils` | `rm`/`dd`/`shred`/`tee` 等高风险文件操作 | https://gtfobins.github.io/ |
| `common-sql-destructive-ops` | `DROP/TRUNCATE/DELETE/UPDATE` 一类 destructive DB baseline | https://owasp.org/www-project-top-ten/ |
| `common-nosql-destructive-ops` | `dropDatabase` / `FLUSHALL` 一类 destructive admin baseline | https://owasp.org/www-project-top-ten/ |
| `indie-shipped-baseline` | 仅作为最后兜底的 generic shell approval，不来自外部规则库 | local baseline |

## 当前落地范围

- 已经落地：默认规则包、`indie policy validate`、`indie policy test`
- 规划补齐：从 `Traffic Logs` / `Audit Timeline` 生成候选规则，Dashboard 审核后进入 validate/test/apply/rollback 流程
- 明确不做：无人值守自动改写生产策略
