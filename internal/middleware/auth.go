package middleware

import (
	"context"
	"time"

	"company-chat/internal/modules/auth"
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

func RequireWebAuth(service Authenticator, timeout time.Duration) gin.HandlerFunc {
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
		auth.SetCurrentUser(c, user)
		auth.SetCurrentSession(c, session)
		c.Next()
	}
}
