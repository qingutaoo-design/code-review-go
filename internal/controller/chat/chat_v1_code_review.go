package chat

import (
	"SuperBizAgent/api/chat/v1"
	"context"

	"github.com/gogf/gf/v2/errors/gerror"
)

// CodeReview performs code review on an uploaded .go file
func (c *ControllerV1) CodeReview(ctx context.Context, req *v1.CodeReviewReq) (res *v1.CodeReviewRes, err error) {
	return nil, gerror.New("代码审查模块尚未实现")
}

// ReviewConfirm confirms or rejects a pending code review result
func (c *ControllerV1) ReviewConfirm(ctx context.Context, req *v1.ReviewConfirmReq) (res *v1.ReviewConfirmRes, err error) {
	return nil, gerror.New("审查确认模块尚未实现")
}
