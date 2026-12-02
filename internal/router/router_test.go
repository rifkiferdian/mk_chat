package router

import (
	"company-chat/internal/config"
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type testDriver struct{}
type testConn struct{}

func (testDriver) Open(string) (driver.Conn, error)  { return testConn{}, nil }
func (testConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (testConn) Close() error                        { return nil }
func (testConn) Begin() (driver.Tx, error)           { return nil, driver.ErrSkip }
func (testConn) Ping(context.Context) error          { return nil }
func TestMain(m *testing.M)                          { sql.Register("router-test", testDriver{}); m.Run() }
func TestHealth(t *testing.T) {
	db, _ := sql.Open("router-test", "")
	cfg := config.Config{App: config.App{Name: "Company Chat", Environment: "test"}, Database: config.Database{QueryTimeout: time.Second}}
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
	cfg := config.Config{App: config.App{Name: "Company Chat", Environment: "test"}, Database: config.Database{QueryTimeout: time.Second}}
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
	cfg := config.Config{App: config.App{Name: "Company Chat", Environment: "test"}, Database: config.Database{QueryTimeout: time.Second}}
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
