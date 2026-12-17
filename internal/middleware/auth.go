package middleware

import (
	"context"
	"time"

	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	"github.com/gin-gonic/gin"
)

type Authenticator interface {
	Authenticate(context.Context, string) (auth.Session, auth.User, error)
}

func RequireAuth(service Authenticator, timeout time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, _ := auth.TokenFromRequest(c)
		if token == "" {
			auth.Unauthorized(c)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		session, user, err := service.Authenticate(ctx, token)
		if err != nil {
			auth.Unauthorized(c)
			return
		}
		auth.SetCurrentUser(c, user)
		auth.SetCurrentSession(c, session)
		c.Next()
	}
}

func RequireWebAuth(service Authenticator, timeout time.Duration, navigation ...Authorizer) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, _ := auth.TokenFromRequest(c)
		if token == "" {
			c.Redirect(303, "/login")
			c.Abort()
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		session, user, err := service.Authenticate(ctx, token)
		if err != nil {
			c.Redirect(303, "/login")
			c.Abort()
			return
		}
		if len(navigation) > 0 && navigation[0] != nil {
			checks := []struct {
				name string
				set  func(bool)
			}{
				{"outlets.manage", func(v bool) { user.CanManageOutlets = v }},
				{"settings.manage", func(v bool) { user.CanManageSettings = v }},
				{"audit_logs.view", func(v bool) { user.CanViewAudit = v }},
				{"users.view", func(v bool) { user.CanViewStaff = v }},
				{"departments.view", func(v bool) { user.CanViewDepartments = v }},
				{"roles.view", func(v bool) { user.CanViewRoles = v }},
				{"announcements.view", func(v bool) { user.CanViewAnnouncements = v }},
			}
			for _, check := range checks {
				allowed, permissionErr := navigation[0].HasPermission(ctx, user.ID, check.name)
				if permissionErr != nil {
					httpx.Error(c, 500, "Gagal memuat izin navigasi")
					return
				}
				check.set(allowed)
			}
		}
		auth.SetCurrentUser(c, user)
		auth.SetCurrentSession(c, session)
		c.Next()
	}
}
