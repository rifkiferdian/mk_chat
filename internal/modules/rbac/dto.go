package rbac

type CreateRoleRequest struct {
	Name        string  `json:"name" binding:"required,min=2,max=100"`
	Description *string `json:"description" binding:"omitempty,max=255"`
}
type UpdateRoleRequest struct {
	Description *string  `json:"description" binding:"omitempty,max=255"`
	Permissions []uint64 `json:"permission_ids" binding:"max=100"`
}
type SavePermissionRequest struct {
	Name        string  `json:"name" binding:"required,min=3,max=120"`
	Description *string `json:"description" binding:"omitempty,max=255"`
}
type DirectPermissionsRequest struct {
	PermissionIDs []uint64 `json:"permission_ids" binding:"max=100"`
}
