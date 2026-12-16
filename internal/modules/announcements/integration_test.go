package announcements

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/modules/rbac"
	"company-chat/internal/modules/users"
	"github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
	"github.com/pressly/goose/v3"
)

func TestAnnouncementOutletIsolationIntegration(t *testing.T) {
	if os.Getenv("MKCHAT_ANN_INTEGRATION") != "1" {
		t.Skip("set MKCHAT_ANN_INTEGRATION=1 to test an isolated local MariaDB database")
	}
	values, err := godotenv.Read(filepath.Join("..", "..", "..", ".env"))
	if err != nil {
		t.Skip("local database configuration unavailable")
	}
	value := func(key, fallback string) string {
		if setting := os.Getenv(key); setting != "" {
			return setting
		}
		if values[key] != "" {
			return values[key]
		}
		return fallback
	}
	dbConfig := mysql.Config{User: value("DB_USER", "root"), Passwd: value("DB_PASSWORD", ""), Net: "tcp", Addr: net.JoinHostPort(value("DB_HOST", "127.0.0.1"), value("DB_PORT", "3306")), ParseTime: true, Loc: time.UTC, AllowNativePasswords: true, Timeout: 3 * time.Second}
	admin, err := sql.Open("mysql", dbConfig.FormatDSN())
	if err != nil {
		t.Fatal("cannot initialize local database connector")
	}
	defer admin.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if admin.PingContext(ctx) != nil {
		t.Skip("local MariaDB is not reachable")
	}
	name := "mkchat_ann_test_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if _, err = admin.ExecContext(ctx, "CREATE DATABASE "+name+" CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Skip("local database account cannot create an isolated test database")
	}
	defer func() {
		if !strings.HasPrefix(name, "mkchat_ann_test_") {
			t.Fatal("unsafe test database cleanup")
		}
		if _, err := admin.Exec("DROP DATABASE " + name); err != nil {
			t.Error("could not remove isolated test database")
		}
	}()
	dbConfig.DBName = name
	db, err := sql.Open("mysql", dbConfig.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	goose.SetLogger(goose.NopLogger())
	if err = goose.SetDialect("mysql"); err != nil {
		t.Fatal(err)
	}
	if err = goose.Up(db, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	for id := 1; id <= 7; id++ {
		if _, err = db.ExecContext(ctx, "INSERT INTO users(id,employee_code,name,email,password_hash) VALUES(?,?,?,?,?)", id, fmt.Sprintf("EMP%d", id), fmt.Sprintf("User %d", id), fmt.Sprintf("user%d@example.test", id), "unused-test-hash"); err != nil {
			t.Fatal(err)
		}
		role := "staff"
		if id == 1 {
			role = "hrd_pusat"
		} else if id == 2 || id == 3 {
			role = "hrd"
		}
		if _, err = db.ExecContext(ctx, "INSERT INTO model_has_roles(role_id,model_type,model_id) SELECT id,'User',? FROM roles WHERE name=?", id, role); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewRepository(db)
	handler := NewHandler(repo, rbac.NewService(rbac.NewRepository(db)), config.Config{})
	policy := func(uid uint64) Policy {
		p, err := handler.policy(ctx, uid)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	central, hrdA, hrdB, staffA, staffB, unassigned := policy(1), policy(2), policy(3), policy(4), policy(5), policy(6)
	if !central.Global || !central.ManageOutlets || hrdA.Global || hrdA.ManageOutlets || staffA.Create {
		t.Fatal("incorrect seeded central and local policies")
	}
	localAccounts, err := handler.auth.HasPermission(ctx, 2, "users.update")
	if err != nil || localAccounts {
		t.Fatal("local HRD retains global account-reset authority")
	}
	centralAccounts, err := handler.auth.HasPermission(ctx, 1, "users.update")
	if err != nil || !centralAccounts {
		t.Fatal("central HRD lost account administration")
	}
	outletA, err := repo.SaveOutlet(ctx, central, 0, OutletRequest{Name: "Outlet A", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	outletB, err := repo.SaveOutlet(ctx, central, 0, OutletRequest{Name: "Outlet B", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, assignment := range []struct {
		outlet, user uint64
		hrd          bool
	}{{outletA, 2, true}, {outletB, 3, true}, {outletA, 4, false}, {outletB, 5, false}, {outletA, 7, false}, {outletB, 7, false}} {
		if err = repo.Assign(ctx, central, assignment.outlet, assignment.user, assignment.hrd, false); err != nil {
			t.Fatal(err)
		}
	}
	save := func(p Policy, outlet *uint64, title string, publish bool) uint64 {
		id, err := repo.Save(ctx, p, 0, SaveRequest{Title: title, Content: "Informasi perusahaan", OutletID: outlet, Publish: publish})
		if err != nil {
			t.Fatalf("save %s: %v", title, err)
		}
		return id
	}
	global := save(central, nil, "Semua outlet", true)
	publishedA := save(hrdA, &outletA, "Outlet A terbit", true)
	save(hrdA, &outletA, "Outlet A draf", false)
	publishedB := save(hrdB, &outletB, "Outlet B terbit", true)
	draftB := save(hrdB, &outletB, "Outlet B draf", false)
	for _, test := range []struct {
		p    Policy
		want int
	}{{central, 5}, {hrdA, 3}, {hrdB, 3}, {staffA, 2}, {staffB, 2}, {unassigned, 1}, {policy(7), 3}} {
		page, err := repo.List(ctx, test.p, "", "all", "", 0)
		if err != nil || len(page.Items) != test.want {
			t.Fatalf("user %d visible=%d want=%d err=%v", test.p.UserID, len(page.Items), test.want, err)
		}
	}
	for _, target := range []*uint64{nil, &outletB} {
		if _, err = repo.Save(ctx, hrdA, 0, SaveRequest{Title: "Cross outlet", Content: "Forbidden", OutletID: target, Publish: true}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("local HRD escaped scope: %v", err)
		}
	}
	if _, err = repo.Save(ctx, staffA, 0, SaveRequest{Title: "Staff publish", Content: "Forbidden", OutletID: &outletA, Publish: true}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("staff could publish: %v", err)
	}
	for _, id := range []uint64{publishedB, draftB} {
		if _, err = repo.Get(ctx, staffA, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("staff could read another outlet: %v", err)
		}
	}
	if _, err = repo.Get(ctx, unassigned, global); err != nil {
		t.Fatal("unassigned user cannot read company-wide announcement")
	}
	for _, id := range []uint64{global, publishedB} {
		if _, err = repo.Save(ctx, hrdA, id, SaveRequest{Title: "Scope takeover", Content: "Forbidden", OutletID: &outletA, Publish: true}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("HRD could take over existing announcement: %v", err)
		}
	}
	if _, err = repo.Save(ctx, hrdA, publishedA, SaveRequest{Title: "Retarget outlet", Content: "Forbidden", OutletID: &outletB, Publish: true}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("HRD could retarget another outlet: %v", err)
	}
	if err = repo.Assign(ctx, hrdA, outletB, 2, true, false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("HRD could assign own authority: %v", err)
	}
	if err = repo.Assign(ctx, central, outletA, 2, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Save(ctx, hrdA, publishedA, SaveRequest{Title: "Revoked HRD", Content: "Forbidden", OutletID: &outletA, Publish: true}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("revoked HRD still has authority: %v", err)
	}
	if err = repo.Assign(ctx, central, outletA, 4, false, true); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Get(ctx, staffA, publishedA); !errors.Is(err, ErrNotFound) {
		t.Fatal("removed outlet member still reads local announcement")
	}
	userRepo := users.NewRepository(db)
	userService := users.NewService(userRepo)
	multiIDs := []uint64{outletB, outletA, outletA}
	multi, err := userService.Create(ctx, users.CreateRequest{EmployeeCode: "MULTI", Name: "Multi outlet employee", Email: "multi@example.test", Password: "Abc123", Role: "staff", OutletIDs: &multiIDs}, 1)
	if err != nil || len(multi.Outlets) != 2 {
		t.Fatalf("multi outlet creation: %#v %v", multi, err)
	}
	if err = repo.Assign(ctx, central, outletA, multi.ID, true, false); err != nil {
		t.Fatal(err)
	}
	retained := []uint64{outletA, outletB}
	updateUser := users.UpdateRequest{EmployeeCode: multi.EmployeeCode, Name: "Updated employee", Email: multi.Email, Role: "staff", OutletIDs: &retained}
	multi, err = userService.Update(ctx, multi.ID, 1, updateUser)
	if err != nil || len(multi.Outlets) != 2 {
		t.Fatalf("multi outlet update: %#v %v", multi, err)
	}
	hrdRetained := false
	for _, outlet := range multi.Outlets {
		if outlet.ID == outletA && outlet.HRD {
			hrdRetained = true
		}
	}
	if !hrdRetained {
		t.Fatal("staff update removed existing outlet HRD responsibility")
	}
	updateUser.OutletIDs = nil
	updateUser.Name = "Name only changed"
	multi, err = userService.Update(ctx, multi.ID, 1, updateUser)
	if err != nil || len(multi.Outlets) != 2 {
		t.Fatalf("omitted assignments were cleared: %v", err)
	}
	invalidIDs := []uint64{9999999}
	updateUser.OutletIDs = &invalidIDs
	updateUser.Name = "Must roll back"
	if _, err = userService.Update(ctx, multi.ID, 1, updateUser); !errors.Is(err, users.ErrOutlet) {
		t.Fatalf("invalid outlet accepted: %v", err)
	}
	multi, err = userRepo.Get(ctx, multi.ID)
	if err != nil || multi.Name != "Name only changed" || len(multi.Outlets) != 2 {
		t.Fatal("staff and outlet changes were not atomic")
	}
	db.SetMaxOpenConns(1)
	staffPage, err := userRepo.List(ctx, "MULTI", 0, nil, 0, 20)
	db.SetMaxOpenConns(25)
	if err != nil || len(staffPage.Items) != 1 || len(staffPage.Items[0].Outlets) != 2 {
		t.Fatalf("staff list missing outlet metadata: %#v %v", staffPage, err)
	}
	cleared := []uint64{}
	updateUser.Name = multi.Name
	updateUser.OutletIDs = &cleared
	multi, err = userService.Update(ctx, multi.ID, 1, updateUser)
	if err != nil || len(multi.Outlets) != 0 {
		t.Fatal("explicit empty outlet list did not clear assignments")
	}
	updateUser.OutletIDs = &retained
	multi, err = userService.Update(ctx, multi.ID, 1, updateUser)
	if err != nil {
		t.Fatal(err)
	}
	for _, outlet := range multi.Outlets {
		if outlet.HRD {
			t.Fatal("new staff assignment automatically grants HRD responsibility")
		}
	}
	if _, err = repo.SaveOutlet(ctx, central, outletB, OutletRequest{Name: "Outlet B", Active: false}); err != nil {
		t.Fatal(err)
	}
	multi, err = userService.Update(ctx, multi.ID, 1, updateUser)
	if err != nil || len(multi.Outlets) != 2 {
		t.Fatalf("inactive retained assignment could not be preserved: %v", err)
	}
	_, err = userService.Create(ctx, users.CreateRequest{EmployeeCode: "INACTIVE", Name: "Inactive assignment", Email: "inactive@example.test", Password: "Abc123", Role: "staff", OutletIDs: &retained}, 1)
	if !errors.Is(err, users.ErrOutlet) {
		t.Fatal("new staff could be assigned to inactive outlet")
	}
	var invalidCount int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE employee_code='INACTIVE'").Scan(&invalidCount); err != nil || invalidCount != 0 {
		t.Fatal("failed staff creation left a partial account")
	}
	if _, err = repo.Get(ctx, staffB, publishedB); !errors.Is(err, ErrNotFound) {
		t.Fatal("inactive outlet announcement visible")
	}
	if _, err = repo.Save(ctx, central, publishedB, SaveRequest{Title: "Withdraw B", Content: "Withdrawn", OutletID: &outletB, Publish: false}); err != nil {
		t.Fatalf("central HRD cannot withdraw inactive outlet announcement: %v", err)
	}
	if err = repo.DeleteOutlet(ctx, hrdA, outletA); !errors.Is(err, ErrForbidden) {
		t.Fatal("local HRD can delete outlet")
	}
	if err = repo.DeleteOutlet(ctx, central, outletA); !errors.Is(err, ErrInUse) {
		t.Fatalf("outlet with members or announcements was deleted: %v", err)
	}
	empty, err := repo.SaveOutlet(ctx, central, 0, OutletRequest{Name: "Empty outlet", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = repo.DeleteOutlet(ctx, central, empty); err != nil {
		t.Fatalf("cannot delete empty outlet: %v", err)
	}
	if err = repo.DeleteOutlet(ctx, central, empty); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted outlet remains: %v", err)
	}
	withAnnouncement, err := repo.SaveOutlet(ctx, central, 0, OutletRequest{Name: "Announcement history", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	save(central, &withAnnouncement, "Retained announcement", false)
	if err = repo.DeleteOutlet(ctx, central, withAnnouncement); !errors.Is(err, ErrInUse) {
		t.Fatalf("announcement history could be lost: %v", err)
	}
	var audits int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit_logs WHERE entity_type IN ('Announcement','Outlet')").Scan(&audits); err != nil || audits < 10 {
		t.Fatalf("missing audit trail %d %v", audits, err)
	}
}
