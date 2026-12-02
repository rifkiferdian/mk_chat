package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"company-chat/internal/config"
	"company-chat/internal/platform/security"
)

var ErrBootstrapUserExists = errors.New("bootstrap user already exists; credentials were not changed")

func BootstrapSuperAdmin(ctx context.Context, db *sql.DB, b config.Bootstrap) error {
	if b.Email == "" {
		return nil
	}
	hash, err := security.HashPassword(b.Password)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin bootstrap: %w", err)
	}
	defer tx.Rollback()
	var exists int
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE email = ? OR employee_code = ?)", strings.ToLower(b.Email), b.EmployeeCode).Scan(&exists); err != nil {
		return fmt.Errorf("check bootstrap user: %w", err)
	}
	if exists == 1 {
		return ErrBootstrapUserExists
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO users (employee_code, name, email, password_hash, is_active) VALUES (?, ?, ?, ?, 1)", b.EmployeeCode, b.Name, strings.ToLower(b.Email), hash)
	if err != nil {
		return fmt.Errorf("insert bootstrap user: %w", err)
	}
	userID, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("bootstrap user id: %w", err)
	}
	result, err = tx.ExecContext(ctx, "INSERT INTO model_has_roles (role_id, model_type, model_id) SELECT id, 'User', ? FROM roles WHERE name = 'super_admin' AND guard_name = 'web'", userID)
	if err != nil {
		return fmt.Errorf("assign super admin: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil || rows != 1 {
		return errors.New("seeded super_admin role not found")
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit bootstrap: %w", err)
	}
	return nil
}
