package dashboard

import "github.com/gin-gonic/gin"

func RegisterRoutes(r *gin.Engine, h *Handler, requireAuth gin.HandlerFunc) {
	r.GET("/", requireAuth, h.Index)
}
