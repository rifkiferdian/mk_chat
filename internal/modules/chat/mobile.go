package chat

import (
	"context"
	"net/http"

	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

// SendHTTP shares storage, authorization and realtime events with Socket.
func (h *Handler) SendHTTP(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 20000)
	cid, err := parseID(c.Param("id"))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	var req sendRequest
	if c.ShouldBindJSON(&req) != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	req.ConversationID = cid
	if !validMessage(req) {
		h.result(c, nil, ErrInvalid)
		return
	}
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	message, ids, err := h.repo.Send(ctx, cid, user.ID, req.ClientID, req.Body, SendOptions{ReplyID: req.ReplyID})
	if err == nil {
		h.hub.publish(ids, message)
	}
	h.result(c, message, err)
}
