package middleware

import (
	"net/http"

	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	"company-chat/internal/platform/security"
	"github.com/gin-gonic/gin"
)

func RequireCSRF(csrf *security.CSRF) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead || c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		_, source := auth.TokenFromRequest(c)
		if source != "cookie" {
			c.Next()
			return
		}
		cookie, err := c.Cookie(security.CSRFCookieName)
		provided := c.GetHeader("X-CSRF-Token")
		if err != nil || provided == "" || !csrf.Verify(cookie) || !csrf.Equal(cookie, provided) {
			httpx.Error(c, http.StatusForbidden, "CSRF token tidak valid")
			return
		}
		c.Next()
	}
}
