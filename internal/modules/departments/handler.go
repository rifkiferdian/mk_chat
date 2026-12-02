package departments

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
	service *Service
	timeout time.Duration
	appName string
}

func NewHandler(s *Service, cfg config.Config) *Handler {
	return &Handler{service: s, timeout: cfg.Database.QueryTimeout, appName: cfg.App.Name}
}
func (h *Handler) Page(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	items, err := h.service.List(ctx, c.Query("q"), nil)
	c.HTML(http.StatusOK, "departments", gin.H{"Title": "Departemen", "AppName": h.appName, "User": u, "Items": items, "Error": err, "Query": c.Query("q"), "Active": "departments"})
}
func (h *Handler) List(c *gin.Context) {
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
	items, err := h.service.List(ctx, c.Query("q"), active)
	if err != nil {
		httpx.Error(c, 500, "Gagal mengambil departemen")
		return
	}
	httpx.Success(c, 200, "Success", items, gin.H{"count": len(items)})
}
func (h *Handler) Create(c *gin.Context) {
	var req SaveRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Data departemen tidak valid")
		return
	}
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	d, err := h.service.Create(ctx, req, u.ID)
	h.write(c, d, err, http.StatusCreated)
}
func (h *Handler) Update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req SaveRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Data departemen tidak valid")
		return
	}
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	d, err := h.service.Update(ctx, id, u.ID, req)
	h.write(c, d, err, http.StatusOK)
}
func (h *Handler) Delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	err := h.service.Delete(ctx, id, u.ID)
	if errors.Is(err, ErrInUse) {
		httpx.Error(c, 409, "Departemen masih memiliki staff")
		return
	}
	if errors.Is(err, ErrNotFound) {
		httpx.Error(c, 404, "Departemen tidak ditemukan")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal menghapus departemen")
		return
	}
	httpx.Success(c, 200, "Departemen dihapus", gin.H{}, nil)
}
func (h *Handler) write(c *gin.Context, d Department, err error, status int) {
	if errors.Is(err, ErrInvalid) {
		httpx.Error(c, 400, "Data departemen tidak valid")
		return
	}
	if errors.Is(err, ErrNotFound) {
		httpx.Error(c, 404, "Departemen tidak ditemukan")
		return
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		httpx.Error(c, 409, "Kode atau nama departemen sudah digunakan")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Operasi departemen gagal")
		return
	}
	httpx.Success(c, status, "Berhasil", d, nil)
}
func parseID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		httpx.Error(c, 400, "ID tidak valid")
		return 0, false
	}
	return id, true
}
