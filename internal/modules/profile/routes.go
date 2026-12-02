package profile

import "github.com/gin-gonic/gin"

func RegisterWeb(r *gin.Engine, h *Handler, auth gin.HandlerFunc) { r.GET("/profile", auth, h.Page) }
func RegisterAPI(api *gin.RouterGroup, h *Handler, auth, csrf gin.HandlerFunc) {
	p := api.Group("/profile", auth)
	p.GET("", h.Get)
	p.PATCH("", csrf, h.Update)
	p.POST("/password", csrf, h.Password)
	p.GET("/sessions", h.Sessions)
	p.DELETE("/sessions/:id", csrf, h.Revoke)
	p.POST("/avatar", csrf, h.UploadAvatar)
	p.GET("/avatar", h.Avatar)
}
