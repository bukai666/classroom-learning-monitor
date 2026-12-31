package alert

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

func (h *Handler) ListRules(c *gin.Context) {
	list, err := h.Svc.ListRules(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list})
}

func (h *Handler) CreateRule(c *gin.Context) {
	var in RuleIn
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	row, err := h.Svc.CreateRule(ctxid.From(c), in)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, row)
}

func (h *Handler) UpdateRule(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	var in RuleIn
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	if err := h.Svc.UpdateRule(ctxid.From(c), id, in); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

func (h *Handler) ListTeacher(c *gin.Context) {
	list, err := h.Svc.TeacherAlerts(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

func (h *Handler) ListStudent(c *gin.Context) {
	list, err := h.Svc.StudentAlerts(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

// SetStatus POST /teacher/alerts/:id/status {status, kind} —— kind: session(默认) / lesson。
func (h *Handler) SetStatus(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	var req struct {
		Status string `json:"status"`
		Kind   string `json:"kind"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	if req.Kind == "" {
		req.Kind = "session"
	}
	if err := h.Svc.SetStatus(ctxid.From(c), id, req.Kind, req.Status); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

// SetNote POST /teacher/alerts/:id/note {note, kind} —— 处理备注。
func (h *Handler) SetNote(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	var req struct {
		Note string `json:"note"`
		Kind string `json:"kind"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	if req.Kind == "" {
		req.Kind = "session"
	}
	if err := h.Svc.SetNote(ctxid.From(c), id, req.Kind, req.Note); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

func writeErr(c *gin.Context, err error) {
	switch err {
	case ErrForbidden:
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "无权限")
	case ErrNotFound:
		resp.Fail(c, http.StatusNotFound, 404, "记录不存在")
	case ErrBadInput:
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
	default:
		resp.Fail(c, http.StatusInternalServerError, 500, err.Error())
	}
}
