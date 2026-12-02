package departments

import "github.com/gin-gonic/gin"

func RegisterWeb(r *gin.Engine, h *Handler, auth, view gin.HandlerFunc) {
	r.GET("/admin/departments", auth, view, h.Page)
}
func RegisterAPI(api *gin.RouterGroup, h *Handler, auth, csrf, view, manage gin.HandlerFunc) {
	g := api.Group("/departments", auth)
	g.GET("", view, h.List)
	g.POST("", csrf, manage, h.Create)
	g.PATCH("/:id", csrf, manage, h.Update)
	g.DELETE("/:id", csrf, manage, h.Delete)
}
