package middleware

import (
	"context"
	"errors"
	"html/template"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

type navigationAuthenticator struct{}

func (navigationAuthenticator) Authenticate(context.Context, string) (auth.Session, auth.User, error) {
	return auth.Session{UserID: 7}, auth.User{ID: 7, Name: "Test User", EmployeeCode: "EMP007"}, nil
}

type navigationAuthorizer struct {
	allowed bool
	err     error
}

func (a navigationAuthorizer) HasPermission(context.Context, uint64, string) (bool, error) {
	return a.allowed, a.err
}
func (navigationAuthorizer) HasRole(context.Context, uint64, string) (bool, error) { return false, nil }
func TestOutletMenuIsRenderedWithPermissionBeforeJavaScript(t *testing.T) {
	gin.SetMode(gin.TestMode)
	templates, err := template.ParseGlob("../../web/templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, allowed := range []bool{true, false} {
		r := gin.New()
		r.SetHTMLTemplate(templates)
		r.GET("/page", RequireWebAuth(navigationAuthenticator{}, time.Second, navigationAuthorizer{allowed: allowed}), func(c *gin.Context) {
			user, _ := auth.CurrentUser(c)
			c.HTML(200, "admin_sidebar", gin.H{"User": user, "AppName": "Test", "Active": "outlets"})
		})
		response := httptest.NewRecorder()
		request := httptest.NewRequest("GET", "/page", nil)
		request.Header.Set("Authorization", "Bearer test-session")
		r.ServeHTTP(response, request)
		if response.Code != 200 {
			t.Fatalf("status %d: %s", response.Code, response.Body.String())
		}
		html := response.Body.String()
		present := strings.Contains(html, `href="/admin/outlets"`)
		if present != allowed {
			t.Fatalf("permission=%v menu present=%v", allowed, present)
		}
		if strings.Contains(html, `x-show="canManageOutlets"`) {
			t.Fatal("outlet menu still depends on browser-side permission loading")
		}
	}
}
func TestNavigationPermissionFailureDoesNotRenderPrivilegedPage(t *testing.T) {
	r := gin.New()
	called := false
	r.GET("/page", RequireWebAuth(navigationAuthenticator{}, time.Second, navigationAuthorizer{err: errors.New("database unavailable")}), func(c *gin.Context) { called = true; c.String(200, "private page") })
	response := httptest.NewRecorder()
	request := httptest.NewRequest("GET", "/page", nil)
	request.Header.Set("Authorization", "Bearer test-session")
	r.ServeHTTP(response, request)
	if response.Code != 500 || called {
		t.Fatalf("failed permission check rendered protected page: %d %v", response.Code, called)
	}
}
