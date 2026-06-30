package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
)

// LlmClient 大模型客户端接口
type LlmClient interface {
	// Complete 发送对话消息，返回结构化 JSON 结果
	// 参数 respType 是目标响应类型的指针，用于 json.Unmarshal
	Complete(ctx context.Context, systemPrompt string, messages []Message, respType any, opts ...CompleteOption) (Usage, error)
}

// Message 对话消息（与 go-openai 解耦）
type Message struct {
	Role    string // "system", "user", "assistant"
	Content string
}

// Usage token 用量
type Usage struct {
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
	TotalTokens      int `json:"totalTokens"`
}

// CompleteOption 补全选项
type CompleteOption struct {
	MaxTokens   int
	Temperature float32
	JSONMode    bool // 强制 JSON 输出格式
}

// defaultCompleteOption 默认选项
var defaultCompleteOption = CompleteOption{
	MaxTokens:   4096,
	Temperature: 0.1,
	JSONMode:    true,
}

// openaiClient OpenAI 兼容客户端实现
type openaiClient struct {
	client    *openai.Client
	model     string
	retryMax  int
	retryWait time.Duration
}

// OpenAIConfig 客户端配置
type OpenAIConfig struct {
	APIKey      string
	BaseURL     string // 例如 https://api.deepseek.com
	Model       string
	RetryMax    int
	RetryWaitMs int
}

// NewLlmClient 创建 LLM 客户端
func NewLlmClient(cfg OpenAIConfig) LlmClient {
	if cfg.RetryMax <= 0 {
		cfg.RetryMax = 3
	}
	if cfg.RetryWaitMs <= 0 {
		cfg.RetryWaitMs = 1000
	}
	if cfg.Model == "" {
		cfg.Model = "deepseek-chat"
	}
	clientCfg := openai.DefaultConfig(cfg.APIKey)
	if cfg.BaseURL != "" {
		clientCfg.BaseURL = cfg.BaseURL
	}
	return &openaiClient{
		client:    openai.NewClientWithConfig(clientCfg),
		model:     cfg.Model,
		retryMax:  cfg.RetryMax,
		retryWait: time.Duration(cfg.RetryWaitMs) * time.Millisecond,
	}
}

// toOpenAIMessages 转换为 go-openai 消息格式
func toOpenAIMessages(systemPrompt string, msgs []Message) []openai.ChatCompletionMessage {
	result := make([]openai.ChatCompletionMessage, 0, 1+len(msgs))
	if systemPrompt != "" {
		result = append(result, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleSystem,
			Content: systemPrompt,
		})
	}
	for _, m := range msgs {
		role := m.Role
		switch role {
		case "system":
			role = openai.ChatMessageRoleSystem
		case "user":
			role = openai.ChatMessageRoleUser
		case "assistant":
			role = openai.ChatMessageRoleAssistant
		}
		result = append(result, openai.ChatCompletionMessage{
			Role:    role,
			Content: m.Content,
		})
	}
	return result
}

// Complete 实现带重试和 JSON 模式的大模型调用
func (c *openaiClient) Complete(ctx context.Context, systemPrompt string, messages []Message, respType any, opts ...CompleteOption) (Usage, error) {
	opt := defaultCompleteOption
	if len(opts) > 0 {
		opt = opts[0]
	}

	apiMsgs := toOpenAIMessages(systemPrompt, messages)

	// 构造请求
	req := openai.ChatCompletionRequest{
		Model:       c.model,
		Messages:    apiMsgs,
		MaxTokens:   opt.MaxTokens,
		Temperature: opt.Temperature,
	}

	// JSON 模式：通过 response_format 或 prompt 约束
	if opt.JSONMode {
		req.ResponseFormat = &openai.ChatCompletionResponseFormat{
			Type: "json_object",
		}
	}

	// 带指数退避的重试
	var lastErr error
	for attempt := 0; attempt < c.retryMax; attempt++ {
		if attempt > 0 {
			waitDuration := time.Duration(float64(c.retryWait) * math.Pow(2, float64(attempt-1)))
			select {
			case <-ctx.Done():
				return Usage{}, ctx.Err()
			case <-time.After(waitDuration):
			}
		}

		resp, err := c.client.CreateChatCompletion(ctx, req)
		if err != nil {
			lastErr = fmt.Errorf("llm call attempt %d: %w", attempt+1, err)
			continue
		}

		usage := Usage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		}

		if len(resp.Choices) == 0 {
			lastErr = fmt.Errorf("llm returned empty choices")
			continue
		}

		content := resp.Choices[0].Message.Content

		// 解析 JSON 响应
		content = trimJSON(content)
		if err := json.Unmarshal([]byte(content), respType); err != nil {
			lastErr = fmt.Errorf("json parse error: %w\ncontent: %s", err, truncate(content, 500))
			continue
		}

		return usage, nil
	}

	return Usage{}, fmt.Errorf("llm call failed after %d retries: %w", c.retryMax, lastErr)
}

// trimJSON 移除 markdown 代码块标记，提取 JSON 部分
func trimJSON(s string) string {
	s = strings.TrimSpace(s)
	// 移除 ```json 或 ``` 包裹
	if strings.HasPrefix(s, "```") {
		lines := strings.SplitN(s, "\n", 2)
		if len(lines) > 1 {
			s = lines[1]
		}
		// 移除结尾 ```
		if idx := strings.LastIndex(s, "```"); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
	}
	return s
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "..."
}

// discardCloser 实现 io.Closer 的空操作，用于满足某些接口要求
type discardCloser struct{}

func (discardCloser) Close() error { return nil }

// Ensure io.Closer is satisfied
var _ io.Closer = discardCloser{}
