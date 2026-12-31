package coursemgmt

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

// ListMyCourses GET /teacher/my-courses
func (h *Handler) ListMyCourses(c *gin.Context) {
	list, err := h.Svc.ListMyCourses(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

// CreateCourse POST /teacher/my-courses {name, description}
func (h *Handler) CreateCourse(c *gin.Context) {
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	dto, err := h.Svc.CreateCourse(ctxid.From(c), in.Name, in.Description)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// UpdateCourse PUT /teacher/my-courses/:id
func (h *Handler) UpdateCourse(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	if err := h.Svc.UpdateCourse(ctxid.From(c), id, in.Name, in.Description); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

// ListMatches GET /teacher/course-matches
func (h *Handler) ListMatches(c *gin.Context) {
	items, candidates, err := h.Svc.ListMatches(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": items, "candidates": candidates})
}

// SetMatch POST /teacher/course-matches {course_name, course_id}
func (h *Handler) SetMatch(c *gin.Context) {
	var in struct {
		CourseName string `json:"course_name"`
		CourseID   int64  `json:"course_id"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	if err := h.Svc.SetMatch(ctxid.From(c), in.CourseName, in.CourseID); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

// DeleteMatch DELETE /teacher/course-matches/:id
func (h *Handler) DeleteMatch(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	if err := h.Svc.DeleteMatch(ctxid.From(c), id); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

// Roster GET /teacher/my-courses/:id/roster
func (h *Handler) Roster(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	list, err := h.Svc.Roster(ctxid.From(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

// ImportRoster POST /teacher/my-courses/:id/roster/import —— 从课表导入名册。
func (h *Handler) ImportRoster(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	added, err := h.Svc.ImportRosterFromTimetable(ctxid.From(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"added": added})
}

// RemoveFromRoster DELETE /teacher/my-courses/:id/roster/:sid
func (h *Handler) RemoveFromRoster(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	sid, err2 := strconv.ParseInt(c.Param("sid"), 10, 64)
	if err != nil || err2 != nil || id <= 0 || sid <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	if err := h.Svc.RemoveFromRoster(ctxid.From(c), id, sid); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

// ClassRoster GET /teacher/classes/:id/students —— 班级学生名册（只读）。
func (h *Handler) ClassRoster(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	list, err := h.Svc.ClassRoster(id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

func writeErr(c *gin.Context, err error) {
	switch err {
	case ErrForbidden:
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "只能管理自己授课的课程")
	case ErrNotFound:
		resp.Fail(c, http.StatusNotFound, 404, "记录不存在")
	case ErrBadInput:
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
	default:
		resp.Fail(c, http.StatusInternalServerError, 500, err.Error())
	}
}
