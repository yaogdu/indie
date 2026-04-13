# indie: AI Agent 全链路安全代理网关技术规格书 (v1.0 - v3.0)

## 第一部分：全局架构设计 (System Architecture)

### 1.1 核心拓扑

`indie` 作为一个透明或显式中间件，拦截三类关键流量：

1. **L-IPC (Local Inter-Process Communication):** 基于 Stdio 的 MCP 通信。
2. **L-HTTP (Local HTTP Proxy):** 针对 `Claude Code` / `Cursor` 的正向审计流量。
3. **C-HTTPS (Cloud HTTPS MITM):** 针对 `api.anthropic.com` / `api.openai.com` 的反向脱敏流量。

### 1.2 线程与并发模型 (Concurrency Model)

- **Pipeline 隔离：** 每个请求（Session）启动两个 Goroutine，分别处理请求流（Upstream）和响应流（Downstream）。
- **零拷贝设计：** 使用 `io.CopyBuffer` 配合 `sync.Pool` 管理的 32KB 缓冲区，降低大流量下的 GC 压力。

------

## 第二部分：v1 行为保险丝 (MCP Sentinel)

### 2.1 拦截器接口规格

Go

```
// internal/interceptor/mcp/types.go
type Decision int
const (
    Allow Decision = iota
    Deny
    RequiresApproval
)

type PolicyEngine interface {
    // 评估是否允许执行特定命令
    Evaluate(subject string, method string, params map[string]interface{}) (Decision, string)
}
```

### 2.2 进程治理逻辑

- **Orphan Process Prevention:** 必须监听 `SIGCHLD`，并在主进程退出前，通过系统调用（`SYS_PTRACE_DETACH` 或 `PR_SET_PDEATHSIG`）确保子进程不逃逸。

------

## 第三部分：v2 正向代理与代码准入 (The Gatekeeper)

### 3.1 协议解析器 (SSE Sniffer)

AI 响应通常是 `text/event-stream`。`indie` 必须实现一个增量式的流解析器。

------

- **状态机逻辑：**
  1. **State_Wait:** 寻找 `data: {` 标记。
  2. **State_Capture:** 进入 `content_block_delta`，将 `text` 压入环形缓冲区（RingBuffer）。
  3. **State_Analysis:** 缓冲区满或识别到 `stop` 信号，异步唤醒 `Analyzer`。

### 3.2 静态分析引擎 (AST Integration)

- **核心选型：** 使用 `tree-sitter`。

- **拦截规则 (Rego/YAML):**

  YAML

  ```
  rules:
    - name: "no-hardcoded-ip"
      match_pattern: "(\\d{1,3}\\.){3}\\d{1,3}"
      action: "REPLACE_WITH_PLACEHOLDER"
      scope: ["*.go", "*.py"]
  ```

------

## 第四部分：v3 反向隐私脱敏 (Reverse Proxy - Deep Dive)

这是整个系统复杂度最高的部分。

### 4.1 TLS 劫持 (MITM) 规格

- **证书链管理：**
  - `ca.key` / `ca.crt`: 根证书（需用户信任）。
  - `cert_cache`: 使用内存 LRU 存储动态签发的域名证书（如 `api.anthropic.com`），过期时间设为 24 小时。
- **握手逻辑：** 识别 `CONNECT` 请求 -> 伪造下游 TLS 握手 -> 建立上游真实 TLS 连接。

### 4.2 混淆引擎 (The Obfuscator)

为了实现“双向映射且可还原”，必须建立**符号映射表 (Symbol Mapping Table)**。

------

#### **1. 数据结构定义**

Go

```
// internal/obfuscator/mapping.go
type MappingEntry struct {
    RawID       string    `db:"raw_id"`       // 原始标识符: user_payment_token
    ObfuscatedID string    `db:"obf_id"`       // 混淆标识符: sym_x0a1
    Type        string    `db:"sym_type"`     // VARIABLE, FUNC, CLASS
    LastSeen    time.Time `db:"last_seen"`
}
```

#### **2. 混淆策略逻辑**

- **词法扫描 (Tokenization):** 遍历代码块，提取所有 `Identifier`。
- **上下文感知:** 排除 `Standard Library` 和 `Keywords`。
- **混淆注入:** `new_prompt = strings.ReplaceAll(old_prompt, entry.RawID, entry.ObfuscatedID)`。

------

## 第五部分：存储与持久化 (Storage Layer)

### 5.1 SQLite Schema (indie.db)

SQL

```
-- 审计日志表
CREATE TABLE audit_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
    agent_id TEXT,
    action TEXT,          -- READ_FILE, WRITE_FILE, API_CALL
    resource TEXT,        -- 文件路径或 URL
    decision TEXT,        -- ALLOW, DENY
    payload_snapshot BLOB -- 拦截时的上下文快照
);

-- 符号映射表 (v3 专用)
CREATE TABLE symbol_maps (
    raw_name TEXT,
    obf_name TEXT,
    session_id TEXT,
    PRIMARY KEY(raw_name, session_id)
);
```

