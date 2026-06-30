package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"codemate-review/internal/model"
	"codemate-review/internal/queue"
)

// WebhookHandler GitHub Webhook 事件处理器
type WebhookHandler struct {
	producer *queue.Producer
}

// NewWebhookHandler 创建 WebhookHandler
func NewWebhookHandler(producer *queue.Producer) *WebhookHandler {
	return &WebhookHandler{producer: producer}
}

// HandlePullRequest 处理 GitHub Pull Request webhook 事件
// POST /webhook/github
func (h *WebhookHandler) HandlePullRequest(c *gin.Context) {
	// X-GitHub-Event 已经在路由层验证过了，这里再次确认
	event := c.GetHeader("X-GitHub-Event")
	if event != "pull_request" {
		writeFail(c, http.StatusBadRequest, "unsupported event: "+event)
		return
	}

	// 读取请求体
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		writeFail(c, http.StatusBadRequest, "failed to read request body")
		return
	}

	// 解析 webhook 负载
	var payload struct {
		Action      string `json:"action"`
		Number      int    `json:"number"`
		PullRequest *struct {
			Head struct {
				SHA string `json:"sha"`
			} `json:"head"`
			Base struct {
				Repo struct {
					FullName string `json:"full_name"`
					ID       int64  `json:"id"`
				} `json:"repo"`
			} `json:"base"`
		} `json:"pull_request"`
		Installation *struct {
			ID int64 `json:"id"`
		} `json:"installation"`
	}

	if err := json.Unmarshal(body, &payload); err != nil {
		writeFail(c, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	if payload.PullRequest == nil {
		writeFail(c, http.StatusBadRequest, "missing pull_request in payload")
		return
	}

	// 只处理 opened 和 synchronize 事件
	if payload.Action != "opened" && payload.Action != "synchronize" {
		writeOK(c, gin.H{"skipped": true, "reason": "action not processed: " + payload.Action})
		return
	}

	installationID := int64(0)
	if payload.Installation != nil {
		installationID = payload.Installation.ID
	}

	// 构建审查任务
	job := &model.ReviewJob{
		RepoFullName:   payload.PullRequest.Base.Repo.FullName,
		PRNumber:       payload.Number,
		HeadSha:        payload.PullRequest.Head.SHA,
		InstallationID: installationID,
	}

	// 入队
	msgID, err := h.producer.Enqueue(c.Request.Context(), job)
	if err != nil {
		writeFail(c, http.StatusInternalServerError, "failed to enqueue review job")
		return
	}

	writeOK(c, gin.H{
		"accepted": true,
		"messageId": msgID,
		"repo":     job.RepoFullName,
		"prNumber": job.PRNumber,
	})
}
