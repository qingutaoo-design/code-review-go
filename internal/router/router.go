package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"codemate-review/internal/handler"
	"codemate-review/internal/middleware"
)

// Setup 配置 Gin 路由并返回 *gin.Engine（闭包模式，匹配 hm-dianping 模式）
// webhookHandler 为可选参数，可由外部注入依赖
func Setup(webhookHandler *handler.WebhookHandler, sigVerifier *middleware.SignatureVerifier) *gin.Engine {
	r := gin.New()

	// === 全局中间件 ===
	r.Use(gin.Logger())
	r.Use(middleware.Recovery())
	r.Use(middleware.CORS())

	// === 健康检查 ===
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "UP",
		})
	})

	// === Webhook 路由组 ===
	if webhookHandler != nil && sigVerifier != nil {
		webhookGroup := r.Group("/webhook/github")
		{
			// 签名验证中间件
			webhookGroup.Use(sigVerifier.Verify())
			// 验证 X-GitHub-Event 头
			webhookGroup.Use(func(c *gin.Context) {
				event := c.GetHeader("X-GitHub-Event")
				if event != "pull_request" {
					c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
						"success": false,
						"errorMsg": "unsupported event: " + event,
					})
					return
				}
				c.Next()
			})
			// POST /webhook/github
			webhookGroup.POST("", webhookHandler.HandlePullRequest)
		}
	}

	return r
}
