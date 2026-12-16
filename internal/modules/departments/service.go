package departments

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
)

var ErrInvalid = errors.New("invalid department data")
var codePattern = regexp.MustCompile(`^[A-Z0-9_-]{2,30}$`)

type Store interface {
	List(context.Context, string, *bool) ([]Department, error)
	Create(context.Context, SaveRequest, uint64) (Department, error)
	Update(context.Context, uint64, uint64, SaveRequest) (Department, error)
	Delete(context.Context, uint64, uint64) error
}
type Service struct{ repo Store }

func NewService(repo Store) *Service { return &Service{repo: repo} }
func (s *Service) List(ctx context.Context, q string, active *bool) ([]Department, error) {
	return s.repo.List(ctx, strings.TrimSpace(q), active)
}
func (s *Service) Create(ctx context.Context, req SaveRequest, actor uint64) (Department, error) {
	normalize(&req)
	if req.Code == "" {
		var value [8]byte
		if _, err := rand.Read(value[:]); err != nil {
			return Department{}, err
		}
		req.Code = "DEP-" + strings.ToUpper(hex.EncodeToString(value[:]))
	}
	if !valid(req) {
		return Department{}, ErrInvalid
	}
	return s.repo.Create(ctx, req, actor)
}
func (s *Service) Update(ctx context.Context, id, actor uint64, req SaveRequest) (Department, error) {
	normalize(&req)
	if !valid(req) {
		return Department{}, ErrInvalid
	}
	return s.repo.Update(ctx, id, actor, req)
}
func (s *Service) Delete(ctx context.Context, id, actor uint64) error {
	return s.repo.Delete(ctx, id, actor)
}
func normalize(r *SaveRequest) {
	r.Code = strings.ToUpper(strings.TrimSpace(r.Code))
	r.Name = strings.TrimSpace(r.Name)
	if r.Description != nil {
		v := strings.TrimSpace(*r.Description)
		r.Description = &v
	}
}
func valid(r SaveRequest) bool {
	return codePattern.MatchString(r.Code) && len(r.Name) >= 2 && len(r.Name) <= 120
}
