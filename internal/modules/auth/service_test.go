package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"company-chat/internal/platform/security"
)

type fakeRepository struct {
	user        User
	findErr     error
	session     Session
	sessionUser User
	activeHash  string
	createdHash string
	revokedHash string
	rotatedOld  string
	rotatedNew  string
}

func (f *fakeRepository) FindUserByIdentity(context.Context, string) (User, error) {
	return f.user, f.findErr
}
func (f *fakeRepository) CreateSession(_ context.Context, _ uint64, hash string, _ SessionMeta, _ time.Time) error {
	f.createdHash = hash
	return nil
}
func (f *fakeRepository) FindActiveSession(_ context.Context, hash string) (Session, User, error) {
	if f.activeHash != "" && hash != f.activeHash {
		return Session{}, User{}, ErrNotFound
	}
	if f.findErr != nil {
		return Session{}, User{}, f.findErr
	}
	return f.session, f.sessionUser, nil
}
func (f *fakeRepository) RotateSession(_ context.Context, oldHash, newHash string, _ SessionMeta, _ time.Time) error {
	if oldHash != f.activeHash {
		return ErrNotFound
	}
	f.rotatedOld = oldHash
	f.rotatedNew = newHash
	return nil
}
func (f *fakeRepository) RevokeSession(_ context.Context, hash string) error {
	f.revokedHash = hash
	return nil
}

func testUser(t *testing.T, active bool) User {
	t.Helper()
	hash, err := security.HashPassword("Correct-Horse-42")
	if err != nil {
		t.Fatal(err)
	}
	return User{ID: 7, EmployeeCode: "EMP007", Name: "Test User", Email: "test@example.com", PasswordHash: hash, IsActive: active}
}

func TestLoginSuccess(t *testing.T) {
	repo := &fakeRepository{user: testUser(t, true)}
	svc := NewService(repo, time.Hour)
	result, err := svc.Login(context.Background(), LoginRequest{Identity: "test@example.com", Password: "Correct-Horse-42"}, SessionMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if result.AccessToken == "" || repo.createdHash == "" {
		t.Fatal("session token not created")
	}
	if result.User.PasswordHash != "" {
		t.Fatal("password hash leaked")
	}
}
func TestLoginWrongPassword(t *testing.T) {
	repo := &fakeRepository{user: testUser(t, true)}
	svc := NewService(repo, time.Hour)
	_, err := svc.Login(context.Background(), LoginRequest{Identity: "EMP007", Password: "wrong-password"}, SessionMeta{})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("got %v", err)
	}
}
func TestLoginInactiveAccount(t *testing.T) {
	repo := &fakeRepository{user: testUser(t, false)}
	svc := NewService(repo, time.Hour)
	_, err := svc.Login(context.Background(), LoginRequest{Identity: "EMP007", Password: "Correct-Horse-42"}, SessionMeta{})
	if !errors.Is(err, ErrInactiveAccount) {
		t.Fatalf("got %v", err)
	}
}
func TestExpiredSessionRejected(t *testing.T) {
	repo := &fakeRepository{findErr: ErrNotFound}
	svc := NewService(repo, time.Hour)
	_, _, err := svc.Authenticate(context.Background(), "long-enough-session-token-value-123456789")
	if !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("got %v", err)
	}
}
func TestRefreshRotatesSession(t *testing.T) {
	old := "long-enough-session-token-value-123456789"
	repo := &fakeRepository{activeHash: hashToken(old), session: Session{ID: 1, UserID: 7}, sessionUser: testUser(t, true)}
	svc := NewService(repo, time.Hour)
	next, _, err := svc.Refresh(context.Background(), old, SessionMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if next == old || repo.rotatedOld == "" || repo.rotatedNew == "" {
		t.Fatal("token was not rotated")
	}
}
func TestLogoutRevokesSession(t *testing.T) {
	token := "long-enough-session-token-value-123456789"
	repo := &fakeRepository{}
	svc := NewService(repo, time.Hour)
	if err := svc.Logout(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if repo.revokedHash != hashToken(token) {
		t.Fatal("wrong token revoked")
	}
}
