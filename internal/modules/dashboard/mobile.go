package dashboard

import (
	"context"
	"database/sql"
	"time"

	"company-chat/internal/modules/announcements"
	"company-chat/internal/modules/auth"
	"company-chat/internal/modules/profile"
	"company-chat/internal/platform/httpx"
	"github.com/gin-gonic/gin"
)

type MobileOutlet struct {
	ID    uint64 `json:"id"`
	Name  string `json:"name"`
	IsHRD bool   `json:"is_hrd"`
}

type MobileStats struct {
	Conversations  uint64 `json:"conversations"`
	UnreadMessages uint64 `json:"unread_messages"`
	Outlets        int    `json:"outlets"`
}

type MobileResponse struct {
	User          profile.Profile              `json:"user"`
	Stats         MobileStats                  `json:"stats"`
	Outlets       []MobileOutlet               `json:"outlets"`
	Announcements []announcements.Announcement `json:"announcements"`
}

// Mobile returns personal information only, including for administrative users.
func Mobile(db *sql.DB, timeout time.Duration, authorizer announcements.Authorizer) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := auth.CurrentUser(c)
		if !ok {
			httpx.Error(c, 401, "Unauthenticated")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		data, err := loadMobile(ctx, db, user.ID, authorizer)
		if err != nil {
			httpx.Error(c, 500, "Gagal mengambil dashboard")
			return
		}
		httpx.Success(c, 200, "Dashboard berhasil dimuat", data, nil)
	}
}

func loadMobile(ctx context.Context, db *sql.DB, userID uint64, authorizer announcements.Authorizer) (MobileResponse, error) {
	data := MobileResponse{Outlets: []MobileOutlet{}, Announcements: []announcements.Announcement{}}
	var err error
	data.User, err = profile.NewService(profile.NewRepository(db)).Get(ctx, userID)
	if err != nil {
		return data, err
	}
	err = db.QueryRowContext(ctx, `SELECT
 (SELECT COUNT(*) FROM conversation_members WHERE user_id=? AND left_at IS NULL),
 (SELECT COUNT(*) FROM conversation_members cm JOIN messages m ON m.conversation_id=cm.conversation_id WHERE cm.user_id=? AND cm.left_at IS NULL AND m.sender_id<>? AND m.deleted_at IS NULL AND m.id>COALESCE(cm.last_read_message_id,0))`, userID, userID, userID).Scan(&data.Stats.Conversations, &data.Stats.UnreadMessages)
	if err != nil {
		return data, err
	}
	rows, err := db.QueryContext(ctx, `SELECT o.id,o.name,om.is_hrd FROM outlet_members om JOIN outlets o ON o.id=om.outlet_id WHERE om.user_id=? AND o.is_active=1 ORDER BY o.name,o.id`, userID)
	if err != nil {
		return data, err
	}
	for rows.Next() {
		var outlet MobileOutlet
		if err = rows.Scan(&outlet.ID, &outlet.Name, &outlet.IsHRD); err != nil {
			rows.Close()
			return data, err
		}
		data.Outlets = append(data.Outlets, outlet)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return data, err
	}
	data.Stats.Outlets = len(data.Outlets)
	allowed, err := authorizer.HasPermission(ctx, userID, "announcements.view")
	if err != nil {
		return data, err
	}
	if allowed {
		// A staff audience policy excludes drafts and other outlets even for admins.
		page, listErr := announcements.NewRepository(db).List(ctx, announcements.Policy{UserID: userID}, "", "published", "", 0)
		if listErr != nil {
			return data, listErr
		}
		data.Announcements = page.Items
		if len(data.Announcements) > 5 {
			data.Announcements = data.Announcements[:5]
		}
	}
	return data, nil
}
