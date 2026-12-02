package departments

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	saved     SaveRequest
	deleted   uint64
	deleteErr error
}

func (f *fakeStore) List(context.Context, string, *bool) ([]Department, error) { return nil, nil }
func (f *fakeStore) Create(_ context.Context, r SaveRequest, _ uint64) (Department, error) {
	f.saved = r
	return Department{Code: r.Code, Name: r.Name}, nil
}
func (f *fakeStore) Update(_ context.Context, id, _ uint64, r SaveRequest) (Department, error) {
	f.saved = r
	return Department{ID: id, Code: r.Code}, nil
}
func (f *fakeStore) Delete(_ context.Context, id, _ uint64) error { f.deleted = id; return f.deleteErr }
func TestCreateNormalizesDepartment(t *testing.T) {
	f := &fakeStore{}
	s := NewService(f)
	description := "  Main office  "
	d, err := s.Create(context.Background(), SaveRequest{Code: " hrd ", Name: " Human Resources ", Description: &description}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if d.Code != "HRD" || f.saved.Name != "Human Resources" || *f.saved.Description != "Main office" {
		t.Fatalf("not normalized: %#v", f.saved)
	}
}
func TestCreateRejectsInvalidCode(t *testing.T) {
	_, err := NewService(&fakeStore{}).Create(context.Background(), SaveRequest{Code: "!", Name: "Valid"}, 1)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v", err)
	}
}
func TestDeletePropagatesInUse(t *testing.T) {
	f := &fakeStore{deleteErr: ErrInUse}
	err := NewService(f).Delete(context.Background(), 2, 1)
	if !errors.Is(err, ErrInUse) {
		t.Fatalf("got %v", err)
	}
}
