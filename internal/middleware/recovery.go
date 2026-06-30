package middleware

import (
	"net/http"
	"runtime"

	"github.com/gin-gonic/gin"

	"codemate-review/internal/response"
)

// Recovery 全局 panic 恢复中间件——捕获 panic 后以 JSON 错误响应返回
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				// 获取调用栈（用于日志）
				stack := make([]byte, 4096)
				n := runtime.Stack(stack, false)

				// 记录 panic 信息
				_ = c.Error(&gin.Error{
					Err:  &panicError{message: formatPanic(err)},
					Type: gin.ErrorTypeAny,
					Meta: string(stack[:n]),
				})

				c.AbortWithStatusJSON(http.StatusInternalServerError, response.Fail("internal server error"))
			}
		}()
		c.Next()
	}
}

type panicError struct {
	message string
}

func (e *panicError) Error() string {
	return e.message
}

func formatPanic(v any) string {
	switch val := v.(type) {
	case error:
		return val.Error()
	case string:
		return val
	default:
		return "unknown panic"
	}
}
