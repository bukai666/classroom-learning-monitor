package attendance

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

// Start POST /teacher/attendance/start {lesson_id, duration_sec}
func (h *Handler) Start(c *gin.Context) {
	var in struct {
		LessonID    int64 `json:"lesson_id"`
		DurationSec int   `json:"duration_sec"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.LessonID <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	dto, err := h.Svc.Start(ctxid.From(c), in.LessonID, in.DurationSec)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// Status GET /teacher/attendance/slots/:id
func (h *Handler) Status(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	dto, err := h.Svc.Status(ctxid.From(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// Close POST /teacher/attendance/slots/:id/close
func (h *Handler) Close(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	dto, err := h.Svc.Close(ctxid.From(c), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// History GET /teacher/attendance/lessons
func (h *Handler) History(c *gin.Context) {
	list, err := h.Svc.TeacherHistory(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

// StudentCurrent GET /student/attendance/current
func (h *Handler) StudentCurrent(c *gin.Context) {
	dto, err := h.Svc.StudentCurrent(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// Sign POST /student/attendance/sign {slot_id, code}
func (h *Handler) Sign(c *gin.Context) {
	var in struct {
		SlotID int64  `json:"slot_id"`
		Code   string `json:"code"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.SlotID <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	dto, err := h.Svc.Sign(ctxid.From(c), in.SlotID, in.Code)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// MyRecords GET /student/attendance/me
func (h *Handler) MyRecords(c *gin.Context) {
	rows, sum, err := h.Svc.MyRecords(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": rows, "total": len(rows), "summary": sum})
}

func writeErr(c *gin.Context, err error) {
	switch err {
	case ErrForbidden:
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "无权限")
	case ErrNotFound:
		resp.Fail(c, http.StatusNotFound, 404, "当前没有可签到的课堂")
	case ErrNotOngoing:
		resp.Fail(c, http.StatusBadRequest, 18004, "课堂不在进行中，无法发起签到")
	case ErrClosed:
		resp.Fail(c, http.StatusBadRequest, resp.AttendanceClosed, "签到已截止")
	case ErrBadCode:
		resp.Fail(c, http.StatusBadRequest, resp.AttendanceBadCode, "验证码不正确")
	case ErrDup:
		resp.Fail(c, http.StatusBadRequest, resp.AttendanceDup, "已经签过到了")
	case ErrNotRoster:
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "你不在本节课的花名册中")
	default:
		resp.Fail(c, http.StatusInternalServerError, 500, err.Error())
	}
}
