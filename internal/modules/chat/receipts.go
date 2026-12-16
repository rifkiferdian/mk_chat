package chat

import (
	"context"
	"database/sql"
	"errors"

	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

type ReadReceipt struct {
	ConversationID    uint64 `json:"conversation_id"`
	UserID            uint64 `json:"user_id"`
	LastReadMessageID uint64 `json:"last_read_message_id"`
}

// Only a participant in a direct chat may inspect the other participant's read marker.
func (r *Repository) ReadReceipt(ctx context.Context, cid, uid uint64) (ReadReceipt, error) {
	state := ReadReceipt{ConversationID: cid}
	err := r.db.QueryRowContext(ctx, `SELECT peer.user_id,COALESCE(peer.last_read_message_id,0)
 FROM conversations c JOIN conversation_members own ON own.conversation_id=c.id AND own.user_id=? AND own.left_at IS NULL
 JOIN conversation_members peer ON peer.conversation_id=c.id AND peer.user_id<>? AND peer.left_at IS NULL
 WHERE c.id=? AND c.type='DIRECT'`, uid, uid, cid).Scan(&state.UserID, &state.LastReadMessageID)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrForbidden
	}
	return state, err
}
func (h *Handler) ReadReceipt(c *gin.Context) {
	cid, err := parseID(c.Param("id"))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	state, err := h.repo.ReadReceipt(ctx, cid, user.ID)
	h.result(c, state, err)
}
