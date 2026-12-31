package middleware

import (
	"net/http"
	"strings"

	"classmonitor/internal/auth"
	"classmonitor/internal/model"
	"classmonitor/internal/pkg/resp"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func JWT(secret string, db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		token := strings.TrimPrefix(header, "Bearer ")
		if header == "" || token == header && !strings.HasPrefix(header, "Bearer ") {
			token = c.Query("token")
		}
		if token == "" {
			resp.Fail(c, http.StatusUnauthorized, resp.Unauthorized, "未登录或 token 无效")
			c.Abort()
			return
		}
		claims, err := auth.ParseAccess(secret, token)
		if err != nil {
			resp.Fail(c, http.StatusUnauthorized, resp.Unauthorized, "未登录或 token 无效")
			c.Abort()
			return
		}
		var user model.User
		if err := db.Select("id, role, status").Where("id = ? AND deleted_at IS NULL", claims.UserID).First(&user).Error; err != nil || user.Status != 1 {
			resp.Fail(c, http.StatusUnauthorized, resp.Unauthorized, "账号已停用或无效")
			c.Abort()
			return
		}
		c.Set("user_id", user.ID)
		c.Set("role", user.Role)
		c.Next()
	}
}

func Role(roles ...string) gin.HandlerFunc {
	allow := map[string]struct{}{}
	for _, r := range roles {
		allow[r] = struct{}{}
	}
	return func(c *gin.Context) {
		role, _ := c.Get("role")
		rs, _ := role.(string)
		if _, ok := allow[rs]; !ok {
			resp.Fail(c, http.StatusForbidden, resp.Forbidden, "无权限")
			c.Abort()
			return
		}
		c.Next()
	}
}

func CORS(origins []string) gin.HandlerFunc {
	allowAll := len(origins) == 0
	allowed := map[string]struct{}{}
	for _, o := range origins {
		allowed[o] = struct{}{}
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if allowAll || origin == "" {
			c.Header("Access-Control-Allow-Origin", "*")
		} else if _, ok := allowed[origin]; ok {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
		}
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
