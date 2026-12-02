package httpx

import "github.com/gin-gonic/gin"

func Success(c *gin.Context, status int, message string, data any, meta any) {
	if meta == nil {
		meta = gin.H{}
	}
	c.JSON(status, gin.H{"success": true, "message": message, "data": data, "meta": meta})
}
func Error(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"success": false, "message": message, "data": nil, "meta": gin.H{}})
}
