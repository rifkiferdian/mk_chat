package departments

type SaveRequest struct {
	Code        string  `json:"code" binding:"omitempty,min=2,max=30"`
	Name        string  `json:"name" binding:"required,min=2,max=120"`
	Description *string `json:"description" binding:"omitempty,max=1000"`
	IsActive    *bool   `json:"is_active"`
}
