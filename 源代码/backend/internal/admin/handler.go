package admin

import (
	"net/http"
	"strconv"
	"time"

	"classmonitor/internal/model"
	"classmonitor/internal/pkg/ctxid"
	"classmonitor/internal/pkg/resp"
	"classmonitor/internal/pkg/vclock"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	Svc *Service
}

func (h *Handler) ListUsers(c *gin.Context) {
	list, err := h.Svc.ListUsers(c.Query("role"), c.Query("q"))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list, "total": len(list)})
}

func (h *Handler) CreateUser(c *gin.Context) {
	var in UserIn
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	user, err := h.Svc.CreateUser(in)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, user)
}

func (h *Handler) UpdateUser(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	var in UserIn
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	if err := h.Svc.UpdateUser(id, in); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

func (h *Handler) DeleteUser(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	if err := h.Svc.DeleteUser(ctxid.From(c), id); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

func (h *Handler) GetPeriod(c *gin.Context) {
	n, err := h.Svc.Period()
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"minutes": n})
}

func (h *Handler) PutPeriod(c *gin.Context) {
	var req struct {
		Minutes int `json:"minutes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		resp.Fail(c, http.StatusBadRequest, resp.BadPeriod, "周期非法")
		return
	}
	if err := h.Svc.SetPeriod(req.Minutes); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"minutes": req.Minutes})
}

// GetVirtualNow 查询虚拟时钟（测试辅助：把「现在」固定到真实课表内的时刻，
// 即可按真实课表驱动当堂课/签到/测验，无需伪造课表数据）。
func (h *Handler) GetVirtualNow(c *gin.Context) {
	v, ok := vclock.Configured()
	out := gin.H{"enabled": ok, "real_now": time.Now().Format("2006-01-02 15:04:05")}
	if ok {
		out["virtual_now"] = v.Format("2006-01-02 15:04")
	} else {
		out["virtual_now"] = ""
	}
	resp.OKData(c, out)
}

// PutVirtualNow 设置/清除虚拟时钟；virtual_now 传空恢复真实时间。重启后自动恢复真实。
func (h *Handler) PutVirtualNow(c *gin.Context) {
	var req struct {
		VirtualNow string `json:"virtual_now"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数不完整")
		return
	}
	if req.VirtualNow == "" {
		vclock.Clear()
		resp.OKData(c, gin.H{"enabled": false, "virtual_now": ""})
		return
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", req.VirtualNow, time.Local)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "时间格式应为 YYYY-MM-DD HH:MM")
		return
	}
	vclock.Set(t)
	resp.OKData(c, gin.H{"enabled": true, "virtual_now": t.Format("2006-01-02 15:04")})
}

func (h *Handler) ListClasses(c *gin.Context) {
	list, err := h.Svc.ListClasses()
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list})
}

func (h *Handler) CreateClass(c *gin.Context) {
	h.saveClass(c, 0)
}

func (h *Handler) UpdateClass(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "编号无效")
		return
	}
	h.saveClass(c, id)
}

func (h *Handler) saveClass(c *gin.Context, id int64) {
	var in model.Class
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	row, err := h.Svc.SaveClass(id, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, row)
}

func (h *Handler) DeleteClass(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.Svc.DeleteClass(id); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

func (h *Handler) ListCourses(c *gin.Context) {
	list, err := h.Svc.ListCourses()
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": list})
}

func (h *Handler) CreateCourse(c *gin.Context) {
	h.saveCourse(c, 0)
}

func (h *Handler) UpdateCourse(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	h.saveCourse(c, id)
}

func (h *Handler) saveCourse(c *gin.Context, id int64) {
	var in model.Course
	if err := c.ShouldBindJSON(&in); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
		return
	}
	row, err := h.Svc.SaveCourse(id, in)
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, row)
}

func (h *Handler) DeleteCourse(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.Svc.DeleteCourse(id); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

func writeErr(c *gin.Context, err error) {
	switch err {
	case ErrDuplicate:
		resp.Fail(c, http.StatusConflict, resp.DuplicateLogin, "学号或工号重复")
	case ErrBadPeriod:
		resp.Fail(c, http.StatusBadRequest, resp.BadPeriod, "周期非法")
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
