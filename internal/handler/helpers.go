package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"codemate-review/internal/response"
)

// writeOK 返回成功 JSON 响应
func writeOK(c *gin.Context, data ...any) {
	c.JSON(http.StatusOK, response.OK(data...))
}

// writeFail 返回失败 JSON 响应
func writeFail(c *gin.Context, httpStatus int, message string) {
	c.JSON(httpStatus, response.Fail(message))
}
