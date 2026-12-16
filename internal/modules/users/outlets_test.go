package users

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

type outletAuthorizer struct{ allowed bool }

func (a outletAuthorizer) HasPermission(_ context.Context, _ uint64, permission string) (bool, error) {
	return permission == "outlets.manage" && a.allowed, nil
}

type outletHandlerStore struct {
	fakeStore
	updated *UpdateRequest
}

func (*outletHandlerStore) Get(context.Context, uint64) (User, error) {
	return User{ID: 2, Role: "staff"}, nil
}
func (f *outletHandlerStore) Update(_ context.Context, id, _ uint64, req UpdateRequest) (User, error) {
	f.updated = &req
	return User{ID: id}, nil
}
func TestStaffOutletAssignmentRequiresSeparatePermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		field   string
		allowed bool
		status  int
	}{{`,"outlet_ids":[1,2]`, false, 403}, {`,"outlet_ids":[]`, false, 403}, {"", false, 200}, {`,"outlet_ids":[1,2]`, true, 200}} {
		store := &outletHandlerStore{}
		handler := NewHandler(NewService(store), config.Config{Database: config.Database{QueryTimeout: time.Second}}, outletAuthorizer{tc.allowed})
		response := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(response)
		ctx.Params = gin.Params{{Key: "id", Value: "2"}}
		ctx.Request = httptest.NewRequest("PATCH", "/api/v1/users/2", strings.NewReader(`{"employee_code":"EMP2","name":"Test User","email":"user@example.test","role":"staff"`+tc.field+`}`))
		ctx.Request.Header.Set("Content-Type", "application/json")
		auth.SetCurrentUser(ctx, auth.User{ID: 1})
		handler.Update(ctx)
		if response.Code != tc.status {
			t.Fatalf("field %q allowed=%v: status=%d body=%s", tc.field, tc.allowed, response.Code, response.Body.String())
		}
		if tc.status == 403 && store.updated != nil {
			t.Fatal("unauthorized request partially updated staff")
		}
	}
}
func TestOutletFieldOmissionAndExplicitClearAreDistinct(t *testing.T) {
	var omitted, cleared UpdateRequest
	if err := json.Unmarshal([]byte(`{}`), &omitted); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"outlet_ids":[]}`), &cleared); err != nil {
		t.Fatal(err)
	}
	if omitted.OutletIDs != nil || cleared.OutletIDs == nil || len(*cleared.OutletIDs) != 0 {
		t.Fatal("outlet preservation and clearing are ambiguous")
	}
}
func TestNormalizeOutletIDs(t *testing.T) {
	ids, err := normalizeOutletIDs([]uint64{2, 1, 2})
	if err != nil || len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("unexpected IDs: %v %v", ids, err)
	}
	if _, err = normalizeOutletIDs([]uint64{0}); err != ErrInvalid {
		t.Fatal("invalid zero outlet accepted")
	}
}
