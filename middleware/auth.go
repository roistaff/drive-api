package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware validates that incoming requests contain the correct auth token.
func AuthMiddleware(expectedToken string) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := ""

		// Check Authorization Header (typically "Bearer <token>")
		authHeader := c.GetHeader("Authorization")
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && strings.ToLower(parts[0]) == "bearer" {
				token = parts[1]
			} else {
				token = authHeader // Fallback if Bearer prefix is missing
			}
		}

		// Fallback 1: Custom header X-Auth-Token
		if token == "" {
			token = c.GetHeader("X-Auth-Token")
		}

		// Fallback 2: Query parameter "token" (very helpful for direct file download links in browsers)
		if token == "" {
			token = c.Query("token")
		}

		if token == "" || token != expectedToken {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Unauthorized: invalid or missing authentication token",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}
