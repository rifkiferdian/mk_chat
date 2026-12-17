package chat

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
)

type groupState struct {
	mode      string
	calls     int
	committed bool
	writes    []string
	values    [][]driver.NamedValue
}
type groupConnector struct{ state *groupState }

func (c groupConnector) Connect(context.Context) (driver.Conn, error) {
	return &groupConn{c.state}, nil
}
func (groupConnector) Driver() driver.Driver { return groupDriver{} }

type groupDriver struct{}

func (groupDriver) Open(string) (driver.Conn, error) { return nil, errors.New("use connector") }

type groupConn struct{ state *groupState }

func (*groupConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (*groupConn) Close() error                        { return nil }
func (c *groupConn) Begin() (driver.Tx, error)         { return groupTx{c.state}, nil }

type groupTx struct{ state *groupState }

func (tx groupTx) Commit() error { tx.state.committed = true; return nil }
func (groupTx) Rollback() error  { return nil }
func groupRepo(t *testing.T, mode string) (*Repository, *groupState) {
	t.Helper()
	state := &groupState{mode: mode}
	db := sql.OpenDB(groupConnector{state})
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return NewRepository(db), state
}
func (c *groupConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	state := c.state
	switch {

	case strings.Contains(q, "SELECT c.id,c.type"):
		if !strings.Contains(q, "AND c.type='DIRECT'") || !strings.Contains(q, "c.type IN ('DIRECT','GROUP')") {
			return nil, errors.New("group lists must not multiply rows through group members")
		}
		return &editRows{[]string{"id", "type", "name", "description", "role", "count", "peer_id", "peer_name", "code", "department", "job_title", "avatar_path", "preview"}, [][]driver.Value{{int64(9), "GROUP", "Team", "Description", "OWNER", int64(3), int64(0), "", "", "", "", "", ""}, {int64(10), "DIRECT", "", "", "MEMBER", int64(2), int64(2), "Budi", "EMP2", "ME", "Developer", "avatars/budi.jpg", "Hello"}}}, nil
	case strings.Contains(q, "SELECT c.id,c.name"):
		if !strings.Contains(q, "own.user_id=? AND own.left_at IS NULL") || !strings.Contains(q, "c.type='GROUP'") {
			return nil, errors.New("group info must require active membership")
		}
		return &editRows{[]string{"id", "name", "description", "role"}, [][]driver.Value{{int64(9), "Team", "Description", "OWNER"}}}, nil
	case strings.Contains(q, "SELECT u.id,u.name,u.employee_code"):
		return &editRows{[]string{"id", "name", "code", "department", "title", "role", "active"}, [][]driver.Value{{int64(1), "Owner", "EMP1", "ME", "Lead", "OWNER", true}, {int64(2), "Budi", "EMP2", "ME", "Developer", "MEMBER", true}}}, nil
	case strings.Contains(q, "SELECT cm.user_id,c.type"):
		state.calls++
		values := [][]driver.Value{{int64(1), "GROUP"}, {int64(2), "GROUP"}, {int64(3), "GROUP"}}
		if state.mode == "singleton" {
			values = [][]driver.Value{{int64(1), "GROUP"}}
		}
		if state.mode == "outsider" || state.mode == "race-remove" && state.calls > 1 {
			values = [][]driver.Value{{int64(2), "GROUP"}, {int64(3), "GROUP"}}
		}
		return &editRows{[]string{"user_id", "type"}, values}, nil
	case strings.Contains(q, "SELECT id,last_message_id FROM conversations"):
		if !strings.Contains(q, "type='GROUP' FOR UPDATE") {
			return nil, errors.New("group mutation must hold group lock")
		}
		return &editRows{[]string{"id", "last_message_id"}, [][]driver.Value{{int64(9), int64(7)}}}, nil
	case strings.Contains(q, "SELECT id FROM conversations"):
		return &editRows{[]string{"id"}, [][]driver.Value{{int64(9)}}}, nil
	case strings.Contains(q, "SELECT id FROM users"):
		if !strings.Contains(q, "is_active=1 LOCK IN SHARE MODE") {
			return nil, errors.New("recipient must be active")
		}
		values := [][]driver.Value{{args[0].Value}}
		if state.mode == "inactive" {
			values = nil
		}
		return &editRows{[]string{"id"}, values}, nil
	case strings.Contains(q, "SELECT member_role"):
		role := "OWNER"
		if args[1].Value != int64(1) {
			role = "MEMBER"
		}
		if state.mode == "member" {
			role = "MEMBER"
		}
		return &editRows{[]string{"member_role"}, [][]driver.Value{{role}}}, nil
	case strings.Contains(q, "SELECT EXISTS"):
		return &editRows{[]string{"exists"}, [][]driver.Value{{state.mode == "existing"}}}, nil
	case strings.Contains(q, "SELECT COUNT(*)"):
		count := int64(3)
		if state.mode == "full" {
			count = 100
		}
		return &editRows{[]string{"count"}, [][]driver.Value{{count}}}, nil
	case strings.Contains(q, "SELECT user_id FROM conversation_members"):
		if !strings.Contains(q, "LIMIT 1 FOR UPDATE") {
			return nil, errors.New("ownership transfer must be locked")
		}
		values := [][]driver.Value{{int64(2)}}
		if state.mode == "singleton" {
			values = nil
		}
		return &editRows{[]string{"user_id"}, values}, nil
	}
	return nil, errors.New("unexpected group query: " + q)
}
func (c *groupConn) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	c.state.writes = append(c.state.writes, q)
	c.state.values = append(c.state.values, args)
	return groupResult{}, nil
}

