# CodeMate Review — 技术栈说明

## 概述

CodeMate Review 是一个基于 **Go 1.22+** 重构的 AI 驱动代码审查系统。本文档详细说明每个技术选型的理由及其在系统中的角色。

---

## 技术栈清单

| 技术 | 版本 | 角色 |
|------|------|------|
| Go | 1.22+ | 编程语言 |
| Gin | v1.10+ | HTTP 框架 |
| Eino | v0.3+ | LLM 应用编排框架 |
| RAG | — | 检索增强生成（代码检索） |
| ReAct | — | Agent 推理-行动模式 |
| Plan-Executor | — | 多步规划执行模式 |
| Multi-Agent | — | 多智能体协作系统 |
| Milvus | 2.4+ | 向量数据库 |
| GTE-Rerank | — | 语义重排序模型 |
| freecache | v1.2+ | 本地进程内缓存 |
| Redis | 7.x | 缓存 + 任务去重 (cancel key) |
| MySQL | 8.x | 持久化存储 |
| GORM | v1.25+ | ORM 框架 |

---

## 架构层次

```
┌──────────────────────────────────────────────────────────────┐
│                        Entry Point                           │
│                  cmd/server/main.go                          │
│            配置加载 → DI 组装 → HTTP 启动                    │
└──────────────────────┬───────────────────────────────────────┘
                       │
┌──────────────────────▼───────────────────────────────────────┐
│                  App Assembly (internal/app/)                 │
│                   显式依赖注入（无容器）                       │
│         GORM → Redis → Milvus → Services → Router            │
└──────┬─────────┬──────────┬──────────┬──────────────────────┘
       │         │          │          │
┌──────▼──┐ ┌────▼────┐ ┌──▼───────┐ ┌▼──────────────────────┐
│ Handler │ │ Router  │ │Middleware│ │      Service           │
│ Webhook │ │ Gin     │ │Auth/CORS │ │  ReviewService         │
│ Receiver│ │ Routing │ │Recovery  │ │  IndexingService       │
└─────────┘ └─────────┘ └──────────┘ └───┬──┬──┬──┬──────────┘
                                          │  │  │  │
            ┌─────────────────────────────┘  │  │  └──────────────┐
            ▼                                ▼  ▼                 ▼
    ┌───────────────┐              ┌──────────────┐   ┌──────────────┐
    │    Parser     │              │    Agent     │   │  Repository  │
    │  Diff Parser  │              │  Bug/Security│   │   GORM ORM   │
    │ Method Extract│              │ Perf/Style/  │   │  MySQL CRUD  │
    │ Java AST Parse│              │  Design      │   │              │
    │ Project Detect│              │ Orchestrator │   │              │
    └───────────────┘              └──────┬───────┘   └──────────────┘
                                          │
                              ┌───────────▼───────────┐
                              │       Aggregator      │
                              │  Dedup → Rank → Cap   │
                              │  Score → Result       │
                              └───────────┬───────────┘
                                          │
                     ┌────────────────────▼──────────────────────┐
                     │            GitHub Publisher               │
                     │  PR Review Comments + Commit Status       │
                     └───────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────────┐
│                     Infrastructure Layer                      │
│  ┌────────┐  ┌────────┐  ┌────────┐  ┌────────┐  ┌────────┐ │
│  │ MySQL  │  │ Redis  │  │Milvus  │  │  LLM   │  │ GitHub │ │
│  │持久化  │  │队列/缓存│  │向量检索│  │API调用 │  │API调用 │ │
│  └────────┘  └────────┘  └────────┘  └────────┘  └────────┘ │
└──────────────────────────────────────────────────────────────┘
```

### 分层说明

1. **Entry Point** — 负责配置加载（Viper）、应用组装（显式 DI）、优雅启停
2. **API Layer** — Gin HTTP 服务器，接收 GitHub Webhook，路由分发
3. **Middleware** — 签名验证、Panic 恢复、CORS
4. **Service Layer** — 业务流程编排，ReviewService 是核心
5. **Parser Layer** — Diff 解析、方法提取、项目检测
6. **Agent Layer** — 多 Agent 并行审查，ReAct 推理模式
7. **Aggregator** — 结果去重、排序、过滤、评分
8. **Repository** — 数据持久化
9. **Infrastructure** — 外部依赖（MySQL/Redis/Milvus/LLM/GitHub）

