package notes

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

// ListMine GET /student/notes/mine
func (h *Handler) ListMine(c *gin.Context) {
	list, err := h.Svc.ListMine(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

// ListShared GET /notes/shared?course=&keyword= —— 学生/教师通用。
func (h *Handler) ListShared(c *gin.Context) {
	role, _ := c.Get("role")
	list, err := h.Svc.ListShared(ctxid.From(c), role.(string), c.Query("course"), c.Query("keyword"))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

// Create POST /student/notes
func (h *Handler) Create(c *gin.Context) {
	var in NoteIn
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	role, _ := c.Get("role")
	dto, err := h.Svc.Create(ctxid.From(c), role.(string), in)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// Update PUT /student/notes/:id
func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	var in NoteIn
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	dto, err := h.Svc.Update(ctxid.From(c), id, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// Delete DELETE /student/notes/:id
func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	if err := h.Svc.Delete(ctxid.From(c), id); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

// Get GET /notes/:id —— 详情。
func (h *Handler) Get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	role, _ := c.Get("role")
	dto, err := h.Svc.Get(ctxid.From(c), role.(string), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// ToggleLike POST /notes/:id/like
func (h *Handler) ToggleLike(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	dto, err := h.Svc.ToggleLike(ctxid.From(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// SetPin POST /teacher/notes/:id/pin {pinned: bool}
func (h *Handler) SetPin(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	var in struct {
		Pinned bool `json:"pinned"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	dto, err := h.Svc.SetPin(ctxid.From(c), id, in.Pinned)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

func writeErr(c *gin.Context, err error) {
	switch err {
	case ErrForbidden:
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "无权限查看这篇笔记")
	case ErrNotFound:
		resp.Fail(c, http.StatusNotFound, resp.NoteNotFound, "笔记不存在")
	case ErrBadInput:
		resp.Fail(c, http.StatusBadRequest, 400, "标题必填，正文不超过 2 万字")
	default:
		resp.Fail(c, http.StatusInternalServerError, 500, err.Error())
	}
}
