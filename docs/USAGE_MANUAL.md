# CodeMate Review — 使用手册

## 概述

CodeMate Review 是一个基于 Go 的 AI 驱动代码审查系统。它作为 GitHub App 运行，监听 PR 事件，自动对变更代码进行多维度 AI 审查并发布评论。

审查覆盖 5 个专业维度：
| 维度 | Agent | 审查内容 |
|------|-------|---------|
| 🐛 Bug | BugAgent | 空指针、并发安全、资源泄漏、边界条件 |
| 🔒 Security | SecurityAgent | SQL注入、XSS、路径遍历、SSRF |
| ⚡ Performance | PerformanceAgent | N+1查询、内存分配、锁竞争、goroutine泄漏 |
| 🎨 Style | StyleAgent | 命名规范、错误处理、包组织、注释规范 |
| 🏗️ Design | DesignAgent | 单一职责、接口设计、耦合度、可测试性 |

---

## 快速开始

### 前置依赖

- Go 1.22+
- MySQL 8.x
- Redis 7.x
- （可选）Milvus 2.4+（RAG 代码检索）
- （可选）Kafka（消息队列，Redis 可作为轻量替代）
- LLM API key（支持 OpenAI / DeepSeek 等）

### 1. 配置

```yaml
# config/config.yaml
server:
  port: 8080

github:
  app_id: 123456
  private_key: |
    -----BEGIN RSA PRIVATE KEY-----
    ...
  webhook_secret: "your-webhook-secret"

llm:
  provider: deepseek          # openai | deepseek
  model: deepseek-chat
  api_key: sk-xxx
  max_tokens_per_review: 50000

database:
  dsn: "root:password@tcp(127.0.0.1:3306)/codemate?charset=utf8mb4"

redis:
  addr: "127.0.0.1:6379"

milvus:                      # 可选
  addr: "127.0.0.1:19530"
  collection: code_chunks

kafka:                       # 可选
  brokers: ["127.0.0.1:9092"]
  topic: code-review-jobs
```

### 2. 启动

```bash
# 构建
go build -o codemate-server ./cmd/server

# 运行（使用默认配置文件）
./codemate-server

# 指定配置文件
./codemate-server --config /path/to/config.yaml
```

### 3. GitHub App 配置

1. 在 GitHub 创建 GitHub App
2. 设置 Webhook URL：`https://your-domain.com/api/webhook`
3. 订阅事件：**Pull requests**（opened, synchronize, reopened）
4. 授予权限：
   - Pull requests: Read & Write（发布评论）
   - Checks: Read & Write（更新 commit status）
   - Contents: Read（获取仓库文件）
5. 将 App 安装到目标仓库

---

## 仓库配置文件 `.codemate.yml`

在每个需要审查的仓库根目录下放置 `.codemate.yml` 以自定义审查行为：

```yaml
version: 1

# 审查级别阈值（low 及以上全部报告）
minSeverity: low

# 单次 PR 最大评论数（防止刷屏）
maxCommentsPerPr: 20

# 最小可信度（0-100），低于此值不显示
minConfidence: 60

# 排除的文件路径（glob 模式）
exclude:
  - "*.generated.*"
  - "vendor/**"
  - "**/*.pb.go"

# 自定义审查规则（附加到 Agent 提示词中）
customRules:
  - "项目内禁止使用 log.Fatal"
  - "所有外部输入必须校验长度"

# 启用的 Agent
agents:
  bug: true
  security: true
  performance: true
  style: true
  design: true

# LLM 设置（覆盖全局配置）
llm:
  provider: openai
  model: gpt-4o
  maxTokensPerReview: 32000
```

---

## 架构与工作流

```
GitHub Webhook 到达
       │
       ▼
  ┌───────────┐
  │  Handler  │ 签名验证 + 事件路由
  └─────┬─────┘
        │
  ┌─────▼──────┐
  │  Queue     │ Kafka/Redis 消息队列（异步处理）
  └─────┬──────┘
        │
  ┌─────▼──────────┐
  │ ReviewService  │ 主流程编排
  └─────┬──────────┘
        │
  ┌─────▼──────┐
  │   Parser   │ Diff → Hunks → 方法提取
  └─────┬──────┘
        │
  ┌─────▼──────────┐
  │  Orchestrator  │ 5 Agent 并行审查
  │  ┌───┬──┬───┐  │
  │  │Bug│..│Dsg│  │ goroutine 池
  │  └───┴──┴───┘  │
  └─────┬──────────┘
        │
  ┌─────▼──────────┐
  │  Aggregator    │ 去重 → 排序 → 截断
  └─────┬──────────┘
        │
  ┌─────▼──────────┐
  │   Publisher    │ GitHub PR Review + Commit Status
  └────────────────┘
```

