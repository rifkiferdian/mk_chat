package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrNotFound     = errors.New("user not found")
	ErrRoleNotFound = errors.New("role not found")
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

const userSelect = `SELECT u.id,u.department_id,d.name,u.employee_code,u.name,COALESCE(u.email,''),u.phone,u.job_title,u.bio,u.is_active,u.activated_at IS NOT NULL,COALESCE(r.name,'staff'),u.last_seen_at,u.created_at FROM users u LEFT JOIN departments d ON d.id=u.department_id LEFT JOIN model_has_roles mhr ON mhr.model_type='User' AND mhr.model_id=u.id LEFT JOIN roles r ON r.id=mhr.role_id`

func scanUser(s interface{ Scan(...any) error }) (User, error) {
	var u User
	err := s.Scan(&u.ID, &u.DepartmentID, &u.DepartmentName, &u.EmployeeCode, &u.Name, &u.Email, &u.Phone, &u.JobTitle, &u.Bio, &u.IsActive, &u.Activated, &u.Role, &u.LastSeenAt, &u.CreatedAt)
	return u, err
}
func (r *Repository) List(ctx context.Context, q string, departmentID uint64, active *bool, before uint64, limit int) (Page, error) {
	var av any
	if active != nil {
		av = *active
	}
	rows, err := r.db.QueryContext(ctx, userSelect+` WHERE (?='' OR u.name LIKE CONCAT('%',?,'%') OR u.email LIKE CONCAT('%',?,'%') OR u.employee_code LIKE CONCAT('%',?,'%')) AND (?=0 OR u.department_id=?) AND (? IS NULL OR u.is_active=?) AND (?=0 OR u.id<?) GROUP BY u.id ORDER BY u.id DESC LIMIT ?`, q, q, q, q, departmentID, departmentID, av, av, before, before, limit+1)
	if err != nil {
		return Page{}, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()
	items := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return Page{}, err
		}
		items = append(items, u)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	if err = rows.Close(); err != nil {
		return Page{}, err
	}
	page := Page{Items: items}
	if len(items) > limit {
		page.HasMore = true
		page.Items = items[:limit]
		page.NextCursor = page.Items[len(page.Items)-1].ID
	}
	if err = r.attachOutlets(ctx, page.Items); err != nil {
		return Page{}, err
	}
	return page, nil
}
func (r *Repository) Get(ctx context.Context, id uint64) (User, error) {
	u, err := scanUser(r.db.QueryRowContext(ctx, userSelect+` WHERE u.id=? GROUP BY u.id`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return u, err
	}
	items := []User{u}
	if err = r.attachOutlets(ctx, items); err != nil {
		return User{}, err
	}
	return items[0], nil
}
func (r *Repository) Options(ctx context.Context) ([]Option, []Option, error) {
	deps, err := queryOptions(ctx, r.db, `SELECT id,name FROM departments WHERE is_active=1 ORDER BY name`)
	if err != nil {
		return nil, nil, err
	}
	roles, err := queryOptions(ctx, r.db, `SELECT id,name FROM roles ORDER BY name`)
	return deps, roles, err
}
func queryOptions(ctx context.Context, db *sql.DB, q string) ([]Option, error) {
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Option{}
	for rows.Next() {
		var o Option
		if err = rows.Scan(&o.ID, &o.Name); err != nil {
			return nil, err
		}
		result = append(result, o)
	}
	return result, rows.Err()
}
func (r *Repository) Create(ctx context.Context, req CreateRequest, passwordHash string, actor uint64) (User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	var activatedAt any
	if !req.Invitation {
		activatedAt = time.Now()
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO users(department_id,employee_code,name,email,password_hash,phone,job_title,bio,is_active,activated_at) VALUES(?,?,?,NULLIF(?,''),?,?,?,?,1,?)`, req.DepartmentID, req.EmployeeCode, req.Name, req.Email, passwordHash, req.Phone, req.JobTitle, req.Bio, activatedAt)
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	id, _ := res.LastInsertId()
	if req.OutletIDs != nil {
		if err = syncUserOutlets(ctx, tx, uint64(id), actor, *req.OutletIDs); err != nil {
			return User{}, err
		}
	}
	if err = assignRole(ctx, tx, uint64(id), req.Role); err != nil {
		return User{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'users.create','User',?,JSON_OBJECT('employee_code',?,'email',?,'role',?))`, actor, id, req.EmployeeCode, req.Email, req.Role)
	if err != nil {
		return User{}, err
	}
	if err = tx.Commit(); err != nil {
		return User{}, err
	}
	return r.Get(ctx, uint64(id))
}
func (r *Repository) Update(ctx context.Context, id, actor uint64, req UpdateRequest) (User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE users SET department_id=?,employee_code=?,name=?,email=NULLIF(?,''),phone=?,job_title=?,bio=? WHERE id=?`, req.DepartmentID, req.EmployeeCode, req.Name, req.Email, req.Phone, req.JobTitle, req.Bio, id)
	if err != nil {
		return User{}, fmt.Errorf("update user: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=?)`, id).Scan(&exists); err != nil {
			return User{}, err
		}
		if !exists {
			return User{}, ErrNotFound
		}
	}
	if req.OutletIDs != nil {
		if err = syncUserOutlets(ctx, tx, id, actor, *req.OutletIDs); err != nil {
			return User{}, err
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM model_has_roles WHERE model_type='User' AND model_id=?`, id); err != nil {
		return User{}, err
	}
	if err = assignRole(ctx, tx, id, req.Role); err != nil {
		return User{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'users.update','User',?,JSON_OBJECT('employee_code',?,'email',?,'role',?))`, actor, id, req.EmployeeCode, req.Email, req.Role)
	if err != nil {
		return User{}, err
	}
	if err = tx.Commit(); err != nil {
		return User{}, err
	}
	return r.Get(ctx, id)
}
func assignRole(ctx context.Context, tx *sql.Tx, userID uint64, role string) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO model_has_roles(role_id,model_type,model_id) SELECT id,'User',? FROM roles WHERE name=? AND guard_name='web'`, userID, role)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows != 1 {
		return ErrRoleNotFound
	}
	return nil
}
func (r *Repository) SetStatus(ctx context.Context, id, actor uint64, active bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE users SET is_active=? WHERE id=?`, active, id)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=?)`, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
	}
	if !active {
		if _, err = tx.ExecContext(ctx, `UPDATE user_sessions SET revoked_at=COALESCE(revoked_at,NOW(3)) WHERE user_id=?`, id); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'users.status','User',?,JSON_OBJECT('is_active',?))`, actor, id, active)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repository) ResetPassword(ctx context.Context, id, actor uint64, hash string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=?`, hash, id)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, `UPDATE user_sessions SET revoked_at=COALESCE(revoked_at,NOW(3)) WHERE user_id=?`, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'users.reset_password','User',?,JSON_OBJECT())`, actor, id)
	if err != nil {
		return err
	}
	return tx.Commit()
}
