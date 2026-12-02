package departments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var (
	ErrNotFound = errors.New("department not found")
	ErrInUse    = errors.New("department still has staff")
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }
func (r *Repository) List(ctx context.Context, search string, active *bool) ([]Department, error) {
	q := `SELECT d.id,d.code,d.name,d.description,d.is_active,COUNT(u.id),d.created_at,d.updated_at FROM departments d LEFT JOIN users u ON u.department_id=d.id WHERE (?='' OR d.code LIKE CONCAT('%',?,'%') OR d.name LIKE CONCAT('%',?,'%')) AND (? IS NULL OR d.is_active=?) GROUP BY d.id ORDER BY d.name`
	var av any
	if active != nil {
		av = *active
	}
	rows, err := r.db.QueryContext(ctx, q, search, search, search, av, av)
	if err != nil {
		return nil, fmt.Errorf("list departments: %w", err)
	}
	defer rows.Close()
	result := []Department{}
	for rows.Next() {
		var d Department
		if err = rows.Scan(&d.ID, &d.Code, &d.Name, &d.Description, &d.IsActive, &d.StaffCount, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, d)
	}
	return result, rows.Err()
}
func (r *Repository) Create(ctx context.Context, req SaveRequest, actor uint64) (Department, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Department{}, err
	}
	defer tx.Rollback()
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO departments(code,name,description,is_active) VALUES(?,?,?,?)`, req.Code, req.Name, req.Description, active)
	if err != nil {
		return Department{}, fmt.Errorf("create department: %w", err)
	}
	id, _ := res.LastInsertId()
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'departments.create','Department',?,JSON_OBJECT('code',?,'name',?))`, actor, id, req.Code, req.Name)
	if err != nil {
		return Department{}, err
	}
	if err = tx.Commit(); err != nil {
		return Department{}, err
	}
	return r.Get(ctx, uint64(id))
}
func (r *Repository) Get(ctx context.Context, id uint64) (Department, error) {
	var d Department
	err := r.db.QueryRowContext(ctx, `SELECT d.id,d.code,d.name,d.description,d.is_active,COUNT(u.id),d.created_at,d.updated_at FROM departments d LEFT JOIN users u ON u.department_id=d.id WHERE d.id=? GROUP BY d.id`, id).Scan(&d.ID, &d.Code, &d.Name, &d.Description, &d.IsActive, &d.StaffCount, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Department{}, ErrNotFound
	}
	return d, err
}
func (r *Repository) Update(ctx context.Context, id, actor uint64, req SaveRequest) (Department, error) {
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Department{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE departments SET code=?,name=?,description=?,is_active=? WHERE id=?`, req.Code, req.Name, req.Description, active, id)
	if err != nil {
		return Department{}, fmt.Errorf("update department: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM departments WHERE id=?)`, id).Scan(&exists); err != nil {
			return Department{}, err
		}
		if !exists {
			return Department{}, ErrNotFound
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'departments.update','Department',?,JSON_OBJECT('code',?,'name',?,'is_active',?))`, actor, id, req.Code, req.Name, active); err != nil {
		return Department{}, err
	}
	if err = tx.Commit(); err != nil {
		return Department{}, err
	}
	return r.Get(ctx, id)
}
func (r *Repository) Delete(ctx context.Context, id, actor uint64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count uint64
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE department_id=?`, id).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return ErrInUse
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM departments WHERE id=?`, id)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return ErrNotFound
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'departments.delete','Department',?,JSON_OBJECT())`, actor, id)
	if err != nil {
		return err
	}
	return tx.Commit()
}
