package profile

import (
	"context"
	"errors"
	"strings"

	"company-chat/internal/platform/security"
)

var (
	ErrInvalid       = errors.New("invalid profile data")
	ErrWrongPassword = errors.New("wrong current password")
)

type Store interface {
	Get(context.Context, uint64) (Profile, string, error)
	Update(context.Context, uint64, UpdateRequest) (Profile, error)
	ChangePassword(context.Context, uint64, uint64, string) error
	Sessions(context.Context, uint64, uint64) ([]Session, error)
	RevokeSession(context.Context, uint64, uint64) error
	SetAvatar(context.Context, uint64, string) (string, error)
}
type Service struct{ repo Store }

func NewService(r Store) *Service { return &Service{repo: r} }
func (s *Service) Get(ctx context.Context, id uint64) (Profile, error) {
	p, _, err := s.repo.Get(ctx, id)
	return withAvatarURL(p), err
}
func (s *Service) Update(ctx context.Context, id uint64, r UpdateRequest) (Profile, error) {
	r.Name = strings.TrimSpace(r.Name)
	trim(&r.Phone)
	trim(&r.JobTitle)
	trim(&r.Bio)
	if len(r.Name) < 2 {
		return Profile{}, ErrInvalid
	}
	p, err := s.repo.Update(ctx, id, r)
	return withAvatarURL(p), err
}

func withAvatarURL(p Profile) Profile {
	p.AvatarURL = nil
	if p.AvatarPath != nil && *p.AvatarPath != "" {
		url := "/api/v1/profile/avatar"
		p.AvatarURL = &url
	}
	return p
}
func (s *Service) ChangePassword(ctx context.Context, userID, sessionID uint64, current, next string) error {
	_, hash, err := s.repo.Get(ctx, userID)
	if err != nil {
		return err
	}
	ok, err := security.VerifyPassword(current, hash)
	if err != nil || !ok {
		return ErrWrongPassword
	}
	if !security.ValidUserPassword(next) {
		return ErrInvalid
	}
	newHash, err := security.HashPassword(next)
	if err != nil {
		return ErrInvalid
	}
	return s.repo.ChangePassword(ctx, userID, sessionID, newHash)
}
func (s *Service) Sessions(ctx context.Context, userID, currentID uint64) ([]Session, error) {
	return s.repo.Sessions(ctx, userID, currentID)
}
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID uint64) error {
	return s.repo.RevokeSession(ctx, userID, sessionID)
}
func (s *Service) SetAvatar(ctx context.Context, userID uint64, path string) (string, error) {
	return s.repo.SetAvatar(ctx, userID, path)
}
func trim(p **string) {
	if *p != nil {
		v := strings.TrimSpace(**p)
		*p = &v
	}
}
