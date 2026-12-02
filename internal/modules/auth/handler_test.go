package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/platform/security"
	"github.com/gin-gonic/gin"
)

func TestSessionCookieSecurity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := config.Config{App: config.App{Environment: "production", BaseURL: "https://chat.example.com"}, Session: config.Session{TTL: time.Hour}}
	h := NewHandler(NewService(&fakeRepository{}, time.Hour), cfg, security.NewCSRF("a-secret-with-more-than-32-characters"), security.NewLoginLimiter(5, time.Minute), security.NewLoginLimiter(30, time.Minute))
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	h.setSessionCookie(c, "session-token")
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies=%d", len(cookies))
	}
	cookie := cookies[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Fatalf("insecure cookie: %#v", cookie)
	}
}
