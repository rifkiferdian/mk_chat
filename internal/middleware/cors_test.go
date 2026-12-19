package middleware

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

func TestAPICORSPreflight(t *testing.T) {
	r := gin.New()
	r.Use(APICORS("http://localhost:5173"))
	for _, tc := range []struct {
		origin string
		status int
	}{{"http://localhost:5173", 204}, {"https://other.example", 403}} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("OPTIONS", "/api/v1/auth/login", nil)
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Access-Control-Request-Method", "POST")
		req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		r.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("origin %s: status %d", tc.origin, w.Code)
		}
		if tc.status == 204 && w.Header().Get("Access-Control-Allow-Origin") != tc.origin {
			t.Fatal("missing allowed origin")
		}
		if tc.status == 403 && w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("unexpected allowed origin")
		}
	}
}
