package dashboard

type MenuItem struct {
	Label      string
	Icon       string
	Stage      string
	Href       string
	Enabled    bool
	Permission string
}

type MenuGroup struct {
	Label string
	Items []MenuItem
}

var PlannedMenuGroups = []MenuGroup{
	{Label: "Komunikasi", Items: []MenuItem{
		{Label: "Chat", Icon: "fa-comments", Href: "/chat", Enabled: true},
		{Label: "Grup", Icon: "fa-user-group", Stage: "Tahap 4"},
		{Label: "Kontak", Icon: "fa-address-book", Stage: "Tahap 3"},
		{Label: "Bookmark", Icon: "fa-bookmark", Stage: "Tahap 5"},
	}},
	{Label: "Administrasi", Items: []MenuItem{
		{Label: "Staff", Icon: "fa-users", Stage: "Tersedia", Href: "/admin/staff", Permission: "users.view"},
		{Label: "Departemen", Icon: "fa-building", Stage: "Tersedia", Href: "/admin/departments", Permission: "departments.view"},
		{Label: "Role & Permission", Icon: "fa-shield-halved", Stage: "Tersedia", Href: "/admin/rbac", Permission: "roles.view"},
		{Label: "Pengumuman", Icon: "fa-bullhorn", Stage: "Tahap 5"},
	}},
	{Label: "Sistem", Items: []MenuItem{
		{Label: "Profil & Perangkat", Icon: "fa-user-gear", Stage: "Tersedia", Href: "/profile", Enabled: true},
		{Label: "Audit Log", Icon: "fa-clock-rotate-left", Stage: "Tahap 6"},
		{Label: "Pengaturan", Icon: "fa-gear", Stage: "Tahap 6"},
	}},
}