### 完整审查流程

1. **接收 Webhook** — 验证签名，解析 PR 事件
2. **入队** — 将任务推入消息队列（Kafka 或 Redis）
3. **消费** — Worker 取出任务，开始审查
4. **获取 PR Diff** — 调用 GitHub API 获取 PR 的 unified diff
5. **解析 Diff** — 拆解为 hunks，按文件分组
6. **获取文件内容** — 拉取变更文件完整内容（辅助分析）
7. **提取方法** — 定位变更涉及的方法/函数，构建 `ChangedMethod`
8. **检测项目信息** — 识别 Go 项目、构建工具、框架
9. **并行审查** — 5 个 Agent 对每个 `ChangedMethod` 并行调用 LLM
10. **聚合** — 去重（相同问题合并）、排序（按严重级别）、截断
11. **发布** — 以 PR Review Comment 形式发布，更新 Commit Status
12. **持久化** — 将审查结果存入 MySQL

---

## 配置详解

### LLM Providers

当前支持通过 `internal/agent/client.go` 的 `LlmClient` 接口接入任意 LLM：

| Provider | 配置 | 特点 |
|----------|------|------|
| DeepSeek | `provider: deepseek` | 性价比高，中文友好 |
| OpenAI | `provider: openai` | 生态成熟，支持 function calling |

### 数据库

- **MySQL**：存储仓库、审查记录、评论数据（GORM ORM，自动迁移）
- **Redis**：缓存 + 任务去重（cancel key 机制防止陈旧的 webhook 覆盖新结果）
- **Milvus**（可选）：向量数据库，用于 RAG 代码检索（需要额外部署）

### 消息队列

| 队列 | 优点 | 适用场景 |
|------|------|---------|
| Kafka | 高吞吐、持久化、水平扩展 | 多 worker 实例，需消息回溯 |
| Redis List | 零额外依赖，部署简单 | 单 worker，轻量场景 |

---

## API 接口

### Webhook（接收 GitHub 事件）

```
POST /api/webhook
Headers:
  X-Hub-Signature-256: sha256=...
  X-GitHub-Event: pull_request
  X-GitHub-Delivery: uuid
```

### 健康检查

```
GET /api/health
→ 200 OK
```

---

## 监控与运维

### 日志

日志输出到 stdout/stderr，格式：
```
[review] SUCCESS repo=owner/repo pr=42 comments=5 score=85 tokens=2340 duration=12345ms
```

### 关键指标

| 指标 | 说明 |
|------|------|
| 审查耗时 | 取决于 LLM 响应速度（通常 10-30s） |
| Token 消耗 | 每 PR 约 2000-5000 tokens（含 diff + 代码上下文） |
| 并发能力 | 受 LLM API 限速和 goroutine 池大小影响 |

### 错误处理

审查流程中每个步骤都有 `stage` 标记，失败时会在 MySQL 的 `review` 表记录错误阶段和原因。消费者日志也会输出：
```
[review] FAILED at stage=parse-diff repo=owner/repo pr=42: ...
```

---

## 开发指南

### 项目结构

```
cmd/server/          # 入口
internal/
  app/               # 应用组装（显式 DI）
  config/            # Viper 配置加载
  model/             # 领域模型
  handler/           # HTTP Handler
  middleware/        # Gin 中间件
  router/            # 路由注册
  service/           # 业务服务
  parser/            # Diff/Method/Project 解析
  agent/             # LLM Agent 层
  aggregator/        # 结果聚合
  github/            # GitHub API 客户端
  repository/        # GORM 数据访问
  cache/             # freecache 缓存
  queue/             # 消息队列（Kafka/Redis）
  rag/               # RAG 向量检索
  response/          # 统一响应
```

### 添加新的 Agent

1. 在 `internal/agent/` 下新建文件（如 `complexity.go`）
2. 嵌入 `BaseReviewAgent`
3. 实现 `Review` 方法
4. 在 `internal/agent/orchestrator.go` 的 `defaultAgents` 注册
5. 在 `internal/model/enums.go` 添加新类别
6. 在 `config/config.yaml` 的 `agents` 节添加开关

### 调试

```bash
# 直接测试某个 PR 的审查
go run cmd/server/main.go --dry-run --repo owner/repo --pr 42

# 查看模板渲染结果
go run cmd/tools/render_prompt.go --agent bug --file main.go
```
