package chat

import (
	"SuperBizAgent/api/chat/v1"
	"SuperBizAgent/internal/ai/agent/code_review_agent"
	"SuperBizAgent/utility/mem"
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/gogf/gf/v2/errors/gerror"
)

// reviewPendingStore stores pending review results for HITL confirmation
var reviewPendingStore = make(map[string]*v1.CodeReviewRes)

// CodeReview performs code review on an uploaded .go file
func (c *ControllerV1) CodeReview(ctx context.Context, req *v1.CodeReviewReq) (res *v1.CodeReviewRes, err error) {
	session := req.Session
	if session == "" {
		session = req.File // use file path as session if not provided
	}

	// Build the review agent
	agent, err := code_review_agent.BuildReviewAgent(ctx)
	if err != nil {
		return nil, gerror.Wrapf(err, "构建审查 Agent 失败")
	}

	// Build messages with system prompt and user request
	messages := code_review_agent.BuildReviewPrompt(req.File)
	// Append history for context
	history := mem.GetSimpleMemory(session).GetMessages()
	if len(history) > 0 {
		// Insert history before the user message
		historyMsgs := make([]*schema.Message, 0)
		historyMsgs = append(historyMsgs, messages[0])   // system
		historyMsgs = append(historyMsgs, history...)      // history
		historyMsgs = append(historyMsgs, messages[1:]...) // user
		messages = historyMsgs
	}

	// Run the agent
	result, err := agent.Generate(ctx, messages)
	if err != nil {
		return nil, gerror.Wrapf(err, "代码审查执行失败")
	}

	reviewText := result.Content

	// Parse review result and build structured response
	// Store in session memory
	mem.GetSimpleMemory(session).SetMessages(schema.UserMessage("代码审查文件: " + req.File))
	mem.GetSimpleMemory(session).SetMessages(schema.SystemMessage(reviewText))

	// Build structured result (the agent's output follows our prompt format)
	res = &v1.CodeReviewRes{
		Score:   0, // Will be parsed from AI output
		Level:   "待定",
		Summary: reviewText,
		Detail:  reviewText,
		Status:  "pending_approval",
	}

	// Store for HITL confirmation
	reviewPendingStore[session] = res

	return res, nil
}

// ReviewConfirm confirms or rejects a pending code review result
func (c *ControllerV1) ReviewConfirm(ctx context.Context, req *v1.ReviewConfirmReq) (res *v1.ReviewConfirmRes, err error) {
	pending, ok := reviewPendingStore[req.Session]
	if !ok {
		return nil, gerror.New("未找到待确认的审查结果，请重新发起审查")
	}

	if req.Approve {
		pending.Status = "approved"
		res = &v1.ReviewConfirmRes{
			Status:  "approved",
			Message: "审查结果已确认",
		}
	} else {
		pending.Status = "rejected"
		reason := req.Reason
		if reason == "" {
			reason = "用户未提供原因"
		}
		res = &v1.ReviewConfirmRes{
			Status:  "rejected",
			Message: "审查结果已拒绝，原因: " + reason,
		}
	}

	delete(reviewPendingStore, req.Session)
	return res, nil
}
