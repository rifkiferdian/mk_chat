package rbac

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
)

type Handler struct {
	service *Service
	timeout time.Duration
	appName string
}

func NewHandler(s *Service, cfg config.Config) *Handler {
	return &Handler{service: s, timeout: cfg.Database.QueryTimeout, appName: cfg.App.Name}
}
func (h *Handler) Page(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	c.HTML(http.StatusOK, "rbac", gin.H{"Title": "Role & Permission", "AppName": h.appName, "User": u, "Active": "rbac"})
}
func (h *Handler) Roles(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	items, err := h.service.Roles(ctx)
	if err != nil {
		httpx.Error(c, 500, "Gagal mengambil role")
		return
	}
	httpx.Success(c, 200, "Success", items, nil)
}
func (h *Handler) Permissions(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	items, err := h.service.Permissions(ctx)
	if err != nil {
		httpx.Error(c, 500, "Gagal mengambil permission")
		return
	}
	httpx.Success(c, 200, "Success", items, nil)
}
func (h *Handler) CreateRole(c *gin.Context) {
	var req CreateRoleRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Data role tidak valid")
		return
	}
	actor, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	role, err := h.service.CreateRole(ctx, actor.ID, req)
	if errors.Is(err, ErrInvalid) {
		httpx.Error(c, 400, "Nama role tidak valid")
		return
	}
	if duplicate(err) {
		httpx.Error(c, 409, "Nama role sudah digunakan")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal membuat role")
		return
	}
	httpx.Success(c, 201, "Role dibuat", role, nil)
}
func (h *Handler) UpdateRole(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req UpdateRoleRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Data role tidak valid")
		return
	}
	actor, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	err := h.service.UpdateRole(ctx, actor.ID, id, req)
	if errors.Is(err, ErrProtected) {
		httpx.Error(c, http.StatusConflict, "Role super_admin dilindungi dan tidak dapat diubah")
		return
	}
	if errors.Is(err, ErrNotFound) {
		httpx.Error(c, 404, "Role atau permission tidak ditemukan")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal memperbarui role")
		return
	}
	httpx.Success(c, 200, "Role diperbarui", gin.H{}, nil)
}
func (h *Handler) CreatePermission(c *gin.Context) {
	var req SavePermissionRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Data permission tidak valid")
		return
	}
	actor, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	p, err := h.service.CreatePermission(ctx, actor.ID, req)
	if errors.Is(err, ErrInvalid) {
		httpx.Error(c, 400, "Gunakan nama seperti module.action")
		return
	}
	if duplicate(err) {
		httpx.Error(c, 409, "Permission sudah digunakan")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal membuat permission")
		return
	}
	httpx.Success(c, 201, "Permission dibuat", p, nil)
}
func (h *Handler) GetDirect(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	ids, err := h.service.DirectPermissions(ctx, id)
	if err != nil {
		httpx.Error(c, 500, "Gagal mengambil direct permission")
		return
	}
	httpx.Success(c, 200, "Success", gin.H{"permission_ids": ids}, nil)
}
func (h *Handler) SetDirect(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req DirectPermissionsRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Data permission tidak valid")
		return
	}
	actor, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	err := h.service.SetDirectPermissions(ctx, actor.ID, id, req.PermissionIDs)
	if errors.Is(err, ErrInvalid) {
		httpx.Error(c, 409, "Direct permission akun sendiri tidak dapat diubah")
		return
	}
	if errors.Is(err, ErrNotFound) {
		httpx.Error(c, 404, "User atau permission tidak ditemukan")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal memperbarui direct permission")
		return
	}
	httpx.Success(c, 200, "Direct permission diperbarui", gin.H{}, nil)
}
func idParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		httpx.Error(c, 400, "ID tidak valid")
		return 0, false
	}
	return id, true
}
func duplicate(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}
