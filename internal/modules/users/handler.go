package users

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
)

type Handler struct {
	service    *Service
	timeout    time.Duration
	appName    string
	authorizer interface {
		HasPermission(context.Context, uint64, string) (bool, error)
	}
}

func NewHandler(s *Service, cfg config.Config, authorizer interface {
	HasPermission(context.Context, uint64, string) (bool, error)
}) *Handler {
	return &Handler{service: s, timeout: cfg.Database.QueryTimeout, appName: cfg.App.Name, authorizer: authorizer}
}
func (h *Handler) Page(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	page, err := h.service.List(ctx, c.Query("q"), 0, nil, 0, 100)
	deps, roles, optErr := h.service.Options(ctx)
	if err == nil {
		err = optErr
	}
	c.HTML(http.StatusOK, "staff", gin.H{"Title": "Staff", "AppName": h.appName, "User": u, "Page": page, "Departments": deps, "Roles": roles, "Error": err, "Query": c.Query("q"), "Active": "staff"})
}
func (h *Handler) List(c *gin.Context) {
	dep, _ := strconv.ParseUint(c.Query("department_id"), 10, 64)
	before, _ := strconv.ParseUint(c.Query("before_id"), 10, 64)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	var active *bool
	if v := c.Query("active"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			httpx.Error(c, 400, "Filter status tidak valid")
			return
		}
		active = &b
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	page, err := h.service.List(ctx, c.Query("q"), dep, active, before, limit)
	if err != nil {
		httpx.Error(c, 500, "Gagal mengambil staff")
		return
	}
	httpx.Success(c, 200, "Success", page, gin.H{"limit": limit})
}
func (h *Handler) Get(c *gin.Context) {
	id, ok := userID(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	u, err := h.service.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		httpx.Error(c, 404, "Staff tidak ditemukan")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal mengambil staff")
		return
	}
	httpx.Success(c, 200, "Success", u, nil)
}
func (h *Handler) Create(c *gin.Context) {
	var req CreateRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Data staff tidak valid")
		return
	}
	actor, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	if req.Role != "staff" {
		allowed, authErr := h.authorizer.HasPermission(ctx, actor.ID, "roles.manage")
		if authErr != nil {
			httpx.Error(c, 500, "Authorization gagal")
			return
		}
		if !allowed {
			httpx.Error(c, 403, "Anda tidak diizinkan menetapkan role tersebut")
			return
		}
	}
	if req.OutletIDs != nil && !h.outletPermission(c, ctx, actor.ID) {
		return
	}
	u, err := h.service.Create(ctx, req, actor.ID)
	h.write(c, u, err, http.StatusCreated)
}
func (h *Handler) Update(c *gin.Context) {
	id, ok := userID(c)
	if !ok {
		return
	}
	var req UpdateRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Data staff tidak valid")
		return
	}
	actor, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	current, getErr := h.service.Get(ctx, id)
	if getErr != nil {
		h.write(c, User{}, getErr, http.StatusOK)
		return
	}
	if req.Role != current.Role {
		if id == actor.ID && current.Role == "super_admin" {
			httpx.Error(c, http.StatusConflict, "Anda tidak dapat menghapus role super_admin dari akun sendiri")
			return
		}
		allowed, authErr := h.authorizer.HasPermission(ctx, actor.ID, "roles.manage")
		if authErr != nil {
			httpx.Error(c, 500, "Authorization gagal")
			return
		}
		if !allowed {
			httpx.Error(c, 403, "Anda tidak diizinkan mengubah role")
			return
		}
	}
	if req.OutletIDs != nil && !h.outletPermission(c, ctx, actor.ID) {
		return
	}
	u, err := h.service.Update(ctx, id, actor.ID, req)
	h.write(c, u, err, http.StatusOK)
}
func (h *Handler) Status(c *gin.Context) {
	id, ok := userID(c)
	if !ok {
		return
	}
	var req StatusRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Status tidak valid")
		return
	}
	actor, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	err := h.service.SetStatus(ctx, id, actor.ID, req.IsActive)
	if errors.Is(err, ErrSelfDeactivate) {
		httpx.Error(c, 409, "Anda tidak dapat menonaktifkan akun sendiri")
		return
	}
	if errors.Is(err, ErrNotFound) {
		httpx.Error(c, 404, "Staff tidak ditemukan")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal mengubah status")
		return
	}
	httpx.Success(c, 200, "Status staff diperbarui", gin.H{}, nil)
}
func (h *Handler) ResetPassword(c *gin.Context) {
	id, ok := userID(c)
	if !ok {
		return
	}
	var req ResetPasswordRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Password minimal 6 karakter dan hanya boleh berisi huruf dan angka")
		return
	}
	actor, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	err := h.service.ResetPassword(ctx, id, actor.ID, req.Password)
	if errors.Is(err, ErrInvalid) {
		httpx.Error(c, 400, "Password minimal 6 karakter dan hanya boleh berisi huruf dan angka")
		return
	}
	if errors.Is(err, ErrNotFound) {
		httpx.Error(c, 404, "Staff tidak ditemukan")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal mereset password")
		return
	}
	httpx.Success(c, 200, "Password berhasil direset", gin.H{}, nil)
}
func (h *Handler) write(c *gin.Context, u User, err error, status int) {
	if errors.Is(err, ErrOutlet) {
		httpx.Error(c, 400, err.Error())
		return
	}

	if errors.Is(err, ErrInvalid) {
		httpx.Error(c, 400, "Data staff tidak valid")
		return
	}
	if errors.Is(err, ErrRoleNotFound) {
		httpx.Error(c, 400, "Role tidak valid")
		return
	}
	if errors.Is(err, ErrNotFound) {
		httpx.Error(c, 404, "Staff tidak ditemukan")
		return
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		httpx.Error(c, 409, "Email atau employee code sudah digunakan")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Operasi staff gagal")
		return
	}
	httpx.Success(c, status, "Berhasil", u, nil)
}
func userID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		httpx.Error(c, 400, "ID tidak valid")
		return 0, false
	}
	return id, true
}

func (h *Handler) outletPermission(c *gin.Context, ctx context.Context, actor uint64) bool {
	allowed, err := h.authorizer.HasPermission(ctx, actor, "outlets.manage")
	if err != nil {
		httpx.Error(c, 500, "Gagal memeriksa izin outlet")
		return false
	}
	if !allowed {
		httpx.Error(c, 403, "Penugasan outlet hanya dapat diubah oleh admin atau HRD pusat")
		return false
	}
	return true
}
