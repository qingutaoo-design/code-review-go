package app

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"codemate-review/internal/agent"
	"codemate-review/internal/aggregator"
	"codemate-review/internal/cache"
	"codemate-review/internal/config"
	"codemate-review/internal/github"
	"codemate-review/internal/handler"
	"codemate-review/internal/middleware"
	"codemate-review/internal/model"
	"codemate-review/internal/parser"
	"codemate-review/internal/queue"
	"codemate-review/internal/rag"
	"codemate-review/internal/repository"
	"codemate-review/internal/router"
	"codemate-review/internal/service"
)

// App 应用根对象（遵循 hm-dianping 模式）
type App struct {
	Router     *gin.Engine
	httpServer *http.Server
	db         *gorm.DB
	rdb        *redis.Client
	localCache cache.LocalCache
	consumer   *queue.Consumer
	producer   *queue.Producer
}

// New 构造应用（显式 DI，无容器）
func New(cfg *config.Config) (*App, error) {
	gin.SetMode(cfg.Server.Mode)

	// === 1. GORM ===
	gormDB, err := gorm.Open(mysql.Open(cfg.MySQL.DSN), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Warn),
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxIdleConns(cfg.MySQL.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MySQL.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(time.Hour)

	// === 2. Redis ===
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		return nil, err
	}

	// === 3. Local Cache (freecache) ===
	var localCache cache.LocalCache
	if cfg.LocalCache.Enabled {
		lc, err := cache.New(cfg.LocalCache.CacheSize)
		if err != nil {
			return nil, err
		}
		localCache = lc
		log.Printf("local cache enabled: size=%d bytes", cfg.LocalCache.CacheSize)
	}

	// === 4. GitHub 客户端 ===
	ghClient := github.NewGitHubClient(cfg.GitHub.Token)

	// === 5. Parser 模块 ===
	diffParser := parser.NewPRDiffParser()
	methodExtractor := parser.NewMethodExtractor()
	projectDetector := parser.NewProjectInfoDetector("")

	// === 6. Agent 模块 ===
	llmClient := agent.NewLlmClient(agent.OpenAIConfig{
		APIKey:      cfg.LLM.APIKey,
		BaseURL:     cfg.LLM.BaseURL,
		Model:       cfg.LLM.Model,
		RetryMax:    3,
		RetryWaitMs: 1000,
	})

	promptBaseDir := "prompts"
	if _, err := os.Stat(promptBaseDir); os.IsNotExist(err) {
		promptBaseDir = "../prompts"
	}
	promptTemplates := agent.NewPromptTemplates(promptBaseDir)
	orchestrator := agent.NewReviewOrchestrator(llmClient, promptTemplates, 5)

	// === 7. Aggregator 模块 ===
	resultAggregator := aggregator.NewResultAggregator(60, 20)

	// === 8. RAG 模块（可选） ===
	var codeIndexer *rag.CodeIndexer
	var codeRetriever *rag.CodeRetriever

	if cfg.Milvus.Host != "" {
		embedSvc := rag.NewEmbeddingService(cfg.LLM.BaseURL, cfg.LLM.APIKey, "text-embedding-3-small")
		milvusClient, err := rag.NewMilvusClient(context.Background(),
			cfg.Milvus.Host+":"+strconv.Itoa(cfg.Milvus.Port),
			cfg.Milvus.CollectionName, cfg.Milvus.Dimension)
		if err != nil {
			log.Printf("milvus init warning: %v, RAG disabled", err)
		} else {
			codeIndexer = rag.NewCodeIndexer(embedSvc, milvusClient)
			codeRetriever = rag.NewCodeRetriever(embedSvc, milvusClient, 5)
		}
	}

	// === 9. 仓库层 ===
	repoRepo := repository.NewRepositoryRepo(gormDB)
	reviewRepo := repository.NewReviewRepo(gormDB)
	commentRepo := repository.NewCommentRepo(gormDB)

	// === 10. 服务层 ===
	indexSvc := service.NewIndexingService(codeIndexer)
	enableRAG := codeRetriever != nil

	reviewSvc := service.NewReviewService(
		ghClient,
		diffParser,
		methodExtractor,
		projectDetector,
		orchestrator,
		resultAggregator,
		github.NewCommentPublisher(ghClient),
		repoRepo,
		reviewRepo,
		commentRepo,
		rdb,
		indexSvc,
		enableRAG,
	)

	// === 11. Kafka 消息队列 ===
	producer := queue.NewProducer(cfg.Kafka.Brokers, cfg.Kafka.Topic)
	consumer := queue.NewConsumer(cfg.Kafka.Brokers, cfg.Kafka.Topic, cfg.Kafka.GroupID).WithRedis(rdb)

	// === 12. 签名验证 ===
	sigVerifier := middleware.NewSignatureVerifier(cfg.GitHub.WebhookSecret)

	// === 13. Handler ===
	webhookHandler := handler.NewWebhookHandler(producer)

	// === 14. Router（闭包模式） ===
	engine := router.Setup(webhookHandler, sigVerifier)

	// === 15. 启动 Kafka 消费者 ===
	consumer.Start(func(ctx context.Context, job *model.ReviewJob) error {
		return reviewSvc.RunReview(ctx, job)
	})

	// 构建 http.Server
	httpServer := &http.Server{
		Addr:         ":" + strconv.Itoa(cfg.Server.Port),
		Handler:      engine,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	log.Printf("codemate-review server initialized")
	return &App{
		Router:     engine,
		httpServer: httpServer,
		db:         gormDB,
		rdb:        rdb,
		localCache: localCache,
		consumer:   consumer,
		producer:   producer,
	}, nil
}

// Start 启动 HTTP 服务器
func (a *App) Start() error {
	log.Printf("codemate-review server listening on %s", a.httpServer.Addr)
	return a.httpServer.ListenAndServe()
}

// Shutdown 优雅关闭
func (a *App) Shutdown(ctx context.Context) error {
	if a.consumer != nil {
		a.consumer.Stop()
	}
	return a.httpServer.Shutdown(ctx)
}

// Close 清理资源
func (a *App) Close() {
	if a.consumer != nil {
		a.consumer.Stop()
	}
	if a.producer != nil {
		_ = a.producer.Close()
	}
	if a.rdb != nil {
		_ = a.rdb.Close()
	}
	if a.localCache != nil {
		a.localCache.Close()
	}
	if a.db != nil {
		sqlDB, err := a.db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	}
}
