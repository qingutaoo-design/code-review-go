package chat

import (
	"SuperBizAgent/api/chat/v1"
	"SuperBizAgent/internal/ai/agent/code_review_agent"
	"SuperBizAgent/utility/common"
	"SuperBizAgent/utility/mem"
	"context"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/gogf/gf/v2/errors/gerror"
)

// reviewPendingStore stores pending review results for HITL confirmation
var (
	reviewPendingMu     sync.RWMutex
	reviewPendingStore  = make(map[string]*v1.CodeReviewRes)
	reviewPendingExpiry = make(map[string]time.Time)
)

const reviewPendingTTL = 30 * time.Minute

func init() {
	// Periodic cleanup of expired pending reviews
	go func() {
		for {
			time.Sleep(5 * time.Minute)
			reviewPendingMu.Lock()
			now := time.Now()
			for k, exp := range reviewPendingExpiry {
				if now.After(exp) {
					delete(reviewPendingStore, k)
					delete(reviewPendingExpiry, k)
				}
			}
			reviewPendingMu.Unlock()
		}
	}()
}

// CodeReview performs code review on an uploaded .go file
func (c *ControllerV1) CodeReview(ctx context.Context, req *v1.CodeReviewReq) (res *v1.CodeReviewRes, err error) {
	session := req.Session
	if session == "" {
		return nil, gerror.New("session 不能为空")
	}

	// Validate file path: only allow files under the review_src directory
	absPath, err := filepath.Abs(req.File)
	if err != nil {
		return nil, gerror.New("无效的文件路径")
	}
	reviewDir, err := filepath.Abs(filepath.Join(common.FileDir, "review_src"))
	if err != nil {
		return nil, gerror.New("审查目录配置错误")
	}
	if !strings.HasPrefix(absPath, reviewDir) {
		return nil, gerror.New("只能审查 review_src 目录下的文件")
	}

	// Build the review agent
	agent, err := code_review_agent.BuildReviewAgent(ctx)
	if err != nil {
		return nil, gerror.Wrapf(err, "构建审查 Agent 失败")
	}

	// Build messages with system prompt and user request
	messages := code_review_agent.BuildReviewPrompt(req.File)
	history := mem.GetSimpleMemory(session).GetMessages()
	if len(history) > 0 {
		historyMsgs := make([]*schema.Message, 0, len(messages)+len(history))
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

	mem.GetSimpleMemory(session).SetMessages(schema.UserMessage("代码审查文件: " + req.File))
	mem.GetSimpleMemory(session).SetMessages(schema.SystemMessage(reviewText))

	res = &v1.CodeReviewRes{
		Summary: reviewText,
		Detail:  reviewText,
		Status:  "pending_approval",
	}

	// Store for HITL confirmation with lock
	reviewPendingMu.Lock()
	reviewPendingStore[session] = res
	reviewPendingExpiry[session] = time.Now().Add(reviewPendingTTL)
	reviewPendingMu.Unlock()

	return res, nil
}

// ReviewConfirm confirms or rejects a pending code review result
func (c *ControllerV1) ReviewConfirm(ctx context.Context, req *v1.ReviewConfirmReq) (res *v1.ReviewConfirmRes, err error) {
	reviewPendingMu.Lock()
	defer reviewPendingMu.Unlock()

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
	delete(reviewPendingExpiry, req.Session)
	return res, nil
}
