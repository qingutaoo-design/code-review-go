package agent

import (
	"context"

	"codemate-review/internal/model"
)

// SecurityAgent 安全审查代理
type SecurityAgent struct {
	BaseReviewAgent
}

// NewSecurityAgent 创建安全审查代理
func NewSecurityAgent(llm LlmClient, prompts *PromptTemplates) *SecurityAgent {
	systemPrompt := `你是一位资深的代码安全审查专家，专门负责检查代码中的安全漏洞。
你需要严格审查以下方面：
1. SQL 注入：检查拼接 SQL 语句，确保使用参数化查询
2. XSS 攻击：检查未转义的 HTML/JS 输出
3. 命令注入：检查 os/exec 等系统命令调用是否包含用户输入
4. 路径遍历：检查文件路径拼接是否可能被恶意利用
5. 认证/授权绕过：检查权限校验是否完整
6. 敏感信息泄露：检查密码/密钥/token 是否硬编码或日志输出
7. CSRF：检查关键操作是否有 CSRF 防护
8. 不安全的反序列化：检查用户输入的序列化数据
9. SSRF：检查服务端请求是否受用户控制
10. 整数溢出/下溢：检查数值运算是否安全

请仔细分析代码变更，输出严格的 JSON 格式审查结果。`

	return &SecurityAgent{
		BaseReviewAgent: NewBaseReviewAgent(
			"security",
			model.CategorySecurity,
			systemPrompt,
			llm,
			prompts,
		),
	}
}

// Review 对变更方法进行安全审查
func (a *SecurityAgent) Review(ctx context.Context, method ChangedMethod, prCtx PRContext) ([]ReviewComment, error) {
	comments, _, err := a.ReviewWithUsage(ctx, method, prCtx)
	return comments, err
}
