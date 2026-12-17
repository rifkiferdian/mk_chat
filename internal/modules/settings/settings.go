package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	"github.com/gin-gonic/gin"
)

type Values struct {
	Name         string `json:"name"`
	LogoURL      string `json:"logo_url"`
	SoundEnabled bool   `json:"sound_enabled"`
}
type Handler struct {
	db       *sql.DB
	fallback string
}

func New(db *sql.DB, fallback string) *Handler { return &Handler{db: db, fallback: fallback} }
func (h *Handler) Read(ctx context.Context) (Values, error) {
	v := Values{Name: h.fallback, SoundEnabled: true}
	rows, err := h.db.QueryContext(ctx, "SELECT setting_key,setting_value FROM system_settings WHERE setting_key IN ('app.name','app.logo_url','notifications.sound_enabled')")
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var raw []byte
		if err = rows.Scan(&key, &raw); err != nil {
			return v, err
		}
		switch key {
		case "app.name":
			_ = json.Unmarshal(raw, &v.Name)
		case "app.logo_url":
			_ = json.Unmarshal(raw, &v.LogoURL)
		case "notifications.sound_enabled":
			_ = json.Unmarshal(raw, &v.SoundEnabled)
		}
	}
	return v, rows.Err()
}
func (h *Handler) Get(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	v, err := h.Read(ctx)
	if err != nil {
		httpx.Error(c, 500, "Gagal memuat pengaturan")
		return
	}
	httpx.Success(c, 200, "OK", v, nil)
}
func (h *Handler) Page(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	c.HTML(200, "settings", gin.H{"Title": "Pengaturan", "AppName": h.fallback, "User": u, "Active": "settings"})
}
func (h *Handler) Save(c *gin.Context) {
	var v Values
	if err := c.ShouldBindJSON(&v); err != nil {
		httpx.Error(c, 400, "Data tidak valid")
		return
	}
	v.Name = strings.TrimSpace(v.Name)
	v.LogoURL = strings.TrimSpace(v.LogoURL)
	if len(v.Name) < 2 || len(v.Name) > 80 || len(v.LogoURL) > 300 || v.LogoURL != "" && (!strings.HasPrefix(v.LogoURL, "https://") && !strings.HasPrefix(v.LogoURL, "/static/")) {
		httpx.Error(c, 400, "Nama atau alamat logo tidak valid")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		httpx.Error(c, 500, "Gagal menyimpan pengaturan")
		return
	}
	defer tx.Rollback()
	for _, item := range []struct {
		key   string
		value any
	}{{"app.name", v.Name}, {"app.logo_url", v.LogoURL}, {"notifications.sound_enabled", v.SoundEnabled}} {
		raw, _ := json.Marshal(item.value)
		if _, err = tx.ExecContext(ctx, "INSERT INTO system_settings(setting_key,setting_value) VALUES(?,?) ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)", item.key, string(raw)); err != nil {
			httpx.Error(c, 500, "Gagal menyimpan pengaturan")
			return
		}
	}
	u, _ := auth.CurrentUser(c)
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,metadata,ip_address) VALUES(?,'settings.update','Settings',JSON_OBJECT('name',?,'logo_url',?,'sound_enabled',?),?)", u.ID, v.Name, v.LogoURL, v.SoundEnabled, c.ClientIP()); err != nil {
		httpx.Error(c, 500, "Gagal menyimpan pengaturan")
		return
	}
	if err = tx.Commit(); err != nil {
		httpx.Error(c, 500, "Gagal menyimpan pengaturan")
		return
	}
	httpx.Success(c, http.StatusOK, "Pengaturan disimpan", v, nil)
}