---

## 技术选型理由

### Go 1.22+

| 属性 | 理由 |
|------|------|
| **性能** | Go 编译为原生二进制，启动快、内存占用低，适合 CI/CD 场景的短期容器 |
| **并发** | goroutine + channel 天然适合多 Agent 并行审查模式 |
| **部署** | 单二进制部署，无 JVM 依赖，Docker 镜像小（~20MB vs Java ~200MB） |
| **生态** | 丰富的云原生工具链（prometheus, opentelemetry, docker） |
| **泛型** | Go 1.18+ 泛型使 ReviewComment[] 等集合操作更安全 |

### Gin

| 属性 | 理由 |
|------|------|
| **性能** | 基准测试 Go HTTP 框架中最快之一，适合高吞吐 Webhook |
| **闭包 Handler** | `func(*Service) gin.HandlerFunc` —— 与 hm-dianping 一致，无容器污染 |
| **中间件链** | 签名验证 → 事件路由 → Webhook 处理的整洁链式调用 |
| **社区** | Go 生态最流行的 HTTP 框架，文档丰富 |

### Eino（字节跳动）

| 属性 | 理由 |
|------|------|
| **LLM 编排** | 原生支持 Chain/Graph/Agent 等 LLM 工作流模式 |
| **ReAct 支持** | 内置 ReAct Agent 实现，支持工具调用和迭代推理 |
| **Plan-Executor** | 支持多步规划模式，适合代码审查这种需要分步分析的场景 |
| **Go 原生** | 相比 LangChain4j（Java）的 Go 替代品，Eino 提供最完整的 LLM 编排能力 |
| **可观测性** | 内置 Callback 机制，方便追踪每次 LLM 调用的 token 用量和延迟 |

### ReAct（推理-行动模式）

| 属性 | 理由 |
|------|------|
| **迭代审题** | Agent 可以多次调用 LLM 并基于前次结果调整分析方向 |
| **工具使用** | Agent 可调用 Git blame、代码搜索等工具获取更多上下文 |
| **可解释性** | 每个推理步骤都有记录，便于调试和审计审查结果 |

### Plan-Executor（规划-执行模式）

| 属性 | 理由 |
|------|------|
| **多步分解** | 审查流程可分解为：理解代码 → 分析风险 → 建议修复 → 验证建议 |
| **容错性** | 单步失败不影响整体流程 |
| **可扩展** | 可动态添加新的分析步骤而不影响已有逻辑 |

### Multi-Agent（多智能体）

| 属性 | 理由 |
|------|------|
| **专精化** | 5 个 Agent（Bug/Security/Performance/Style/Design）各自专注一个维度 |
| **并行处理** | goroutine 池按 Agent × 方法数并行审查，显著降低延迟 |
| **可配置** | 每个 Agent 可独立启用/禁用，通过 `.codemate.yml` 配置 |
| **评分** | 综合各 Agent 结果加权评分 |

### RAG（检索增强生成）

| 属性 | 理由 |
|------|------|
| **项目上下文** | 审查时检索仓库中相似的代码模式，提高审查准确性 |
| **历史参考** | 检索该仓库历史 review 数据或代码规范 |
| **减少幻觉** | 基于项目实际代码给出建议而非通用模板 |

### Milvus（向量数据库）

| 属性 | 理由 |
|------|------|
| **高性能** | 十亿级向量检索毫秒级响应，独立部署不抢占应用资源 |
| **Go SDK** | 官方 Go 客户端，集成成本低 |
| **混合搜索** | 支持向量 + 标量过滤，可按 repo_id 分片存储 |
| **相比 pgvector** | Milvus 提供更高吞吐和更丰富的索引类型（IVF_FLAT, HNSW） |

### GTE-Rerank（阿里通义重排序模型）

| 属性 | 理由 |
|------|------|
| **中文优化** | 对中国开发者代码库的中文注释/文档理解更好 |
| **精度提升** | 二阶段排序：Milvus 初筛 top-K → GTE 重排序提升精度 |
| **SaaS 部署** | 可通过阿里 DashScope API 调用，无需自建 GPU 服务 |

