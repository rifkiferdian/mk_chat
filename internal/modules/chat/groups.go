package chat

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

const maxGroupMembers = 100

var ErrGroupAdmin = errors.New("Hanya pemilik atau admin grup yang dapat melakukan tindakan ini")
var ErrGroupFull = errors.New("Grup maksimal berisi 100 anggota")

type GroupRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	MemberIDs   []uint64 `json:"member_ids"`
}
type GroupMember struct {
	Person
	Role   string `json:"role"`
	Active bool   `json:"is_active"`
}
type GroupInfo struct {
	ID          uint64        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	MyRole      string        `json:"my_role"`
	Members     []GroupMember `json:"members"`
}

func normalizeGroup(req *GroupRequest, uid uint64) error {
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if !utf8.ValidString(req.Name) || !utf8.ValidString(req.Description) || utf8.RuneCountInString(req.Name) < 2 || utf8.RuneCountInString(req.Name) > 150 || utf8.RuneCountInString(req.Description) > 500 || len(req.MemberIDs) > maxGroupMembers {
		return ErrInvalid
	}
	unique := map[uint64]bool{}
	ids := []uint64{}
	for _, id := range req.MemberIDs {
		if id == 0 {
			return ErrInvalid
		}
		if id != uid && !unique[id] {
			unique[id] = true
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	req.MemberIDs = ids
	if len(ids) == 0 {
		return ErrInvalid
	}
	if len(ids) >= maxGroupMembers {
		return ErrGroupFull
	}
	return nil
}
func (r *Repository) CreateGroup(ctx context.Context, uid uint64, req GroupRequest) (uint64, []uint64, error) {
	if err := normalizeGroup(&req, uid); err != nil {
		return 0, nil, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()
	ids := append([]uint64{uid}, req.MemberIDs...)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		var found uint64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=? AND is_active=1 LOCK IN SHARE MODE", id).Scan(&found); errors.Is(err, sql.ErrNoRows) {
			return 0, nil, ErrForbidden
		} else if err != nil {
			return 0, nil, err
		}
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO conversations(type,name,description,created_by) VALUES('GROUP',?,?,?)", req.Name, req.Description, uid)
	if err != nil {
		return 0, nil, err
	}
	value, err := result.LastInsertId()
	if err != nil {
		return 0, nil, err
	}
	cid := uint64(value)
	for _, id := range ids {
		role := "MEMBER"
		if id == uid {
			role = "OWNER"
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO conversation_members(conversation_id,user_id,member_role) VALUES(?,?,?)", cid, id, role); err != nil {
			return 0, nil, err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'groups.create','Group',?,JSON_OBJECT('name',?,'member_count',?))", uid, cid, req.Name, len(ids)); err != nil {
		return 0, nil, err
	}
	if err = tx.Commit(); err != nil {
		return 0, nil, err
	}
	return cid, ids, nil
}
func (r *Repository) Group(ctx context.Context, cid, uid uint64) (GroupInfo, error) {
	if _, err := r.Members(ctx, cid, uid); err != nil {
		return GroupInfo{}, err
	}
	var info GroupInfo
	err := r.db.QueryRowContext(ctx, "SELECT c.id,c.name,COALESCE(c.description,''),own.member_role FROM conversations c JOIN conversation_members own ON own.conversation_id=c.id AND own.user_id=? AND own.left_at IS NULL WHERE c.id=? AND c.type='GROUP'", uid, cid).Scan(&info.ID, &info.Name, &info.Description, &info.MyRole)
	if errors.Is(err, sql.ErrNoRows) {
		return info, ErrForbidden
	}
	if err != nil {
		return info, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT u.id,u.name,u.employee_code,COALESCE(d.name,''),COALESCE(u.job_title,''),cm.member_role,u.is_active FROM conversation_members cm JOIN users u ON u.id=cm.user_id LEFT JOIN departments d ON d.id=u.department_id WHERE cm.conversation_id=? AND cm.left_at IS NULL ORDER BY FIELD(cm.member_role,'OWNER','ADMIN','MEMBER'),u.name,u.id`, cid)
	if err != nil {
		return info, err
	}
	defer rows.Close()
	info.Members = []GroupMember{}
	for rows.Next() {
		var member GroupMember
		if err = rows.Scan(&member.ID, &member.Name, &member.EmployeeCode, &member.DepartmentName, &member.JobTitle, &member.Role, &member.Active); err != nil {
			return info, err
		}
		info.Members = append(info.Members, member)
	}
	return info, rows.Err()
}

// Every membership change and send locks the conversation first. A removed user
// cannot send a message using a membership check made before the removal.
func (r *Repository) ChangeGroup(ctx context.Context, cid, uid uint64, kind string, req GroupRequest, target uint64) ([]uint64, error) {
	if kind != "update" && kind != "add" && kind != "remove" && kind != "leave" {
		return nil, ErrInvalid
	}
	if (kind == "add" || kind == "remove") && (target == 0 || target == uid) {
		return nil, ErrInvalid
	}
	if kind == "update" {
		req.Name = strings.TrimSpace(req.Name)
		req.Description = strings.TrimSpace(req.Description)
		if !utf8.ValidString(req.Name) || utf8.RuneCountInString(req.Name) < 2 || utf8.RuneCountInString(req.Name) > 150 || !utf8.ValidString(req.Description) || utf8.RuneCountInString(req.Description) > 500 {
			return nil, ErrInvalid
		}
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var locked uint64
	var last sql.NullInt64
	err = tx.QueryRowContext(ctx, "SELECT id,last_message_id FROM conversations WHERE id=? AND type='GROUP' FOR UPDATE", cid).Scan(&locked, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	ids, err := members(ctx, tx, cid, uid)
	if err != nil {
		return nil, err
	}
	var role string
	if err = tx.QueryRowContext(ctx, "SELECT member_role FROM conversation_members WHERE conversation_id=? AND user_id=? AND left_at IS NULL", cid, uid).Scan(&role); err != nil {
		return nil, err
	}
	if kind != "leave" && role != "OWNER" && role != "ADMIN" {
		return nil, ErrGroupAdmin
	}
	switch kind {
	case "update":
		_, err = tx.ExecContext(ctx, "UPDATE conversations SET name=?,description=? WHERE id=?", req.Name, req.Description, cid)
	case "add":
		var found uint64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=? AND is_active=1 LOCK IN SHARE MODE", target).Scan(&found); errors.Is(err, sql.ErrNoRows) {
			return nil, ErrForbidden
		} else if err != nil {
			return nil, err
		}
		var exists bool
		var total int
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM conversation_members WHERE conversation_id=? AND user_id=? AND left_at IS NULL)", cid, target).Scan(&exists); err != nil {
			return nil, err
		}
		if exists {
			return ids, tx.Commit()
		}
		if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM conversation_members WHERE conversation_id=? AND left_at IS NULL", cid).Scan(&total); err != nil {
			return nil, err
		}
		if total >= maxGroupMembers {
			return nil, ErrGroupFull
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO conversation_members(conversation_id,user_id,member_role,last_read_message_id) VALUES(?,?,'MEMBER',?) ON DUPLICATE KEY UPDATE left_at=NULL,joined_at=NOW(3),member_role='MEMBER',last_read_message_id=VALUES(last_read_message_id)", cid, target, last)
		ids = append(ids, target)
	case "remove":
		var targetRole string
		err = tx.QueryRowContext(ctx, "SELECT member_role FROM conversation_members WHERE conversation_id=? AND user_id=? AND left_at IS NULL", cid, target).Scan(&targetRole)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrForbidden
		}
		if err != nil {
			return nil, err
		}
		if targetRole == "OWNER" {
			return nil, ErrGroupAdmin
		}
		_, err = tx.ExecContext(ctx, "UPDATE conversation_members SET left_at=NOW(3) WHERE conversation_id=? AND user_id=?", cid, target)
	case "leave":
		if role == "OWNER" {
			var successor uint64
			err = tx.QueryRowContext(ctx, "SELECT user_id FROM conversation_members WHERE conversation_id=? AND user_id<>? AND left_at IS NULL ORDER BY joined_at,user_id LIMIT 1 FOR UPDATE", cid, uid).Scan(&successor)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			if err == nil {
				if _, err = tx.ExecContext(ctx, "UPDATE conversation_members SET member_role='OWNER' WHERE conversation_id=? AND user_id=?", cid, successor); err != nil {
					return nil, err
				}
			}
		}
		_, err = tx.ExecContext(ctx, "UPDATE conversation_members SET left_at=NOW(3) WHERE conversation_id=? AND user_id=?", cid, uid)
	}
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,?,'Group',?,JSON_OBJECT('target_user_id',?))", uid, "groups."+kind, cid, target); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}
func (r *Repository) AddGroupMembers(ctx context.Context, cid, uid uint64, targets []uint64) ([]uint64, error) {
	if len(targets) == 0 || len(targets) >= maxGroupMembers {
		return nil, ErrInvalid
	}
	unique := make(map[uint64]bool, len(targets))
	for _, id := range targets {
		if id == 0 || id == uid || unique[id] {
			return nil, ErrInvalid
		}
		unique[id] = true
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var locked uint64
	var last sql.NullInt64
	err = tx.QueryRowContext(ctx, "SELECT id,last_message_id FROM conversations WHERE id=? AND type='GROUP' FOR UPDATE", cid).Scan(&locked, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	ids, err := members(ctx, tx, cid, uid)
	if err != nil {
		return nil, err
	}
	var role string
	if err = tx.QueryRowContext(ctx, "SELECT member_role FROM conversation_members WHERE conversation_id=? AND user_id=? AND left_at IS NULL", cid, uid).Scan(&role); err != nil {
		return nil, err
	}
	if role != "OWNER" && role != "ADMIN" {
		return nil, ErrGroupAdmin
	}
	var total int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM conversation_members WHERE conversation_id=? AND left_at IS NULL", cid).Scan(&total); err != nil {
		return nil, err
	}
	toAdd := make([]uint64, 0, len(targets))
	for _, id := range targets {
		var found uint64
		err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=? AND is_active=1 LOCK IN SHARE MODE", id).Scan(&found)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrForbidden
		}
		if err != nil {
			return nil, err
		}
		var exists bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM conversation_members WHERE conversation_id=? AND user_id=? AND left_at IS NULL)", cid, id).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			toAdd = append(toAdd, id)
		}
	}
	if total+len(toAdd) > maxGroupMembers {
		return nil, ErrGroupFull
	}
	for _, id := range toAdd {
		if _, err = tx.ExecContext(ctx, "INSERT INTO conversation_members(conversation_id,user_id,member_role,last_read_message_id) VALUES(?,?,'MEMBER',?) ON DUPLICATE KEY UPDATE left_at=NULL,joined_at=NOW(3),member_role='MEMBER',last_read_message_id=VALUES(last_read_message_id)", cid, id, last); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if len(toAdd) > 0 {
		if _, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'groups.add_members','Group',?,JSON_OBJECT('member_count',?))", uid, cid, len(toAdd)); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}
func (h *Handler) AddGroupMembers(c *gin.Context) {
	cid, err := parseID(c.Param("id"))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	var req struct {
		UserIDs []uint64 `json:"user_ids"`
	}
	if c.ShouldBindJSON(&req) != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	ids, err := h.repo.AddGroupMembers(ctx, cid, u.ID, req.UserIDs)
	if err == nil {
		h.hub.publishEvent(ids, Message{ConversationID: cid}, "conversation.changed")
	}
	h.result(c, gin.H{"id": cid}, err)
}
func (h *Handler) CreateGroup(c *gin.Context) {
	var req GroupRequest
	if c.ShouldBindJSON(&req) != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	cid, ids, err := h.repo.CreateGroup(ctx, u.ID, req)
	if err == nil {
		h.hub.publishEvent(ids, Message{ConversationID: cid}, "conversation.changed")
	}
	h.result(c, gin.H{"id": cid}, err)
}
func (h *Handler) Group(c *gin.Context) {
	cid, err := parseID(c.Param("id"))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	info, err := h.repo.Group(ctx, cid, u.ID)
	h.result(c, info, err)
}
func (h *Handler) ChangeGroup(c *gin.Context) {
	cid, err := parseID(c.Param("id"))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	kind := c.Param("action")
	if c.Request.Method == "PATCH" {
		kind = "update"
	}
	var req GroupRequest
	var target uint64
	if kind == "update" {
		if c.ShouldBindJSON(&req) != nil {
			h.result(c, nil, ErrInvalid)
			return
		}
	} else if kind == "add" || kind == "remove" {
		var body struct {
			UserID uint64 `json:"user_id"`
		}
		if c.ShouldBindJSON(&body) != nil {
			h.result(c, nil, ErrInvalid)
			return
		}
		target = body.UserID
	}
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	ids, err := h.repo.ChangeGroup(ctx, cid, u.ID, kind, req, target)
	if err == nil {
		h.hub.publishEvent(ids, Message{ConversationID: cid}, "conversation.changed")
	}
	h.result(c, gin.H{"id": cid}, err)
}
