package agent

import (
	"context"
	"fmt"
	"time"

	"codemate-review/internal/model"
)

// contextKey 用于 context 传值的内部 key
type contextKey string

const (
	// CtxKeyMaxTokens 通过 context 传递每个请求的最大 token 数
	CtxKeyMaxTokens contextKey = "max_tokens"
)

// ChangedMethod 别名，方便 package 内引用
type ChangedMethod = model.ChangedMethod

// PRContext 别名
type PRContext = model.PRContext

// ReviewComment 别名
type ReviewComment = model.ReviewComment

// ReviewCategory 别名
type ReviewCategory = model.ReviewCategory

// Severity 别名
type Severity = model.Severity

// parseSeverity 将字符串严重级别转换为模型枚举
func parseSeverity(s string) Severity {
	switch s {
	case "critical":
		return model.SeverityCritical
	case "high":
		return model.SeverityHigh
	case "medium":
		return model.SeverityMedium
	case "low":
		return model.SeverityLow
	default:
		return model.SeverityMedium
	}
}

// parseCategory 将字符串类别转换为模型枚举
func parseCategory(s string) ReviewCategory {
	switch s {
	case "bug":
		return model.CategoryBug
	case "security":
		return model.CategorySecurity
	case "performance":
		return model.CategoryPerformance
	case "style":
		return model.CategoryStyle
	case "design":
		return model.CategoryDesign
	default:
		return model.CategoryBug
	}
}

// ReviewAgent 审查代理接口
type ReviewAgent interface {
	// Name 返回代理名称
	Name() string
	// Category 返回审查类别
	Category() ReviewCategory
	// SystemPrompt 返回系统提示词
	SystemPrompt() string
	// Review 对单个变更方法执行审查，返回评论和错误
	Review(ctx context.Context, method ChangedMethod, prCtx PRContext) ([]ReviewComment, error)
}

// LLMReviewItem JSON 响应中的单个审查条目
type LLMReviewItem struct {
	Line          int      `json:"line"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Suggestion    string   `json:"suggestion"`
	SuggestedCode string   `json:"suggestedCode,omitempty"`
	Severity      string   `json:"severity"`
	Confidence    int      `json:"confidence"`
	References    []string `json:"references,omitempty"`
}

// LLMReviewResponse LLM 返回的完整 JSON 结构
type LLMReviewResponse struct {
	Items []LLMReviewItem `json:"items"`
}

// BaseReviewAgent 基础审查代理——所有具体代理嵌入此结构
type BaseReviewAgent struct {
	agentName    string
	category     ReviewCategory
	systemPrompt string
	llm          LlmClient
	prompts      *PromptTemplates
}

// NewBaseReviewAgent 创建基础代理
func NewBaseReviewAgent(name string, category ReviewCategory, systemPrompt string, llm LlmClient, prompts *PromptTemplates) BaseReviewAgent {
	return BaseReviewAgent{
		agentName:    name,
		category:     category,
		systemPrompt: systemPrompt,
		llm:          llm,
		prompts:      prompts,
	}
}

// Name 返回代理名称
func (b *BaseReviewAgent) Name() string {
	return b.agentName
}

// Category 返回审查类别
func (b *BaseReviewAgent) Category() ReviewCategory {
	return b.category
}

// SystemPrompt 返回系统提示词
func (b *BaseReviewAgent) SystemPrompt() string {
	return b.systemPrompt
}

// ReviewWithUsage 执行审查并返回评论及 token 用量
// 这是具体代理 review 方法的核心——内嵌后在其 Review 中调用此方法
func (b *BaseReviewAgent) ReviewWithUsage(ctx context.Context, method ChangedMethod, prCtx PRContext) ([]ReviewComment, Usage, error) {
	// 从 context 获取 token 预算（由 orchestrator 设置）
	maxTokens := 4096
	if mt, ok := ctx.Value(CtxKeyMaxTokens).(int); ok && mt > 0 {
		maxTokens = mt
	}

	// 构建提示词变量
	customRules := ""
	if len(prCtx.Config.CustomRules) > 0 {
		for i, rule := range prCtx.Config.CustomRules {
			if i > 0 {
				customRules += "\n"
			}
			customRules += rule
		}
	}

	vars := PromptVarsFromContext(method, DefaultOutputFormat, customRules, "")
	vars.SetProjectInfo(prCtx.ProjectInfo.BuildTool, prCtx.ProjectInfo.Frameworks)

	// 加载用户提示词模板（按代理名称加载）
	promptName := b.agentName
	userPrompt, err := b.prompts.LoadAndRender(promptName, vars)
	if err != nil {
		// 如果模板不存在，使用默认提示词
		userPrompt = b.buildDefaultPrompt(method, vars)
	}

	// 构造消息
	messages := []Message{
		{
			Role:    "user",
			Content: userPrompt,
		},
	}

	// 调用 LLM
	respType := &LLMReviewResponse{}
	opt := CompleteOption{
		MaxTokens:   maxTokens,
		Temperature: 0.1,
		JSONMode:    true,
	}
	usage, err := b.llm.Complete(ctx, b.systemPrompt, messages, respType, opt)
	if err != nil {
		return nil, usage, fmt.Errorf("%s agent review: %w", b.agentName, err)
	}

	// 解析 JSON 响应
	comments := b.parseResponse(respType, method.FilePath)
	return comments, usage, nil
}

// parseResponse 将 LLM 响应转换为 ReviewComment 列表
func (b *BaseReviewAgent) parseResponse(resp *LLMReviewResponse, filePath string) []ReviewComment {
	if resp == nil || len(resp.Items) == 0 {
		return nil
	}

	comments := make([]ReviewComment, 0, len(resp.Items))
	for _, item := range resp.Items {
		comment := ReviewComment{
			AgentName:     b.agentName,
			FilePath:      filePath,
			Line:          item.Line,
			Severity:      parseSeverity(item.Severity),
			Category:      b.category,
			Title:         item.Title,
			Description:   item.Description,
			Suggestion:    item.Suggestion,
			SuggestedCode: item.SuggestedCode,
			Confidence:    item.Confidence,
			References:    item.References,
		}
		if comment.Confidence <= 0 {
			comment.Confidence = 50
		}
		if comment.Confidence > 100 {
			comment.Confidence = 100
		}
		comments = append(comments, comment)
	}
	return comments
}

// buildDefaultPrompt 构建默认提示词（当模板文件不存在时的后备方案）
func (b *BaseReviewAgent) buildDefaultPrompt(method ChangedMethod, vars PromptVars) string {
	prompt := fmt.Sprintf(`请审查以下代码变更，发现潜在的%s问题。

文件路径: %s
类型: %s
方法名: %s

## 变更代码(Diff)
%s

## 完整代码
%s

## 项目信息
构建工具: %s
框架: %s

`,
		b.agentName,
		method.FilePath,
		method.TypeName,
		method.MethodName,
		method.DiffCode,
		method.FullCode,
		vars.ProjectBuildTool,
		vars.ProjectFrameworks,
	)

	if vars.CustomRules != "" {
		prompt += fmt.Sprintf("## 自定义规则\n%s\n", vars.CustomRules)
	}

	prompt += fmt.Sprintf("\n请严格按照以下 JSON 格式输出审查结果，不要包含其他内容：\n%s", DefaultOutputFormat)

	return prompt
}

// nowMs 返回当前时间戳毫秒
func nowMs() int64 {
	return time.Now().UnixMilli()
}