### freecache（本地缓存）

| 属性 | 理由 |
|------|------|
| **零依赖** | 纯 Go 实现，无外部依赖 |
| **高并发** | 分段锁设计，适合多 goroutine 并发访问 |
| **低延迟** | 纳秒级读写，适合缓存配置、提示词模板等数据 |
| **内存可控** | 预设缓存大小，自动淘汰，避免 OOM |

### Redis

| 属性 | 理由 |
|------|------|
| **任务去重** | `cancel:{repo}:{pr}` 键用于检测陈旧 webhook 事件 |
| **多数据结构** | String/Hash/Set/ZSet 覆盖缓存/去重/排序需求 |
| **持久化** | AOF/RDB 保证消息不丢失 |

### Kafka

| 属性 | 理由 |
|------|------|
| **高吞吐** | 适合大量 PR webhook 事件的生产消费场景 |
| **持久化** | 消息落盘，Consumer 重启后可从断点继续消费 |
| **消费者组** | 天然支持水平扩展，多个 worker 实例协同消费 |
| **offset 管理** | 自动提交 offset，处理成功后再 commit，失败可重试 |
| **与 Redis 解耦** | 消息队列不再占用 Redis 连接，Redis 专注缓存和 cancel 键 |

### MySQL + GORM

| 属性 | 理由 |
|------|------|
| **结构化数据** | Review 记录、评论、仓库配置等结构化数据天然适合关系型数据库 |
| **事务** | 确保 review 状态更新和评论存储的原子性 |
| **GORM** | Go 生态最流行的 ORM，支持 AutoMigrate、Hook、Preload |
| **兼容性** | 遵循 hm-dianping 模式，与现有技术栈一致 |

---

## 从 Java 到 Go 的变更清单

| Java 组件 | Go 替代 | 差异说明 |
|-----------|---------|---------|
| Spring Boot 3.3 | 无，显式 DI | 去除框架自动装配，手工构造依赖图 |
| LangChain4j 0.36 | go-openai（直接 HTTP） | 更轻量的 LLM 客户端 |
| JavaParser 3.26 | go/parser + go/ast | 使用 Go 标准库解析，支持多语言扩展 |
| PostgreSQL + pgvector | MySQL + Milvus | MySQL 做结构化存储，Milvus 做向量检索 |
| Flyway 迁移 | golang-migrate | 数据库迁移工具 |
| Jackson 序列化 | encoding/json + yaml.v3 | 标准库序列化 |
| Redis Stream (Lettuce) | go-redis v9 + segmentio/kafka-go | 取消键用 Redis，消息队列用 Kafka |
| SLF4J + Logback | log（标准库） | 轻量级日志 |

---

## 架构模式对照

| hm-dianping 模式 | CodeMate Review Go 实现 |
|------------------|------------------------|
| `cmd/server/main.go` | `cmd/server/main.go` |
| `internal/app/app.go`（显式 DI） | `internal/app/app.go`（显式 DI） |
| `internal/config/config.go`（Viper） | `internal/config/config.go`（Viper） |
| `internal/model/models.go`（单一源） | `internal/model/{enums,domain,entity}.go` |
| `internal/response/result.go` | `internal/response/result.go` |
| `internal/handler/{closure}` | `internal/handler/{webhook,helpers}.go` |
| `internal/middleware/` | `internal/middleware/{recovery,cors,signature}.go` |
| `internal/router/router.go` | `internal/router/router.go` |
| `internal/cache/cache.go`（freecache） | `internal/cache/cache.go`（freecache） |
| `internal/service/*Service` | `internal/service/{review,index}.go` |
| `internal/constants/` | 配置化（Viper） |

---

## 性能预期

| 指标 | 原 Java 版 | Go 版预期 |
|------|-----------|----------|
| 启动时间 | ~5-10s（JVM 预热） | < 100ms |
| 内存占用 | ~256MB+ | ~30-50MB |
| Docker 镜像 | ~200MB+ (JRE) | ~15MB (Alpine) |
| 单 PR 审查延迟 | 依赖 LLM 调用 | 不变（LLM 是瓶颈） |
| 并发处理 | Virtual Threads (~100) | goroutine (~10,000) |
| Webhook 吞吐 | ~50/s | ~500/s+ |
