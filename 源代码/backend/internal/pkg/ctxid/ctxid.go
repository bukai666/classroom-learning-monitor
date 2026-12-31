package ctxid

import "github.com/gin-gonic/gin"

func From(c *gin.Context) int64 {
	v, ok := c.Get("user_id")
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}
