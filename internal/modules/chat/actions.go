package chat

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

func sameReply(a, b *uint64) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

type SavedMessage struct {
	ID         uint64    `json:"id"`
	Body       string    `json:"body"`
	SenderID   uint64    `json:"sender_id"`
	CreatedAt  time.Time `json:"created_at"`
	Starred    bool      `json:"starred"`
	Pinned     bool      `json:"pinned"`
	SenderName string    `json:"sender_name"`
}

func (r *Repository) Saved(ctx context.Context, cid, uid uint64) ([]SavedMessage, error) {
	if _, err := r.Members(ctx, cid, uid); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT m.id,m.body,m.sender_id,m.created_at,
 EXISTS(SELECT 1 FROM message_bookmarks b WHERE b.message_id=m.id AND b.user_id=?),
 EXISTS(SELECT 1 FROM message_pins p WHERE p.message_id=m.id AND p.conversation_id=m.conversation_id),COALESCE((SELECT u.name FROM users u WHERE u.id=m.sender_id),'Pengguna')
 FROM messages m WHERE m.conversation_id=? AND m.deleted_at IS NULL AND
 (EXISTS(SELECT 1 FROM message_bookmarks b WHERE b.message_id=m.id AND b.user_id=?) OR
 EXISTS(SELECT 1 FROM message_pins p WHERE p.message_id=m.id AND p.conversation_id=m.conversation_id)) ORDER BY m.id DESC`, uid, cid, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SavedMessage{}
	for rows.Next() {
		var m SavedMessage
		if err = rows.Scan(&m.ID, &m.Body, &m.SenderID, &m.CreatedAt, &m.Starred, &m.Pinned, &m.SenderName); err != nil {
			return nil, err
		}
		if m.Body, err = r.cipher.Decrypt(cid, m.Body); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *Repository) SetFlag(ctx context.Context, cid, mid, uid uint64, kind string, enabled bool) ([]uint64, error) {
	if kind != "star" && kind != "pin" {
		return nil, ErrInvalid
	}
	ids, err := r.Members(ctx, cid, uid)
	if err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var locked uint64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM conversations WHERE id=? FOR UPDATE", cid).Scan(&locked); err != nil {
		return nil, err
	}
	ids, err = members(ctx, tx, cid, uid)
	if err != nil {
		return nil, err
	}
	var found uint64
	err = tx.QueryRowContext(ctx, "SELECT id FROM messages WHERE id=? AND conversation_id=? AND deleted_at IS NULL LOCK IN SHARE MODE", mid, cid).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	if kind == "star" {
		if enabled {
			_, err = tx.ExecContext(ctx, "INSERT INTO message_bookmarks(user_id,message_id) VALUES(?,?) ON DUPLICATE KEY UPDATE message_id=VALUES(message_id)", uid, mid)
		} else {
			_, err = tx.ExecContext(ctx, "DELETE FROM message_bookmarks WHERE user_id=? AND message_id=?", uid, mid)
		}
	} else {
		if enabled {
			_, err = tx.ExecContext(ctx, "INSERT INTO message_pins(conversation_id,message_id,pinned_by) VALUES(?,?,?) ON DUPLICATE KEY UPDATE message_id=VALUES(message_id)", cid, mid, uid)
		} else {
			_, err = tx.ExecContext(ctx, "DELETE FROM message_pins WHERE conversation_id=? AND message_id=?", cid, mid)
		}
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *Repository) Source(ctx context.Context, cid, mid, uid uint64) (Message, error) {
	if _, err := r.Members(ctx, cid, uid); err != nil {
		return Message{}, err
	}
	var m Message
	err := r.db.QueryRowContext(ctx, "SELECT "+messageColumns+" FROM messages WHERE id=? AND conversation_id=? AND deleted_at IS NULL", mid, cid).Scan(&m.ID, &m.ConversationID, &m.SenderID, &m.ClientID, &m.Body, &m.CreatedAt, &m.EditedAt, &m.ReplyID, &m.Forwarded, &m.ReplyBody, &m.SenderName)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrForbidden
	}
	if err == nil {
		err = r.decryptMessage(&m)
	}
	return m, err
}

func actionIDs(c *gin.Context) (uint64, uint64, error) {
	cid, err := parseID(c.Param("id"))
	if err != nil {
		return 0, 0, err
	}
	mid, err := parseID(c.Param("messageID"))
	return cid, mid, err
}
func (h *Handler) Saved(c *gin.Context) {
	cid, err := parseID(c.Param("id"))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	saved, err := h.repo.Saved(ctx, cid, user.ID)
	h.result(c, saved, err)
}
func (h *Handler) Flag(c *gin.Context) {
	cid, mid, err := actionIDs(c)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Enabled == nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	kind := c.Param("kind")
	ids, err := h.repo.SetFlag(ctx, cid, mid, user.ID, kind, *req.Enabled)
	if err == nil {
		if kind == "star" {
			ids = []uint64{user.ID}
		}
		h.hub.publishEvent(ids, Message{ID: mid, ConversationID: cid}, "message.flags")
	}
	h.result(c, gin.H{"enabled": *req.Enabled}, err)
}
func (h *Handler) Forward(c *gin.Context) {
	cid, mid, err := actionIDs(c)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	var req struct {
		UserID         uint64 `json:"user_id"`
		ConversationID uint64 `json:"conversation_id"`
		ClientID       string `json:"client_message_id"`
	}
	if c.ShouldBindJSON(&req) != nil || (req.UserID == 0 && req.ConversationID == 0) || (req.UserID != 0 && req.ConversationID != 0) || !validUUID(req.ClientID) {
		h.result(c, nil, ErrInvalid)
		return
	}
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	source, err := h.repo.Source(ctx, cid, mid, user.ID)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	target := req.ConversationID
	if target > 0 {
		_, err = h.repo.Members(ctx, target, user.ID)
	} else {
		target, err = h.repo.Direct(ctx, user.ID, req.UserID)
	}
	if err != nil {
		h.result(c, nil, err)
		return
	}
	message, ids, err := h.repo.Send(ctx, target, user.ID, req.ClientID, source.Body, SendOptions{Forwarded: true})
	if err == nil {
		h.hub.publish(ids, message)
	}
	h.result(c, message, err)
}
