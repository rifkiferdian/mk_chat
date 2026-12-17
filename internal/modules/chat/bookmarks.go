package chat

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

type Bookmark struct {
	ID               uint64    `json:"id"`
	ConversationID   uint64    `json:"conversation_id"`
	ConversationType string    `json:"conversation_type"`
	ConversationName string    `json:"conversation_name"`
	SenderID         uint64    `json:"sender_id"`
	SenderName       string    `json:"sender_name"`
	Body             string    `json:"body"`
	CreatedAt        time.Time `json:"created_at"`
	SavedAt          time.Time `json:"saved_at"`
}
type bookmarkCursor struct {
	SavedAt time.Time `json:"saved_at"`
	ID      uint64    `json:"id"`
}
type BookmarkPage struct {
	Items      []Bookmark `json:"items"`
	NextCursor string     `json:"next_cursor"`
	HasMore    bool       `json:"has_more"`
}

func decodeBookmarkCursor(value string) (bookmarkCursor, error) {
	var cursor bookmarkCursor
	if len(value) > 256 {
		return cursor, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return cursor, ErrInvalid
	}
	if json.Unmarshal(raw, &cursor) != nil || cursor.ID == 0 || cursor.SavedAt.IsZero() {
		return cursor, ErrInvalid
	}
	return cursor, nil
}
func (r *Repository) Bookmarks(ctx context.Context, uid uint64, query, kind, cursor string) (BookmarkPage, error) {
	page := BookmarkPage{Items: []Bookmark{}}
	query = strings.TrimSpace(query)
	kind = strings.ToUpper(kind)
	if !utf8.ValidString(query) || utf8.RuneCountInString(query) > 150 || (kind != "" && kind != "DIRECT" && kind != "GROUP") {
		return page, ErrInvalid
	}
	sqlQuery := `SELECT m.id,m.conversation_id,c.type,CASE WHEN c.type='GROUP' THEN c.name ELSE peer_user.name END,m.sender_id,sender.name,m.body,m.created_at,b.created_at
 FROM message_bookmarks b JOIN messages m ON m.id=b.message_id AND m.deleted_at IS NULL
 JOIN conversations c ON c.id=m.conversation_id AND c.type IN ('DIRECT','GROUP')
 JOIN conversation_members own ON own.conversation_id=c.id AND own.user_id=b.user_id AND own.left_at IS NULL
 JOIN users sender ON sender.id=m.sender_id
 LEFT JOIN conversation_members peer ON peer.conversation_id=c.id AND peer.user_id<>b.user_id AND peer.left_at IS NULL AND c.type='DIRECT'
 LEFT JOIN users peer_user ON peer_user.id=peer.user_id
 WHERE b.user_id=? AND (c.type='GROUP' OR peer_user.is_active=1)
 AND (?='' OR c.type=?)`
	args := []any{uid, kind, kind}
	if cursor != "" {
		before, err := decodeBookmarkCursor(cursor)
		if err != nil {
			return page, err
		}
		sqlQuery += " AND (b.created_at<? OR (b.created_at=? AND b.message_id<?))"
		args = append(args, before.SavedAt, before.SavedAt, before.ID)
	}
	sqlQuery += " ORDER BY b.created_at DESC,b.message_id DESC"
	rows, err := r.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var item Bookmark
		if err = rows.Scan(&item.ID, &item.ConversationID, &item.ConversationType, &item.ConversationName, &item.SenderID, &item.SenderName, &item.Body, &item.CreatedAt, &item.SavedAt); err != nil {
			return page, err
		}
		if item.Body, err = r.cipher.Decrypt(item.ConversationID, item.Body); err != nil {
			return page, err
		}
		if query != "" && !strings.Contains(strings.ToLower(item.Body+" "+item.SenderName+" "+item.ConversationName), strings.ToLower(query)) {
			continue
		}
		page.Items = append(page.Items, item)
		if len(page.Items) > 50 {
			break
		}
	}
	if err = rows.Err(); err != nil {
		return page, err
	}
	if len(page.Items) > 50 {
		page.HasMore = true
		page.Items = page.Items[:50]
		last := page.Items[49]
		raw, _ := json.Marshal(bookmarkCursor{SavedAt: last.SavedAt, ID: last.ID})
		page.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	return page, nil
}
func (h *Handler) BookmarksPage(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	c.HTML(200, "bookmarks", gin.H{"Title": "Bookmark", "AppName": h.appName, "User": u, "Active": "bookmarks"})
}
func (h *Handler) Bookmarks(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	page, err := h.repo.Bookmarks(ctx, u.ID, c.Query("q"), c.Query("kind"), c.Query("cursor"))
	h.result(c, page, err)
}
