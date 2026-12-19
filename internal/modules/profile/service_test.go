package profile

import (
	"context"
	"errors"
	"strings"
	"testing"

	"company-chat/internal/platform/security"
)

type fakeStore struct {
	profile Profile
	hash    string
	changed string
	revoked uint64
}

func (f *fakeStore) Get(context.Context, uint64) (Profile, string, error) {
	return f.profile, f.hash, nil
}
func (f *fakeStore) Update(_ context.Context, _ uint64, r UpdateRequest) (Profile, error) {
	f.profile.Name = r.Name
	return f.profile, nil
}
func (f *fakeStore) ChangePassword(_ context.Context, _, _ uint64, h string) error {
	f.changed = h
	return nil
}
func (f *fakeStore) Sessions(context.Context, uint64, uint64) ([]Session, error) { return nil, nil }
func (f *fakeStore) RevokeSession(_ context.Context, _ uint64, id uint64) error {
	f.revoked = id
	return nil
}
func (f *fakeStore) SetAvatar(context.Context, uint64, string) (string, error) { return "", nil }
func TestChangePassword(t *testing.T) {
	hash, _ := security.HashPassword("Current-Password-42")
	f := &fakeStore{hash: hash}
	err := NewService(f).ChangePassword(context.Background(), 1, 2, "Current-Password-42", "Abc123")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f.changed, "$argon2id$") {
		t.Fatal("new password not hashed")
	}
}

func TestProfileAvatarURL(t *testing.T) {
	path := "avatars/example.jpg"
	for _, avatar := range []*string{nil, &path} {
		s := NewService(&fakeStore{profile: Profile{Name: "Staff", AvatarPath: avatar}})
		p, err := s.Get(context.Background(), 1)
		if err != nil {
			t.Fatal(err)
		}
		if avatar == nil && p.AvatarURL != nil {
			t.Fatal("unexpected avatar URL")
		}
		if avatar != nil && (p.AvatarURL == nil || *p.AvatarURL != "/api/v1/profile/avatar") {
			t.Fatal("missing authenticated avatar URL")
		}
		p, err = s.Update(context.Background(), 1, UpdateRequest{Name: "Staff Baru"})
		if err != nil || (avatar != nil && p.AvatarURL == nil) {
			t.Fatal("update must retain avatar URL")
		}
	}
}
func TestChangePasswordRejectsWrongCurrent(t *testing.T) {
	hash, _ := security.HashPassword("Current-Password-42")
	err := NewService(&fakeStore{hash: hash}).ChangePassword(context.Background(), 1, 2, "wrong-password", "Abc123")
	if !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("got %v", err)
	}
}
