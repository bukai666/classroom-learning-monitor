package live

import (
	"net/http"
	"strconv"
	"time"

	"classmonitor/internal/pkg/ctxid"
	"classmonitor/internal/pkg/resp"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type Handler struct {
	Svc *Service
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  512,
	WriteBufferSize: 512,
}

// CurrentStudent GET /student/live-lesson
func (h *Handler) CurrentStudent(c *gin.Context) {
	dto, err := h.Svc.CurrentForStudent(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// Submit POST /student/live-lesson/feedback
func (h *Handler) Submit(c *gin.Context) {
	var in struct {
		Score   int      `json:"score"`
		Reasons []string `json:"reasons"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	if err := h.Svc.Submit(ctxid.From(c), in.Score, in.Reasons); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

// CurrentTeacher GET /teacher/live-lesson
func (h *Handler) CurrentTeacher(c *gin.Context) {
	dto, err := h.Svc.CurrentForTeacher(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// EndEarly POST /teacher/live-lesson/:id/end-early
func (h *Handler) EndEarly(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	if err := h.Svc.EndEarly(ctxid.From(c), id); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

// Close POST /teacher/live-lesson/:id/close
func (h *Handler) Close(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	if err := h.Svc.Close(ctxid.From(c), id); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

// Reports GET /teacher/lesson-reports
func (h *Handler) Reports(c *gin.Context) {
	from, to := parseClock(c.Query("from")), parseClock(c.Query("to"))
	list, err := h.Svc.Reports(ctxid.From(c), from, to, c.Query("course_name"))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

// ExportReports GET /teacher/lesson-reports/export
func (h *Handler) ExportReports(c *gin.Context) {
	from, to := parseClock(c.Query("from")), parseClock(c.Query("to"))
	list, err := h.Svc.Reports(ctxid.From(c), from, to, c.Query("course_name"))
	if err != nil {
		writeErr(c, err)
		return
	}
	buf, err := ExportReports(list)
	if err != nil {
		resp.Fail(c, http.StatusInternalServerError, 500, "导出失败")
		return
	}
	c.Header("Content-Disposition", "attachment; filename=lesson-history.xlsx")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf)
}

// Roster GET /teacher/course-roster?course_name=
func (h *Handler) Roster(c *gin.Context) {
	students, courses, err := h.Svc.CourseRoster(ctxid.From(c), c.Query("course_name"))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"students": students, "courses": courses})
}

// Enroll POST /teacher/course-roster
func (h *Handler) Enroll(c *gin.Context) {
	var in struct {
		CourseName string `json:"course_name"`
		StudentNo  string `json:"student_no"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.CourseName == "" || in.StudentNo == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "请填写课程和学号")
		return
	}
	n, err := h.Svc.EnrollStudent(ctxid.From(c), in.CourseName, in.StudentNo)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"added": n})
}

func parseClock(s string) *time.Time {
	if s == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return &t
		}
	}
	return nil
}

// Timetable GET /teacher/timetable-lessons —— 教师本周生效的课表（我的课堂）。
func (h *Handler) Timetable(c *gin.Context) {
	week, total, groups, err := h.Svc.TeacherTimetable(ctxid.From(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"week": week, "total": total, "groups": groups})
}

// NotifyWS GET /notify/ws?token= —— 学生端全局通知通道。
func (h *Handler) NotifyWS(c *gin.Context) {
	role, _ := c.Get("role")
	rs, _ := role.(string)
	if rs != "student" && rs != "teacher" {
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "无权限")
		return
	}
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	uid := ctxid.From(c)
	ch := h.Svc.Hub.Join(uid)
	defer h.Svc.Hub.Leave(uid, ch)

	// 读取客户端消息仅为探测断连，收到任何读错误即退出推送循环
	go func() {
		conn.SetReadDeadline(time.Now().Add(24 * time.Hour))
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				conn.Close()
				return
			}
		}
	}()
	for payload := range ch {
		if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
			return
		}
	}
}

func writeErr(c *gin.Context, err error) {
	switch err {
	case ErrNoLesson:
		resp.Fail(c, http.StatusNotFound, 17001, "当前不在上课时段")
	case ErrLocked:
		resp.Fail(c, http.StatusForbidden, 17002, "本节课尚未下课，反馈未解锁")
	case ErrBadScore:
		resp.Fail(c, http.StatusBadRequest, 17003, "分数应为 1–6")
	case ErrNeedReason:
		resp.Fail(c, http.StatusBadRequest, 17005, "较低分请至少选择一项原因")
	case ErrBadReason:
		resp.Fail(c, http.StatusBadRequest, 17006, "原因标签无效")
	case ErrForbidden:
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "无权限")
	case ErrNoStudent:
		resp.Fail(c, http.StatusNotFound, 17007, "找不到该学号的学生")
	case ErrNotFound:
		resp.Fail(c, http.StatusNotFound, 404, "课堂不存在")
	case ErrNotOngoing:
		resp.Fail(c, http.StatusBadRequest, 17004, "课堂已不在进行中")
	default:
		resp.Fail(c, http.StatusInternalServerError, 500, err.Error())
	}
}
