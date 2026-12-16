package chat

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type editDriver struct{}
type editConn struct{ mode string }
type editTx struct{}
type editRows struct {
	columns []string
	values  [][]driver.Value
}

func (editDriver) Open(mode string) (driver.Conn, error) { return &editConn{mode}, nil }
func (*editConn) Prepare(string) (driver.Stmt, error)    { return nil, driver.ErrSkip }
func (*editConn) Close() error                           { return nil }
func (*editConn) Begin() (driver.Tx, error)              { return editTx{}, nil }
func (editTx) Commit() error                             { return nil }
func (editTx) Rollback() error                           { return nil }
func (r *editRows) Columns() []string                    { return r.columns }
func (*editRows) Close() error                           { return nil }
func (r *editRows) Next(dest []driver.Value) error {
	if len(r.values) == 0 {
		return io.EOF
	}
	copy(dest, r.values[0])
	r.values = r.values[1:]
	return nil
}
func (c *editConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	switch {
	case strings.Contains(q, "SELECT cm.user_id"):
		values := [][]driver.Value{{int64(1), "DIRECT"}, {int64(2), "DIRECT"}}
		if c.mode == "outsider" {
			values = [][]driver.Value{{int64(3), "DIRECT"}, {int64(4), "DIRECT"}}
		}
		return &editRows{[]string{"user_id", "type"}, values}, nil
	case strings.Contains(q, "SELECT id FROM conversations"):
		return &editRows{[]string{"id"}, [][]driver.Value{{int64(9)}}}, nil
	case strings.Contains(q, "SELECT id,conversation_id"):
		if !strings.Contains(q, "sender_id=? AND deleted_at IS NULL FOR UPDATE") || args[2].Value != int64(1) {
			return nil, errors.New("missing sender authorization")
		}
		values := [][]driver.Value{{int64(7), int64(9), int64(1), "client", "original", time.Now(), nil, nil, false, "", "Sender"}}
		if c.mode == "other-sender" {
			values = nil
		}
		return &editRows{[]string{"id", "conversation_id", "sender_id", "client_message_id", "body", "created_at", "edited_at", "reply_to_message_id", "is_forwarded", "reply_body", "sender_name"}, values}, nil
	case strings.Contains(q, "SELECT body,edited_at"):
		return &editRows{[]string{"body", "edited_at"}, [][]driver.Value{{"edited", time.Now()}}}, nil
	}
	return nil, errors.New("unexpected query: " + q)
}
func (c *editConn) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	if !strings.Contains(q, "created_at>DATE_SUB(NOW(3),INTERVAL 2 MINUTE)") || !strings.Contains(q, "created_at<=NOW(3)") {
		return nil, errors.New("missing atomic database deadline")
	}
	if args[0].Value != "edited" {
		return nil, errors.New("wrong message body")
	}
	if c.mode == "expired" {
		return driver.RowsAffected(0), nil
	}
	return driver.RowsAffected(1), nil
}
func init() { sql.Register("chat-edit-test", editDriver{}) }
func TestEditAuthorizationAndDeadline(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want error
	}{{"allowed", nil}, {"expired", ErrEditExpired}, {"other-sender", ErrForbidden}, {"outsider", ErrForbidden}} {
		t.Run(tc.mode, func(t *testing.T) {
			db, err := sql.Open("chat-edit-test", tc.mode)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			m, ids, err := NewRepository(db).Edit(context.Background(), 9, 7, 1, "edited")
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
			if err == nil && (m.Body != "edited" || m.EditedAt == nil || len(ids) != 2) {
				t.Fatalf("invalid edit result: %#v", m)
			}
		})
	}
}
