package announcements

import (
	"context"
	"errors"
	"strconv"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
)

type Handler struct {
	repo    *Repository
	auth    Authorizer
	timeout time.Duration
	appName string
}

func NewHandler(r *Repository, a Authorizer, cfg config.Config) *Handler {
	return &Handler{r, a, cfg.Database.QueryTimeout, cfg.App.Name}
}
func (h *Handler) Page(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	c.HTML(200, "announcements", gin.H{"Title": "Pengumuman", "AppName": h.appName, "User": u, "Active": "announcements"})
}
func (h *Handler) OutletsPage(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	c.HTML(200, "outlets", gin.H{"Title": "Outlet", "AppName": h.appName, "User": u, "Active": "outlets"})
}
func (h *Handler) OutletMembersPage(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		httpx.Error(c, 400, "ID outlet tidak valid")
		return
	}
	u, _ := auth.CurrentUser(c)
	c.HTML(200, "outlet_members", gin.H{"Title": "Anggota outlet", "AppName": h.appName, "User": u, "Active": "outlets", "OutletID": id})
}
func (h *Handler) policy(ctx context.Context, uid uint64) (Policy, error) {
	p := Policy{UserID: uid}
	for _, check := range []struct {
		name  string
		value *bool
	}{{"announcements.manage_all", &p.Global}, {"announcements.create", &p.Create}, {"announcements.publish", &p.Publish}, {"outlets.manage", &p.ManageOutlets}} {
		allowed, err := h.auth.HasPermission(ctx, uid, check.name)
		if err != nil {
			return p, err
		}
		*check.value = allowed
	}
	if p.Global {
		p.Create = true
		p.Publish = true
	}
	return p, nil
}
func (h *Handler) run(c *gin.Context, fn func(context.Context, Policy) (any, error)) {
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	p, err := h.policy(ctx, u.ID)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	data, err := fn(ctx, p)
	h.result(c, data, err)
}
func (h *Handler) result(c *gin.Context, data any, err error) {
	if err == nil {
		httpx.Success(c, 200, "OK", data, nil)
		return
	}
	status := 500
	message := "Gagal memproses data. Silakan coba lagi."
	switch {
	case errors.Is(err, ErrInvalid), errors.Is(err, ErrInactive):
		status = 400
		message = err.Error()
	case errors.Is(err, ErrInUse):
		status = 409
		message = err.Error()
	case errors.Is(err, ErrForbidden):
		status = 403
		message = err.Error()
	case errors.Is(err, ErrNotFound):
		status = 404
		message = err.Error()
	}
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		status = 409
		message = "Nama outlet sudah digunakan"
	}
	httpx.Error(c, status, message)
}
func parseID(c *gin.Context, name string) (uint64, error) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		return 0, ErrInvalid
	}
	return id, nil
}
func (h *Handler) Meta(c *gin.Context) {
	h.run(c, func(ctx context.Context, p Policy) (any, error) {
		outlets, err := h.repo.Outlets(ctx, p)
		return gin.H{"policy": p, "outlets": outlets}, err
	})
}
func (h *Handler) List(c *gin.Context) {
	h.run(c, func(ctx context.Context, p Policy) (any, error) {
		var before uint64
		if value := c.Query("before_id"); value != "" {
			id, err := strconv.ParseUint(value, 10, 64)
			if err != nil || id == 0 {
				return nil, ErrInvalid
			}
			before = id
		}
		return h.repo.List(ctx, p, c.Query("q"), c.DefaultQuery("status", "published"), c.Query("outlet"), before)
	})
}
func (h *Handler) Get(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		h.result(c, nil, err)
		return
	}
	h.run(c, func(ctx context.Context, p Policy) (any, error) { return h.repo.Get(ctx, p, id) })
}
func (h *Handler) Save(c *gin.Context) {
	var id uint64
	var err error
	if c.Param("id") != "" {
		id, err = parseID(c, "id")
		if err != nil {
			h.result(c, nil, err)
			return
		}
	}
	var req SaveRequest
	if c.ShouldBindJSON(&req) != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	h.run(c, func(ctx context.Context, p Policy) (any, error) {
		saved, err := h.repo.Save(ctx, p, id, req)
		return gin.H{"id": saved}, err
	})
}
func (h *Handler) Outlets(c *gin.Context) {
	h.run(c, func(ctx context.Context, p Policy) (any, error) {
		if !p.ManageOutlets {
			return nil, ErrForbidden
		}
		return h.repo.Outlets(ctx, p)
	})
}
func (h *Handler) SaveOutlet(c *gin.Context) {
	var id uint64
	var err error
	if c.Param("id") != "" {
		id, err = parseID(c, "id")
		if err != nil {
			h.result(c, nil, err)
			return
		}
	}
	var req OutletRequest
	if c.ShouldBindJSON(&req) != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	h.run(c, func(ctx context.Context, p Policy) (any, error) {
		saved, err := h.repo.SaveOutlet(ctx, p, id, req)
		return gin.H{"id": saved}, err
	})
}
func (h *Handler) Members(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		h.result(c, nil, err)
		return
	}
	h.run(c, func(ctx context.Context, p Policy) (any, error) { return h.repo.Members(ctx, p, id) })
}
func (h *Handler) Assign(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		h.result(c, nil, err)
		return
	}
	var req struct {
		UserID uint64 `json:"user_id"`
		HRD    bool   `json:"is_hrd"`
	}
	if c.ShouldBindJSON(&req) != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	h.run(c, func(ctx context.Context, p Policy) (any, error) {
		return gin.H{}, h.repo.Assign(ctx, p, id, req.UserID, req.HRD, false)
	})
}
func (h *Handler) Remove(c *gin.Context) {
	id, err := parseID(c, "id")
	user, userErr := parseID(c, "userID")
	if err != nil || userErr != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	h.run(c, func(ctx context.Context, p Policy) (any, error) {
		return gin.H{}, h.repo.Assign(ctx, p, id, user, false, true)
	})
}
func (h *Handler) People(c *gin.Context) {
	h.run(c, func(ctx context.Context, p Policy) (any, error) { return h.repo.People(ctx, p) })
}

func (h *Handler) DeleteOutlet(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		h.result(c, nil, err)
		return
	}
	h.run(c, func(ctx context.Context, p Policy) (any, error) { return gin.H{}, h.repo.DeleteOutlet(ctx, p, id) })
}
