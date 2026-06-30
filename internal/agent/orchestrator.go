package agent

import (
	"context"
	"fmt"
	"runtime/debug"
	"sort"
	"sync"

	"codemate-review/internal/model"
)

// AgentFactory 代理工厂函数
type AgentFactory func(llm LlmClient, prompts *PromptTemplates) ReviewAgent

// agentPriority 代理优先级顺序（从高到低）
var agentPriority = []string{"bug", "security", "performance", "style", "design"}

// agentFactories 代理名称到工厂函数的映射
var agentFactories = map[string]AgentFactory{
	"bug":         func(llm LlmClient, prompts *PromptTemplates) ReviewAgent { return NewBugAgent(llm, prompts) },
	"security":    func(llm LlmClient, prompts *PromptTemplates) ReviewAgent { return NewSecurityAgent(llm, prompts) },
	"performance": func(llm LlmClient, prompts *PromptTemplates) ReviewAgent { return NewPerformanceAgent(llm, prompts) },
	"style":       func(llm LlmClient, prompts *PromptTemplates) ReviewAgent { return NewStyleAgent(llm, prompts) },
	"design":      func(llm LlmClient, prompts *PromptTemplates) ReviewAgent { return NewDesignAgent(llm, prompts) },
}

// agentCategoryMap 代理名称到类别的映射
var agentCategoryMap = map[string]ReviewCategory{
	"bug":         model.CategoryBug,
	"security":    model.CategorySecurity,
	"performance": model.CategoryPerformance,
	"style":       model.CategoryStyle,
	"design":      model.CategoryDesign,
}

// ReviewOrchestrator 审查编排器
type ReviewOrchestrator struct {
	llm      LlmClient
	prompts  *PromptTemplates
	poolSize int // goroutine 池大小
}

// NewReviewOrchestrator 创建审查编排器
func NewReviewOrchestrator(llm LlmClient, prompts *PromptTemplates, poolSize int) *ReviewOrchestrator {
	if poolSize <= 0 {
		poolSize = 5 // 默认池大小
	}
	return &ReviewOrchestrator{
		llm:      llm,
		prompts:  prompts,
		poolSize: poolSize,
	}
}

// OrchestrateResult 编排结果
type OrchestrateResult struct {
	Comments  []ReviewComment
	TokensUsed int
	DurationMs int64
	Err        error
}

// agentResult 单个代理对单个方法的审查结果
type agentResult struct {
	agentName string
	comments  []ReviewComment
	usage     Usage
	err       error
	panicVal  any
}

