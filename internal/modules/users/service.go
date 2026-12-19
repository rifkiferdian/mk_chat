package users

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"

	"company-chat/internal/platform/security"
)

var (
	ErrInvalid        = errors.New("invalid user data")
	ErrSelfDeactivate = errors.New("cannot deactivate own account")
)

type Store interface {
	List(context.Context, string, uint64, *bool, uint64, int) (Page, error)
	Get(context.Context, uint64) (User, error)
	Options(context.Context) ([]Option, []Option, error)
	Create(context.Context, CreateRequest, string, uint64) (User, error)
	Update(context.Context, uint64, uint64, UpdateRequest) (User, error)
	SetStatus(context.Context, uint64, uint64, bool) error
	ResetPassword(context.Context, uint64, uint64, string) error
}
type Service struct{ repo Store }

func NewService(repo Store) *Service { return &Service{repo: repo} }
func (s *Service) List(ctx context.Context, q string, dep uint64, active *bool, before uint64, limit int) (Page, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return s.repo.List(ctx, strings.TrimSpace(q), dep, active, before, limit)
}
func (s *Service) Get(ctx context.Context, id uint64) (User, error) { return s.repo.Get(ctx, id) }
func (s *Service) Options(ctx context.Context) ([]Option, []Option, error) {
	return s.repo.Options(ctx)
}
func (s *Service) Create(ctx context.Context, req CreateRequest, actor uint64) (User, error) {
	normalizeCreate(&req)
	if req.OutletIDs != nil {
		ids, err := normalizeOutletIDs(*req.OutletIDs)
		if err != nil {
			return User{}, err
		}
		req.OutletIDs = &ids
	}
	if !valid(req.EmployeeCode, req.Name, req.Email, req.Role) || (req.Password != "" && !security.ValidUserPassword(req.Password)) {
		return User{}, ErrInvalid
	}
	if req.Password == "" {
		req.Invitation = true
		secret := make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return User{}, err
		}
		req.Password = hex.EncodeToString(secret)
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return User{}, ErrInvalid
	}
	return s.repo.Create(ctx, req, hash, actor)
}
func (s *Service) Update(ctx context.Context, id, actor uint64, req UpdateRequest) (User, error) {
	normalizeUpdate(&req)
	if req.OutletIDs != nil {
		ids, err := normalizeOutletIDs(*req.OutletIDs)
		if err != nil {
			return User{}, err
		}
		req.OutletIDs = &ids
	}
	if !valid(req.EmployeeCode, req.Name, req.Email, req.Role) {
		return User{}, ErrInvalid
	}
	return s.repo.Update(ctx, id, actor, req)
}
func (s *Service) SetStatus(ctx context.Context, id, actor uint64, active bool) error {
	if id == actor && !active {
		return ErrSelfDeactivate
	}
	return s.repo.SetStatus(ctx, id, actor, active)
}
func (s *Service) ResetPassword(ctx context.Context, id, actor uint64, password string) error {
	if !security.ValidUserPassword(password) {
		return ErrInvalid
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return ErrInvalid
	}
	return s.repo.ResetPassword(ctx, id, actor, hash)
}
func valid(code, name, email, role string) bool {
	if len(code) < 2 || len(code) > 50 || len(name) < 2 || len(name) > 150 || role == "" {
		return false
	}
	if email == "" {
		return true
	}
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email
}
func normalizeCreate(r *CreateRequest) {
	r.EmployeeCode = strings.ToUpper(strings.TrimSpace(r.EmployeeCode))
	r.Name = strings.TrimSpace(r.Name)
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	r.Role = strings.TrimSpace(r.Role)
	trim(&r.Phone)
	trim(&r.JobTitle)
	trim(&r.Bio)
}
func normalizeUpdate(r *UpdateRequest) {
	r.EmployeeCode = strings.ToUpper(strings.TrimSpace(r.EmployeeCode))
	r.Name = strings.TrimSpace(r.Name)
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	r.Role = strings.TrimSpace(r.Role)
	trim(&r.Phone)
	trim(&r.JobTitle)
	trim(&r.Bio)
}
func trim(p **string) {
	if *p != nil {
		v := strings.TrimSpace(**p)
		*p = &v
	}
}