type groupResult struct{}

func (groupResult) LastInsertId() (int64, error) { return 9, nil }
func (groupResult) RowsAffected() (int64, error) { return 1, nil }
func TestGroupCreationNormalizesMembersAndAssignsOwner(t *testing.T) {
	r, state := groupRepo(t, "owner")
	cid, ids, err := r.CreateGroup(context.Background(), 1, GroupRequest{Name: "  Tim Engineering  ", MemberIDs: []uint64{3, 2, 2, 1}})
	if err != nil || cid != 9 || len(ids) != 3 || !state.committed {
		t.Fatalf("invalid group: %d %v %v", cid, ids, err)
	}
	if len(state.writes) != 5 || state.values[4][1].Value != int64(9) || state.values[0][0].Value != "Tim Engineering" || state.values[1][2].Value != "OWNER" || state.values[2][2].Value != "MEMBER" {
		t.Fatalf("incorrect group creation writes: %#v", state.values)
	}
}
func TestGroupCreationValidation(t *testing.T) {
	for _, req := range []GroupRequest{{Name: "x", MemberIDs: []uint64{2}}, {Name: "Team"}, {Name: "Team", MemberIDs: []uint64{1}}, {Name: "Team", MemberIDs: []uint64{0}}, {Name: strings.Repeat("a", 151), MemberIDs: []uint64{2}}} {
		if _, _, err := NewRepository(nil).CreateGroup(context.Background(), 1, req); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted invalid group: %#v %v", req, err)
		}
	}
	r, state := groupRepo(t, "inactive")
	if _, _, err := r.CreateGroup(context.Background(), 1, GroupRequest{Name: "Team", MemberIDs: []uint64{2}}); !errors.Is(err, ErrForbidden) || state.committed {
		t.Fatalf("inactive member accepted: %v", err)
	}
}
func TestGroupMemberAccessSupportsManyAndSingleMembers(t *testing.T) {
	for _, mode := range []string{"owner", "singleton"} {
		r, _ := groupRepo(t, mode)
		ids, err := r.Members(context.Background(), 9, 1)
		if err != nil || len(ids) == 0 {
			t.Fatalf("%s: %v", mode, err)
		}
	}
	r, _ := groupRepo(t, "outsider")
	if _, err := r.Members(context.Background(), 9, 1); !errors.Is(err, ErrForbidden) {
		t.Fatal("outsider accepted")
	}
}
func TestGroupChangesRequireAdminAndEnforceCapacity(t *testing.T) {
	for _, tc := range []struct {
		mode, kind string
		target     uint64
		want       error
	}{{"member", "update", 0, ErrGroupAdmin}, {"outsider", "add", 4, ErrForbidden}, {"full", "add", 4, ErrGroupFull}, {"owner", "remove", 1, ErrInvalid}, {"owner", "add", 4, nil}, {"owner", "remove", 2, nil}, {"owner", "update", 0, nil}} {
		t.Run(tc.mode+tc.kind, func(t *testing.T) {
			r, _ := groupRepo(t, tc.mode)
			_, err := r.ChangeGroup(context.Background(), 9, 1, tc.kind, GroupRequest{Name: "New team"}, tc.target)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
		})
	}
}
func TestOwnerLeavingTransfersOwnershipAndSingletonCanLeave(t *testing.T) {
	for _, mode := range []string{"owner", "singleton"} {
		r, state := groupRepo(t, mode)
		if _, err := r.ChangeGroup(context.Background(), 9, 1, "leave", GroupRequest{}, 0); err != nil || !state.committed {
			t.Fatalf("%s: %v", mode, err)
		}
		transferred := false
		for _, write := range state.writes {
			if strings.Contains(write, "SET member_role='OWNER'") {
				transferred = true
			}
		}
		if transferred != (mode == "owner") {
			t.Fatalf("wrong ownership transfer for %s", mode)
		}
	}
}
func TestRemovedMemberCannotSendUsingStaleAuthorization(t *testing.T) {
	r, state := groupRepo(t, "race-remove")
	_, _, err := r.Send(context.Background(), 9, 1, "68ed7536-755c-491e-95cf-e1a42adebb72", "private")
	if !errors.Is(err, ErrForbidden) || len(state.writes) > 0 {
		t.Fatalf("stale member could write: %v", err)
	}
}

