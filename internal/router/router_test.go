package router

import (
	"bytes"
	"company-chat/internal/config"
	"context"
	"database/sql"
	"database/sql/driver"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type testDriver struct{}

func TestChatEndpointsRequireAuthentication(t *testing.T) {
	db, _ := sql.Open("router-test", "")
	defer db.Close()
	cfg := config.Config{App: config.App{Name: "Company Chat", Environment: "test"}, Database: config.Database{QueryTimeout: time.Second}, ChatEncryptionKey: "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}
	r, err := New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []struct{ method, path string }{
		{"POST", "/api/v1/chat/conversations/1/messages"},
		{"GET", "/api/v1/mobile/announcements"},
		{"GET", "/api/v1/mobile/announcements/meta"},
		{"GET", "/api/v1/mobile/announcements/1"},
		{"GET", "/api/v1/dashboard"},
		{"GET", "/api/v1/navigation"}, {"DELETE", "/api/v1/outlets/1"}, {"GET", "/api/v1/announcements"}, {"GET", "/api/v1/announcements/meta"}, {"GET", "/api/v1/announcements/1"}, {"POST", "/api/v1/announcements"}, {"PATCH", "/api/v1/announcements/1"}, {"GET", "/api/v1/outlets"}, {"GET", "/api/v1/outlets/people"}, {"POST", "/api/v1/outlets"}, {"PATCH", "/api/v1/outlets/1"}, {"GET", "/api/v1/outlets/1/members"}, {"PUT", "/api/v1/outlets/1/members"}, {"DELETE", "/api/v1/outlets/1/members/1"}, {"GET", "/api/v1/chat/bookmarks"}, {"GET", "/api/v1/chat/conversations/1/receipts"}, {"GET", "/api/v1/chat/unread"}, {"POST", "/api/v1/chat/conversations/1/read"}, {"GET", "/api/v1/chat/notifications"}, {"GET", "/api/v1/chat/people"}, {"GET", "/api/v1/chat/conversations"},
		{"PATCH", "/api/v1/chat/conversations/1/messages/1"},
		{"GET", "/api/v1/chat/conversations/1/saved"},
		{"PUT", "/api/v1/chat/conversations/1/messages/1/flags/star"},
		{"PUT", "/api/v1/chat/conversations/1/messages/1/flags/pin"},
		{"POST", "/api/v1/chat/conversations/1/messages/1/forward"},
		{"POST", "/api/v1/chat/groups"}, {"GET", "/api/v1/chat/groups/1"}, {"PATCH", "/api/v1/chat/groups/1"}, {"POST", "/api/v1/chat/groups/1/add"}, {"POST", "/api/v1/chat/groups/1/remove"}, {"POST", "/api/v1/chat/groups/1/leave"}, {"POST", "/api/v1/chat/direct"}, {"GET", "/api/v1/chat/conversations/1/messages"},
		{"GET", "/api/v1/chat/ws"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(endpoint.method, endpoint.path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d", endpoint.path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/chat", nil))
	if w.Code != http.StatusSeeOther {
		t.Fatalf("chat page status %d", w.Code)
	}
}

type testConn struct{}

func (testDriver) Open(string) (driver.Conn, error)  { return testConn{}, nil }
func (testConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (testConn) Close() error                        { return nil }
func (testConn) Begin() (driver.Tx, error)           { return nil, driver.ErrSkip }
func (testConn) Ping(context.Context) error          { return nil }
func TestMain(m *testing.M)                          { sql.Register("router-test", testDriver{}); m.Run() }
func TestHealth(t *testing.T) {
	db, _ := sql.Open("router-test", "")
	cfg := config.Config{App: config.App{Name: "Company Chat", Environment: "test"}, Database: config.Database{QueryTimeout: time.Second}, ChatEncryptionKey: "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}
	r, err := New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(w, req)
	body, _ := io.ReadAll(w.Body)
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, body)
	}
}

func TestHomeRequiresAuthentication(t *testing.T) {
	db, _ := sql.Open("router-test", "")
	cfg := config.Config{App: config.App{Name: "Company Chat", Environment: "test"}, Database: config.Database{QueryTimeout: time.Second}, ChatEncryptionKey: "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}
	r, err := New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/login" {
		t.Fatalf("status=%d location=%s", w.Code, w.Header().Get("Location"))
	}
}

func TestLoginPageRendersForm(t *testing.T) {
	db, _ := sql.Open("router-test", "")
	cfg := config.Config{App: config.App{Name: "Company Chat", Environment: "test"}, Database: config.Database{QueryTimeout: time.Second}, ChatEncryptionKey: "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}
	r, err := New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/login", nil))
	body := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, body)
	}
	for _, want := range []string{"action=\"/login\"", "name=\"identity\"", "name=\"password\"", "name=\"csrf_token\"", "Company Chat"} {
		if !strings.Contains(body, want) {
			t.Errorf("response missing %q", want)
		}
	}
}

func TestChatRegistersBeforeAlpineStarts(t *testing.T) {
	templates, err := template.ParseGlob("../../web/templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var page bytes.Buffer
	err = templates.ExecuteTemplate(&page, "chat", map[string]any{
		"AppName": "Company Chat", "Active": "chat",
		"User": map[string]any{"ID": 1, "Name": "Test User", "EmployeeCode": "EMP001"},
	})
	if err != nil {
		t.Fatal(err)
	}
	html := page.String()
	chatScript := strings.Index(html, "src=\"/static/js/chat.js")
	alpineScript := strings.Index(html, "src=\"/static/vendor/alpine.min.js\"")
	if chatScript < 0 || alpineScript < 0 || chatScript > alpineScript {
		t.Fatal("chat component must register before deferred Alpine script starts")
	}
}

func TestBookmarksPageRequiresAuthentication(t *testing.T) {
	db, _ := sql.Open("router-test", "")
	defer db.Close()
	cfg := config.Config{App: config.App{Name: "Company Chat", Environment: "test"}, Database: config.Database{QueryTimeout: time.Second}, ChatEncryptionKey: "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}
	r, err := New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/bookmarks", nil))
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status %d", w.Code)
	}
}

func TestAnnouncementPagesRequireAuthentication(t *testing.T) {
	db, _ := sql.Open("router-test", "")
	defer db.Close()
	cfg := config.Config{App: config.App{Name: "Company Chat", Environment: "test"}, Database: config.Database{QueryTimeout: time.Second}, ChatEncryptionKey: "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}
	r, err := New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/announcements", "/admin/outlets"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusSeeOther {
			t.Fatalf("%s: status %d", path, w.Code)
		}
	}
}
