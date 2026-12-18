package chat

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

type SharedItem struct {
	MessageID uint64 `json:"message_id"`
	URL       string `json:"url"`
	Name      string `json:"name"`
	MIME      string `json:"mime_type,omitempty"`
	Size      int64  `json:"size,omitempty"`
}

var sharedURL = regexp.MustCompile(`https?://[^\s<>"']+`)

func (r *Repository) GroupShared(ctx context.Context, cid, uid uint64, kind string) ([]SharedItem, error) {
	if _, err := r.Members(ctx, cid, uid); err != nil {
		return nil, err
	}
	items := []SharedItem{}
	if kind == "links" {
		rows, err := r.db.QueryContext(ctx, "SELECT id,COALESCE(body,'') FROM messages WHERE conversation_id=? AND message_type='TEXT' AND deleted_at IS NULL ORDER BY id DESC LIMIT 300", cid)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var mid uint64
			var body string
			if err = rows.Scan(&mid, &body); err != nil {
				return nil, err
			}
			body, err = r.cipher.Decrypt(cid, body)
			if err != nil {
				return nil, err
			}
			for _, match := range sharedURL.FindAllString(body, -1) {
				match = strings.TrimRight(match, ".,;!?)]}")
				parsed, parseErr := url.Parse(match)
				if parseErr != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
					continue
				}
				items = append(items, SharedItem{MessageID: mid, URL: match, Name: parsed.Hostname()})
				if len(items) == 24 {
					break
				}
			}
			if len(items) == 24 {
				break
			}
		}
		return items, rows.Err()
	}
	if kind != "media" && kind != "docs" {
		return nil, ErrInvalid
	}
	filter := "a.mime_type LIKE 'image/%'"
	if kind == "docs" {
		filter = "a.mime_type NOT LIKE 'image/%'"
	}
	rows, err := r.db.QueryContext(ctx, `SELECT m.id,a.id,a.original_name,a.mime_type,a.file_size FROM message_attachments a JOIN messages m ON m.id=a.message_id WHERE m.conversation_id=? AND m.deleted_at IS NULL AND `+filter+` ORDER BY m.id DESC LIMIT 24`, cid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item SharedItem
		var aid uint64
		if err = rows.Scan(&item.MessageID, &aid, &item.Name, &item.MIME, &item.Size); err != nil {
			return nil, err
		}
		item.URL = "/api/v1/chat/attachments/" + strconv.FormatUint(aid, 10)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (h *Handler) GroupShared(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	u, _ := auth.CurrentUser(c)
	items, err := h.repo.GroupShared(c.Request.Context(), id, u.ID, c.Query("kind"))
	h.result(c, items, err)
}
