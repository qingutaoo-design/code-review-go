package agent

import (
	"context"

	"codemate-review/internal/model"
)

// StyleAgent 代码风格审查代理
type StyleAgent struct {
	BaseReviewAgent
}

// NewStyleAgent 创建代码风格审查代理
func NewStyleAgent(llm LlmClient, prompts *PromptTemplates) *StyleAgent {
	systemPrompt := `你是一位资深的 Go 代码风格审查专家，专门负责检查代码风格和最佳实践问题。
你需要严格审查以下方面：
1. 命名规范：检查变量/函数/类型命名是否符合 Go 惯例（驼峰、首字母大小写）
2. 错误处理：检查 error 是否按照 Go 习惯处理（if err != nil）
3. 代码格式：检查缩进、空行、导入分组是否符合 gofmt 规范
4. 注释质量：检查导出的类型/函数是否有合适注释
5. 魔法数字：检查是否有硬编码的数字/字符串应定义为常量
6. 函数复杂度：检查函数是否过长、参数是否过多
7. 包命名：检查包名是否简洁小写
8. 接收器命名：检查方法接收器命名是否一致（单字母/简短）
9. 零值初始化：是否利用了 Go 的零值语义
10. 不必要的代码：检查死代码、未使用的变量/导入

请仔细分析代码变更，输出严格的 JSON 格式审查结果。`

	return &StyleAgent{
		BaseReviewAgent: NewBaseReviewAgent(
			"style",
			model.CategoryStyle,
			systemPrompt,
			llm,
			prompts,
		),
	}
}

// Review 对变更方法进行代码风格审查
func (a *StyleAgent) Review(ctx context.Context, method ChangedMethod, prCtx PRContext) ([]ReviewComment, error) {
	comments, _, err := a.ReviewWithUsage(ctx, method, prCtx)
	return comments, err
}
