package middleware

import (
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// CORS 跨域中间件——允许所有来源（匹配 hm-dianping 模式）
func CORS() gin.HandlerFunc {
	return cors.New(cors.Config{
		// 允许所有来源
		AllowAllOrigins: true,
		// 允许的 HTTP 方法
		AllowMethods: []string{
			"GET",
			"POST",
			"PUT",
			"PATCH",
			"DELETE",
			"OPTIONS",
			"HEAD",
		},
		// 允许的请求头
		AllowHeaders: []string{
			"Origin",
			"Content-Type",
			"Accept",
			"Authorization",
			"X-Requested-With",
			"X-GitHub-Event",
			"X-Hub-Signature-256",
			"X-Hub-Signature",
			"X-GitHub-Delivery",
		},
		// 允许浏览器暴露给前端 JS 的响应头
		ExposeHeaders: []string{
			"Content-Length",
			"Content-Type",
		},
		// 预检请求缓存时间
		MaxAge: 12 * time.Hour,
		// 允许携带凭证
		AllowCredentials: false,
	})
}
