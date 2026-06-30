package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 应用配置（hm-dianping 模式：Viper 加载 + struct tags + env 覆盖）
type Config struct {
	Server     Server     `mapstructure:"server"      json:"server"      yaml:"server"`
	MySQL      MySQL      `mapstructure:"mysql"       json:"mysql"       yaml:"mysql"`
	Redis      Redis      `mapstructure:"redis"       json:"redis"       yaml:"redis"`
	LLM        LLM        `mapstructure:"llm"         json:"llm"         yaml:"llm"`
	GitHub     GitHub     `mapstructure:"github"      json:"github"      yaml:"github"`
	Milvus     Milvus     `mapstructure:"milvus"      json:"milvus"      yaml:"milvus"`
	Rerank     Rerank     `mapstructure:"rerank"      json:"rerank"      yaml:"rerank"`
	Kafka      Kafka      `mapstructure:"kafka"       json:"kafka"       yaml:"kafka"`
	LocalCache LocalCache `mapstructure:"local_cache" json:"localCache"  yaml:"local_cache"`
	Eino       Eino       `mapstructure:"eino"        json:"eino"        yaml:"eino"`
}

// Server 服务配置
type Server struct {
	Port          int           `mapstructure:"port"          json:"port"          yaml:"port"`
	Mode          string        `mapstructure:"mode"          json:"mode"          yaml:"mode"`
	ReadTimeout   time.Duration `mapstructure:"read_timeout"  json:"readTimeout"   yaml:"read_timeout"`
	WriteTimeout  time.Duration `mapstructure:"write_timeout" json:"writeTimeout"  yaml:"write_timeout"`
}

// MySQL 数据库配置
type MySQL struct {
	DSN          string `mapstructure:"dsn"            json:"dsn"           yaml:"dsn"`
	MaxIdleConns int    `mapstructure:"max_idle_conns" json:"maxIdleConns"  yaml:"max_idle_conns"`
	MaxOpenConns int    `mapstructure:"max_open_conns" json:"maxOpenConns"  yaml:"max_open_conns"`
}

// Redis 缓存配置
type Redis struct {
	Addr     string `mapstructure:"addr"     json:"addr"     yaml:"addr"`
	Password string `mapstructure:"password" json:"password" yaml:"password"`
	DB       int    `mapstructure:"db"       json:"db"       yaml:"db"`
}

// LLM 大语言模型配置
type LLM struct {
	Provider    string  `mapstructure:"provider"    json:"provider"    yaml:"provider"`
	Model       string  `mapstructure:"model"       json:"model"       yaml:"model"`
	APIKey      string  `mapstructure:"api_key"     json:"apiKey"      yaml:"api_key"`
	BaseURL     string  `mapstructure:"base_url"    json:"baseUrl"     yaml:"base_url"`
	MaxTokens   int     `mapstructure:"max_tokens"  json:"maxTokens"   yaml:"max_tokens"`
	Temperature float64 `mapstructure:"temperature" json:"temperature" yaml:"temperature"`
}

// GitHub 应用配置
type GitHub struct {
	AppID         int64  `mapstructure:"app_id"          json:"appId"         yaml:"app_id"`
	PrivateKey    string `mapstructure:"private_key"     json:"privateKey"    yaml:"private_key"`
	WebhookSecret string `mapstructure:"webhook_secret"  json:"webhookSecret" yaml:"webhook_secret"`
	Token         string `mapstructure:"token"           json:"token"         yaml:"token"`
}

// Milvus 向量数据库配置
type Milvus struct {
	Host           string `mapstructure:"host"             json:"host"            yaml:"host"`
	Port           int    `mapstructure:"port"             json:"port"            yaml:"port"`
	CollectionName string `mapstructure:"collection_name"  json:"collectionName" yaml:"collection_name"`
	Dimension      int    `mapstructure:"dimension"        json:"dimension"       yaml:"dimension"`
}

// Rerank 重排序配置
type Rerank struct {
	Enabled  bool   `mapstructure:"enabled"  json:"enabled"  yaml:"enabled"`
	Endpoint string `mapstructure:"endpoint" json:"endpoint" yaml:"endpoint"`
	Model    string `mapstructure:"model"    json:"model"    yaml:"model"`
	APIKey   string `mapstructure:"api_key"  json:"apiKey"   yaml:"api_key"`
}

// Kafka 消息队列配置
type Kafka struct {
	Brokers []string `mapstructure:"brokers"   json:"brokers"   yaml:"brokers"`
	Topic   string   `mapstructure:"topic"     json:"topic"     yaml:"topic"`
	GroupID string   `mapstructure:"group_id"  json:"groupId"   yaml:"group_id"`
}

// LocalCache 本地缓存配置
type LocalCache struct {
	Enabled   bool `mapstructure:"enabled"    json:"enabled"   yaml:"enabled"`
	CacheSize int  `mapstructure:"cache_size" json:"cacheSize" yaml:"cache_size"`
}

// Eino 智能体编排框架配置
type Eino struct {
	Enabled       bool `mapstructure:"enabled"         json:"enabled"        yaml:"enabled"`
	MaxIterations int  `mapstructure:"max_iterations"  json:"maxIterations"  yaml:"max_iterations"`
	PlanVerbose   bool `mapstructure:"plan_verbose"    json:"planVerbose"    yaml:"plan_verbose"`
}

