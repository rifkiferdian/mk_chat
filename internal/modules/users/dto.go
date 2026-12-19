package users

type CreateRequest struct {
	Invitation   bool      `json:"-"`
	DepartmentID *uint64   `json:"department_id"`
	OutletIDs    *[]uint64 `json:"outlet_ids,omitempty"`
	EmployeeCode string    `json:"employee_code" binding:"required,max=50"`
	Name         string    `json:"name" binding:"required,max=150"`
	Email        string    `json:"email" binding:"omitempty,email,max=190"`
	Password     string    `json:"password" binding:"omitempty,min=6,max=1024,alphanum"`
	Phone        *string   `json:"phone" binding:"omitempty,max=30"`
	JobTitle     *string   `json:"job_title" binding:"omitempty,max=120"`
	Bio          *string   `json:"bio" binding:"omitempty,max=500"`
	Role         string    `json:"role" binding:"required,max=100"`
}
type UpdateRequest struct {
	DepartmentID *uint64   `json:"department_id"`
	OutletIDs    *[]uint64 `json:"outlet_ids,omitempty"`
	EmployeeCode string    `json:"employee_code" binding:"required,max=50"`
	Name         string    `json:"name" binding:"required,max=150"`
	Email        string    `json:"email" binding:"omitempty,email,max=190"`
	Phone        *string   `json:"phone" binding:"omitempty,max=30"`
	JobTitle     *string   `json:"job_title" binding:"omitempty,max=120"`
	Bio          *string   `json:"bio" binding:"omitempty,max=500"`
	Role         string    `json:"role" binding:"required,max=100"`
}
type StatusRequest struct {
	IsActive bool `json:"is_active"`
}
type ResetPasswordRequest struct {
	Password string `json:"password" binding:"required,min=6,max=1024,alphanum"`
}
