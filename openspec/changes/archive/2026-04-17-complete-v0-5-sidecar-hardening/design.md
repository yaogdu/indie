## Context

`v0.5.0` 是 `PRDv6` 中紧接当前代码基线的 sidecar 硬化里程碑。当前仓库已经具备多通道拦截、审计、成本分析、Dashboard、transparent onboarding、cluster shared-state 与 enterprise client foundations，但最近一轮交付也暴露了几个直接影响默认可交付性的缺口：`policy.default.yaml` 仍过薄、缺少本地策略验证/测试工具、Dashboard 配置更新还主要依赖文件直写、单机 graceful restart 仍会出现 steady-state 双 worker 残留。

这一里程碑仍以本地 sidecar 为中心，而不是控制面服务端。设计必须优先解决“本机可稳定交付、可验证、可运维”这三件事，并为后续控制面与更大规模 rollout 保持兼容。

## Goals / Non-Goals

**Goals:**
- 把默认策略包扩展到可以作为企业 sidecar 默认交付基线的水平，并形成正例/反例/绕过测试矩阵。
- 为策略文件提供本地 CLI 验证与测试能力，包括结构校验、正则校验、冲突/冗余分析、场景库执行和覆盖结果输出。
- 为 Dashboard 增加“策略建议 -> 人工审核 -> validate/test -> apply/rollback”的演进闭环，但不允许无人值守自动改写生产策略。
- 将 runtime config 更新从“直接写 YAML”提升到“带历史、回滚、watcher、热更新字段分类”的持久化治理模型。
- 让单机 graceful restart 达到可宣称可用：replacement ready 前旧 worker 不退出，steady-state 只有一个 active worker，listener/pid/token 状态可预测。
- 沉淀可重复执行的性能基线命令与文档，用于后续回归和里程碑验收。

**Non-Goals:**
- 本 change 不实现 `v0.6+` 的 control-plane server 端能力。
- 不在本阶段引入多租户、SSO/RBAC 或 Windows host-integrated onboarding。
- 不把 runtime config 持久化直接扩展成完整 cluster config DB；本阶段优先解决单机历史与回滚。
- 不重写现有策略引擎 DSL；继续沿用 YAML 规则模型。

## Decisions

1. **默认策略包继续沿用 YAML 规则模型，按类别扩展而不是引入新 DSL**
   - 原因：现有 `internal/policy` 已经稳定，缺的是规则覆盖而不是表达能力。
   - 备选：引入新的策略语法或图形化模板描述。
   - 放弃原因：会抬高迁移和测试成本，且无法优先解决“默认规则过薄”的交付问题。

2. **`policy validate/test` 作为 `cmd/indie` 的本地 CLI 子命令，而不是先做 dashboard/API 版本**
   - 原因：`v0.5` 聚焦 sidecar 硬化，本地 CLI 更适合作为交付和 CI 门禁。
   - 备选：直接实现服务端/API 版本。
   - 放弃原因：这会把需求拉向 control-plane 范围，偏离当前里程碑。

3. **策略测试使用内置场景库 + 自定义 payload 两条路径并存**
   - 原因：既要覆盖预置类别，也要支持 operator 对单条 payload 快速试跑。
   - 备选：只支持预置场景库，或只支持单条 payload。
   - 放弃原因：前者不利于快速调试，后者不利于形成标准交付测试矩阵。

4. **策略演进采用“系统给建议，人来确认”的 operator-in-the-loop 模型**
   - 原因：安全规则的自我进化如果没有人工闸门，误封、策略漂移和回滚复杂度都会明显上升。
   - 备选：允许系统基于 audit/traffic 自动写入并启用新规则。
   - 放弃原因：不满足 sidecar 默认交付的可控性要求，也会削弱 operator 对策略版本的可解释性。

5. **runtime config 先引入 SQLite-backed history/rollback 层，而不是直接把所有运行配置 DB 化**
   - 原因：PRD 里最紧迫的问题是历史版本、回滚、Dashboard 写文件竞态和后续统一持久层接口，而不是大规模分布式配置中心。
   - 备选：继续使用 YAML 文件直写并在旁边追加历史文件；或一次性引入完整配置表/迁移框架。
   - 放弃原因：前者无法彻底解决并发/一致性问题，后者超出 v0.5 成本。

6. **single-node graceful restart 继续沿用 replacement worker handoff 模型，但必须增加显式 drain/retire 收口**
   - 原因：现有 restart API 和 handoff 状态已有基础，问题在旧 worker 退出和 steady-state 清理不彻底。
   - 备选：回退到粗暴 stop/start；或完全改成 cluster-only lifecycle。
   - 放弃原因：前者会中断现有 Codex/Claude Code 会话，后者会混淆单机与 cluster 语义。

7. **性能基线采用“命令 + 报告文档 + 可留档结果”的轻量模式**
   - 原因：当前仓库已有 `load_baseline.sh` 和多种 smoke/walkthrough 脚本，补齐统一入口和报告格式即可形成回归基线。
   - 备选：引入独立 benchmark service 或复杂可视化系统。
   - 放弃原因：超出 v0.5 范围，且会拖慢当前硬化节奏。

## Risks / Trade-offs

- **[规则数量快速增长导致误报]** → 用正例/反例/绕过测试矩阵和 `policy test` 场景库约束质量，同时保留规则优先级和 effect 分层。
- **[冲突/冗余分析结果不够精确]** → 第一阶段只承诺静态可解释分析，先覆盖明显冲突、重复 regex、永远不命中的模式。
- **[配置历史层与 YAML 文件 watcher 出现双写不一致]** → 统一通过持久化层生成版本，再由单一路径回写生效文件和触发 reload。
- **[restart 修复影响现有单机流程]** → 保持现有 API 和 dashboard 行为不变，新增更强的 lifecycle 测试和系统状态字段验证 steady-state。
- **[性能基线结果受本地环境波动影响]** → 报告中区分“目标阈值”和“本次测量值”，并要求命令输出环境元数据。

## Migration Plan

1. 先补齐策略类别、场景库和 CLI 子命令，让 `policy.default.yaml` 与 `make check-full` 测试闭环先稳定。
2. 引入 runtime config 历史/回滚持久层，并把 dashboard settings 更新切到新路径。
3. 在配置治理路径稳定后收口 single-node graceful restart，避免和旧配置直写路径相互干扰。
4. 最后补 `make perf-baseline`、基线文档与留档格式，形成 v0.5 验收闭环。
5. 回滚策略：
   - policy CLI/规则包可通过回退策略文件与测试场景库恢复；
   - config history 可通过回滚到最近稳定版本恢复；
   - restart handoff 如异常应保留旧 worker，不允许 replacement 未 ready 时主动切断服务。

## Open Questions

- `policy test` 的覆盖率报告是否先按“规则命中/未命中/冲突告警”给出，还是首版就要求更细粒度类别覆盖率百分比？
- runtime config 历史库是否与现有 audit SQLite 复用文件，还是独立 `config.db` 更清晰？
- `make perf-baseline` 首版是否只要求本地 benchmark 结果文本化留档，还是同时生成 JSON 供后续 dashboard/control-plane 使用？
