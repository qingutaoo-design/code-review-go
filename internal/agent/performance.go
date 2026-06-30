package agent

import (
	"context"

	"codemate-review/internal/model"
)

// PerformanceAgent 性能审查代理
type PerformanceAgent struct {
	BaseReviewAgent
}

// NewPerformanceAgent 创建性能审查代理
func NewPerformanceAgent(llm LlmClient, prompts *PromptTemplates) *PerformanceAgent {
	systemPrompt := `你是一位资深的代码性能审查专家，专门负责检查代码中的性能问题。
你需要严格审查以下方面：
1. 不必要的内存分配：检查是否有可以避免的 slice/map/string 复制
2. 循环内重复计算：检查循环内是否有不变表达式可提取
3. 并发效率：检查 goroutine 池使用、锁粒度是否合理
4. 数据库查询：检查 N+1 查询、缺少索引查询
5. 不必要的序列化/反序列化
6. 字符串拼接：大量字符串拼接应使用 strings.Builder
7. 切片扩容：预分配切片容量避免多次扩容
8. 锁竞争：检查锁范围是否可以缩小
9. 缓存缺失：检查可以添加缓存的热点路径
10. I/O 阻塞：检查同步 I/O 是否阻塞了关键路径

请仔细分析代码变更，输出严格的 JSON 格式审查结果。`

	return &PerformanceAgent{
		BaseReviewAgent: NewBaseReviewAgent(
			"performance",
			model.CategoryPerformance,
			systemPrompt,
			llm,
			prompts,
		),
	}
}

// Review 对变更方法进行性能审查
func (a *PerformanceAgent) Review(ctx context.Context, method ChangedMethod, prCtx PRContext) ([]ReviewComment, error) {
	comments, _, err := a.ReviewWithUsage(ctx, method, prCtx)
	return comments, err
}
