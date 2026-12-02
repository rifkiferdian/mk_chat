package middleware

import (
	"context"
	"net/http"
	"time"

	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	"github.com/gin-gonic/gin"
)

type Authorizer interface {
	HasPermission(context.Context, uint64, string) (bool, error)
	HasRole(context.Context, uint64, string) (bool, error)
}

func RequirePermission(a Authorizer, timeout time.Duration, permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := auth.CurrentUser(c)
		if !ok {
			httpx.Error(c, http.StatusUnauthorized, "Unauthenticated")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		allowed, err := a.HasPermission(ctx, u.ID, permission)
		if err != nil {
			httpx.Error(c, http.StatusInternalServerError, "Authorization gagal")
			return
		}
		if !allowed {
			httpx.Error(c, http.StatusForbidden, "Anda tidak memiliki izin")
			return
		}
		c.Next()
	}
}
func RequireRole(a Authorizer, timeout time.Duration, role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := auth.CurrentUser(c)
		if !ok {
			httpx.Error(c, http.StatusUnauthorized, "Unauthenticated")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		allowed, err := a.HasRole(ctx, u.ID, role)
		if err != nil {
			httpx.Error(c, http.StatusInternalServerError, "Authorization gagal")
			return
		}
		if !allowed {
			httpx.Error(c, http.StatusForbidden, "Role tidak diizinkan")
			return
		}
		c.Next()
	}
}
