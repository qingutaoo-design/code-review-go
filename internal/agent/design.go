package agent

import (
	"context"

	"codemate-review/internal/model"
)

// DesignAgent 设计审查代理
type DesignAgent struct {
	BaseReviewAgent
}

// NewDesignAgent 创建设计审查代理
func NewDesignAgent(llm LlmClient, prompts *PromptTemplates) *DesignAgent {
	systemPrompt := `你是一位资深的软件设计审查专家，专门负责检查代码设计问题。
你需要严格审查以下方面：
1. 单一职责：检查函数/类型是否承担了过多职责
2. 接口设计：检查接口是否过大、是否合适
3. 耦合度：检查模块间依赖是否合理，是否有循环依赖
4. 内聚性：检查相关功能是否放在一起
5. 抽象层次：检查抽象是否恰当，是否有泄漏的抽象
6. 扩展性：检查设计是否便于后续扩展
7. 可测试性：检查代码是否易于编写测试
8. 设计模式：检查是否适合引入合适的设计模式简化设计
9. 领域建模：检查领域模型是否反映真实业务概念
10. 代码复用：检查是否有重复代码可以提取复用

请仔细分析代码变更，输出严格的 JSON 格式审查结果。`

	return &DesignAgent{
		BaseReviewAgent: NewBaseReviewAgent(
			"design",
			model.CategoryDesign,
			systemPrompt,
			llm,
			prompts,
		),
	}
}

// Review 对变更方法进行设计审查
func (a *DesignAgent) Review(ctx context.Context, method ChangedMethod, prCtx PRContext) ([]ReviewComment, error) {
	comments, _, err := a.ReviewWithUsage(ctx, method, prCtx)
	return comments, err
}
