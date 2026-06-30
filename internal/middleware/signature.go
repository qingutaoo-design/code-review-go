package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"codemate-review/internal/response"
)

// SignatureVerifier GitHub Webhook HMAC-SHA256 签名验证中间件
type SignatureVerifier struct {
	secret []byte
}

// NewSignatureVerifier 创建签名验证器
func NewSignatureVerifier(secret string) *SignatureVerifier {
	return &SignatureVerifier{secret: []byte(secret)}
}

// Verify 返回 Gin 中间件——验证 X-Hub-Signature-256 头
func (sv *SignatureVerifier) Verify() gin.HandlerFunc {
	return func(c *gin.Context) {
		signatureHeader := c.GetHeader("X-Hub-Signature-256")
		if signatureHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, response.Fail("missing X-Hub-Signature-256 header"))
			return
		}

		// 读取请求体（需要重新注入以便后续 handler 读取）
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, response.Fail("failed to read request body"))
			return
		}
		// 重新注入请求体
		c.Request.Body = io.NopCloser(strings.NewReader(string(body)))

		// 计算期望签名
		expectedMAC := fmt.Sprintf("sha256=%s", hmacSHA256Hex(sv.secret, body))

		// 恒定时间比较防止时序攻击
		if !hmac.Equal([]byte(signatureHeader), []byte(expectedMAC)) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, response.Fail("signature mismatch"))
			return
		}

		c.Next()
	}
}

func hmacSHA256Hex(secret, data []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil))
}
