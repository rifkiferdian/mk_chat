package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const userContextKey = "auth.user"
const sessionContextKey = "auth.session"

func RegisterWebRoutes(r *gin.Engine, h *Handler, requireAuth gin.HandlerFunc) {
	r.GET("/login", h.LoginPage)
	r.POST("/login", h.WebLogin)
	r.POST("/logout", requireAuth, h.WebLogout)
}

func RegisterAPIRoutes(group *gin.RouterGroup, h *Handler, requireAuth gin.HandlerFunc) {
	a := group.Group("/auth")
	a.POST("/login", h.APILogin)
	a.GET("/csrf", h.CSRF)
	a.POST("/refresh", h.Refresh)
	a.POST("/logout", requireAuth, h.Logout)
	a.GET("/me", requireAuth, h.Me)
}

func TokenFromRequest(c *gin.Context) (string, string) {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.HasPrefix(strings.ToLower(header), "bearer ") {
		if token := strings.TrimSpace(header[7:]); token != "" {
			return token, "bearer"
		}
	}
	// Browsers cannot set Authorization on WebSocket handshakes.
	if c.Request.URL.Path == "/api/v1/chat/ws" && strings.EqualFold(c.GetHeader("Upgrade"), "websocket") {
		protocols := strings.Split(c.GetHeader("Sec-WebSocket-Protocol"), ",")
		for _, protocol := range protocols {
			protocol = strings.TrimSpace(protocol)
			if strings.HasPrefix(protocol, "bearer.") && len(protocol) > 7 {
				return strings.TrimPrefix(protocol, "bearer."), "bearer"
			}
		}
	}
	if token, err := c.Cookie(SessionCookieName); err == nil && token != "" {
		return token, "cookie"
	}
	return "", ""
}

func SetCurrentUser(c *gin.Context, u User)       { c.Set(userContextKey, u) }
func SetCurrentSession(c *gin.Context, s Session) { c.Set(sessionContextKey, s) }
func CurrentUser(c *gin.Context) (User, bool) {
	value, ok := c.Get(userContextKey)
	if !ok {
		return User{}, false
	}
	u, ok := value.(User)
	return u, ok
}
func CurrentSession(c *gin.Context) (Session, bool) {
	value, ok := c.Get(sessionContextKey)
	if !ok {
		return Session{}, false
	}
	s, ok := value.(Session)
	return s, ok
}
func Unauthorized(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"success": false, "message": "Unauthenticated", "data": nil, "meta": gin.H{}})
}
