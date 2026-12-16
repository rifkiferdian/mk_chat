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

type actionDriver struct{}
type actionConn struct {
	mode      string
	reply     driver.Value
	forwarded bool
	body      string
}

func (actionDriver) Open(mode string) (driver.Conn, error) { return &actionConn{mode: mode}, nil }
func (*actionConn) Prepare(string) (driver.Stmt, error)    { return nil, driver.ErrSkip }
func (*actionConn) Close() error                           { return nil }
func (*actionConn) Begin() (driver.Tx, error)              { return editTx{}, nil }
func init()                                                { sql.Register("chat-actions-test", actionDriver{}) }
func (c *actionConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	switch {
	case strings.Contains(q, "SELECT peer.user_id,COALESCE(peer.last_read_message_id,0)"):
		if !strings.Contains(q, "own.user_id=? AND own.left_at IS NULL") || !strings.Contains(q, "peer.user_id<>? AND peer.left_at IS NULL") || !strings.Contains(q, "c.type='DIRECT'") || args[0].Value != int64(1) || args[1].Value != int64(1) || args[2].Value != int64(9) {
			return nil, errors.New("read receipt must be scoped to a direct chat participant")
		}
		values := [][]driver.Value{{int64(2), int64(7)}}
		if c.mode == "outsider" || c.mode == "group" {
			values = nil
		}
		return &editRows{[]string{"user_id", "last_read_message_id"}, values}, nil
	case strings.Contains(q, "SELECT own.conversation_id,COUNT(m.id),MAX(m.id)"):
		if !strings.Contains(q, "m.id>COALESCE(own.last_read_message_id,0)") || !strings.Contains(q, "m.sender_id<>?") || !strings.Contains(q, "WHERE own.user_id=? AND own.left_at IS NULL") || args[0].Value != int64(1) || args[1].Value != int64(1) {
			return nil, errors.New("unread counts must use requesting member read marker and exclude own messages")
		}
		return &editRows{[]string{"conversation_id", "count", "last_message_id"}, [][]driver.Value{{int64(9), int64(3), int64(7)}}}, nil

	case strings.Contains(q, "SELECT COALESCE(MAX(m.id),0)"), strings.Contains(q, "SELECT m.id,m.conversation_id,m.sender_id"):
		if !strings.Contains(q, "own.user_id=? AND own.left_at IS NULL") || !strings.Contains(q, "m.sender_id<>?") || !strings.Contains(q, "m.deleted_at IS NULL") || args[0].Value != int64(1) || args[1].Value != int64(1) {
			return nil, errors.New("notification query must be scoped to participant and incoming messages")
		}
		if len(args) == 2 {
			return &editRows{[]string{"cursor"}, [][]driver.Value{{int64(6)}}}, nil
		}
		if args[2].Value != int64(6) || !strings.Contains(q, "AND m.id>? ORDER BY m.id LIMIT 100") {
			return nil, errors.New("notification cursor not applied")
		}
		return &editRows{[]string{"id", "conversation_id", "sender_id"}, [][]driver.Value{{int64(7), int64(9), int64(2)}}}, nil
	case strings.Contains(q, "SELECT cm.user_id"):
		values := [][]driver.Value{{int64(1), "DIRECT"}, {int64(2), "DIRECT"}}
		if c.mode == "outsider" {
			values = [][]driver.Value{{int64(3), "DIRECT"}, {int64(4), "DIRECT"}}
		}
		return &editRows{[]string{"user_id", "type"}, values}, nil
	case strings.Contains(q, "SELECT id FROM conversations"):
		return &editRows{[]string{"id"}, [][]driver.Value{{int64(9)}}}, nil
	case strings.HasPrefix(q, "SELECT id FROM messages"):
		if !strings.Contains(q, "conversation_id=? AND deleted_at IS NULL LOCK IN SHARE MODE") || args[1].Value != int64(9) {
			return nil, errors.New("message must belong to selected conversation")
		}
		values := [][]driver.Value{{int64(7)}}
		if c.mode == "foreign-message" {
			values = nil
		}
		return &editRows{[]string{"id"}, values}, nil
	case strings.Contains(q, "SELECT id,conversation_id"):
		if strings.Contains(q, "WHERE id=?") && !strings.Contains(q, "AND conversation_id=? AND deleted_at IS NULL") {
			return nil, errors.New("unscoped forwarding source")
		}
		values := [][]driver.Value{{int64(7), int64(9), int64(1), "68ed7536-755c-491e-95cf-e1a42adebb72", c.body, time.Now(), nil, c.reply, c.forwarded, "quoted", "Sender"}}
		return &editRows{[]string{"id", "conversation_id", "sender_id", "client_message_id", "body", "created_at", "edited_at", "reply_to_message_id", "is_forwarded", "reply_body", "sender_name"}, values}, nil
	case strings.Contains(q, "SELECT m.id,m.body"):
		if args[0].Value != int64(1) || args[1].Value != int64(9) || args[2].Value != int64(1) {
			return nil, errors.New("stars must be scoped to requesting user")
		}
		return &editRows{[]string{"id", "body", "sender_id", "created_at", "starred", "pinned", "sender_name"}, [][]driver.Value{{int64(7), "saved", int64(2), time.Now(), true, false, "Sender"}}}, nil
	}
	return nil, errors.New("unexpected query: " + q)
}
func (c *actionConn) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	switch {
	case strings.HasPrefix(q, "UPDATE conversation_members"):
		if !strings.Contains(q, "last_read_message_id=GREATEST(COALESCE(last_read_message_id,0),?)") || !strings.Contains(q, "AND user_id=? AND left_at IS NULL") || args[0].Value != int64(7) || args[1].Value != int64(9) || args[2].Value != int64(1) {
			return nil, errors.New("read marker must be monotonic and belong to acting member")
		}

	case strings.HasPrefix(q, "INSERT INTO messages("):
		if len(args) != 6 || args[0].Value != int64(9) || args[1].Value != int64(1) {
			return nil, errors.New("incorrect send metadata")
		}
		c.body = args[3].Value.(string)
		c.reply = args[4].Value
		c.forwarded = args[5].Value.(bool)
	case strings.Contains(q, "message_bookmarks"):
		if args[0].Value != int64(1) || args[1].Value != int64(7) {
			return nil, errors.New("stars must belong to acting user")
		}
	case strings.Contains(q, "message_pins"):
		if args[0].Value != int64(9) || args[1].Value != int64(7) {
			return nil, errors.New("pin must belong to conversation")
		}
	case strings.HasPrefix(q, "UPDATE conversations"):
	default:
		return nil, errors.New("unexpected write: " + q)
	}
	return driver.RowsAffected(1), nil
}
func actionRepository(t *testing.T, mode string) *Repository {
	t.Helper()
	db, err := sql.Open("chat-actions-test", mode)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewRepository(db)
}
func TestFlagsScopeAndRemoval(t *testing.T) {
	for _, kind := range []string{"star", "pin"} {
		for _, enabled := range []bool{true, false} {
			r := actionRepository(t, "allowed")
			ids, err := r.SetFlag(context.Background(), 9, 7, 1, kind, enabled)
			if err != nil || len(ids) != 2 {
				t.Fatalf("%s enabled=%v: %v", kind, enabled, err)
			}
		}
	}
	for _, mode := range []string{"outsider", "foreign-message"} {
		_, err := actionRepository(t, mode).SetFlag(context.Background(), 9, 7, 1, "pin", true)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("%s: got %v", mode, err)
		}
	}
}
func TestSavedMessagesArePrivateAndAuthorized(t *testing.T) {
	saved, err := actionRepository(t, "allowed").Saved(context.Background(), 9, 1)
	if err != nil || len(saved) != 1 || !saved[0].Starred || saved[0].Pinned {
		t.Fatalf("unexpected saved messages: %v %v", saved, err)
	}
	_, err = actionRepository(t, "outsider").Saved(context.Background(), 9, 1)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("got %v", err)
	}
}
func TestReplyStaysInConversationAndPersistsMetadata(t *testing.T) {
	id := uint64(7)
	m, _, err := actionRepository(t, "allowed").Send(context.Background(), 9, 1, "68ed7536-755c-491e-95cf-e1a42adebb72", "reply", SendOptions{ReplyID: &id})
	if err != nil || m.ReplyID == nil || *m.ReplyID != id || m.ReplyBody != "quoted" {
		t.Fatalf("reply metadata missing: %#v %v", m, err)
	}
	_, _, err = actionRepository(t, "foreign-message").Send(context.Background(), 9, 1, "68ed7536-755c-491e-95cf-e1a42adebb72", "reply", SendOptions{ReplyID: &id})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-conversation reply accepted: %v", err)
	}
}
func TestForwardMarkerPersistsAndSourceRequiresMembership(t *testing.T) {
	m, _, err := actionRepository(t, "allowed").Send(context.Background(), 9, 1, "68ed7536-755c-491e-95cf-e1a42adebb72", "forwarded", SendOptions{Forwarded: true})
	if err != nil || !m.Forwarded || m.ReplyID != nil {
		t.Fatalf("forward metadata missing: %#v %v", m, err)
	}
	_, err = actionRepository(t, "outsider").Source(context.Background(), 9, 7, 1)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("unauthorized source accepted: %v", err)
	}
}
