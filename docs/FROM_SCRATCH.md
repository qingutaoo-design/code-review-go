# 从 0 搭建 AI 代码审查系统 —— 思路与技术选型

## 前言

本文档记录 **CodeMate Review** 从零开始搭建的全过程思考：做什么、怎么做、为什么这么做。面向希望理解系统设计决策的开发者，以及想搭建类似系统的团队。

---

## 一、需求分析

### 核心问题

> 在代码合并前，如何高效、全面、一致地发现潜在问题？

人工 Code Review 的痛点：
- **精力有限**：Reviewer 很难同时关注 Bug、安全、性能、风格、设计 5 个维度
- **标准不一**：不同 reviewer 标准不同，新人 Reviewer 经验不足
- **速度慢**：等待 reviewer 空闲，大型 PR 审查耗时数小时
- **遗漏**：肉眼容易忽略边界条件、并发隐患等深层问题

### 解决方案

构建一个 **AI 驱动的自动化代码审查机器人**，作为 GitHub App：
1. 自动监听 PR 事件
2. 多维度并行审查（5 个专业 AI Agent）
3. 结果聚合后以 PR Review 形式发布
4. 可配置策略，适配不同团队风格

### 关键指标

| 指标 | 目标 |
|------|------|
| 审查延迟 | ≤ 30s（主要受 LLM 速度影响） |
| 维度覆盖 | ≥ 4 个专业维度 |
| 误报率 | ≤ 15%（可通过配置 minConfidence 过滤） |
| 部署复杂度 | 单二进制 + MySQL + Redis |

---

## 二、架构推演

### 第 1 步：定义边界

```
外部世界（GitHub） → 系统入口 → 业务编排 → AI 审查 → 结果输出（GitHub）
```

系统需要：
- 监听 Webhook 的 HTTP 服务器
- 处理 PR 事件的工作流引擎
- 调用 LLM 的 AI 层
- 持久化存储

### 第 2 步：分层设计

从内向外推导：

```
┌──────────────────────────────────────────┐
│  AI Agent 层（审查逻辑）                   │
│  输入: ChangedMethod → 输出: ReviewComment│
└────────────────┬─────────────────────────┘
                 │
┌────────────────▼─────────────────────────┐
│  代码分析层（Diff / Method / Project）     │
│  raw diff → hunks → methods              │
└────────────────┬─────────────────────────┘
                 │
┌────────────────▼─────────────────────────┐
│  编排层（ReviewService）                   │
│  获取PR → 解析 → 审查 → 聚合 → 发布       │
└────┬───────────┬───────────┬─────────────┘
     │           │           │
     ▼           ▼           ▼
┌────────┐ ┌────────┐ ┌───────────┐
│ Handler│ │ Queue  │ │ Publisher │
│Webhook │ │ Kafka  │ │ GitHub API│
└────────┘ └────────┘ └───────────┘
```

### 第 3 步：扩展要点

设计时的未来考量：
- **多语言支持**：Parser 层可插拔（目前仅 Java 解析器，Go 按文件级审查）
- **RAG 增强**：Milvus 向量检索 + 语义重排序，提供项目上下文
- **多 Worker**：Kafka 消费者组支持水平扩展
- **自定义规则**：`.codemate.yml` 允许仓库级定制

---

## 三、技术选型详解

### 3.1 Go — 为什么不是 Java/Python/Rust？

| 对比项 | Go | Java | Python | Rust |
|--------|----|------|--------|------|
| 编译产物 | 单二进制 | JAR + JRE | 解释执行 | 单二进制 |
| 镜像大小 | ~15MB | ~200MB | ~150MB | ~10MB |
| 启动时间 | <10ms | ~5s | ~1s | <5ms |
| 并发模型 | goroutine | Virtual Thread | asyncio | OS Thread |
| LLM 生态 | 基础 | 丰富（LangChain4j） | 丰富（LangChain） | 较少 |
| 开发效率 | 高 | 中 | 高 | 低 |
| 内存占用 | ~30MB | ~256MB | ~100MB | ~10MB |

**选择 Go 的核心原因**：
1. **CI/CD 场景匹配**：审查 Agent 通常是短期容器，Go 的快速启动和低内存占用非常适合
2. **并发天然**：5 Agent × N 方法 = 大量并行 LLM 调用，goroutine 是最轻量的并发原语
3. **部署简单**：单二进制 + 配置文件，无需 JVM/Python 运行时
4. **团队可行性**：Go 上手快、代码可读性强，团队能在短时间内贡献代码

