package chat

import (
	"context"
	"database/sql"
	"errors"

	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

type UnreadConversation struct {
	ConversationID uint64 `json:"conversation_id"`
	Count          uint64 `json:"count"`
	LastMessageID  uint64 `json:"last_message_id"`
}

func (r *Repository) Unread(ctx context.Context, uid uint64) ([]UnreadConversation, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT own.conversation_id,COUNT(m.id),MAX(m.id) FROM conversation_members own
 JOIN conversations c ON c.id=own.conversation_id AND c.type IN ('DIRECT','GROUP')
 JOIN messages m ON m.conversation_id=own.conversation_id AND m.id>COALESCE(own.last_read_message_id,0) AND m.sender_id<>? AND m.deleted_at IS NULL
 WHERE own.user_id=? AND own.left_at IS NULL GROUP BY own.conversation_id`, uid, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UnreadConversation{}
	for rows.Next() {
		var item UnreadConversation
		if err = rows.Scan(&item.ConversationID, &item.Count, &item.LastMessageID); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
func (r *Repository) MarkRead(ctx context.Context, cid, uid, through uint64) error {
	if through == 0 {
		return ErrInvalid
	}
	if _, err := r.Members(ctx, cid, uid); err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked uint64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM conversations WHERE id=? FOR UPDATE", cid).Scan(&locked); err != nil {
		return err
	}
	if _, err = members(ctx, tx, cid, uid); err != nil {
		return err
	}
	var found uint64
	err = tx.QueryRowContext(ctx, "SELECT id FROM messages WHERE id=? AND conversation_id=? AND deleted_at IS NULL LOCK IN SHARE MODE", through, cid).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE conversation_members SET last_read_message_id=GREATEST(COALESCE(last_read_message_id,0),?) WHERE conversation_id=? AND user_id=? AND left_at IS NULL", through, cid, uid)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (h *Handler) Unread(c *gin.Context) {
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	items, err := h.repo.Unread(ctx, user.ID)
	h.result(c, items, err)
}
func (h *Handler) MarkRead(c *gin.Context) {
	cid, err := parseID(c.Param("id"))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	var req struct {
		Through uint64 `json:"last_message_id"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Through == 0 {
		h.result(c, nil, ErrInvalid)
		return
	}
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	err = h.repo.MarkRead(ctx, cid, user.ID, req.Through)
	if err == nil {
		audience := []uint64{user.ID}
		if receipt, e := h.repo.ReadReceipt(ctx, cid, user.ID); e == nil {
			audience = append(audience, receipt.UserID)
		}
		h.hub.publishEvent(audience, Message{ID: req.Through, ConversationID: cid, SenderID: user.ID}, "conversation.read")
	}
	h.result(c, gin.H{"last_message_id": req.Through}, err)
}
