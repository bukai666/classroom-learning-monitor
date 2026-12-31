package timetable

import (
	"errors"
	"net/http"
	"strings"

	"classmonitor/internal/pkg/ctxid"
	"classmonitor/internal/pkg/resp"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	Svc *Service
}

type importReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Identity string `json:"identity"` // postgraduate（默认）/ undergraduate
}

// ImportFromUSTC 接收统一身份认证账密，登录并导入课表。
// 凭证只用于本次认证，不写入数据库与日志。
func (h *Handler) ImportFromUSTC(c *gin.Context) {
	var in importReq
	if err := c.ShouldBindJSON(&in); err != nil || in.Username == "" || in.Password == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "请填写学号与密码")
		return
	}
	result, err := h.Svc.ImportFromUSTC(c.Request.Context(), ctxid.From(c), in.Identity, ImportInput{
		Username: strings.TrimSpace(in.Username),
		Password: in.Password,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, result)
}

func (h *Handler) List(c *gin.Context) {
	rows, err := h.Svc.List(ctxid.From(c), c.Query("semester"))
	if err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"items": rows, "total": len(rows)})
}

func (h *Handler) Clear(c *gin.Context) {
	if err := h.Svc.Clear(ctxid.From(c), c.Query("semester")); err != nil {
		writeErr(c, err)
		return
	}
	resp.OKData(c, gin.H{"ok": true})
}

func writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrBadInput):
		resp.Fail(c, http.StatusBadRequest, 400, "参数无效")
	case errors.Is(err, ErrUSTCLogin):
		msg := "统一身份认证登录失败，请检查学号密码"
		if strings.Contains(err.Error(), "验证码") {
			msg = "登录触发验证码/风控，请稍后再试或在浏览器完成一次登录"
		}
		if strings.Contains(err.Error(), "ustc: 访问") || strings.Contains(err.Error(), "ustc: 提交") {
			msg = "无法连接学校认证服务，请稍后再试"
		}
		resp.Fail(c, http.StatusBadGateway, 16001, msg)
	case errors.Is(err, ErrUSTCFetch):
		resp.Fail(c, http.StatusBadGateway, 16002, "课表获取失败："+cleanUSTCMsg(err))
	default:
		resp.Fail(c, http.StatusInternalServerError, 500, err.Error())
	}
}

// cleanUSTCMsg 去掉内部错误前缀，只保留用户可读信息。
func cleanUSTCMsg(err error) string {
	msg := err.Error()
	for _, p := range []string{"ustc login failed: ", "ustc schedule fetch failed: ", "ustc: "} {
		msg = strings.ReplaceAll(msg, p, "")
	}
	return msg
}
