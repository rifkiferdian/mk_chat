package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/platform/security"
	"github.com/gin-gonic/gin"
)

const SessionCookieName = "company_chat_session"

type Handler struct {
	service         *Service
	cfg             config.Config
	csrf            *security.CSRF
	identityLimiter *security.LoginLimiter
	ipLimiter       *security.LoginLimiter
}

func NewHandler(service *Service, cfg config.Config, csrf *security.CSRF, identityLimiter, ipLimiter *security.LoginLimiter) *Handler {
	return &Handler{service: service, cfg: cfg, csrf: csrf, identityLimiter: identityLimiter, ipLimiter: ipLimiter}
}

func (h *Handler) LoginPage(c *gin.Context) {
	token, err := h.csrf.Issue()
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	h.setCSRFCookie(c, token)
	c.HTML(http.StatusOK, "login", gin.H{"Title": "Masuk", "AppName": h.cfg.App.Name, "Error": c.Query("error"), "CSRFToken": token})
}

func (h *Handler) WebLogin(c *gin.Context) {
	if !h.validCSRF(c) {
		h.webError(c, http.StatusForbidden, "Permintaan tidak valid. Muat ulang halaman.")
		return
	}
	var req LoginRequest
	if err := c.ShouldBind(&req); err != nil {
		h.webError(c, http.StatusBadRequest, "Email/kode pegawai dan kata sandi wajib diisi.")
		return
	}
	identityKey := strings.ToLower(strings.TrimSpace(req.Identity))
	ipKey := c.ClientIP()
	if !h.identityLimiter.Allow(identityKey) || !h.ipLimiter.Allow(ipKey) {
		c.Header("Retry-After", h.identityLimiter.RetryAfter(identityKey))
		h.webError(c, http.StatusTooManyRequests, "Terlalu banyak percobaan. Silakan tunggu sebelum mencoba lagi.")
		return
	}
	ctx, cancel := contextWithTimeout(c, h.cfg.Database.QueryTimeout)
	defer cancel()
	result, err := h.service.Login(ctx, req, requestMeta(c))
	if err != nil {
		if !errors.Is(err, ErrInvalidCredentials) && !errors.Is(err, ErrInactiveAccount) {
			h.webError(c, http.StatusInternalServerError, "Terjadi gangguan. Silakan coba kembali.")
			return
		}
		h.service.RecordLoginFailure(ctx, identityKey, ipKey)
		h.webError(c, http.StatusUnauthorized, "Email, kode pegawai, atau kata sandi tidak sesuai.")
		return
	}
	h.identityLimiter.Reset(identityKey)
	h.ipLimiter.Reset(ipKey)
	h.setSessionCookie(c, result.AccessToken)
	c.Redirect(http.StatusSeeOther, "/")
}

func (h *Handler) APILogin(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonError(c, http.StatusBadRequest, "Request tidak valid")
		return
	}
	identityKey := strings.ToLower(strings.TrimSpace(req.Identity))
	ipKey := c.ClientIP()
	if !h.identityLimiter.Allow(identityKey) || !h.ipLimiter.Allow(ipKey) {
		c.Header("Retry-After", h.identityLimiter.RetryAfter(identityKey))
		jsonError(c, http.StatusTooManyRequests, "Terlalu banyak percobaan login")
		return
	}
	ctx, cancel := contextWithTimeout(c, h.cfg.Database.QueryTimeout)
	defer cancel()
	result, err := h.service.Login(ctx, req, requestMeta(c))
	if err != nil {
		if !errors.Is(err, ErrInvalidCredentials) && !errors.Is(err, ErrInactiveAccount) {
			jsonError(c, http.StatusInternalServerError, "Terjadi gangguan internal")
			return
		}
		h.service.RecordLoginFailure(ctx, identityKey, ipKey)
		jsonError(c, http.StatusUnauthorized, "Kredensial tidak valid")
		return
	}
	h.identityLimiter.Reset(identityKey)
	h.ipLimiter.Reset(ipKey)
	// API returns a bearer token for mobile and also sets the secure web cookie.
	h.setSessionCookie(c, result.AccessToken)
	csrfToken, _ := h.csrf.Issue()
	h.setCSRFCookie(c, csrfToken)
	jsonSuccess(c, http.StatusOK, "Login berhasil", result)
}

func (h *Handler) Me(c *gin.Context) {
	u, ok := CurrentUser(c)
	if !ok {
		jsonError(c, http.StatusUnauthorized, "Unauthenticated")
		return
	}
	jsonSuccess(c, http.StatusOK, "Success", MeResponse{User: u})
}

