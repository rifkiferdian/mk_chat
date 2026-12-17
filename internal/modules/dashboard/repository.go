package dashboard

import (
	"context"
	"database/sql"
	"fmt"
)

type Repository interface {
	Summary(context.Context, uint64) (ViewModel, error)
}
type SQLRepository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *SQLRepository { return &SQLRepository{db: db} }

func (r *SQLRepository) Summary(ctx context.Context, userID uint64) (ViewModel, error) {
	var vm ViewModel
	err := r.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM users),(SELECT COUNT(*) FROM users WHERE is_active=1),(SELECT COUNT(*) FROM departments WHERE is_active=1),(SELECT COUNT(*) FROM conversations),(SELECT COUNT(*) FROM user_sessions WHERE revoked_at IS NULL AND expires_at>NOW(3))`).Scan(&vm.Stats.TotalUsers, &vm.Stats.ActiveUsers, &vm.Stats.Departments, &vm.Stats.Conversations, &vm.Stats.ActiveSessions)
	if err != nil {
		return ViewModel{}, fmt.Errorf("dashboard statistics: %w", err)
	}
	rows, err := r.db.QueryContext(ctx, `SELECT r.name FROM roles r JOIN model_has_roles mhr ON mhr.role_id=r.id WHERE mhr.model_type='User' AND mhr.model_id=? ORDER BY r.name`, userID)
	if err != nil {
		return ViewModel{}, fmt.Errorf("dashboard roles: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var role string
		if err = rows.Scan(&role); err != nil {
			return ViewModel{}, fmt.Errorf("scan role: %w", err)
		}
		vm.Roles = append(vm.Roles, role)
	}
	if err = rows.Err(); err != nil {
		return ViewModel{}, fmt.Errorf("iterate roles: %w", err)
	}
	if err = rows.Close(); err != nil {
		return ViewModel{}, fmt.Errorf("close role rows: %w", err)
	}
	vm.Permissions, err = r.names(ctx, `SELECT DISTINCT p.name FROM permissions p LEFT JOIN model_has_permissions mp ON mp.permission_id=p.id AND mp.model_type='User' AND mp.model_id=? LEFT JOIN role_has_permissions rp ON rp.permission_id=p.id LEFT JOIN model_has_roles mr ON mr.role_id=rp.role_id AND mr.model_type='User' AND mr.model_id=? WHERE mp.model_id IS NOT NULL OR mr.model_id IS NOT NULL ORDER BY p.name`, userID, userID)
	if err = r.db.QueryRowContext(ctx, `SELECT
 (SELECT COUNT(*) FROM conversation_members cm WHERE cm.user_id=? AND cm.left_at IS NULL),
 (SELECT COUNT(*) FROM conversation_members cm JOIN messages m ON m.conversation_id=cm.conversation_id WHERE cm.user_id=? AND cm.left_at IS NULL AND m.sender_id<>? AND m.deleted_at IS NULL AND m.id>COALESCE(cm.last_read_message_id,0)),
 (SELECT COUNT(*) FROM outlet_members om JOIN outlets o ON o.id=om.outlet_id WHERE om.user_id=? AND o.is_active=1)`, userID, userID, userID, userID).Scan(&vm.Personal.Conversations, &vm.Personal.UnreadMessages, &vm.Personal.Outlets); err != nil {
		return ViewModel{}, fmt.Errorf("dashboard personal statistics: %w", err)
	}
	if err != nil {
		return ViewModel{}, fmt.Errorf("dashboard permissions: %w", err)
	}
	allowed := map[string]bool{}
	for _, permission := range vm.Permissions {
		allowed[permission] = true
	}
	if allowed["users.view"] {
		vm.RecentUsers, _ = r.recentUsers(ctx)
	}
	if allowed["departments.view"] {
		vm.RecentDepartments, _ = r.recentDepartments(ctx)
	}
	if allowed["audit_logs.view"] {
		vm.RecentAudits, _ = r.recentAudits(ctx)
	}
	return vm, nil
}
func (r *SQLRepository) names(ctx context.Context, q string, args ...any) ([]string, error) {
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
func (r *SQLRepository) recentUsers(ctx context.Context) ([]RecentUser, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT name,employee_code,DATE_FORMAT(created_at,'%d %b %Y') FROM users ORDER BY id DESC LIMIT 5`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecentUser{}
	for rows.Next() {
		var v RecentUser
		if err = rows.Scan(&v.Name, &v.EmployeeCode, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *SQLRepository) recentDepartments(ctx context.Context) ([]RecentDepartment, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT name,code,DATE_FORMAT(created_at,'%d %b %Y') FROM departments ORDER BY id DESC LIMIT 5`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecentDepartment{}
	for rows.Next() {
		var v RecentDepartment
		if err = rows.Scan(&v.Name, &v.Code, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *SQLRepository) recentAudits(ctx context.Context) ([]RecentAudit, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT a.action,COALESCE(u.name,'System'),DATE_FORMAT(a.created_at,'%d %b %Y %H:%i') FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_user_id ORDER BY a.id DESC LIMIT 5`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecentAudit{}
	for rows.Next() {
		var v RecentAudit
		if err = rows.Scan(&v.Action, &v.Actor, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