func TestGroupAndDirectListMetadata(t *testing.T) {
	r, _ := groupRepo(t, "owner")
	items, err := r.List(context.Background(), 1)
	if err != nil || len(items) != 2 {
		t.Fatalf("invalid list %v %v", items, err)
	}
	if items[0].Type != "GROUP" || items[0].Peer.Name != "Team" || items[0].Peer.EmployeeCode != "3 anggota" || items[1].Peer.ID != 2 || items[1].Peer.AvatarURL != "/api/v1/chat/people/2/avatar" {
		t.Fatalf("invalid conversation metadata: %#v", items)
	}
}
func TestGroupInfoIsMemberOnly(t *testing.T) {
	r, _ := groupRepo(t, "owner")
	info, err := r.Group(context.Background(), 9, 1)
	if err != nil || info.Name != "Team" || info.MyRole != "OWNER" || len(info.Members) != 2 {
		t.Fatalf("invalid info %#v %v", info, err)
	}
	r, _ = groupRepo(t, "outsider")
	if _, err = r.Group(context.Background(), 9, 1); !errors.Is(err, ErrForbidden) {
		t.Fatalf("outsider could inspect group: %v", err)
	}
}
func TestRemovedMemberCannotEditPinOrMarkReadUsingStaleMembership(t *testing.T) {
	for _, operation := range []string{"edit", "pin", "read"} {
		t.Run(operation, func(t *testing.T) {
			r, state := groupRepo(t, "race-remove")
			var err error
			switch operation {
			case "edit":
				_, _, err = r.Edit(context.Background(), 9, 7, 1, "edited")
			case "pin":
				_, err = r.SetFlag(context.Background(), 9, 7, 1, "pin", true)
			case "read":
				err = r.MarkRead(context.Background(), 9, 1, 7)
			}
			if !errors.Is(err, ErrForbidden) || len(state.writes) > 0 {
				t.Fatalf("removed member could %s: %v", operation, err)
			}
		})
	}
}
func TestGroupMemberLimitIncludesCreator(t *testing.T) {
	req := GroupRequest{Name: "Team"}
	for id := uint64(2); id <= 101; id++ {
		req.MemberIDs = append(req.MemberIDs, id)
	}
	if err := normalizeGroup(&req, 1); !errors.Is(err, ErrGroupFull) {
		t.Fatalf("overfilled group accepted: %v", err)
	}
	req.MemberIDs = req.MemberIDs[:99]
	if err := normalizeGroup(&req, 1); err != nil {
		t.Fatalf("100 total members rejected: %v", err)
	}
}