func (h *Handler) Refresh(c *gin.Context) {
	token, source := TokenFromRequest(c)
	if token == "" {
		jsonError(c, http.StatusUnauthorized, "Unauthenticated")
		return
	}
	if source == "cookie" && !h.validCSRF(c) {
		jsonError(c, http.StatusForbidden, "CSRF token tidak valid")
		return
	}
	ctx, cancel := contextWithTimeout(c, h.cfg.Database.QueryTimeout)
	defer cancel()
	newToken, expires, err := h.service.Refresh(ctx, token, requestMeta(c))
	if err != nil {
		h.clearCookies(c)
		jsonError(c, http.StatusUnauthorized, "Session tidak valid atau kedaluwarsa")
		return
	}
	if source == "cookie" {
		h.setSessionCookie(c, newToken)
	}
	jsonSuccess(c, http.StatusOK, "Session diperbarui", gin.H{"access_token": newToken, "token_type": "Bearer", "expires_in": expires})
}

func (h *Handler) Logout(c *gin.Context) {
	token, source := TokenFromRequest(c)
	if source == "cookie" && !h.validCSRF(c) {
		jsonError(c, http.StatusForbidden, "CSRF token tidak valid")
		return
	}
	ctx, cancel := contextWithTimeout(c, h.cfg.Database.QueryTimeout)
	defer cancel()
	if err := h.service.Logout(ctx, token); err != nil {
		jsonError(c, http.StatusInternalServerError, "Logout gagal")
		return
	}
	h.clearCookies(c)
	jsonSuccess(c, http.StatusOK, "Logout berhasil", gin.H{})
}

func (h *Handler) WebLogout(c *gin.Context) {
	if !h.validCSRF(c) {
		c.Redirect(http.StatusSeeOther, "/")
		return
	}
	token, _ := TokenFromRequest(c)
	ctx, cancel := contextWithTimeout(c, h.cfg.Database.QueryTimeout)
	defer cancel()
	_ = h.service.Logout(ctx, token)
	h.clearCookies(c)
	c.Redirect(http.StatusSeeOther, "/login")
}

func (h *Handler) CSRF(c *gin.Context) {
	token, err := h.csrf.Issue()
	if err != nil {
		jsonError(c, http.StatusInternalServerError, "Gagal membuat CSRF token")
		return
	}
	h.setCSRFCookie(c, token)
	jsonSuccess(c, http.StatusOK, "Success", gin.H{"csrf_token": token})
}

func (h *Handler) setSessionCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, &http.Cookie{Name: SessionCookieName, Value: token, Path: "/", MaxAge: int(h.cfg.Session.TTL.Seconds()), Expires: time.Now().Add(h.cfg.Session.TTL), HttpOnly: true, Secure: h.secureCookie(), SameSite: http.SameSiteLaxMode})
}
func (h *Handler) setCSRFCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, &http.Cookie{Name: security.CSRFCookieName, Value: token, Path: "/", MaxAge: int(h.cfg.Session.TTL.Seconds()), HttpOnly: false, Secure: h.secureCookie(), SameSite: http.SameSiteLaxMode})
}
func (h *Handler) clearCookies(c *gin.Context) {
	for _, name := range []string{SessionCookieName, security.CSRFCookieName} {
		http.SetCookie(c.Writer, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(1, 0), HttpOnly: name == SessionCookieName, Secure: h.secureCookie(), SameSite: http.SameSiteLaxMode})
	}
}
func (h *Handler) secureCookie() bool {
	return h.cfg.App.Environment == "production" || strings.HasPrefix(strings.ToLower(h.cfg.App.BaseURL), "https://")
}
func (h *Handler) validCSRF(c *gin.Context) bool {
	cookie, err := c.Cookie(security.CSRFCookieName)
	if err != nil {
		return false
	}
	provided := c.GetHeader("X-CSRF-Token")
	if provided == "" {
		provided = c.PostForm("csrf_token")
	}
	return h.csrf.Verify(cookie) && h.csrf.Equal(cookie, provided)
}
func (h *Handler) webError(c *gin.Context, status int, message string) {
	if status == http.StatusTooManyRequests {
		c.Status(status)
		c.HTML(status, "login", gin.H{"Title": "Masuk", "AppName": h.cfg.App.Name, "Error": message})
		return
	}
	c.Redirect(http.StatusSeeOther, "/login?error="+url.QueryEscape(message))
}
func requestMeta(c *gin.Context) SessionMeta {
	return SessionMeta{DeviceName: "Web/API client", IPAddress: c.ClientIP(), UserAgent: truncate(c.Request.UserAgent(), 500)}
}
func truncate(v string, max int) string {
	if len(v) <= max {
		return v
	}
	return v[:max]
}
func contextWithTimeout(c *gin.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(c.Request.Context(), d)
}
func jsonSuccess(c *gin.Context, status int, message string, data any) {
	c.JSON(status, gin.H{"success": true, "message": message, "data": data, "meta": gin.H{}})
}
func jsonError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"success": false, "message": message, "data": nil, "meta": gin.H{}})
}
