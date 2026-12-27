package middleware

import (
	"github.com/gin-gonic/gin"
)

// SecurityHeaders adds the headers that limit what a browser does with an answer of the API. The
// answers are data and never pages, so the content security policy allows nothing.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		c.Header("Referrer-Policy", "no-referrer")
		// Browsers ignore this header unless the connection uses HTTPS
		c.Header("Strict-Transport-Security", "max-age=31536000")
		// Tokens, balances and names must not stay behind in a cache
		c.Header("Cache-Control", "no-store")

		c.Next()
	}
}
