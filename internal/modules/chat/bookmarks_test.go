package chat

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"
)

type bookmarkConnector struct{}

func (bookmarkConnector) Connect(context.Context) (driver.Conn, error) { return bookmarkConn{}, nil }
func (bookmarkConnector) Driver() driver.Driver                        { return groupDriver{} }

type bookmarkConn struct{}

func (bookmarkConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (bookmarkConn) Close() error                        { return nil }
func (bookmarkConn) Begin() (driver.Tx, error)           { return nil, errors.New("unexpected transaction") }
func (bookmarkConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	for _, required := range []string{"WHERE b.user_id=?", "own.user_id=b.user_id AND own.left_at IS NULL", "m.deleted_at IS NULL", "c.type IN ('DIRECT','GROUP')", "ORDER BY b.created_at DESC,b.message_id DESC LIMIT 51"} {
		if !strings.Contains(q, required) {
			return nil, errors.New("missing bookmark scope: " + required)
		}
	}
	if args[0].Value != int64(7) || args[1].Value != "GROUP" || args[3].Value != "important" {
		return nil, errors.New("incorrect account, kind, or search arguments")
	}
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	first, last := 100, 50
	if len(args) > 7 {
		if !strings.Contains(q, "b.created_at<? OR (b.created_at=? AND b.message_id<?)") || args[9].Value != int64(51) {
			return nil, errors.New("invalid stable bookmark cursor")
		}
		first, last = 50, 50
	}
	values := [][]driver.Value{}
	for id := first; id >= last; id-- {
		values = append(values, []driver.Value{int64(id), int64(9), "GROUP", "Engineering", int64(2), "Budi", "important", at, at})
	}
	return &editRows{[]string{"id", "conversation_id", "conversation_type", "conversation_name", "sender_id", "sender_name", "body", "created_at", "saved_at"}, values}, nil
}
func TestBookmarksPrivateScopedSearchAndStablePagination(t *testing.T) {
	db := sql.OpenDB(bookmarkConnector{})
	defer db.Close()
	r := NewRepository(db)
	first, err := r.Bookmarks(context.Background(), 7, " important ", "GROUP", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 50 || !first.HasMore || first.NextCursor == "" || first.Items[0].SenderName != "Budi" {
		t.Fatalf("invalid first page: %#v", first)
	}
	second, err := r.Bookmarks(context.Background(), 7, "important", "GROUP", first.NextCursor)
	if err != nil || len(second.Items) != 1 || second.Items[0].ID != 50 || second.HasMore {
		t.Fatalf("invalid second page: %#v %v", second, err)
	}
}
func TestBookmarksRejectInvalidFilterAndCursorBeforeQuery(t *testing.T) {
	for _, tc := range []struct{ q, kind, cursor string }{{"", "CHANNEL", ""}, {strings.Repeat("a", 151), "", ""}, {"", "", "invalid cursor"}} {
		if _, err := NewRepository(nil).Bookmarks(context.Background(), 7, tc.q, tc.kind, tc.cursor); !errors.Is(err, ErrInvalid) {
			t.Fatalf("got %v", err)
		}
	}
}
