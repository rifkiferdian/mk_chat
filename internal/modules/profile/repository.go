package profile

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var ErrNotFound = errors.New("profile not found")

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }
func (r *Repository) Get(ctx context.Context, id uint64) (Profile, string, error) {
	var p Profile
	var hash string
	err := r.db.QueryRowContext(ctx, `SELECT u.id,u.employee_code,u.name,COALESCE(u.email,''),u.phone,u.job_title,u.bio,u.avatar_path,d.name,u.password_hash FROM users u LEFT JOIN departments d ON d.id=u.department_id WHERE u.id=?`, id).Scan(&p.ID, &p.EmployeeCode, &p.Name, &p.Email, &p.Phone, &p.JobTitle, &p.Bio, &p.AvatarPath, &p.Department, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return Profile{}, "", ErrNotFound
	}
	if err != nil {
		return Profile{}, "", fmt.Errorf("get profile: %w", err)
	}
	p.Roles, err = r.names(ctx, `SELECT r.name FROM roles r JOIN model_has_roles m ON m.role_id=r.id WHERE m.model_type='User' AND m.model_id=? ORDER BY r.name`, id)
	if err != nil {
		return Profile{}, "", fmt.Errorf("get profile roles: %w", err)
	}
	p.Permissions, err = r.names(ctx, `SELECT DISTINCT p.name FROM permissions p LEFT JOIN model_has_permissions mp ON mp.permission_id=p.id AND mp.model_type='User' AND mp.model_id=? LEFT JOIN role_has_permissions rp ON rp.permission_id=p.id LEFT JOIN model_has_roles mr ON mr.role_id=rp.role_id AND mr.model_type='User' AND mr.model_id=? WHERE mp.model_id IS NOT NULL OR mr.model_id IS NOT NULL ORDER BY p.name`, id, id)
	if err != nil {
		return Profile{}, "", fmt.Errorf("get profile permissions: %w", err)
	}
	return p, hash, nil
}
func (r *Repository) names(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if err = rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *Repository) Update(ctx context.Context, id uint64, req UpdateRequest) (Profile, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Profile{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE users SET name=?,phone=COALESCE(?,phone),job_title=COALESCE(?,job_title),bio=COALESCE(?,bio) WHERE id=?`, req.Name, req.Phone, req.JobTitle, req.Bio, id)
	if err != nil {
		return Profile{}, err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=?)`, id).Scan(&exists); err != nil {
			return Profile{}, err
		}
		if !exists {
			return Profile{}, ErrNotFound
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'profile.update','User',?,JSON_OBJECT())`, id, id); err != nil {
		return Profile{}, err
	}
	if err = tx.Commit(); err != nil {
		return Profile{}, err
	}
	p, _, err := r.Get(ctx, id)
	return p, err
}
func (r *Repository) ChangePassword(ctx context.Context, userID, currentSessionID uint64, hash string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=?`, hash, userID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE user_sessions SET revoked_at=COALESCE(revoked_at,NOW(3)) WHERE user_id=? AND id<>?`, userID, currentSessionID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'profile.change_password','User',?,JSON_OBJECT())`, userID, userID); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repository) Sessions(ctx context.Context, userID, currentID uint64) ([]Session, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,device_name,ip_address,user_agent,expires_at,created_at,id=? FROM user_sessions WHERE user_id=? AND revoked_at IS NULL AND expires_at>NOW(3) ORDER BY created_at DESC`, currentID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var s Session
		if err = rows.Scan(&s.ID, &s.DeviceName, &s.IPAddress, &s.UserAgent, &s.ExpiresAt, &s.CreatedAt, &s.IsCurrent); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
func (r *Repository) RevokeSession(ctx context.Context, userID, sessionID uint64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE user_sessions SET revoked_at=COALESCE(revoked_at,NOW(3)) WHERE id=? AND user_id=? AND revoked_at IS NULL", sessionID, userID)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'profile.revoke_session','User',?,JSON_OBJECT('session_id',?))", userID, userID, sessionID); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repository) SetAvatar(ctx context.Context, userID uint64, path string) (string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var old sql.NullString
	if err = tx.QueryRowContext(ctx, `SELECT avatar_path FROM users WHERE id=? FOR UPDATE`, userID).Scan(&old); errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET avatar_path=? WHERE id=?`, path, userID); err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'profile.avatar','User',?,JSON_OBJECT())`, userID, userID); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return old.String, nil
}
