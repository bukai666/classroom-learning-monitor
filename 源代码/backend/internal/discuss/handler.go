package discuss

import (
	"net/http"
	"strconv"

	"classmonitor/internal/pkg/ctxid"
	"classmonitor/internal/pkg/resp"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type Handler struct {
	Svc    *Service
	Secret string
}

var upgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

func scopeFrom(c *gin.Context) (string, int64, bool) {
	if id, err := strconv.ParseInt(c.Param("id"), 10, 64); err == nil && id > 0 {
		return "session", id, true
	}
	return "", 0, false
}

func lessonScopeFrom(c *gin.Context) (string, int64, bool) {
	if id, err := strconv.ParseInt(c.Param("id"), 10, 64); err == nil && id > 0 {
		return "lesson", id, true
	}
	return "", 0, false
}

// List GET /sessions/:id/messages —— 手动开课（旧流程）的消息列表。
func (h *Handler) List(c *gin.Context) {
	scope, id, ok := scopeFrom(c)
	if !ok {
		resp.Fail(c, http.StatusBadRequest, 400, "会话无效")
		return
	}
	role, _ := c.Get("role")
	list, err := h.Svc.List(ctxid.From(c), role.(string), scope, id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

// ListLesson GET /lessons/:id/messages —— 课表课堂的互动消息列表。
func (h *Handler) ListLesson(c *gin.Context) {
	scope, id, ok := lessonScopeFrom(c)
	if !ok {
		resp.Fail(c, http.StatusBadRequest, 400, "课堂无效")
		return
	}
	role, _ := c.Get("role")
	list, err := h.Svc.List(ctxid.From(c), role.(string), scope, id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

// Send POST /sessions/:id/messages
func (h *Handler) Send(c *gin.Context) {
	scope, id, ok := scopeFrom(c)
	if !ok {
		resp.Fail(c, http.StatusBadRequest, 400, "会话无效")
		return
	}
	h.send(c, scope, id)
}

// SendLesson POST /lessons/:id/messages —— 弹幕/提问走这里。
func (h *Handler) SendLesson(c *gin.Context) {
	scope, id, ok := lessonScopeFrom(c)
	if !ok {
		resp.Fail(c, http.StatusBadRequest, 400, "课堂无效")
		return
	}
	h.send(c, scope, id)
}

func (h *Handler) send(c *gin.Context, scope string, id int64) {
	var in SendInput
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	role, _ := c.Get("role")
	dto, err := h.Svc.Send(ctxid.From(c), role.(string), scope, id, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// ToggleLike POST /messages/:id/like —— 两种作用域通用。
func (h *Handler) ToggleLike(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "消息无效")
		return
	}
	role, _ := c.Get("role")
	dto, err := h.Svc.ToggleLike(ctxid.From(c), role.(string), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

// SetFlag POST /messages/:id/flag —— 教师标记提问已答 / 置顶。
func (h *Handler) SetFlag(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "消息无效")
		return
	}
	var req struct {
		Action string `json:"action"` // resolve / pin
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Action == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	dto, err := h.Svc.SetFlag(ctxid.From(c), id, req.Action)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, dto)
}

func (h *Handler) Upload(c *gin.Context) {
	if c.Request.ContentLength > maxUpload {
		resp.Fail(c, http.StatusBadRequest, resp.BadFile, "文件非法")
		return
	}
	fh, err := c.FormFile("file")
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, resp.BadFile, "文件非法")
		return
	}
	f, err := fh.Open()
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, resp.BadFile, "文件非法")
		return
	}
	defer f.Close()
	role, _ := c.Get("role")
	rec, err := h.Svc.SaveUpload(ctxid.From(c), role.(string), fh.Filename, fh.Size, f)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"id": rec.ID, "mime": rec.Mime, "size": rec.Size})
}

func (h *Handler) Download(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "文件无效")
		return
	}
	role, _ := c.Get("role")
	rec, err := h.Svc.OpenFile(ctxid.From(c), role.(string), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.Header("Content-Type", rec.Mime)
	c.File(rec.StoragePath)
}

// WS GET /ws?session_id= —— 手动开课讨论通道。
func (h *Handler) WS(c *gin.Context) {
	sid, err := strconv.ParseInt(c.Query("session_id"), 10, 64)
	if err != nil || sid == 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "会话无效")
		return
	}
	role, _ := c.Get("role")
	rs, _ := role.(string)
	if _, err := h.Svc.List(ctxid.From(c), rs, "session", sid); err != nil {
		writeErr(c, err)
		return
	}
	h.serve(c, h.Svc.Hub, sid)
}

// LessonWS GET /lesson-ws?lesson_id= —— 课表课堂弹幕/互动通道。
func (h *Handler) LessonWS(c *gin.Context) {
	lid, err := strconv.ParseInt(c.Query("lesson_id"), 10, 64)
	if err != nil || lid == 0 {
		resp.Fail(c, http.StatusBadRequest, 400, "课堂无效")
		return
	}
	role, _ := c.Get("role")
	rs, _ := role.(string)
	if _, err := h.Svc.List(ctxid.From(c), rs, "lesson", lid); err != nil {
		writeErr(c, err)
		return
	}
	h.serve(c, h.Svc.LessonHub, lid)
}

func (h *Handler) serve(c *gin.Context, hub *Hub, room int64) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	ch := hub.Join(room)
	defer hub.Leave(room, ch)
	for payload := range ch {
		if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
			return
		}
	}
}

func writeErr(c *gin.Context, err error) {
	switch err {
	case ErrForbidden:
		resp.Fail(c, http.StatusForbidden, resp.Forbidden, "无权限")
	case ErrNoSession:
		resp.Fail(c, http.StatusBadRequest, resp.NoSession, "当前没有正在进行的课堂")
	case ErrLessonClosed:
		resp.Fail(c, http.StatusBadRequest, 21002, "本节课已结束，互动通道关闭")
	case ErrBadFile:
		resp.Fail(c, http.StatusBadRequest, resp.BadFile, "文件非法")
	case ErrBadText:
		resp.Fail(c, http.StatusBadRequest, 400, "消息内容非法")
	case ErrTooFast:
		resp.Fail(c, http.StatusTooManyRequests, resp.DanmakuTooFast, "发言太快，歇 2 秒再发")
	case ErrNotFound:
		resp.Fail(c, http.StatusNotFound, 404, "记录不存在")
	default:
		resp.Fail(c, http.StatusInternalServerError, 500, err.Error())
	}
}
