package audit

import (
	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	"context"
	"database/sql"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"strconv"
	"strings"
	"time"
)

type Entry struct {
	ID         uint64    `json:"id"`
	ActorID    *uint64   `json:"actor_id"`
	ActorName  string    `json:"actor_name"`
	Action     string    `json:"action"`
	EntityType string    `json:"entity_type"`
	EntityID   *uint64   `json:"entity_id"`
	Metadata   any       `json:"metadata"`
	IPAddress  *string   `json:"ip_address"`
	CreatedAt  time.Time `json:"created_at"`
}
type Handler struct {
	db      *sql.DB
	appName string
}

func New(db *sql.DB, name string) *Handler { return &Handler{db, name} }
func (h *Handler) Page(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	c.HTML(200, "audit", gin.H{"Title": "Audit Log", "AppName": h.appName, "User": u, "Active": "audit"})
}
func (h *Handler) List(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	kind := strings.TrimSpace(c.Query("kind"))
	from := c.Query("from")
	to := c.Query("to")
	if len(q) > 100 || len(kind) > 100 {
		httpx.Error(c, 400, "Filter terlalu panjang")
		return
	}
	for _, d := range []string{from, to} {
		if d != "" {
			if _, e := time.Parse("2006-01-02", d); e != nil {
				httpx.Error(c, 400, "Tanggal tidak valid")
				return
			}
		}
	}
	cursor := uint64(0)
	if c.Query("before_id") != "" {
		n, e := strconv.ParseUint(c.Query("before_id"), 10, 64)
		if e != nil || n == 0 {
			httpx.Error(c, 400, "Cursor tidak valid")
			return
		}
		cursor = n
	}
	where := []string{"1=1"}
	args := []any{}
	if q != "" {
		where = append(where, "(u.name LIKE ? OR u.employee_code LIKE ? OR a.action LIKE ? OR a.entity_type LIKE ?)")
		for i := 0; i < 4; i++ {
			args = append(args, "%"+q+"%")
		}
	}
	if kind != "" {
		where = append(where, "a.action LIKE ?")
		args = append(args, kind+".%")
	}
	if from != "" {
		where = append(where, "a.created_at >= ?")
		args = append(args, from+" 00:00:00")
	}
	if to != "" {
		where = append(where, "a.created_at < DATE_ADD(?, INTERVAL 1 DAY)")
		args = append(args, to+" 00:00:00")
	}
	if cursor > 0 {
		where = append(where, "a.id < ?")
		args = append(args, cursor)
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	args = append(args, 31)
	rows, e := h.db.QueryContext(ctx, "SELECT a.id,a.actor_user_id,COALESCE(u.name,'Sistem'),a.action,a.entity_type,a.entity_id,a.metadata,a.ip_address,a.created_at FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_user_id WHERE "+strings.Join(where, " AND ")+" ORDER BY a.id DESC LIMIT ?", args...)
	if e != nil {
		httpx.Error(c, 500, "Gagal memuat audit log")
		return
	}
	defer rows.Close()
	items := []Entry{}
	for rows.Next() {
		var item Entry
		var raw []byte
		if e = rows.Scan(&item.ID, &item.ActorID, &item.ActorName, &item.Action, &item.EntityType, &item.EntityID, &raw, &item.IPAddress, &item.CreatedAt); e != nil {
			httpx.Error(c, 500, "Gagal memuat audit log")
			return
		}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &item.Metadata)
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		httpx.Error(c, 500, "Gagal memuat audit log")
		return
	}
	more := len(items) > 30
	if more {
		items = items[:30]
	}
	next := uint64(0)
	if more {
		next = items[len(items)-1].ID
	}
	httpx.Success(c, 200, "OK", gin.H{"items": items, "has_more": more, "next_cursor": next}, nil)
}
