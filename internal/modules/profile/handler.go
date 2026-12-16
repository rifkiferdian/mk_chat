package profile

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	platformstorage "company-chat/internal/platform/storage"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service   *Service
	storage   platformstorage.Storage
	timeout   time.Duration
	appName   string
	maxAvatar int64
}

func NewHandler(s *Service, storage platformstorage.Storage, cfg config.Config) *Handler {
	return &Handler{service: s, storage: storage, timeout: cfg.Database.QueryTimeout, appName: cfg.App.Name, maxAvatar: 5 * 1024 * 1024}
}
func (h *Handler) Page(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	c.HTML(http.StatusOK, "profile", gin.H{"Title": "Profil", "AppName": h.appName, "User": u, "Active": "profile"})
}
func (h *Handler) Get(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	p, err := h.service.Get(ctx, u.ID)
	if err != nil {
		httpx.Error(c, 500, "Gagal mengambil profil")
		return
	}
	httpx.Success(c, 200, "Success", p, nil)
}
func (h *Handler) Update(c *gin.Context) {
	var req UpdateRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Data profil tidak valid")
		return
	}
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	p, err := h.service.Update(ctx, u.ID, req)
	if errors.Is(err, ErrInvalid) {
		httpx.Error(c, 400, "Data profil tidak valid")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal memperbarui profil")
		return
	}
	httpx.Success(c, 200, "Profil diperbarui", p, nil)
}
func (h *Handler) Password(c *gin.Context) {
	var req PasswordRequest
	if c.ShouldBindJSON(&req) != nil {
		httpx.Error(c, 400, "Password baru minimal 6 karakter dan hanya boleh berisi huruf dan angka")
		return
	}
	u, _ := auth.CurrentUser(c)
	session, _ := auth.CurrentSession(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	err := h.service.ChangePassword(ctx, u.ID, session.ID, req.CurrentPassword, req.NewPassword)
	if errors.Is(err, ErrWrongPassword) {
		httpx.Error(c, 400, "Password saat ini tidak sesuai")
		return
	}
	if errors.Is(err, ErrInvalid) {
		httpx.Error(c, 400, "Password baru minimal 6 karakter dan hanya boleh berisi huruf dan angka")
		return
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal mengubah password")
		return
	}
	httpx.Success(c, 200, "Password berhasil diubah", gin.H{}, nil)
}
func (h *Handler) Sessions(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	current, _ := auth.CurrentSession(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	items, err := h.service.Sessions(ctx, u.ID, current.ID)
	if err != nil {
		httpx.Error(c, 500, "Gagal mengambil session")
		return
	}
	httpx.Success(c, 200, "Success", items, nil)
}
func (h *Handler) Revoke(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		httpx.Error(c, 400, "ID session tidak valid")
		return
	}
	u, _ := auth.CurrentUser(c)
	current, _ := auth.CurrentSession(c)
	if id == current.ID {
		httpx.Error(c, 409, "Gunakan tombol logout untuk session saat ini")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	if err = h.service.RevokeSession(ctx, u.ID, id); errors.Is(err, ErrNotFound) {
		httpx.Error(c, 404, "Session tidak ditemukan")
		return
	} else if err != nil {
		httpx.Error(c, 500, "Gagal merevoke session")
		return
	}
	httpx.Success(c, 200, "Session direvoke", gin.H{}, nil)
}
func (h *Handler) UploadAvatar(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxAvatar+1024*1024)
	file, header, err := c.Request.FormFile("avatar")
	if err != nil {
		httpx.Error(c, 400, "File avatar wajib diisi")
		return
	}
	defer file.Close()
	if header.Size > h.maxAvatar {
		httpx.Error(c, 413, "Avatar maksimal 5 MB")
		return
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	mime := http.DetectContentType(head[:n])
	ext := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}[mime]
	if ext == "" {
		httpx.Error(c, 415, "Format avatar harus JPG, PNG, atau WEBP")
		return
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		httpx.Error(c, 500, "Gagal membaca avatar")
		return
	}
	random := make([]byte, 16)
	if _, err = rand.Read(random); err != nil {
		httpx.Error(c, 500, "Gagal membuat nama file")
		return
	}
	key := filepath.ToSlash(filepath.Join("avatars", hex.EncodeToString(random)+ext))
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	saved, err := h.storage.Save(ctx, key, file)
	if err != nil {
		httpx.Error(c, 500, "Gagal menyimpan avatar")
		return
	}
	u, _ := auth.CurrentUser(c)
	old, err := h.service.SetAvatar(ctx, u.ID, saved)
	if err != nil {
		_ = h.storage.Delete(ctx, saved)
		httpx.Error(c, 500, "Gagal memperbarui avatar")
		return
	}
	_ = h.storage.Delete(ctx, old)
	httpx.Success(c, 200, "Avatar diperbarui", gin.H{"avatar_url": "/api/v1/profile/avatar"}, nil)
}
func (h *Handler) Avatar(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	p, err := h.service.Get(ctx, u.ID)
	if err != nil || p.AvatarPath == nil || *p.AvatarPath == "" {
		c.Status(http.StatusNotFound)
		return
	}
	f, err := h.storage.Open(ctx, *p.AvatarPath)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer f.Close()
	ext := strings.ToLower(filepath.Ext(*p.AvatarPath))
	mime := map[string]string{".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}[ext]
	c.Header("Content-Type", mime)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, max-age=300")
	_, _ = io.Copy(c.Writer, f)
}
