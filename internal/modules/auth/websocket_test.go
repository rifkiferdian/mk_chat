package auth

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

func TestWebSocketProtocolTokenIsScoped(t *testing.T) {
	for _, tc := range []struct{ path, upgrade, want string }{
		{"/api/v1/chat/ws", "websocket", "browser-token"},
		{"/api/v1/auth/me", "websocket", ""},
		{"/api/v1/chat/ws", "", ""},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", tc.path, nil)
		c.Request.Header.Set("Upgrade", tc.upgrade)
		c.Request.Header.Set("Sec-WebSocket-Protocol", "mk-chat, bearer.browser-token")
		token, _ := TokenFromRequest(c)
		if token != tc.want {
			t.Fatalf("%s upgrade %s: unexpected token", tc.path, tc.upgrade)
		}
	}
}
