package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrNotFound = errors.New("not found")

type Repository interface {
	FindUserByIdentity(context.Context, string) (User, error)
	CreateSession(context.Context, uint64, string, SessionMeta, time.Time) error
	FindActiveSession(context.Context, string) (Session, User, error)
	RotateSession(context.Context, string, string, SessionMeta, time.Time) error
	RevokeSession(context.Context, string) error
}

type SQLRepository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db: db} }

func (r *SQLRepository) FindUserByIdentity(ctx context.Context, identity string) (User, error) {
	var u User
	err := r.db.QueryRowContext(ctx, `SELECT id,department_id,employee_code,name,COALESCE(email,''),password_hash,avatar_path,job_title,is_active,last_seen_at FROM users WHERE (email = ? OR employee_code = ?) AND activated_at IS NOT NULL LIMIT 1`, strings.ToLower(identity), identity).Scan(&u.ID, &u.DepartmentID, &u.EmployeeCode, &u.Name, &u.Email, &u.PasswordHash, &u.AvatarPath, &u.JobTitle, &u.IsActive, &u.LastSeenAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find user: %w", err)
	}
	return u, nil
}

func (r *SQLRepository) CreateSession(ctx context.Context, userID uint64, tokenHash string, meta SessionMeta, expires time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT INTO user_sessions(user_id,token_hash,device_name,ip_address,user_agent,expires_at) VALUES(?,?,?,?,?,?)", userID, tokenHash, meta.DeviceName, meta.IPAddress, meta.UserAgent, expires); err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata,ip_address) VALUES(?,'auth.login','User',?,JSON_OBJECT('device',?),?)", userID, userID, meta.DeviceName, meta.IPAddress); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *SQLRepository) RecordLoginFailure(ctx context.Context, identity, ip string) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO audit_logs(action,entity_type,metadata,ip_address) VALUES('auth.login_failed','User',JSON_OBJECT('identity',?),?)", identity, ip)
	return err
}
func (r *SQLRepository) FindActiveSession(ctx context.Context, tokenHash string) (Session, User, error) {
	var s Session
	var u User
	err := r.db.QueryRowContext(ctx, `SELECT s.id,s.user_id,s.expires_at,s.revoked_at,u.id,u.department_id,u.employee_code,u.name,COALESCE(u.email,''),u.avatar_path,u.job_title,u.is_active,u.last_seen_at FROM user_sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.revoked_at IS NULL AND s.expires_at>NOW(3) AND u.is_active=1 AND u.activated_at IS NOT NULL LIMIT 1`, tokenHash).Scan(&s.ID, &s.UserID, &s.ExpiresAt, &s.RevokedAt, &u.ID, &u.DepartmentID, &u.EmployeeCode, &u.Name, &u.Email, &u.AvatarPath, &u.JobTitle, &u.IsActive, &u.LastSeenAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, User{}, ErrNotFound
	}
	if err != nil {
		return Session{}, User{}, fmt.Errorf("find session: %w", err)
	}
	return s, u, nil
}

func (r *SQLRepository) RotateSession(ctx context.Context, oldHash, newHash string, meta SessionMeta, expires time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin rotate session: %w", err)
	}
	defer tx.Rollback()
	var sessionID, userID uint64
	err = tx.QueryRowContext(ctx, `SELECT id,user_id FROM user_sessions WHERE token_hash=? AND revoked_at IS NULL AND expires_at>NOW(3) FOR UPDATE`, oldHash).Scan(&sessionID, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock session: %w", err)
	}
	result, err := tx.ExecContext(ctx, `UPDATE user_sessions SET revoked_at=NOW(3) WHERE id=? AND revoked_at IS NULL`, sessionID)
	if err != nil {
		return fmt.Errorf("revoke old session: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows != 1 {
		return ErrNotFound
	}
	newSession, err := tx.ExecContext(ctx, `INSERT INTO user_sessions(user_id,token_hash,device_name,ip_address,user_agent,expires_at) VALUES(?,?,?,?,?,?)`, userID, newHash, meta.DeviceName, meta.IPAddress, meta.UserAgent, expires)
	if err != nil {
		return fmt.Errorf("create rotated session: %w", err)
	}
	newID, err := newSession.LastInsertId()
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE push_deliveries SET session_id=? WHERE session_id=? AND user_id=? AND completed_at IS NULL`, newID, sessionID, userID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE push_devices SET session_id=? WHERE session_id=? AND user_id=?`, newID, sessionID, userID); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit rotate session: %w", err)
	}
	return nil
}

func (r *SQLRepository) RevokeSession(ctx context.Context, tokenHash string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var userID uint64
	err = tx.QueryRowContext(ctx, "SELECT user_id FROM user_sessions WHERE token_hash=? AND revoked_at IS NULL FOR UPDATE", tokenHash).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE user_sessions SET revoked_at=NOW(3) WHERE token_hash=?", tokenHash); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'auth.logout','User',?,JSON_OBJECT())", userID, userID); err != nil {
		return err
	}
	return tx.Commit()
}
