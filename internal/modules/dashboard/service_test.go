package dashboard

import (
	"context"
	"testing"
)

type fakeRepo struct {
	vm  ViewModel
	err error
}

func (f fakeRepo) Summary(context.Context, uint64) (ViewModel, error) { return f.vm, f.err }
func TestSummary(t *testing.T) {
	want := ViewModel{Stats: Stats{TotalUsers: 10, ActiveUsers: 9}, Roles: []string{"super_admin"}}
	got, err := NewService(fakeRepo{vm: want}).Summary(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Stats.TotalUsers != 10 || len(got.Roles) != 1 {
		t.Fatalf("unexpected result: %#v", got)
	}
}
