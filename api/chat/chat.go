// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package chat

import (
	"context"

	"SuperBizAgent/api/chat/v1"
)

type IChatV1 interface {
	Chat(ctx context.Context, req *v1.ChatReq) (res *v1.ChatRes, err error)
	ChatStream(ctx context.Context, req *v1.ChatStreamReq) (res *v1.ChatStreamRes, err error)
	FileUpload(ctx context.Context, req *v1.FileUploadReq) (res *v1.FileUploadRes, err error)
	AIOps(ctx context.Context, req *v1.AIOpsReq) (res *v1.AIOpsRes, err error)
	CodeReviewUpload(ctx context.Context, req *v1.CodeReviewUploadReq) (res *v1.CodeReviewUploadRes, err error)
	CodeReview(ctx context.Context, req *v1.CodeReviewReq) (res *v1.CodeReviewRes, err error)
	ReviewConfirm(ctx context.Context, req *v1.ReviewConfirmReq) (res *v1.ReviewConfirmRes, err error)
}
