package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ChatReq struct {
	g.Meta   `path:"/chat" method:"post" summary:"对话"`
	Id       string
	Question string
}

type ChatRes struct {
	Answer string `json:"answer"`
}

type ChatStreamReq struct {
	g.Meta   `path:"/chat_stream" method:"post" summary:"流式对话"`
	Id       string
	Question string
}

type ChatStreamRes struct {
}

type FileUploadReq struct {
	g.Meta `path:"/upload" method:"post" mime:"multipart/form-data" summary:"文件上传"`
}

type FileUploadRes struct {
	FileName string `json:"fileName" dc:"保存的文件名"`
	FilePath string `json:"filePath" dc:"文件保存路径"`
	FileSize int64  `json:"fileSize" dc:"文件大小(字节)"`
}

type AIOpsReq struct {
	g.Meta `path:"/ai_ops" method:"post" summary:"AI运维"`
}

type AIOpsRes struct {
	Result string   `json:"result"`
	Detail []string `json:"detail"`
}

type CodeReviewUploadReq struct {
	g.Meta `path:"/code_review_upload" method:"post" mime:"multipart/form-data" summary:"上传待审查代码文件"`
}

type CodeReviewUploadRes struct {
	FileName string `json:"fileName" dc:"保存的文件名"`
	FilePath string `json:"filePath" dc:"文件保存路径"`
	FileSize int64  `json:"fileSize" dc:"文件大小(字节)"`
}

type CodeReviewReq struct {
	g.Meta  `path:"/code_review" method:"post" summary:"代码审查"`
	Session string `json:"session" dc:"会话id"`
	File    string `json:"file" dc:"待审查文件路径"`
}

type CodeReviewRes struct {
	Score       int      `json:"score" dc:"总分"`
	Level       string   `json:"level" dc:"等级"`
	Summary     string   `json:"summary" dc:"审查总结"`
	BugList     []string `json:"bugList" dc:"Bug 列表"`
	Suggestions []string `json:"suggestions" dc:"改进建议"`
	Detail      string   `json:"detail" dc:"详细审查报告"`
	Status      string   `json:"status" dc:"状态: pending_approval / approved / rejected"`
}

type ReviewConfirmReq struct {
	g.Meta  `path:"/review_confirm" method:"post" summary:"确认或拒绝审查结果"`
	Session string `json:"session" dc:"会话id"`
	Approve bool   `json:"approve" dc:"是否批准"`
	Reason  string `json:"reason,omitempty" dc:"拒绝理由"`
}

type ReviewConfirmRes struct {
	Status  string `json:"status" dc:"最终状态"`
	Message string `json:"message" dc:"提示消息"`
}
