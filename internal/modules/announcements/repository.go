package announcements

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db} }
func announcementSQL(p Policy, full bool) (string, []any) {
	content := "LEFT(a.content,240)"
	if full {
		content = "a.content"
	}
	query := `SELECT a.id,a.title,` + content + `,a.outlet_id,COALESCE(o.name,'Semua outlet'),u.name,a.created_by,a.published_at,a.created_at,a.updated_at,
 (?=1 OR (?=1 AND o.is_active=1 AND EXISTS(SELECT 1 FROM outlet_members manager WHERE manager.outlet_id=a.outlet_id AND manager.user_id=? AND manager.is_hrd=1)))
 FROM announcements a JOIN users u ON u.id=a.created_by LEFT JOIN outlets o ON o.id=a.outlet_id WHERE
 (?=1 OR (a.published_at IS NOT NULL AND a.published_at<=NOW(3) AND (a.outlet_id IS NULL OR (o.is_active=1 AND EXISTS(SELECT 1 FROM outlet_members audience WHERE audience.outlet_id=a.outlet_id AND audience.user_id=?))))
 OR (?=1 AND o.is_active=1 AND EXISTS(SELECT 1 FROM outlet_members manager WHERE manager.outlet_id=a.outlet_id AND manager.user_id=? AND manager.is_hrd=1)))`
	return query, []any{p.Global, p.Create, p.UserID, p.Global, p.UserID, p.Create, p.UserID}
}
func scanAnnouncement(row interface{ Scan(...any) error }) (Announcement, error) {
	var a Announcement
	err := row.Scan(&a.ID, &a.Title, &a.Content, &a.OutletID, &a.OutletName, &a.Author, &a.CreatedBy, &a.PublishedAt, &a.CreatedAt, &a.UpdatedAt, &a.CanManage)
	return a, err
}
func (r *Repository) List(ctx context.Context, p Policy, q, status, outlet string, before uint64) (Page, error) {
	page := Page{Items: []Announcement{}}
	q = strings.TrimSpace(q)
	if !utf8.ValidString(q) || utf8.RuneCountInString(q) > 150 || (status != "published" && status != "draft" && status != "all") {
		return page, ErrInvalid
	}
	query, args := announcementSQL(p, false)
	if status == "published" {
		query += " AND a.published_at IS NOT NULL AND a.published_at<=NOW(3)"
	}
	if status == "draft" {
		query += " AND a.published_at IS NULL"
	}
	if outlet == "global" {
		query += " AND a.outlet_id IS NULL"
	} else if outlet == "mine" {
		query += " AND a.outlet_id IS NOT NULL AND o.is_active=1 AND EXISTS(SELECT 1 FROM outlet_members own_outlet WHERE own_outlet.outlet_id=a.outlet_id AND own_outlet.user_id=?)"
		args = append(args, p.UserID)
	} else if outlet != "" {
		id, err := strconv.ParseUint(outlet, 10, 64)
		if err != nil || id == 0 {
			return page, ErrInvalid
		}
		query += " AND a.outlet_id=?"
		args = append(args, id)
	}
	if q != "" {
		query += " AND (a.title LIKE ? OR a.content LIKE ?)"
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	if before > 0 {
		query += " AND a.id<?"
		args = append(args, before)
	}
	query += " ORDER BY a.id DESC LIMIT 21"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		a, err := scanAnnouncement(rows)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, a)
	}
	if err = rows.Err(); err != nil {
		return page, err
	}
	if len(page.Items) > 20 {
		page.More = true
		page.Items = page.Items[:20]
		page.Before = page.Items[19].ID
	}
	return page, nil
}
func (r *Repository) Get(ctx context.Context, p Policy, id uint64) (Announcement, error) {
	query, args := announcementSQL(p, true)
	query += " AND a.id=?"
	args = append(args, id)
	a, err := scanAnnouncement(r.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return a, err
}
func authorizeScope(ctx context.Context, tx *sql.Tx, p Policy, outlet *uint64, publishing bool) error {
	if outlet == nil {
		if p.Global {
			return nil
		}
		return ErrForbidden
	}
	if p.Global {
		var active bool
		err := tx.QueryRowContext(ctx, "SELECT is_active FROM outlets WHERE id=? LOCK IN SHARE MODE", *outlet).Scan(&active)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInactive
		}
		if err != nil {
			return err
		}
		if publishing && !active {
			return ErrInactive
		}
		return nil
	}
	if !p.Create {
		return ErrForbidden
	}
	var hrd bool
	err := tx.QueryRowContext(ctx, "SELECT om.is_hrd FROM outlet_members om JOIN outlets o ON o.id=om.outlet_id WHERE om.outlet_id=? AND om.user_id=? AND o.is_active=1 LOCK IN SHARE MODE", *outlet, p.UserID).Scan(&hrd)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}
	if !hrd {
		return ErrForbidden
	}
	return nil
}
func (r *Repository) Save(ctx context.Context, p Policy, id uint64, req SaveRequest) (uint64, error) {
	if err := validate(&req); err != nil {
		return 0, err
	}
	if !p.Global && !p.Create {
		return 0, ErrForbidden
	}
	if req.Publish && !p.Global && !p.Publish {
		return 0, ErrForbidden
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if id > 0 {
		var previousOutlet *uint64
		var published sql.NullTime
		err = tx.QueryRowContext(ctx, "SELECT outlet_id,published_at FROM announcements WHERE id=? FOR UPDATE", id).Scan(&previousOutlet, &published)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		if err != nil {
			return 0, err
		}
		if err = authorizeScope(ctx, tx, p, previousOutlet, false); err != nil {
			return 0, err
		}
		if published.Valid && !p.Global && !p.Publish {
			return 0, ErrForbidden
		}
	}
	if err = authorizeScope(ctx, tx, p, req.OutletID, req.Publish); err != nil {
		return 0, err
	}
	action := "announcements.update"
	if id == 0 {
		action = "announcements.create"
		result, e := tx.ExecContext(ctx, "INSERT INTO announcements(title,content,outlet_id,created_by,published_at) VALUES(?,?,?,?,IF(?,NOW(3),NULL))", req.Title, req.Content, req.OutletID, p.UserID, req.Publish)
		if e != nil {
			return 0, e
		}
		value, e := result.LastInsertId()
		if e != nil {
			return 0, e
		}
		id = uint64(value)
	} else {
		_, err = tx.ExecContext(ctx, "UPDATE announcements SET title=?,content=?,outlet_id=?,published_at=IF(?,COALESCE(published_at,NOW(3)),NULL) WHERE id=?", req.Title, req.Content, req.OutletID, req.Publish, id)
		if err != nil {
			return 0, err
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,?,'Announcement',?,JSON_OBJECT('outlet_id',?,'published',?))", p.UserID, action, id, req.OutletID, req.Publish)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}
func (r *Repository) Outlets(ctx context.Context, p Policy) ([]Outlet, error) {
	query := `SELECT o.id,o.name,o.address,o.is_active,COALESCE(own.is_hrd,0),(SELECT COUNT(*) FROM outlet_members members WHERE members.outlet_id=o.id) FROM outlets o LEFT JOIN outlet_members own ON own.outlet_id=o.id AND own.user_id=? WHERE (?=1 OR ?=1 OR (own.user_id IS NOT NULL AND o.is_active=1)) ORDER BY o.name,o.id`
	rows, err := r.db.QueryContext(ctx, query, p.UserID, p.Global, p.ManageOutlets)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Outlet{}
	for rows.Next() {
		var o Outlet
		if err = rows.Scan(&o.ID, &o.Name, &o.Address, &o.Active, &o.HRD, &o.Count); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
func (r *Repository) SaveOutlet(ctx context.Context, p Policy, id uint64, req OutletRequest) (uint64, error) {
	if !p.ManageOutlets {
		return 0, ErrForbidden
	}
	if err := validateOutlet(&req); err != nil {
		return 0, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if id == 0 {
		result, e := tx.ExecContext(ctx, "INSERT INTO outlets(name,address,is_active) VALUES(?,?,?)", req.Name, req.Address, req.Active)
		if e != nil {
			return 0, e
		}
		value, e := result.LastInsertId()
		if e != nil {
			return 0, e
		}
		id = uint64(value)
	} else {
		var found uint64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM outlets WHERE id=? FOR UPDATE", id).Scan(&found); errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		} else if err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE outlets SET name=?,address=?,is_active=? WHERE id=?", req.Name, req.Address, req.Active, id); err != nil {
			return 0, err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'outlets.save','Outlet',?,JSON_OBJECT('name',?,'is_active',?))", p.UserID, id, req.Name, req.Active); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}
func (r *Repository) Members(ctx context.Context, p Policy, id uint64) ([]Member, error) {
	if !p.ManageOutlets {
		return nil, ErrForbidden
	}
	rows, err := r.db.QueryContext(ctx, `SELECT u.id,u.name,u.employee_code,om.is_hrd,u.is_active,COALESCE((SELECT r.name FROM model_has_roles assigned JOIN roles r ON r.id=assigned.role_id WHERE assigned.model_type='User' AND assigned.model_id=u.id ORDER BY r.name LIMIT 1),'staff') FROM outlet_members om JOIN users u ON u.id=om.user_id WHERE om.outlet_id=? ORDER BY om.is_hrd DESC,u.name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var member Member
		if err = rows.Scan(&member.ID, &member.Name, &member.EmployeeCode, &member.HRD, &member.Active, &member.Role); err != nil {
			return nil, err
		}
		out = append(out, member)
	}
	return out, rows.Err()
}
func (r *Repository) Assign(ctx context.Context, p Policy, outlet, user uint64, hrd, remove bool) error {
	if !p.ManageOutlets {
		return ErrForbidden
	}
	if outlet == 0 || user == 0 {
		return ErrInvalid
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var userActive bool
	if err = tx.QueryRowContext(ctx, "SELECT is_active FROM users WHERE id=? FOR UPDATE", user).Scan(&userActive); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if !remove && !userActive {
		return ErrInactive
	}
	var active bool
	if err = tx.QueryRowContext(ctx, "SELECT is_active FROM outlets WHERE id=? FOR UPDATE", outlet).Scan(&active); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if !active && !remove {
		return ErrInactive
	}
	if remove {
		_, err = tx.ExecContext(ctx, "DELETE FROM outlet_members WHERE outlet_id=? AND user_id=?", outlet, user)
	} else {
		_, err = tx.ExecContext(ctx, "INSERT INTO outlet_members(outlet_id,user_id,is_hrd) VALUES(?,?,?) ON DUPLICATE KEY UPDATE is_hrd=VALUES(is_hrd)", outlet, user, hrd)
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'outlets.membership','Outlet',?,JSON_OBJECT('user_id',?,'is_hrd',?,'removed',?))", p.UserID, outlet, user, hrd, remove)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repository) People(ctx context.Context, p Policy) ([]Member, error) {
	if !p.ManageOutlets {
		return nil, ErrForbidden
	}
	rows, err := r.db.QueryContext(ctx, `SELECT u.id,u.name,u.employee_code,u.is_active,COALESCE((SELECT r.name FROM model_has_roles assigned JOIN roles r ON r.id=assigned.role_id WHERE assigned.model_type='User' AND assigned.model_id=u.id ORDER BY r.name LIMIT 1),'staff') FROM users u WHERE u.is_active=1 ORDER BY u.name,u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var member Member
		if err = rows.Scan(&member.ID, &member.Name, &member.EmployeeCode, &member.Active, &member.Role); err != nil {
			return nil, err
		}
		out = append(out, member)
	}
	return out, rows.Err()
}

func (r *Repository) DeleteOutlet(ctx context.Context, p Policy, id uint64) error {
	if !p.ManageOutlets {
		return ErrForbidden
	}
	if id == 0 {
		return ErrInvalid
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var name string
	err = tx.QueryRowContext(ctx, "SELECT name FROM outlets WHERE id=? FOR UPDATE", id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var members, announcements int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM outlet_members WHERE outlet_id=?", id).Scan(&members); err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM announcements WHERE outlet_id=?", id).Scan(&announcements); err != nil {
		return err
	}
	if members > 0 || announcements > 0 {
		return ErrInUse
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM outlets WHERE id=?", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'outlets.delete','Outlet',?,JSON_OBJECT('name',?))", p.UserID, id, name); err != nil {
		return err
	}
	return tx.Commit()
}
