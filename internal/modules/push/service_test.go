package push

import (
	"context"
	"database/sql"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"company-chat/internal/config"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
)

type fakeSender struct {
	calls   int
	err     error
	invalid bool
}

func (f *fakeSender) Send(ctx context.Context, d Delivery) error {
	f.calls++
	if _, ok := ctx.Deadline(); !ok {
		panic("FCM send requires a deadline")
	}
	return f.err
}
func (f *fakeSender) Invalid(err error) bool { return f.invalid }

func TestDeliveryChecksAuthorizationAndRetriesWithoutExposingContent(t *testing.T) {
	for _, tc := range []struct {
		name       string
		authorized bool
		sendError  error
		invalid    bool
		attempts   int
		finish     string
	}{
		{"revoked session, muted, read or removed membership", false, nil, false, 1, "UPDATE push_deliveries SET completed_at"},
		{"success", true, nil, false, 1, "UPDATE push_deliveries SET completed_at"},
		{"transient failure schedules bounded retry", true, errors.New("unavailable"), false, 1, "UPDATE push_deliveries SET lease_until=NULL"},
		{"permanent invalid token is removed", true, errors.New("unregistered"), true, 1, "DELETE FROM push_devices"},
		{"retry limit stops failed delivery", true, errors.New("unavailable"), false, 5, "UPDATE push_deliveries SET completed_at"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT id FROM push_deliveries").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
			mock.ExpectExec("UPDATE push_deliveries SET lease_until=DATE_ADD").WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
			query := mock.ExpectQuery("SELECT q.id,d.id,m.id,m.conversation_id,d.user_id,d.token,q.attempts")
			if tc.authorized {
				query.WillReturnRows(sqlmock.NewRows([]string{"id", "device", "message", "conversation", "user", "token", "attempts"}).AddRow(1, 2, 3, 4, 5, "device-token", tc.attempts))
			} else {
				query.WillReturnError(sql.ErrNoRows)
			}
			mock.ExpectExec(tc.finish).WillReturnResult(sqlmock.NewResult(0, 1))
			sender := &fakeSender{err: tc.sendError, invalid: tc.invalid}
			ok, err := New(db, sender).deliverNext(context.Background())
			if err != nil || !ok {
				t.Fatalf("delivery: %v %v", ok, err)
			}
			want := 0
			if tc.authorized {
				want = 1
			}
			if sender.calls != want {
				t.Fatalf("FCM calls=%d, want=%d", sender.calls, want)
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNotificationPayloadHasOnlyGenericTextAndNumericRouting(t *testing.T) {
	m := message(Delivery{Token: "token", MessageID: 7, ConversationID: 8, UserID: 9})
	if m.Notification.Body != "Ada pesan baru untuk Anda." || len(m.Data) != 4 || m.Data["recipient_user_id"] != "9" || m.Data["message_id"] != "7" || m.Data["conversation_id"] != "8" {
		t.Fatal("unexpected private payload")
	}
	if m.Android.Notification.ChannelID != "mk_chat_messages" || m.Android.TTL.Seconds() != 900 {
		t.Fatal("unexpected Android configuration")
	}
}

func TestRegistrationRejectsMalformedAndOversizedInputBeforeDB(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, body := range []string{`{"platform":"ios"}`, `{"device_id":"../bad","token":"some-token","platform":"android"}`, strings.Repeat("a", 3000)} {
		r := gin.New()
		r.PUT("/devices", New(nil, nil).Register)
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/devices", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != 400 {
			t.Fatalf("status=%d", w.Code)
		}
	}
}

func TestFirebaseInitializationRejectsMissingKey(t *testing.T) {
	_, err := NewFirebase(context.Background(), config.Push{ProjectID: "chat-mannakampus", CredentialsFile: t.TempDir() + "/missing.json"})
	if err == nil {
		t.Fatal("missing credentials must fail initialization")
	}
}

// This optional check parses a real service-account file without sending any
// notification. CI and normal unit tests do not need private credentials.
func TestFirebaseInitializationWithConfiguredKey(t *testing.T) {
	path := os.Getenv("FIREBASE_TEST_CREDENTIALS")
	if path == "" {
		t.Skip("no external Firebase credential supplied")
	}
	_, err := NewFirebase(context.Background(), config.Push{ProjectID: "chat-mannakampus", CredentialsFile: path})
	if err != nil {
		t.Fatal("Firebase credential initialization failed")
	}
}
