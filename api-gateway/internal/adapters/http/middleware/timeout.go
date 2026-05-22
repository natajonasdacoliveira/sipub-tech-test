package middleware

import "github.com/gin-gonic/gin"

func Timeout() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
	}
}
