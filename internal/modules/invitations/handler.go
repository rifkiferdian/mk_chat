package invitations

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/platform/httpx"
	"company-chat/internal/platform/security"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	db   *sql.DB
	cfg  config.Config
	csrf *security.CSRF
}

func New(db *sql.DB, cfg config.Config, csrf *security.CSRF) *Handler {
	return &Handler{db: db, cfg: cfg, csrf: csrf}
}

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (h *Handler) Create(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		httpx.Error(c, 400, "ID staff tidak valid")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.cfg.Database.QueryTimeout)
	defer cancel()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		httpx.Error(c, 500, "Gagal membuat undangan")
		return
	}
	defer tx.Rollback()
	var active bool
	err = tx.QueryRowContext(ctx, "SELECT is_active FROM users WHERE id=? AND activated_at IS NULL FOR UPDATE", id).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Error(c, 409, "Akun sudah aktif atau staff tidak ditemukan")
		return
	}
	if err != nil || !active {
		httpx.Error(c, 409, "Staff tidak aktif atau tidak tersedia")
		return
	}
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		httpx.Error(c, 500, "Gagal membuat undangan")
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expires := time.Now().Add(24 * time.Hour)
	if _, err = tx.ExecContext(ctx, "DELETE FROM staff_invitations WHERE user_id=?", id); err == nil {
		_, err = tx.ExecContext(ctx, "INSERT INTO staff_invitations(user_id,token_hash,expires_at) VALUES(?,?,?)", id, hash(token), expires)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal membuat undangan")
		return
	}
	link := strings.TrimRight(h.cfg.App.BaseURL, "/") + "/activate?token=" + url.QueryEscape(token)
	httpx.Success(c, 200, "Undangan dibuat", gin.H{"url": link, "expires_at": expires}, nil)
}

func (h *Handler) Page(c *gin.Context) {
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Cache-Control", "no-store")
	token := c.Query("token")
	valid := false
	name := ""
	if len(token) == 43 {
		ctx, cancel := context.WithTimeout(c.Request.Context(), h.cfg.Database.QueryTimeout)
		defer cancel()
		err := h.db.QueryRowContext(ctx, "SELECT u.name FROM staff_invitations i JOIN users u ON u.id=i.user_id WHERE i.token_hash=? AND i.used_at IS NULL AND i.expires_at>NOW(3) AND u.activated_at IS NULL AND u.is_active=1", hash(token)).Scan(&name)
		valid = err == nil
	}
	csrfToken, _ := h.csrf.Issue()
	http.SetCookie(c.Writer, &http.Cookie{Name: security.CSRFCookieName, Value: csrfToken, Path: "/", MaxAge: 3600, HttpOnly: false, Secure: h.cfg.App.Environment == "production" || strings.HasPrefix(h.cfg.App.BaseURL, "https://"), SameSite: http.SameSiteLaxMode})
	c.HTML(200, "activate", gin.H{"Title": "Aktivasi akun", "AppName": h.cfg.App.Name, "Valid": valid, "Name": name, "Token": token, "CSRFToken": csrfToken, "Error": c.Query("error")})
}

func (h *Handler) Activate(c *gin.Context) {
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Cache-Control", "no-store")
	token := c.PostForm("token")
	csrfCookie, _ := c.Cookie(security.CSRFCookieName)
	if len(token) != 43 || !h.csrf.Verify(csrfCookie) || !h.csrf.Equal(csrfCookie, c.PostForm("csrf_token")) {
		c.Redirect(303, "/login")
		return
	}
	password := c.PostForm("password")
	if !security.ValidUserPassword(password) || password != c.PostForm("confirm_password") {
		c.Redirect(303, "/activate?token="+url.QueryEscape(token)+"&error="+url.QueryEscape("Password tidak valid atau tidak sama"))
		return
	}
	encoded, err := security.HashPassword(password)
	if err != nil {
		c.Status(500)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.cfg.Database.QueryTimeout)
	defer cancel()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		c.Status(500)
		return
	}
	defer tx.Rollback()
	var invitationID, userID uint64
	var employeeCode string
	err = tx.QueryRowContext(ctx, "SELECT i.id,i.user_id,u.employee_code FROM staff_invitations i JOIN users u ON u.id=i.user_id WHERE i.token_hash=? AND i.used_at IS NULL AND i.expires_at>NOW(3) FOR UPDATE", hash(token)).Scan(&invitationID, &userID, &employeeCode)
	if err != nil {
		c.Redirect(303, "/activate?token="+url.QueryEscape(token))
		return
	}
	if !strings.EqualFold(strings.TrimSpace(c.PostForm("employee_code")), employeeCode) {
		c.Redirect(303, "/activate?token="+url.QueryEscape(token)+"&error="+url.QueryEscape("Kode pegawai tidak sesuai"))
		return
	}
	result, err := tx.ExecContext(ctx, "UPDATE users SET password_hash=?,activated_at=NOW(3) WHERE id=? AND activated_at IS NULL AND is_active=1", encoded, userID)
	if err != nil {
		c.Status(500)
		return
	}
	rows, _ := result.RowsAffected()
	if rows != 1 {
		c.Redirect(303, "/activate?token="+url.QueryEscape(token))
		return
	}
	_, err = tx.ExecContext(ctx, "UPDATE staff_invitations SET used_at=NOW(3) WHERE id=?", invitationID)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		c.Status(500)
		return
	}
	c.Redirect(303, "/login")
}
