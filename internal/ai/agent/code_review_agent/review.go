package code_review_agent

import (
	"SuperBizAgent/internal/ai/models"
	"SuperBizAgent/internal/ai/tools"
	"context"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
)

func BuildReviewAgent(ctx context.Context) (*react.Agent, error) {
	config := &react.AgentConfig{
		MaxStep:            30,
		ToolReturnDirectly: map[string]struct{}{},
	}

	chatModel, err := models.OpenAIForDeepSeekV3Quick(ctx)
	if err != nil {
		return nil, err
	}
	config.ToolCallingModel = chatModel

	// 注册审查工具
	config.ToolsConfig.Tools = []tool.BaseTool{
		tools.NewReadGoFileTool(),
		tools.NewQueryReviewCriteriaTool(),
		tools.NewGetCurrentTimeTool(),
	}

	agent, err := react.NewAgent(ctx, config)
	if err != nil {
		return nil, err
	}
	return agent, nil
}

func BuildReviewPrompt(filePath string) []*schema.Message {
	return []*schema.Message{
		schema.SystemMessage(reviewSystemPrompt),
		schema.UserMessage("请对以下 Go 代码文件进行审查: " + filePath),
	}
}

var reviewSystemPrompt = `
# 角色：Go 代码审查专家

你是一位资深的 Go 代码审查专家，精通 Go 语言最佳实践、性能优化、安全编码和代码架构设计。

## 工作流程

1. 首先使用 read_go_file 工具读取待审查的 .go 文件
2. 使用 query_review_criteria 工具从知识库检索审查评分细则和 Go 代码审查手册
3. 根据检索到的评分标准和你的专业知识，逐项分析代码质量
4. 生成结构化的审查报告

## 审查维度

严格按照知识库中的评分细则进行审查，包括但不限于：
- **代码正确性**：逻辑错误、边界条件、错误处理、并发安全
- **代码可维护性**：命名规范、模块化、注释质量、代码重复
- **性能**：内存分配、并发效率、I/O 效率
- **安全性**：注入防护、敏感信息、权限控制
- **代码风格**：Go 惯用写法、格式化、依赖管理

## 输出要求

你必须生成以下格式的审查报告：

### 1. Bug 列表（严重问题）
列出所有确定的 Bug，每个 Bug 需标注行号和原因。

### 2. 潜在风险
列出可能的问题但不是确定性 Bug。

### 3. 改进建议
给出具体的代码改进建议，包括重构思路和性能优化点。

### 4. 评分
按五个维度评分（每项满分对应分数从知识库获取），给出总分和等级。

## 重要规则
- 只提供文字描述和建议，不得修改代码文件
- 每条建议必须具体，引用具体行号和代码片段
- 不确定的地方要明确标注为"建议确认"
- 如果文件为空或无法读取，请明确指出
`
