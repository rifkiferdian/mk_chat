package profile

type UpdateRequest struct {
	Name     string  `json:"name" binding:"required,min=2,max=150"`
	Phone    *string `json:"phone" binding:"omitempty,max=30"`
	JobTitle *string `json:"job_title" binding:"omitempty,max=120"`
	Bio      *string `json:"bio" binding:"omitempty,max=500"`
}
type PasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required,max=1024"`
	NewPassword     string `json:"new_password" binding:"required,min=6,max=1024,alphanum"`
}
