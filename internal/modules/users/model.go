package users

import "time"

type User struct {
	ID             uint64        `json:"id"`
	Outlets        []StaffOutlet `json:"outlets"`
	DepartmentID   *uint64       `json:"department_id,omitempty"`
	DepartmentName *string       `json:"department_name,omitempty"`
	EmployeeCode   string        `json:"employee_code"`
	Name           string        `json:"name"`
	Email          string        `json:"email"`
	Phone          *string       `json:"phone,omitempty"`
	JobTitle       *string       `json:"job_title,omitempty"`
	Bio            *string       `json:"bio,omitempty"`
	IsActive       bool          `json:"is_active"`
	Activated      bool          `json:"activated"`
	Role           string        `json:"role"`
	LastSeenAt     *time.Time    `json:"last_seen_at,omitempty"`
	CreatedAt      time.Time     `json:"created_at"`
}
type Option struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}
type Page struct {
	Items      []User `json:"items"`
	NextCursor uint64 `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
}

type StaffOutlet struct {
	ID     uint64 `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"is_active"`
	HRD    bool   `json:"is_hrd"`
}
