package rbac

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

var (
	ErrInvalid   = errors.New("invalid RBAC data")
	ErrNotFound  = errors.New("RBAC record not found")
	ErrProtected = errors.New("protected RBAC record")
)
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]{1,119}$`)

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }
func (s *Service) HasPermission(ctx context.Context, userID uint64, p string) (bool, error) {
	return s.repo.HasPermission(ctx, userID, p)
}
func (s *Service) HasRole(ctx context.Context, userID uint64, r string) (bool, error) {
	return s.repo.HasRole(ctx, userID, r)
}
func (s *Service) Roles(ctx context.Context) ([]Role, error) { return s.repo.Roles(ctx) }
func (s *Service) Permissions(ctx context.Context) ([]Permission, error) {
	return s.repo.Permissions(ctx)
}
func (s *Service) CreateRole(ctx context.Context, actor uint64, r CreateRoleRequest) (Role, error) {
	r.Name = normalizeName(r.Name)
	trim(&r.Description)
	if !namePattern.MatchString(r.Name) {
		return Role{}, ErrInvalid
	}
	return s.repo.CreateRole(ctx, actor, r.Name, r.Description)
}
func (s *Service) UpdateRole(ctx context.Context, actor, id uint64, r UpdateRoleRequest) error {
	trim(&r.Description)
	return s.repo.UpdateRole(ctx, actor, id, r.Description, r.Permissions)
}
func (s *Service) CreatePermission(ctx context.Context, actor uint64, r SavePermissionRequest) (Permission, error) {
	r.Name = normalizeName(r.Name)
	trim(&r.Description)
	if !namePattern.MatchString(r.Name) || !strings.Contains(r.Name, ".") {
		return Permission{}, ErrInvalid
	}
	return s.repo.CreatePermission(ctx, actor, r.Name, r.Description)
}
func (s *Service) DirectPermissions(ctx context.Context, userID uint64) ([]uint64, error) {
	return s.repo.DirectPermissions(ctx, userID)
}
func (s *Service) SetDirectPermissions(ctx context.Context, actor, userID uint64, ids []uint64) error {
	if actor == userID {
		return ErrInvalid
	}
	return s.repo.SetDirectPermissions(ctx, actor, userID, ids)
}
func trim(p **string) {
	if *p != nil {
		v := strings.TrimSpace(**p)
		*p = &v
	}
}
