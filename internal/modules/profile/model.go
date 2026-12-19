package profile

import "time"

type Profile struct {
	ID           uint64   `json:"id"`
	EmployeeCode string   `json:"employee_code"`
	Name         string   `json:"name"`
	Email        string   `json:"email"`
	Phone        *string  `json:"phone,omitempty"`
	JobTitle     *string  `json:"job_title,omitempty"`
	Bio          *string  `json:"bio,omitempty"`
	AvatarPath   *string  `json:"-"`
	AvatarURL    *string  `json:"avatar_url"`
	Department   *string  `json:"department,omitempty"`
	Roles        []string `json:"roles"`
	Permissions  []string `json:"permissions"`
}
type Session struct {
	ID         uint64    `json:"id"`
	DeviceName *string   `json:"device_name,omitempty"`
	IPAddress  *string   `json:"ip_address,omitempty"`
	UserAgent  *string   `json:"user_agent,omitempty"`
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
	IsCurrent  bool      `json:"is_current"`
}
