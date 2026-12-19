package users

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeStore struct {
	created   CreateRequest
	hash      string
	statusID  uint64
	active    bool
	resetHash string
}

func (f *fakeStore) List(context.Context, string, uint64, *bool, uint64, int) (Page, error) {
	return Page{}, nil
}
func (f *fakeStore) Get(context.Context, uint64) (User, error)           { return User{}, nil }
func (f *fakeStore) Options(context.Context) ([]Option, []Option, error) { return nil, nil, nil }
func (f *fakeStore) Create(_ context.Context, r CreateRequest, h string, _ uint64) (User, error) {
	f.created = r
	f.hash = h
	return User{EmployeeCode: r.EmployeeCode}, nil
}
func (f *fakeStore) Update(context.Context, uint64, uint64, UpdateRequest) (User, error) {
	return User{}, nil
}
func (f *fakeStore) SetStatus(_ context.Context, id, _ uint64, a bool) error {
	f.statusID = id
	f.active = a
	return nil
}
func (f *fakeStore) ResetPassword(_ context.Context, _ uint64, _ uint64, h string) error {
	f.resetHash = h
	return nil
}
func TestCreateNormalizesAndHashesPassword(t *testing.T) {
	f := &fakeStore{}
	s := NewService(f)
	u, err := s.Create(context.Background(), CreateRequest{EmployeeCode: " emp01 ", Name: " Test User ", Email: " TEST@EXAMPLE.COM ", Password: "Abc123", Role: "staff"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if u.EmployeeCode != "EMP01" || f.created.Email != "test@example.com" || !strings.HasPrefix(f.hash, "$argon2id$") {
		t.Fatalf("unexpected create: %#v hash=%q", f.created, f.hash)
	}
}
func TestCreateWithoutEmailUsesInvitation(t *testing.T) {
	f := &fakeStore{}
	_, err := NewService(f).Create(context.Background(), CreateRequest{EmployeeCode: "EMP02", Name: "Staff Baru", Role: "staff"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if f.created.Email != "" || !f.created.Invitation || !strings.HasPrefix(f.hash, "$argon2id$") {
		t.Fatalf("unexpected invitation account: %#v", f.created)
	}
}
func TestCannotDeactivateSelf(t *testing.T) {
	err := NewService(&fakeStore{}).SetStatus(context.Background(), 7, 7, false)
	if !errors.Is(err, ErrSelfDeactivate) {
		t.Fatalf("got %v", err)
	}
}
func TestCanActivateSelf(t *testing.T) {
	f := &fakeStore{}
	err := NewService(f).SetStatus(context.Background(), 7, 7, true)
	if err != nil || !f.active {
		t.Fatalf("err=%v active=%v", err, f.active)
	}
}
func TestResetRejectsWeakPassword(t *testing.T) {
	err := NewService(&fakeStore{}).ResetPassword(context.Background(), 2, 1, "short")
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v", err)
	}
}

func TestResetRejectsNonAlphanumericPassword(t *testing.T) {
	err := NewService(&fakeStore{}).ResetPassword(context.Background(), 2, 1, "Abc123!")
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v", err)
	}
}