### 3.2 Gin — HTTP 框架

**选择理由**：
- GitHub Webhook 入口需要高性能 HTTP 服务器
- Gin 是 Go 生态中性能最好的 HTTP 框架之一
- 中间件链模式（签名验证 → 事件路由 → 处理）天然适合 Webhook
- 与主流 Go 项目风格一致

**不选标准库 `net/http` 的原因**：
- 路由匹配能力有限（不支持路径参数分组）
- 缺少中间件链机制
- 需要额外第三方路由库（如 chi），而 Gin 一站式解决

### 3.3 LLM 客户端 — 为什么不用 LangChain？

**设计决策**：直接使用 `go-openai` SDK + 手写 Prompt 模板，而非 LangChain 框架。

| 对比项 | 手写 Prompt | LangChain |
|--------|------------|-----------|
| 依赖 | 极少（仅 go-openai） | 全链路框架 |
| 控制力 | 完全控制 Prompt 和调用逻辑 | 受框架抽象限制 |
| 调试难度 | 低（直接看 Prompt + Response） | 高（框架层层包装） |
| 灵活性 | 高（可任意组合） | 中（受框架模式限制） |
| 代码量 | 更多 | 更少 |
| 一致性 | 需自行维护 | 框架保证 |

**选择手写 Prompt 的原因**：
- 审查任务本质上是 **单一的 LLM 调用**（输入代码 → 输出 JSON），不需要 Chain/Agent 编排
- Prompt 模板是静态 Markdown 文件，非技术人员也可以修改
- 一个 `go-openai` 客户端 + 模板渲染引擎 = 完整的 LLM 层，极其轻量
- 排查问题时，直接查看发送给 LLM 的完整 Prompt 和最原始的 Response

### 3.4 Multi-Agent 模式

**5 个 Agent 的设计思路**：

```
PR Diff
  │
  ├──→ Bug Agent（运行时缺陷）
  ├──→ Security Agent（安全漏洞）
  ├──→ Performance Agent（性能瓶颈）
  ├──→ Style Agent（代码规范）
  └──→ Design Agent（架构设计）
```

- **专精化**：每个 Agent 只关注一个维度，Prompt 更短、更聚焦，LLM 输出质量更高
- **并行化**：Agent 之间无依赖，goroutine 池并行执行，延迟 = max(单 Agent 延迟)
- **可配置**：每个 Agent 可独立开关，团队可以选择只启用部分维度
- **可扩展**：新增 Agent 只需实现接口 + 写 Prompt，不影响其他 Agent

### 3.5 MySQL + GORM

| 对比项 | MySQL | PostgreSQL |
|--------|-------|-----------|
| 运维熟悉度 | 更高（国内团队） | 较低 |
| JSON 支持 | 有（JSON 类型） | 更好 |
| 向量搜索 | 无（需 Milvus） | pgvector |
| GORM 兼容 | 完全兼容 | 完全兼容 |

**选择 MySQL 的原因**：
- 数据模型简单（仓库、审查记录、评论），不需要 PostgreSQL 的高级特性
- 团队对 MySQL 运维更熟悉
- 向量搜索需求由 Milvus 承担，MySQL 只做结构化存储

### 3.6 Redis + Kafka 双队列

**为什么用两个消息组件**：

```
Redis: cancel:{repo}:{pr} — 检测陈旧 webhook 事件（去重）
Kafka: code-review-jobs — 消息队列（异步处理）
```

- **Redis**：轻量去重，利用 SETNX + TTL 实现 PR 级别的任务去重
- **Kafka**：消息持久化 + 水平扩展，多个 Worker 实例通过消费者组协同
- 小团队可用 Redis List 替代 Kafka（零额外依赖）

### 3.7 Milvus（可选 RAG）

**为什么不是 pgvector**：
- Milvus 独立部署，不竞争 MySQL 连接资源
- 支持 IVF_FLAT、HNSW 等多种索引，适合不同规模的代码库
- 官方 Go SDK 集成成熟
- 搜索性能 > pgvector（尤其是在百万级向量以上）

### 3.8 显式依赖注入（无容器）

**设计决策**：手工构造依赖图，不使用 wire / google/wire 等 DI 容器。

