package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"company-chat/internal/platform/security"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInactiveAccount    = errors.New("inactive account")
	ErrInvalidSession     = errors.New("invalid or expired session")
)

type Service struct {
	repo      Repository
	ttl       time.Duration
	now       func() time.Time
	dummyHash string
}

func NewService(repo Repository, ttl time.Duration) *Service {
	dummy, _ := security.HashPassword("dummy-password-not-valid")
	return &Service{repo: repo, ttl: ttl, now: time.Now, dummyHash: dummy}
}

func (s *Service) Login(ctx context.Context, req LoginRequest, meta SessionMeta) (LoginResponse, error) {
	identity := strings.TrimSpace(req.Identity)
	u, err := s.repo.FindUserByIdentity(ctx, identity)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			_, _ = security.VerifyPassword(req.Password, s.dummyHash)
			return LoginResponse{}, ErrInvalidCredentials
		}
		return LoginResponse{}, err
	}
	ok, verifyErr := security.VerifyPassword(req.Password, u.PasswordHash)
	if verifyErr != nil || !ok {
		return LoginResponse{}, ErrInvalidCredentials
	}
	if !u.IsActive {
		return LoginResponse{}, ErrInactiveAccount
	}
	token, hash, err := newToken()
	if err != nil {
		return LoginResponse{}, err
	}
	expires := s.now().Add(s.ttl)
	if err = s.repo.CreateSession(ctx, u.ID, hash, meta, expires); err != nil {
		return LoginResponse{}, err
	}
	return LoginResponse{User: safeUser(u), AccessToken: token, TokenType: "Bearer", ExpiresIn: int64(s.ttl.Seconds())}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (Session, User, error) {
	if len(token) < 32 {
		return Session{}, User{}, ErrInvalidSession
	}
	session, u, err := s.repo.FindActiveSession(ctx, hashToken(token))
	if err != nil {
		return Session{}, User{}, ErrInvalidSession
	}
	return session, safeUser(u), nil
}

func (s *Service) Refresh(ctx context.Context, oldToken string, meta SessionMeta) (string, int64, error) {
	if _, _, err := s.Authenticate(ctx, oldToken); err != nil {
		return "", 0, err
	}
	token, hash, err := newToken()
	if err != nil {
		return "", 0, err
	}
	if err = s.repo.RotateSession(ctx, hashToken(oldToken), hash, meta, s.now().Add(s.ttl)); err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", 0, ErrInvalidSession
		}
		return "", 0, err
	}
	return token, int64(s.ttl.Seconds()), nil
}

func (s *Service) RecordLoginFailure(ctx context.Context, identity, ip string) {
	if recorder, ok := s.repo.(interface {
		RecordLoginFailure(context.Context, string, string) error
	}); ok {
		_ = recorder.RecordLoginFailure(ctx, identity, ip)
	}
}
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.repo.RevokeSession(ctx, hashToken(token))
}

func newToken() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, hashToken(token), nil
}
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func safeUser(u User) User { u.PasswordHash = ""; return u }
