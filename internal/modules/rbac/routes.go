package rbac

import "github.com/gin-gonic/gin"

func RegisterWeb(r *gin.Engine, h *Handler, auth, manage gin.HandlerFunc) {
	r.GET("/admin/rbac", auth, manage, h.Page)
}
func RegisterAPI(api *gin.RouterGroup, h *Handler, auth, csrf, view, manage gin.HandlerFunc) {
	roles := api.Group("/roles", auth)
	roles.GET("", view, h.Roles)
	roles.POST("", csrf, manage, h.CreateRole)
	roles.PATCH("/:id", csrf, manage, h.UpdateRole)
	permissions := api.Group("/permissions", auth)
	permissions.GET("", view, h.Permissions)
	permissions.POST("", csrf, manage, h.CreatePermission)
	users := api.Group("/users", auth)
	users.GET("/:id/permissions", manage, h.GetDirect)
	users.PUT("/:id/permissions", csrf, manage, h.SetDirect)
}
