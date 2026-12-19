package push

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"company-chat/internal/config"
	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"
)

type Sender interface {
	Send(context.Context, Delivery) error
	Invalid(error) bool
}

type firebaseSender struct{ client *messaging.Client }

func NewFirebase(ctx context.Context, cfg config.Push) (Sender, error) {
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: cfg.ProjectID}, option.WithCredentialsFile(cfg.CredentialsFile))
	if err != nil {
		return nil, fmt.Errorf("initialize Firebase Admin: %w", err)
	}
	client, err := app.Messaging(ctx)
	if err != nil {
		return nil, fmt.Errorf("initialize Firebase Messaging: %w", err)
	}
	return &firebaseSender{client}, nil
}

// Never put staff names, message bodies, or API credentials in the lock-screen payload.
func message(d Delivery) *messaging.Message {
	ttl := 15 * time.Minute
	return &messaging.Message{
		Token:        d.Token,
		Notification: &messaging.Notification{Title: "MK Chat", Body: "Ada pesan baru untuk Anda."},
		Data:         map[string]string{"type": "chat.message", "conversation_id": strconv.FormatUint(d.ConversationID, 10), "message_id": strconv.FormatUint(d.MessageID, 10), "recipient_user_id": strconv.FormatUint(d.UserID, 10)},
		Android:      &messaging.AndroidConfig{Priority: "high", TTL: &ttl, Notification: &messaging.AndroidNotification{ChannelID: "mk_chat_messages", Icon: "ic_stat_chat", Tag: fmt.Sprintf("chat-%d", d.ConversationID)}},
	}
}

func (s *firebaseSender) Send(ctx context.Context, d Delivery) error {
	_, err := s.client.Send(ctx, message(d))
	return err
}
func (s *firebaseSender) Invalid(err error) bool {
	return messaging.IsUnregistered(err) || messaging.IsSenderIDMismatch(err)
}
