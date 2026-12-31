package quiz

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

// Create POST /teacher/quizzes
func (h *Handler) Create(c *gin.Context) {
	var in QuizIn
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	dto, err := h.Svc.Create(ctxid.From(c), in)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// List GET /teacher/quizzes
func (h *Handler) List(c *gin.Context) {
	list, err := h.Svc.List(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

// Detail GET /teacher/quizzes/:id
func (h *Handler) Detail(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	dto, err := h.Svc.Detail(ctxid.From(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// Publish POST /teacher/quizzes/:id/publish
func (h *Handler) Publish(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	dto, err := h.Svc.Publish(ctxid.From(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// Export GET /teacher/quizzes/:id/export —— 成绩单 Excel。
func (h *Handler) Export(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	data, err := h.Svc.ExportXLSX(ctxid.From(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", "attachment; filename=quiz_"+strconv.FormatInt(id, 10)+".xlsx")
	c.Writer.Write(data)
}

// StudentCurrent GET /student/quizzes/current
func (h *Handler) StudentCurrent(c *gin.Context) {
	dto, err := h.Svc.StudentCurrent(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// StudentGet GET /student/quizzes/:id
func (h *Handler) StudentGet(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	dto, err := h.Svc.StudentGet(ctxid.From(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// Submit POST /student/quizzes/:id/submit {answers: {"题号ID": "0"}}
func (h *Handler) Submit(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	var in struct {
		Answers map[string]string `json:"answers"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || len(in.Answers) == 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "请先作答")
		return
	}
	dto, err := h.Svc.Submit(ctxid.From(c), id, in.Answers)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

func writeErr(c *gin.Context, err error) {
	switch err {
	case ErrForbidden:
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "无权限")
	case ErrNotFound:
		resp.Fail(c, http.StatusNotFound, 404, "测验不存在")
	case ErrBadPaper:
		resp.Fail(c, http.StatusBadRequest, resp.QuizBadPaper, err.Error())
	case ErrNotLive:
		resp.Fail(c, http.StatusBadRequest, resp.QuizNotLive, "测验不在答题时间内")
	case ErrSubmitted:
		resp.Fail(c, http.StatusBadRequest, resp.QuizSubmitted, "已交过卷，每人限一次")
	case ErrNotRoster:
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "你不在本测验的花名册中")
	default:
		resp.Fail(c, http.StatusInternalServerError, 500, err.Error())
	}
}
