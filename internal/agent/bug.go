package agent

import (
	"context"

	"codemate-review/internal/model"
)

// BugAgent Bug 审查代理
type BugAgent struct {
	BaseReviewAgent
}

// NewBugAgent 创建 Bug 审查代理
func NewBugAgent(llm LlmClient, prompts *PromptTemplates) *BugAgent {
	systemPrompt := `你是一位资深的 Go 语言代码审查专家，专门负责检查代码中的 Bug 和逻辑错误。
你需要严格审查以下方面：
1. 空指针解引用：检查是否有 nil 检查遗漏
2. 切片/数组越界：检查索引访问是否安全
3. 并发安全问题：检查共享变量是否有竞态条件
4. 资源泄漏：检查 file/connection/goroutine 是否正确关闭
5. 类型转换错误：检查 interface{} 断言是否安全
6. 死锁和 goroutine 泄漏
7. 逻辑条件错误：检查 if/for/switch 条件是否正确
8. 错误处理遗漏：检查 error 是否被忽略或错误传播
9. 边界条件：检查边界值处理是否正确
10. 上下文取消：检查 context 是否被正确传递和检查

请仔细分析代码变更，输出严格的 JSON 格式审查结果。`

	return &BugAgent{
		BaseReviewAgent: NewBaseReviewAgent(
			"bug",
			model.CategoryBug,
			systemPrompt,
			llm,
			prompts,
		),
	}
}

// Review 对变更方法进行 Bug 审查
func (a *BugAgent) Review(ctx context.Context, method ChangedMethod, prCtx PRContext) ([]ReviewComment, error) {
	comments, _, err := a.ReviewWithUsage(ctx, method, prCtx)
	return comments, err
}