// DefaultConfig 返回带合理默认值的配置
func DefaultConfig() *Config {
	return &Config{
		Server: Server{
			Port:         8080,
			Mode:         "release",
			ReadTimeout:  10 * time.Second,
			WriteTimeout: 30 * time.Second,
		},
		MySQL: MySQL{
			DSN:          "root:root@tcp(127.0.0.1:3306)/codemate?charset=utf8mb4&parseTime=True&loc=Local",
			MaxIdleConns: 10,
			MaxOpenConns: 100,
		},
		Redis: Redis{
			Addr:     "127.0.0.1:6379",
			Password: "",
			DB:       0,
		},
		LLM: LLM{
			Provider:    "deepseek",
			Model:       "deepseek-chat",
			APIKey:      "",
			BaseURL:     "",
			MaxTokens:   4096,
			Temperature: 0.7,
		},
		GitHub: GitHub{
			AppID:         0,
			PrivateKey:    "",
			WebhookSecret: "changeme",
			Token:         "",
		},
		Milvus: Milvus{
			Host:           "127.0.0.1",
			Port:           19530,
			CollectionName: "codemate_embeddings",
			Dimension:      1024,
		},
		Rerank: Rerank{
			Enabled:  false,
			Endpoint: "",
			Model:    "",
			APIKey:   "",
		},
		Kafka: Kafka{
			Brokers: []string{"127.0.0.1:9092"},
			Topic:   "codemate-review-jobs",
			GroupID: "codemate-review-workers",
		},
		LocalCache: LocalCache{
			Enabled:   true,
			CacheSize: 10000,
		},
		Eino: Eino{
			Enabled:       false,
			MaxIterations: 5,
			PlanVerbose:   false,
		},
	}
}

// Load 加载配置文件，支持 YAML / JSON / TOML 格式，
// 并通过环境变量 CODEMATE_XXX 覆盖配置项。
func Load(path string) (*Config, error) {
	v := viper.New()

	// 1. 默认值
	cfg := DefaultConfig()
	bindDefaults(v, cfg)

	// 2. 配置文件
	if path != "" {
		v.SetConfigFile(path)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath(".")
		v.AddConfigPath("./config")
	}

	// 读取配置；文件不存在不报错
	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("read config file: %w", err)
		}
	}

	// 3. 环境变量覆盖 — CODEMATE_ 前缀，层级用 _ 分隔
	v.SetEnvPrefix("CODEMATE")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// 4. 反序列化到结构体
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	return cfg, nil
}

// bindDefaults 将默认值注册到 Viper，确保 env 和文件能正确覆盖。
func bindDefaults(v *viper.Viper, cfg *Config) {
	v.SetDefault("server.port", cfg.Server.Port)
	v.SetDefault("server.mode", cfg.Server.Mode)
	v.SetDefault("server.read_timeout", cfg.Server.ReadTimeout)
	v.SetDefault("server.write_timeout", cfg.Server.WriteTimeout)

	v.SetDefault("mysql.dsn", cfg.MySQL.DSN)
	v.SetDefault("mysql.max_idle_conns", cfg.MySQL.MaxIdleConns)
	v.SetDefault("mysql.max_open_conns", cfg.MySQL.MaxOpenConns)

	v.SetDefault("redis.addr", cfg.Redis.Addr)
	v.SetDefault("redis.password", cfg.Redis.Password)
	v.SetDefault("redis.db", cfg.Redis.DB)

	v.SetDefault("llm.provider", cfg.LLM.Provider)
	v.SetDefault("llm.model", cfg.LLM.Model)
	v.SetDefault("llm.api_key", cfg.LLM.APIKey)
	v.SetDefault("llm.base_url", cfg.LLM.BaseURL)
	v.SetDefault("llm.max_tokens", cfg.LLM.MaxTokens)
	v.SetDefault("llm.temperature", cfg.LLM.Temperature)

	v.SetDefault("github.app_id", cfg.GitHub.AppID)
	v.SetDefault("github.private_key", cfg.GitHub.PrivateKey)
	v.SetDefault("github.webhook_secret", cfg.GitHub.WebhookSecret)
	v.SetDefault("github.token", cfg.GitHub.Token)

	v.SetDefault("milvus.host", cfg.Milvus.Host)
	v.SetDefault("milvus.port", cfg.Milvus.Port)
	v.SetDefault("milvus.collection_name", cfg.Milvus.CollectionName)
	v.SetDefault("milvus.dimension", cfg.Milvus.Dimension)

	v.SetDefault("rerank.enabled", cfg.Rerank.Enabled)
	v.SetDefault("rerank.endpoint", cfg.Rerank.Endpoint)
	v.SetDefault("rerank.model", cfg.Rerank.Model)
	v.SetDefault("rerank.api_key", cfg.Rerank.APIKey)

	v.SetDefault("kafka.brokers", []string{"127.0.0.1:9092"})
	v.SetDefault("kafka.topic", "codemate-review-jobs")
	v.SetDefault("kafka.group_id", "codemate-review-workers")

	v.SetDefault("local_cache.enabled", cfg.LocalCache.Enabled)
	v.SetDefault("local_cache.cache_size", cfg.LocalCache.CacheSize)

	v.SetDefault("eino.enabled", cfg.Eino.Enabled)
	v.SetDefault("eino.max_iterations", cfg.Eino.MaxIterations)
	v.SetDefault("eino.plan_verbose", cfg.Eino.PlanVerbose)
}
