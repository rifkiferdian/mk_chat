package announcements

import (
	"context"
	"strconv"

	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

// MobileList uses audience membership, independently of administrative roles.
func (h *Handler) MobileList(c *gin.Context) {
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	var before uint64
	if value := c.Query("before_id"); value != "" {
		id, err := strconv.ParseUint(value, 10, 64)
		if err != nil || id == 0 {
			h.result(c, nil, ErrInvalid)
			return
		}
		before = id
	}
	page, err := h.repo.List(ctx, Policy{UserID: user.ID}, c.Query("q"), "published", c.Query("outlet"), before)
	h.result(c, page, err)
}

func (h *Handler) MobileGet(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		h.result(c, nil, err)
		return
	}
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	item, err := h.repo.Get(ctx, Policy{UserID: user.ID}, id)
	h.result(c, item, err)
}

func (h *Handler) MobileMeta(c *gin.Context) {
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	outlets, err := h.repo.Outlets(ctx, Policy{UserID: user.ID})
	active := []Outlet{}
	for _, outlet := range outlets {
		if outlet.Active {
			active = append(active, outlet)
		}
	}
	h.result(c, gin.H{"outlets": active}, err)
}
