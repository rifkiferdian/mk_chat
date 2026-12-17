package dashboard

type Stats struct {
	TotalUsers     uint64
	ActiveUsers    uint64
	Departments    uint64
	Conversations  uint64
	ActiveSessions uint64
}

type PersonalStats struct {
	Conversations  uint64
	UnreadMessages uint64
	Outlets        uint64
}
type ViewModel struct {
	Personal          PersonalStats
	Stats             Stats
	Roles             []string
	Permissions       []string
	RecentUsers       []RecentUser
	RecentDepartments []RecentDepartment
	RecentAudits      []RecentAudit
}
type RecentUser struct {
	Name         string
	EmployeeCode string
	CreatedAt    string
}
type RecentDepartment struct {
	Name      string
	Code      string
	CreatedAt string
}
type RecentAudit struct {
	Action    string
	Actor     string
	CreatedAt string
}
