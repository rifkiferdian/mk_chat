package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/platform/security"
	"github.com/gin-gonic/gin"
)

func TestMobileAuthRejectsMissingCredentials(t *testing.T) {
	h := &Handler{}
	r := gin.New()
	r.POST("/login", h.APILogin)
	r.POST("/refresh", h.Refresh)
	r.GET("/me", h.Me)
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{{"POST", "/login", "{}", 400}, {"POST", "/refresh", "", 401}, {"GET", "/me", "", 401}} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("%s: got %d", tc.path, w.Code)
		}
	}
}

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
