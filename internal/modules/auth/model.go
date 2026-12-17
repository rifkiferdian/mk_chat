package auth

import "time"

type User struct {
	CanManageOutlets     bool       `json:"-"`
	CanViewStaff         bool       `json:"-"`
	CanViewDepartments   bool       `json:"-"`
	CanViewRoles         bool       `json:"-"`
	CanViewAnnouncements bool       `json:"-"`
	CanManageSettings    bool       `json:"-"`
	CanViewAudit         bool       `json:"-"`
	ID                   uint64     `json:"id"`
	DepartmentID         *uint64    `json:"department_id,omitempty"`
	EmployeeCode         string     `json:"employee_code"`
	Name                 string     `json:"name"`
	Email                string     `json:"email"`
	PasswordHash         string     `json:"-"`
	AvatarPath           *string    `json:"avatar_path,omitempty"`
	JobTitle             *string    `json:"job_title,omitempty"`
	IsActive             bool       `json:"is_active"`
	LastSeenAt           *time.Time `json:"last_seen_at,omitempty"`
}

type Session struct {
	ID        uint64
	UserID    uint64
	ExpiresAt time.Time
	RevokedAt *time.Time
}

type SessionMeta struct {
	DeviceName string
	IPAddress  string
	UserAgent  string
}