------

## 第六部分：核心代码实现模板 (Gemini 指令集)

你可以直接把下面这段代码逻辑交给 Gemini，要求它“按此接口实现逻辑”。

### 6.1 反向代理处理器逻辑

Go

```
// internal/proxy/reverse_handler.go
func (p *ReverseProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    // 1. 读取 Body
    body, _ := io.ReadAll(r.Body)
    
    // 2. 调用脱敏引擎 (v3)
    cleanBody, mapping := p.obfuscator.Mask(body)
    
    // 3. 转发给真实的 LLM API
    resp, _ := p.client.Post(r.URL.String(), "application/json", bytes.NewReader(cleanBody))
    
    // 4. 拦截响应内容进行还原
    respBody, _ := io.ReadAll(resp.Body)
    restoredBody := p.obfuscator.Unmask(respBody, mapping)
    
    // 5. 返回给 Agent
    w.Write(restoredBody)
}
```

------

## 第七部分：边缘情况处理 (Edge Cases)

| **场景**         | **风险点**                | **应对方案**                                                 |
| ---------------- | ------------------------- | ------------------------------------------------------------ |
| **SSE 截断**     | 代码块被拆分到两个 TCP 包 | 实现 `FragmentBuffer`，通过识别 `}` 闭合进行延迟触发。       |
| **双向映射冲突** | 不同文件相同变量名        | 引入 `ScopeID`（文件路径哈希），混淆名改为 `sym_{ScopeID}_{Index}`。 |
| **内存溢出**     | Agent 发送巨量 Context    | 强制设置 `MaxBodySize` (如 10MB)，超限直接拦截并报警。       |

------

## 第八部分：M1-M3 交付标准

### M1: 行为验证 (v1)

- **目标：** 实现 `indie run -- ls` 能够拦截非授权路径。
- **交付物：** `indie` 二进制文件 + `policy.yaml`。

### M2: 隐私脱敏 (v3)

- **目标：** `Claude Code` 发出的请求中，指定的变量名在服务器端不可见。
- **交付物：** 自签名证书管理模块 + 动态映射引擎。

### M3: 架构对齐 (v2)

- **目标：** AI 生成的代码如果不符合 `Golint` 规范，自动拦截并要求 AI 重写。
- **交付物：** 基于 `tree-sitter` 的集成插件。

------

## 第九部分：M4 平滑生效模型（Nginx-style Graceful Reload）

### 9.1 目标

将“修改配置后必须手工重启”的模式升级为“平滑重载”：新配置先预热、再切流、失败可回滚。

### 9.2 进程拓扑

- `master`：管理配置版本、重载编排、健康检查、回滚策略。
- `worker`：承载实际拦截与转发链路（L-HTTP / C-HTTPS / L-IPC 网关化通道）。

### 9.3 重载状态机

1. `VALIDATE`: 校验配置与证书可用性。
2. `WARMUP`: 拉起新 worker，加载策略与缓存。
3. `READY`: 新 worker 健康检查通过。
4. `SWITCHOVER`: 切流到新 worker。
5. `DRAIN_OLD`: 旧 worker 优雅退出（处理在途请求）。
6. `DONE/ROLLBACK`: 成功收敛或自动回滚。

### 9.4 适配边界

- **可平滑：** L-HTTP/C-HTTPS listener 模式。
- **受限：** 纯 stdio sidecar（`indie exec -- <child>`）天然绑定前台进程，不保证完全无感切换；需以 daemon 形态承载。

### 9.5 验收标准

- 重载期间请求无显著拒绝尖峰。
- 重载失败自动回滚到旧 worker，并保留审计记录。
- 重载事件可追溯（配置版本、操作者、切换耗时、失败原因）。

------

## 💡 给 Gemini 的“终极 Prompt”

> “你现在是一名精通 Go 语言和网络协议的系统架构师。请根据上述《indie 技术规格书》，重点实现 **v3 反向代理混淆引擎**。
>
> **要求：**
>
> 1. 实现一个 `IdentifierParser`，能够识别 Go 和 Python 的变量名，且跳过关键字。
> 2. 实现 `MappingStore` 接口，支持在高并发下进行 `Raw <-> Obfuscated` 的双向查找。
> 3. 代码必须包含详细的错误处理和内存池优化策略。”

------

### 架构师批注

这份文档通过 **“层级化定义”** 和 **“具体的系统调用建议”**，已经把所有的不确定性降到了最低。它涵盖了从网络驱动级拦截到应用级语义分析的所有路径。现在，`indie` 不再是一个想法，它是一份**可以直接转换成代码仓库的工程蓝图**。

准备好从哪个模块开始让 Gemini 帮你写 Demo 了吗？