```go
// internal/app/app.go
func NewApp(cfg *config.Config) *App {
    db := initDB(cfg)
    redis := initRedis(cfg)
    ghClient := github.NewGitHubClient(cfg.GitHub.Token)
    parser := parser.NewPRDiffParser()
    agent := agent.NewBugAgent(llm, prompts)
    service := service.NewReviewService(ghClient, parser, agent, ...)
    ...
}
```

**选择手工 DI 的原因**：
- 项目规模不大（~20 个顶级依赖），手工 DI 足够清晰
- 零框架依赖，编译时即可发现依赖缺失
- 依赖图一目了然，新人也能快速理解
- 避免反射/代码生成带来的复杂性和调试困难
- 与 Java 版 hm-dianping 的显式 DI 风格一致

---

## 四、数据模型设计

### 核心实体

```
Repository (仓库) 1──N Review (审查记录)
                              │
                              1──N ReviewComment (审查评论)
```

```go
// Repository 仓库
type Repository struct {
    ID           int64
    FullName     string  // owner/repo
    Owner        string
    Name         string
    Language     string
    InstallationID int64 // GitHub App 安装 ID
}

// Review 审查记录
type Review struct {
    ID           int64
    RepoID       int64
    PRNumber     int
    CommitSha    string
    Status       string  // pending/running/success/failed
    Score        int
    CriticalCount int
    // ...
}

// ReviewComment 审查评论
type ReviewComment struct {
    ID          int64
    ReviewID    int64
    AgentName   string
    FilePath    string
    Line        int
    Severity    string
    Title       string
    Description string
    Suggestion  string
    Confidence  int
}
```

---

## 五、部署架构

### 最小部署（单机）

```
┌──────────────────────────────────────┐
│             单台服务器                │
│  ┌────────────┐ ┌─────────┐          │
│  │ CodeMate   │ │  MySQL  │          │
│  │ Server     │ │  (本地) │          │
│  │ (二进制)   │ └─────────┘          │
│  │            │ ┌─────────┐          │
│  │            │ │  Redis  │          │
│  └────────────┘ │  (本地) │          │
│                 └─────────┘          │
└──────────────────────────────────────┘
```

### 生产部署

```
                 GitHub
                    │ (Webhook)
                    ▼
┌──────────────────────────────────────┐
│  Nginx / Cloudflare (TLS termination)│
└─────────────┬────────────────────────┘
              │
┌─────────────▼────────────────────────┐
│      CodeMate Server (2+ 实例)        │
│  ┌───────────┐  ┌───────────┐        │
│  │  Instance1│  │  Instance2│        │
│  └─────┬─────┘  └─────┬─────┘        │
└────────┼───────────────┼─────────────┘
         │               │
┌────────▼───────┐ ┌────▼─────────────┐
│    Kafka       │ │  MySQL (主从)     │
│  (3 broker)    │ │  Redis (哨兵)     │
└────────────────┘ └──────────────────┘
```

---

## 六、演进路线

### Phase 1：核心链路（已完成）
- [x] GitHub Webhook 接收与签名验证
- [x] Diff 解析 + 方法提取
- [x] 5 Agent 并行审查
- [x] 结果聚合与去重
- [x] GitHub PR Review 发布
- [x] MySQL 持久化

### Phase 2：增强功能
- [ ] Go 语言解析器（当前 Go 文件按文件级审查）
- [ ] RAG 代码检索（Milvus 集成已完成，SDK API 待适配）
- [ ] 自定义规则引擎（.codemate.yml 已支持基础规则）
- [ ] 审查结果缓存（避免重复审查相同代码段）

### Phase 3：高级能力
- [ ] ReAct 模式 Agent（Agent 可调用工具获取更多上下文）
- [ ] 增量审查（仅审查变更影响的方法，而非整个文件）
- [ ] 历史趋势分析（追踪代码质量变化）
- [ ] 多种 LLM 混合（不同维度使用不同模型）

---

## 七、经验教训

1. **不要过度设计**：初期只需要单 Agent 单个调用 LLM，5 Agent + 并行是渐进式演进的
2. **Prompt 即代码**：Prompt 模板放在独立的 MD 文件中，和代码一起版本管理
3. **JSON 模式是关键**：要求 LLM 输出严格 JSON，否则解析逻辑会非常脆弱
4. **限流保护**：GitHub API 和 LLM API 都有速率限制，需要合理的重试和退避策略
5. **幂等性**：同个 PR 的重复 webhook 事件应该是幂等的（取消之前的审查任务）
