package users

import "github.com/gin-gonic/gin"

type Guards struct{ Auth, CSRF, View, Create, Update, Deactivate gin.HandlerFunc }

func RegisterWeb(r *gin.Engine, h *Handler, g Guards) { r.GET("/admin/staff", g.Auth, g.View, h.Page) }
func RegisterAPI(api *gin.RouterGroup, h *Handler, g Guards) {
	u := api.Group("/users", g.Auth)
	u.GET("", g.View, h.List)
	u.POST("", g.CSRF, g.Create, h.Create)
	u.GET("/:id", g.View, h.Get)
	u.PATCH("/:id", g.CSRF, g.Update, h.Update)
	u.PATCH("/:id/status", g.CSRF, g.Deactivate, h.Status)
	u.POST("/:id/reset-password", g.CSRF, g.Update, h.ResetPassword)
}