// Orchestrate 执行完整的多代理审查
func (o *ReviewOrchestrator) Orchestrate(ctx context.Context, prCtx PRContext) OrchestrateResult {
	startTime := nowMs()

	// 获取变更方法列表
	methods := prCtx.ChangedMethods
	if len(methods) == 0 {
		return OrchestrateResult{
			DurationMs: nowMs() - startTime,
		}
	}

	// 确定启用的代理
	enabledAgents := o.enabledAgents(prCtx.Config)
	if len(enabledAgents) == 0 {
		// 没有启用任何代理，返回空结果
		return OrchestrateResult{
			DurationMs: nowMs() - startTime,
		}
	}

	// 创建代理实例（按优先级顺序）
	agents := make([]ReviewAgent, 0, len(enabledAgents))
	for _, name := range agentPriority {
		if enabledAgents[name] {
			factory, ok := agentFactories[name]
			if ok {
				agents = append(agents, factory(o.llm, o.prompts))
			}
		}
	}

	// 确定 token 预算（按方法数量均分）
	tokenBudget := prCtx.Config.LLM.MaxTokensReview
	if tokenBudget <= 0 {
		tokenBudget = 50000
	}
	methodsCount := len(methods) * len(agents)
	if methodsCount == 0 {
		methodsCount = 1
	}
	tokensPerReview := tokenBudget / methodsCount
	if tokensPerReview < 1000 {
		tokensPerReview = 1000
	}
	if tokensPerReview > 16000 {
		tokensPerReview = 16000
	}

	// 建立工作通道
	type workItem struct {
		agent  ReviewAgent
		method ChangedMethod
	}
	workCh := make(chan workItem, len(agents)*len(methods))
	resultCh := make(chan agentResult, len(agents)*len(methods))

	// 填充工作队列
	for _, agent := range agents {
		for _, method := range methods {
			workCh <- workItem{agent: agent, method: method}
		}
	}
	close(workCh)

	// 启动 goroutine 池
	var wg sync.WaitGroup
	poolSize := o.poolSize
	if poolSize > len(workCh) {
		poolSize = len(workCh)
	}
	if poolSize == 0 {
		poolSize = 1
	}

	sem := make(chan struct{}, poolSize)

	for i := 0; i < poolSize; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range workCh {
				sem <- struct{}{}
				func() {
					defer func() { <-sem }()
					result := o.executeReview(ctx, item.agent, item.method, prCtx, tokensPerReview)
					resultCh <- result
				}()
			}
		}()
	}

	// 等待所有工作完成
	go func() {
		wg.Wait()
		close(resultCh)
	}()

	// 收集结果
	var allComments []ReviewComment
	totalTokens := 0
	var collectMu sync.Mutex

	for result := range resultCh {
		if result.panicVal != nil {
			// panic 已捕获，记录错误但不中断流程
			continue
		}
		if result.err != nil {
			// 单个审查失败不影响其他
			continue
		}

		collectMu.Lock()
		allComments = append(allComments, result.comments...)
		totalTokens += result.usage.TotalTokens
		collectMu.Unlock()
	}

	// 按配置过滤评论
	allComments = o.filterComments(allComments, prCtx.Config)

	// 按行号排序
	sortComments(allComments)

	duration := nowMs() - startTime

	return OrchestrateResult{
		Comments:   allComments,
		TokensUsed: totalTokens,
		DurationMs: duration,
	}
}

// executeReview 执行单个审查（带 panic 保护）
func (o *ReviewOrchestrator) executeReview(ctx context.Context, agent ReviewAgent, method ChangedMethod, prCtx PRContext, maxTokens int) (result agentResult) {
	result.agentName = agent.Name()

	// 将 token 预算通过 context 传递
	ctx = context.WithValue(ctx, CtxKeyMaxTokens, maxTokens)

	// 捕获 panic
	defer func() {
		if r := recover(); r != nil {
			result.panicVal = r
			fmt.Printf("[orchestrator] panic recovered in %s agent reviewing %s.%s: %v\nstack: %s\n",
				agent.Name(), method.TypeName, method.MethodName, r, string(debug.Stack()))
		}
	}()

	// 检查上下文是否已取消
	select {
	case <-ctx.Done():
		result.err = ctx.Err()
		return
	default:
	}

	// 如果方法已被删除，跳过审查
	if method.ChangeType == model.ChangeTypeDeleted {
		return
	}

	// 执行审查
	comments, err := agent.Review(ctx, method, prCtx)
	if err != nil {
		result.err = fmt.Errorf("%s agent %s.%s: %w", agent.Name(), method.TypeName, method.MethodName, err)
		return
	}

	result.comments = comments
	// 注意：当前 Review 接口不返回 Usage，需要通过其他方式获取
	// 这里简化处理，不追踪单次调用的精确 token 用量
	// 实际可以通过 ReviewWithUsage 扩展，但为了保持接口简洁，token 追踪在 agent 层完成
	return result
}

// enabledAgents 获取启用的代理列表
func (o *ReviewOrchestrator) enabledAgents(cfg model.CodemateConfig) map[string]bool {
	result := make(map[string]bool)
	for _, name := range agentPriority {
		if cfg.IsAgentEnabled(name) {
			result[name] = true
		}
	}
	return result
}

