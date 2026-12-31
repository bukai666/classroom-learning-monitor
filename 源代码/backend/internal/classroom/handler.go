package classroom

import (
	"net/http"
	"strconv"
	"time"

	"classmonitor/internal/pkg/ctxid"
	"classmonitor/internal/pkg/resp"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	Svc *Service
}

func (h *Handler) Start(c *gin.Context) {
	h.mutateSession(c, h.Svc.Start)
}

func (h *Handler) End(c *gin.Context) {
	h.mutateSession(c, h.Svc.End)
}

func (h *Handler) Reopen(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "会话编号无效")
		return
	}
	sess, err := h.Svc.Reopen(ctxid.From(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"id": sess.ID, "status": sess.Status})
}

func (h *Handler) mutateSession(c *gin.Context, fn func(int64, int64) error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "会话编号无效")
		return
	}
	if err := fn(ctxid.From(c), id); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

func (h *Handler) Create(c *gin.Context) {
	var req struct {
		CourseID int64 `json:"course_id"`
		ClassID  int64 `json:"class_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.CourseID == 0 || req.ClassID == 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "课程或班级无效")
		return
	}
	sess, err := h.Svc.Create(ctxid.From(c), req.CourseID, req.ClassID)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"id": sess.ID, "status": sess.Status})
}

func (h *Handler) List(c *gin.Context) {
	list, err := h.Svc.List(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

func (h *Handler) MyFeedback(c *gin.Context) {
	score, ok, err := h.Svc.MyFeedback(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	if !ok {
		resp.OKData(c, gin.H{"score": nil})
		return
	}
	resp.OKData(c, gin.H{"score": score})
}

func (h *Handler) TeacherClasses(c *gin.Context) {
	list, err := h.Svc.ListClasses()
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list})
}

func (h *Handler) TeacherCourses(c *gin.Context) {
	list, err := h.Svc.TeacherCourses(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list})
}

func (h *Handler) CurrentSession(c *gin.Context) {
	dto, err := h.Svc.CurrentForStudent(ctxid.From(c))
	if err == ErrNoSession {
		resp.JSON(c, http.StatusOK, resp.NoSession, "当前没有正在进行的课堂", nil)
		return
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

func (h *Handler) Submit(c *gin.Context) {
	var req struct {
		Score int `json:"score"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		resp.Fail(c, http.StatusBadRequest, resp.BadScore, "分数非法")
		return
	}
	if err := h.Svc.Submit(ctxid.From(c), req.Score); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

func (h *Handler) CurrentStats(c *gin.Context) {
	dto, err := h.Svc.CurrentStats(ctxid.From(c))
	if err == ErrNoSession {
		resp.JSON(c, http.StatusOK, resp.NoSession, "当前没有正在进行的课堂", nil)
		return
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

func (h *Handler) History(c *gin.Context) {
	from, to := parseRange(c.Query("from"), c.Query("to"))
	list, err := h.Svc.History(ctxid.From(c), from, to, c.Query("course_name"))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

func (h *Handler) Export(c *gin.Context) {
	from, to := parseRange(c.Query("from"), c.Query("to"))
	list, err := h.Svc.History(ctxid.From(c), from, to, c.Query("course_name"))
	if err != nil {
		writeErr(c, err)
		return
	}
	buf, err := ExportXLSX(list)
	if err != nil {
		resp.Fail(c, http.StatusInternalServerError, 500, "导出失败")
		return
	}
	c.Header("Content-Disposition", "attachment; filename=history.xlsx")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf)
}

func parseRange(fromS, toS string) (*time.Time, *time.Time) {
	return parseTime(fromS), parseTime(toS)
}

func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	layouts := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return &t
		}
	}
	return nil
}

func writeErr(c *gin.Context, err error) {
	switch err {
	case ErrNoSession:
		resp.Fail(c, http.StatusBadRequest, resp.NoSession, "当前没有正在进行的课堂")
	case ErrBadScore:
		resp.Fail(c, http.StatusBadRequest, resp.BadScore, "分数非法")
	case ErrForbidden:
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "无权限")
	case ErrNotFound:
		resp.Fail(c, http.StatusNotFound, 404, "记录不存在")
	case ErrClassBusy:
		resp.Fail(c, http.StatusConflict, 409, "该班级已有进行中的课堂")
	case ErrNotPending:
		resp.Fail(c, http.StatusBadRequest, 400, "只能开启待开课的会话")
	case ErrNotEnded:
		resp.Fail(c, http.StatusBadRequest, 400, "只能从已结束的课堂复制新课")
	default:
		resp.Fail(c, http.StatusInternalServerError, 500, err.Error())
	}
}
