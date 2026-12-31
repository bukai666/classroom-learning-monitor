package analytics

import (
	"net/http"
	"strconv"

	"classmonitor/internal/pkg/ctxid"
	"classmonitor/internal/pkg/resp"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	Svc *Service
}

// StudentMe GET /student/analytics —— 学生本人学情全景。
func (h *Handler) StudentMe(c *gin.Context) {
	dto, err := h.Svc.StudentAnalytics(ctxid.From(c))
	if err != nil {
		resp.Fail(c, http.StatusNotFound, 404, "学情数据加载失败")
		return
	}
	resp.OKData(c, dto)
}

// TeacherStudent GET /teacher/students/:id/analytics —— 教师查看学生画像（预警处理钻取）。
func (h *Handler) TeacherStudent(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	dto, err := h.Svc.StudentAnalytics(id)
	if err != nil {
		resp.Fail(c, http.StatusNotFound, 404, "学生不存在")
		return
	}
	resp.OKData(c, dto)
}