// filterComments 按配置过滤评论
func (o *ReviewOrchestrator) filterComments(comments []ReviewComment, cfg model.CodemateConfig) []ReviewComment {
	if len(comments) == 0 {
		return nil
	}

	// 按严重级别和置信度过滤
	filtered := make([]ReviewComment, 0, len(comments))
	for _, c := range comments {
		// 过滤严重级别
		if c.Severity < cfg.MinSeverity {
			continue
		}
		// 过滤置信度
		if c.Confidence < cfg.MinConfidence {
			continue
		}
		filtered = append(filtered, c)
	}

	// 限制评论总数
	if cfg.MaxComments > 0 && len(filtered) > cfg.MaxComments {
		// 按严重级别排序（critical 优先），然后截断
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].Severity != filtered[j].Severity {
				return filtered[i].Severity > filtered[j].Severity
			}
			return filtered[i].Confidence > filtered[j].Confidence
		})
		filtered = filtered[:cfg.MaxComments]
	}

	return filtered
}

// sortComments 按文件路径和行号排序
func sortComments(comments []ReviewComment) {
	sort.Slice(comments, func(i, j int) bool {
		if comments[i].FilePath != comments[j].FilePath {
			return comments[i].FilePath < comments[j].FilePath
		}
		if comments[i].Line != comments[j].Line {
			return comments[i].Line < comments[j].Line
		}
		// 同文件同行号：严重级别高的优先
		if comments[i].Severity != comments[j].Severity {
			return comments[i].Severity > comments[j].Severity
		}
		return comments[i].AgentName < comments[j].AgentName
	})
}

// BatchOrchestrate 批量审查多个 PR（可选扩展）
func (o *ReviewOrchestrator) BatchOrchestrate(ctx context.Context, prCtxList []PRContext) []OrchestrateResult {
	results := make([]OrchestrateResult, len(prCtxList))
	var wg sync.WaitGroup
	for i, prCtx := range prCtxList {
		wg.Add(1)
		go func(idx int, prctx PRContext) {
			defer wg.Done()
			results[idx] = o.Orchestrate(ctx, prctx)
		}(i, prCtx)
	}
	wg.Wait()
	return results
}

// OrchestrateSingleMethod 对单个方法执行所有代理审查（用于测试或增量审查）
func (o *ReviewOrchestrator) OrchestrateSingleMethod(ctx context.Context, method ChangedMethod, prCtx PRContext) OrchestrateResult {
	startTime := nowMs()

	enabledAgents := o.enabledAgents(prCtx.Config)
	if len(enabledAgents) == 0 {
		return OrchestrateResult{DurationMs: nowMs() - startTime}
	}

	agents := make([]ReviewAgent, 0, len(enabledAgents))
	for _, name := range agentPriority {
		if enabledAgents[name] {
			factory, ok := agentFactories[name]
			if ok {
				agents = append(agents, factory(o.llm, o.prompts))
			}
		}
	}

	var allComments []ReviewComment
	totalTokens := 0

	for _, agent := range agents {
		result := o.executeReview(ctx, agent, method, prCtx, 16000)
		if result.err != nil || result.panicVal != nil {
			continue
		}
		allComments = append(allComments, result.comments...)
		totalTokens += result.usage.TotalTokens
	}

	allComments = o.filterComments(allComments, prCtx.Config)
	sortComments(allComments)

	return OrchestrateResult{
		Comments:   allComments,
		TokensUsed: totalTokens,
		DurationMs: nowMs() - startTime,
	}
}

// GetAgentNames 返回所有可用代理名称（按优先级顺序）
func GetAgentNames() []string {
	names := make([]string, len(agentPriority))
	copy(names, agentPriority)
	return names
}

// GetAgentCategory 获取代理对应的类别
func GetAgentCategory(name string) (ReviewCategory, bool) {
	cat, ok := agentCategoryMap[name]
	return cat, ok
}
