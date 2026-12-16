package chat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

func TestReadReceiptIsLimitedToDirectParticipants(t *testing.T) {
	state, err := actionRepository(t, "allowed").ReadReceipt(context.Background(), 9, 1)
	if err != nil || state.UserID != 2 || state.LastReadMessageID != 7 || state.ConversationID != 9 {
		t.Fatalf("invalid receipt: %#v %v", state, err)
	}
	for _, mode := range []string{"outsider", "group"} {
		if _, err = actionRepository(t, mode).ReadReceipt(context.Background(), 9, 1); !errors.Is(err, ErrForbidden) {
			t.Fatalf("%s receipt exposed: %v", mode, err)
		}
	}
}
func TestMarkReadNotifiesReaderAndDirectSenderOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	hub := NewHub()
	reader := &client{queue: make(chan []byte, 4)}
	sender := &client{queue: make(chan []byte, 4)}
	outsider := &client{queue: make(chan []byte, 4)}
	hub.add(1, reader)
	hub.add(2, sender)
	hub.add(3, outsider)
	handler := &Handler{repo: actionRepository(t, "allowed"), hub: hub, timeout: time.Second}
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	ctx.Params = gin.Params{{Key: "id", Value: "9"}}
	ctx.Request = httptest.NewRequest("POST", "/api/v1/chat/conversations/9/read", strings.NewReader(`{"last_message_id":7}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	auth.SetCurrentUser(ctx, auth.User{ID: 1})
	handler.MarkRead(ctx)
	if response.Code != 200 {
		t.Fatalf("mark read failed: %s", response.Body.String())
	}
	for _, subscriber := range []*client{reader, sender} {
		if len(subscriber.queue) != 1 {
			t.Fatal("read receipt event missing")
		}
		var event struct {
			Type    string  `json:"type"`
			Message Message `json:"message"`
		}
		if err := json.Unmarshal(<-subscriber.queue, &event); err != nil || event.Type != "conversation.read" || event.Message.SenderID != 1 || event.Message.ID != 7 {
			t.Fatalf("invalid read receipt: %#v %v", event, err)
		}
	}
	if len(outsider.queue) != 0 {
		t.Fatal("read status leaked to another user")
	}
}
