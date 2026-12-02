package rbac

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }
func (r *Repository) HasPermission(ctx context.Context, userID uint64, permission string) (bool, error) {
	var allowed bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM model_has_permissions mhp JOIN permissions p ON p.id=mhp.permission_id WHERE mhp.model_type='User' AND mhp.model_id=? AND p.name=? UNION ALL SELECT 1 FROM model_has_roles mhr JOIN role_has_permissions rhp ON rhp.role_id=mhr.role_id JOIN permissions p ON p.id=rhp.permission_id WHERE mhr.model_type='User' AND mhr.model_id=? AND p.name=? LIMIT 1)`, userID, permission, userID, permission).Scan(&allowed)
	if err != nil {
		return false, fmt.Errorf("check permission: %w", err)
	}
	return allowed, nil
}
func (r *Repository) HasRole(ctx context.Context, userID uint64, role string) (bool, error) {
	var allowed bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM model_has_roles mhr JOIN roles r ON r.id=mhr.role_id WHERE mhr.model_type='User' AND mhr.model_id=? AND r.name=?)`, userID, role).Scan(&allowed)
	if err != nil {
		return false, fmt.Errorf("check role: %w", err)
	}
	return allowed, nil
}

func (r *Repository) Roles(ctx context.Context) ([]Role, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT r.id,r.name,r.description,p.name FROM roles r LEFT JOIN role_has_permissions rp ON rp.role_id=r.id LEFT JOIN permissions p ON p.id=rp.permission_id ORDER BY r.name,p.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Role{}
	index := map[uint64]int{}
	for rows.Next() {
		var id uint64
		var name string
		var desc, perm sql.NullString
		if err = rows.Scan(&id, &name, &desc, &perm); err != nil {
			return nil, err
		}
		i, ok := index[id]
		if !ok {
			var d *string
			if desc.Valid {
				v := desc.String
				d = &v
			}
			result = append(result, Role{ID: id, Name: name, Description: d, Permissions: []string{}})
			i = len(result) - 1
			index[id] = i
		}
		if perm.Valid {
			result[i].Permissions = append(result[i].Permissions, perm.String)
		}
	}
	return result, rows.Err()
}
func (r *Repository) Permissions(ctx context.Context) ([]Permission, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,name,description FROM permissions ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Permission{}
	for rows.Next() {
		var p Permission
		if err = rows.Scan(&p.ID, &p.Name, &p.Description); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (r *Repository) CreateRole(ctx context.Context, actor uint64, name string, description *string) (Role, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Role{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO roles(name,guard_name,description) VALUES(?,'web',?)`, name, description)
	if err != nil {
		return Role{}, err
	}
	id, _ := res.LastInsertId()
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'roles.create','Role',?,JSON_OBJECT('name',?))`, actor, id, name); err != nil {
		return Role{}, err
	}
	if err = tx.Commit(); err != nil {
		return Role{}, err
	}
	return Role{ID: uint64(id), Name: name, Description: description, Permissions: []string{}}, nil
}
func (r *Repository) UpdateRole(ctx context.Context, actor, id uint64, description *string, permissionIDs []uint64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var name string
	if err = tx.QueryRowContext(ctx, `SELECT name FROM roles WHERE id=? FOR UPDATE`, id).Scan(&name); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if name == "super_admin" {
		return ErrProtected
	}
	if _, err = tx.ExecContext(ctx, `UPDATE roles SET description=? WHERE id=?`, description, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM role_has_permissions WHERE role_id=?`, id); err != nil {
		return err
	}
	for _, permissionID := range uniqueIDs(permissionIDs) {
		res, e := tx.ExecContext(ctx, `INSERT INTO role_has_permissions(role_id,permission_id) SELECT ?,id FROM permissions WHERE id=?`, id, permissionID)
		if e != nil {
			return e
		}
		rows, _ := res.RowsAffected()
		if rows != 1 {
			return ErrNotFound
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'roles.update','Role',?,JSON_OBJECT('name',?,'permissions_count',?))`, actor, id, name, len(uniqueIDs(permissionIDs))); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repository) CreatePermission(ctx context.Context, actor uint64, name string, description *string) (Permission, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Permission{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO permissions(name,guard_name,description) VALUES(?,'web',?)`, name, description)
	if err != nil {
		return Permission{}, err
	}
	id, _ := res.LastInsertId()
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'permissions.create','Permission',?,JSON_OBJECT('name',?))`, actor, id, name); err != nil {
		return Permission{}, err
	}
	if err = tx.Commit(); err != nil {
		return Permission{}, err
	}
	return Permission{ID: uint64(id), Name: name, Description: description}, nil
}
func (r *Repository) DirectPermissions(ctx context.Context, userID uint64) ([]uint64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT permission_id FROM model_has_permissions WHERE model_type='User' AND model_id=? ORDER BY permission_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []uint64{}
	for rows.Next() {
		var id uint64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
func (r *Repository) SetDirectPermissions(ctx context.Context, actor, userID uint64, ids []uint64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=?)`, userID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM model_has_permissions WHERE model_type='User' AND model_id=?`, userID); err != nil {
		return err
	}
	for _, id := range uniqueIDs(ids) {
		res, e := tx.ExecContext(ctx, `INSERT INTO model_has_permissions(permission_id,model_type,model_id) SELECT id,'User',? FROM permissions WHERE id=?`, userID, id)
		if e != nil {
			return e
		}
		rows, _ := res.RowsAffected()
		if rows != 1 {
			return ErrNotFound
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'users.permissions','User',?,JSON_OBJECT('permissions_count',?))`, actor, userID, len(uniqueIDs(ids))); err != nil {
		return err
	}
	return tx.Commit()
}
func uniqueIDs(ids []uint64) []uint64 {
	seen := map[uint64]bool{}
	out := []uint64{}
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
func normalizeName(v string) string { return strings.ToLower(strings.TrimSpace(v)) }
