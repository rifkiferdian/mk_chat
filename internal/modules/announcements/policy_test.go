package announcements

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestAnnouncementValidation(t *testing.T) {
	for _, req := range []SaveRequest{{Title: "x", Content: "Valid"}, {Title: "Valid", Content: " "}, {Title: strings.Repeat("a", 201), Content: "Valid"}, {Title: "Valid", Content: strings.Repeat("a", 10001)}} {
		if err := validate(&req); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid request accepted: %v", err)
		}
	}
	req := SaveRequest{Title: "  Kabar outlet  ", Content: "  Informasi penting  "}
	if err := validate(&req); err != nil || req.Title != "Kabar outlet" || req.Content != "Informasi penting" {
		t.Fatalf("normalization failed %#v %v", req, err)
	}
}
func TestCentralAndOutletAuthorizationDoNotBypassScope(t *testing.T) {
	ctx := context.Background()
	if err := authorizeScope(ctx, nil, Policy{Global: true}, nil, true); err != nil {
		t.Fatal(err)
	}
	if err := authorizeScope(ctx, nil, Policy{Create: true, Publish: true}, nil, true); !errors.Is(err, ErrForbidden) {
		t.Fatal("outlet HRD could publish globally")
	}
	outlet := uint64(1)
	if err := authorizeScope(ctx, nil, Policy{}, &outlet, true); !errors.Is(err, ErrForbidden) {
		t.Fatal("regular member could publish")
	}
}
func TestMutationsRequireProperCapabilities(t *testing.T) {
	r := NewRepository(nil)
	ctx := context.Background()
	req := SaveRequest{Title: "Valid title", Content: "Valid content", Publish: true}
	if _, err := r.Save(ctx, Policy{}, 0, req); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := r.Save(ctx, Policy{Create: true}, 0, req); !errors.Is(err, ErrForbidden) {
		t.Fatal("publish permission ignored")
	}
	if _, err := r.SaveOutlet(ctx, Policy{}, 0, OutletRequest{Name: "Outlet"}); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	if err := r.Assign(ctx, Policy{}, 1, 2, true, false); !errors.Is(err, ErrForbidden) {
		t.Fatal("local HRD can grant authority")
	}
}
