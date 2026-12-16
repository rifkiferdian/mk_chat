package chat

import (
	"company-chat/internal/modules/auth"
	"context"
	"github.com/gin-gonic/gin"
)

type Notification struct {
	ID             uint64 `json:"id"`
	ConversationID uint64 `json:"conversation_id"`
	SenderID       uint64 `json:"sender_id"`
}
type NotificationBatch struct {
	Messages []Notification `json:"messages"`
	Cursor   uint64         `json:"cursor"`
	More     bool           `json:"more"`
}

// Notifications recovers events missed while navigating or reconnecting. The first
// request establishes a baseline rather than notifying about historical messages.
func (r *Repository) Notifications(ctx context.Context, uid uint64, after *uint64) (NotificationBatch, error) {
	batch := NotificationBatch{Messages: []Notification{}}
	const scope = ` FROM messages m JOIN conversation_members own ON own.conversation_id=m.conversation_id AND own.user_id=? AND own.left_at IS NULL JOIN conversations c ON c.id=m.conversation_id AND c.type IN ('DIRECT','GROUP') WHERE m.sender_id<>? AND m.deleted_at IS NULL AND m.created_at>=own.joined_at`
	if after == nil {
		err := r.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(m.id),0)"+scope, uid, uid).Scan(&batch.Cursor)
		return batch, err
	}
	batch.Cursor = *after
	rows, err := r.db.QueryContext(ctx, "SELECT m.id,m.conversation_id,m.sender_id"+scope+" AND m.id>? ORDER BY m.id LIMIT 100", uid, uid, *after)
	if err != nil {
		return batch, err
	}
	defer rows.Close()
	for rows.Next() {
		var event Notification
		if err = rows.Scan(&event.ID, &event.ConversationID, &event.SenderID); err != nil {
			return batch, err
		}
		batch.Messages = append(batch.Messages, event)
		batch.Cursor = event.ID
	}
	batch.More = len(batch.Messages) == 100
	return batch, rows.Err()
}
func (h *Handler) Notifications(c *gin.Context) {
	var after *uint64
	if value, exists := c.GetQuery("after_id"); exists {
		// Zero is a valid cursor for an account that had no incoming messages.
		id, err := parseID(value)
		if value == "0" {
			err = nil
		}
		if err != nil {
			h.result(c, nil, ErrInvalid)
			return
		}
		after = &id
	}
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	batch, err := h.repo.Notifications(ctx, user.ID, after)
	h.result(c, batch, err)
}
