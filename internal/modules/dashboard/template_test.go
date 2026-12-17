package dashboard

import (
	"bytes"
	"company-chat/internal/modules/auth"
	"html/template"
	"strings"
	"testing"
)

func TestDashboardAudience(t *testing.T) {
	tmpl, err := template.ParseGlob("../../../web/templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		user         auth.User
		manager      bool
		want, absent string
	}{
		{name: "staff", user: auth.User{Name: "Staff", EmployeeCode: "S01", CanViewAnnouncements: true}, manager: false, want: "Aktivitas Anda", absent: "Staff terbaru"},
		{name: "manager", user: auth.User{Name: "Manager", EmployeeCode: "M01", CanViewStaff: true, CanViewDepartments: true}, manager: true, want: "Staff terbaru", absent: "Aktivitas Anda"},
		{name: "central hrd", user: auth.User{Name: "HRD Pusat", EmployeeCode: "H01", CanViewStaff: true, CanManageOutlets: true}, manager: true, want: "Staff terbaru", absent: "Departemen terbaru"},
		{name: "super admin", user: auth.User{Name: "Super Admin", EmployeeCode: "A01", CanViewStaff: true, CanViewDepartments: true, CanViewAudit: true, CanManageSettings: true}, manager: true, want: "Aktivitas admin", absent: "Aktivitas Anda"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := tmpl.ExecuteTemplate(&out, "dashboard", map[string]any{"Title": "Dashboard", "AppName": "Chat", "Active": "dashboard", "User": tc.user, "ManagerView": tc.manager, "Stats": Stats{}, "Personal": PersonalStats{}})
			if err != nil {
				t.Fatal(err)
			}
			html := out.String()
			if !strings.Contains(html, tc.want) || strings.Contains(html, tc.absent) {
				t.Fatalf("dashboard audience mismatch: want %q absent %q", tc.want, tc.absent)
			}
		})
	}
}
