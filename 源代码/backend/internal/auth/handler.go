package auth

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"

	"classmonitor/internal/pkg/ctxid"
	"classmonitor/internal/pkg/resp"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	Svc *Service
}

func (h *Handler) LoginPassword(c *gin.Context) {
	var req struct {
		LoginName string `json:"login_name"`
		Password  string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.LoginName == "" || req.Password == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "参数不完整")
		return
	}
	pair, err := h.Svc.LoginPassword(req.LoginName, req.Password)
	if err != nil {
		resp.Fail(c, http.StatusUnauthorized, resp.Unauthorized, "账号或密码错误")
		return
	}
	resp.OKData(c, pair)
}

func (h *Handler) SendSMS(c *gin.Context) {
	var req struct {
		Phone string `json:"phone"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Phone == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "手机号不能为空")
		return
	}
	code, err := h.Svc.SendSMS(req.Phone)
	if err == ErrSMSTooSoon {
		resp.Fail(c, http.StatusTooManyRequests, resp.SMSInvalid, "发送过于频繁")
		return
	}
	if err != nil {
		resp.Fail(c, http.StatusInternalServerError, 500, "发送失败")
		return
	}
	resp.OKData(c, gin.H{"sent": true, "mock_code": code})
}

func (h *Handler) LoginSMS(c *gin.Context) {
	var req struct {
		Phone string `json:"phone"`
		Code  string `json:"code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Phone == "" || req.Code == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "参数不完整")
		return
	}
	pair, err := h.Svc.LoginSMS(req.Phone, req.Code)
	if err != nil {
		resp.Fail(c, http.StatusUnauthorized, resp.SMSInvalid, "验证码不正确或已失效")
		return
	}
	resp.OKData(c, pair)
}

func (h *Handler) SendEmail(c *gin.Context) {
	var req struct {
		Email   string `json:"email"`
		Purpose string `json:"purpose"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Email == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "邮箱不能为空")
		return
	}
	uid := ctxid.From(c)
	if uid == 0 {
		if raw := c.GetHeader("Authorization"); len(raw) > 7 && raw[:7] == "Bearer " {
			if claims, err := ParseAccess(h.Svc.JWTSecret, raw[7:]); err == nil {
				uid = claims.UserID
			}
		}
	}
	code, mock, err := h.Svc.SendEmail(req.Email, req.Purpose, uid)
	if errors.Is(err, ErrSMSTooSoon) {
		resp.Fail(c, http.StatusTooManyRequests, resp.SMSInvalid, "发送过于频繁")
		return
	}
	if errors.Is(err, ErrBadEmail) {
		resp.Fail(c, http.StatusBadRequest, 400, "邮箱格式不正确")
		return
	}
	if errors.Is(err, ErrEmailNotBound) {
		resp.Fail(c, http.StatusUnauthorized, resp.SMSInvalid, "该邮箱尚未绑定，请先到个人中心绑定")
		return
	}
	if errors.Is(err, ErrBadCredential) {
		resp.Fail(c, http.StatusUnauthorized, resp.Unauthorized, "请先登录再绑定邮箱")
		return
	}
	if err != nil {
		log.Printf("email send failed: %v", err)
		resp.Fail(c, http.StatusInternalServerError, 500, "邮件发送失败，请稍后重试")
		return
	}
	out := gin.H{"sent": true}
	if mock {
		out["mock_code"] = code
	}
	resp.OKData(c, out)
}

func (h *Handler) LoginEmail(c *gin.Context) {
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Email == "" || req.Code == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "参数不完整")
		return
	}
	pair, err := h.Svc.LoginEmail(req.Email, req.Code)
	if errors.Is(err, ErrBadEmail) {
		resp.Fail(c, http.StatusBadRequest, 400, "邮箱格式不正确")
		return
	}
	if err != nil {
		resp.Fail(c, http.StatusUnauthorized, resp.SMSInvalid, "验证码不正确或已失效")
		return
	}
	resp.OKData(c, pair)
}

func (h *Handler) BindEmail(c *gin.Context) {
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Email == "" || req.Code == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "参数不完整")
		return
	}
	err := h.Svc.BindEmail(ctxid.From(c), req.Email, req.Code)
	if errors.Is(err, ErrBadEmail) {
		resp.Fail(c, http.StatusBadRequest, 400, "邮箱格式不正确")
		return
	}
	if errors.Is(err, ErrEmailTaken) {
		resp.Fail(c, http.StatusConflict, 400, "该邮箱已绑定其他账号")
		return
	}
	if err != nil {
		resp.Fail(c, http.StatusUnauthorized, resp.SMSInvalid, "验证码不正确或已失效")
		return
	}
	resp.OKData(c, gin.H{"bound": true})
}

func (h *Handler) UnbindEmail(c *gin.Context) {
	if err := h.Svc.UnbindEmail(ctxid.From(c)); err != nil {
		resp.Fail(c, http.StatusInternalServerError, 500, "解绑失败")
		return
	}
	resp.OKData(c, gin.H{"unbound": true})
}

func (h *Handler) OAuthURL(c *gin.Context) {
	provider := c.Param("provider")
	loginName := c.Query("login_name")
	openid := mockOpenID(provider, loginName)
	u := "/api/v1/auth/oauth/" + provider + "/callback?openid=" + url.QueryEscape(openid)
	if loginName != "" {
		u += "&login_name=" + url.QueryEscape(loginName)
	}
	resp.OKData(c, gin.H{
		"url":      u,
		"provider": provider,
		"openid":   openid,
	})
}

func (h *Handler) OAuthStart(c *gin.Context) {
	provider := c.Param("provider")
	if provider != "wechat" && provider != "qq" {
		resp.Fail(c, http.StatusBadRequest, 400, "不支持的登录方式")
		return
	}
	mode := c.DefaultQuery("mode", "login")
	st := OAuthStateClaims{Mode: mode, Provider: provider, LoginName: c.Query("login_name"), Role: c.Query("role")}
	if tok := c.Query("access_token"); tok != "" {
		if claims, err := ParseAccess(h.Svc.JWTSecret, tok); err == nil {
			st.UserID = claims.UserID
			if st.Role == "" {
				st.Role = claims.Role
			}
		}
	}
	if mode == "bind" && st.UserID == 0 {
		c.Redirect(http.StatusFound, h.Svc.DoneURL(url.Values{"error": {"未登录无法绑定"}}))
		return
	}
	state, err := SignOAuthState(h.Svc.JWTSecret, st)
	if err != nil {
		resp.Fail(c, http.StatusInternalServerError, 500, "无法开始授权")
		return
	}
	if h.Svc.OfficialOAuth(provider) {
		loc, err := h.Svc.OfficialAuthorizeURL(provider, state)
		if err != nil {
			resp.Fail(c, http.StatusInternalServerError, 500, "无法开始授权")
			return
		}
		c.Redirect(http.StatusFound, loc)
		return
	}
	c.Redirect(http.StatusFound, h.Svc.GateURL(provider, state))
}

func (h *Handler) OAuthCallback(c *gin.Context) {
	provider := c.Param("provider")
	if state := c.Query("state"); state != "" {
		st, err := ParseOAuthState(h.Svc.JWTSecret, state)
		if err != nil || st.Provider != provider {
			c.Redirect(http.StatusFound, h.Svc.DoneURL(url.Values{"error": {"授权已过期，请重试"}}))
			return
		}
		openid := c.Query("openid")
		if code := c.Query("code"); code != "" && h.Svc.OfficialOAuth(provider) {
			openid, err = h.Svc.ExchangeOfficialOpenID(provider, code)
			if err != nil {
				c.Redirect(http.StatusFound, h.Svc.DoneURL(url.Values{"error": {"开放平台授权失败"}}))
				return
			}
		}
		if openid == "" {
			c.Redirect(http.StatusFound, h.Svc.DoneURL(url.Values{"error": {"未取得第三方账号"}}))
			return
		}
		c.Redirect(http.StatusFound, h.Svc.DoneURL(h.Svc.CompleteOAuth(st, openid)))
		return
	}
	loginName := c.Query("login_name")
	openid := c.DefaultQuery("openid", mockOpenID(provider, loginName))
	pair, err := h.Svc.MockOAuthLogin(provider, openid, loginName)
	if err != nil {
		resp.OKData(c, gin.H{"need_bind": true, "provider": provider, "openid": openid, "login_name": loginName})
		return
	}
	resp.OKData(c, pair)
}

func (h *Handler) OAuthConfirm(c *gin.Context) {
	provider := c.Param("provider")
	var req struct {
		State   string `json:"state"`
		Account string `json:"account"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.State == "" || req.Account == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "请填写QQ号或微信号")
		return
	}
	st, err := ParseOAuthState(h.Svc.JWTSecret, req.State)
	if err != nil || st.Provider != provider {
		resp.Fail(c, http.StatusUnauthorized, resp.Unauthorized, "授权已过期，请重试")
		return
	}
	openid, err := AccountOpenID(provider, req.Account)
	if err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "账号格式不正确")
		return
	}
	resp.OKData(c, gin.H{"redirect": h.Svc.DoneURL(h.Svc.CompleteOAuth(st, openid))})
}

func (h *Handler) BindOAuth(c *gin.Context) {
	var req struct {
		LoginName string `json:"login_name"`
		Password  string `json:"password"`
		Provider  string `json:"provider"`
		OpenID    string `json:"openid"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.LoginName == "" || req.Password == "" || req.Provider == "" || req.OpenID == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "参数不完整")
		return
	}
	pair, err := h.Svc.LoginPassword(req.LoginName, req.Password)
	if err != nil {
		resp.Fail(c, http.StatusUnauthorized, resp.Unauthorized, "账号或密码错误")
		return
	}
	if err := h.Svc.BindOAuth(pair.User.ID, req.Provider, req.OpenID); err != nil {
		bindFail(c, err)
		return
	}
	resp.OKData(c, pair)
}

func (h *Handler) BindMe(c *gin.Context) {
	var req struct {
		Provider string `json:"provider"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Provider == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "参数不完整")
		return
	}
	openid, err := h.Svc.BindSelf(ctxid.From(c), req.Provider)
	if err != nil {
		bindFail(c, err)
		return
	}
	resp.OKData(c, gin.H{"provider": req.Provider, "openid": openid, "bound": true})
}

func (h *Handler) UnbindOAuth(c *gin.Context) {
	if err := h.Svc.UnbindSelf(ctxid.From(c), c.Param("provider")); err != nil {
		bindFail(c, err)
		return
	}
	resp.OKData(c, gin.H{"unbound": true})
}

func (h *Handler) ChangePassword(c *gin.Context) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		resp.Fail(c, http.StatusBadRequest, 400, "参数不完整")
		return
	}
	err := h.Svc.ChangePassword(ctxid.From(c), req.OldPassword, req.NewPassword)
	if errors.Is(err, ErrWeakPassword) {
		resp.Fail(c, http.StatusBadRequest, 400, "新密码至少 8 位")
		return
	}
	if err != nil {
		resp.Fail(c, http.StatusUnauthorized, resp.Unauthorized, "旧密码不正确")
		return
	}
	resp.OKData(c, gin.H{"changed": true})
}

func (h *Handler) Me(c *gin.Context) {
	profile, err := h.Svc.Profile(ctxid.From(c))
	if err != nil {
		resp.Fail(c, http.StatusUnauthorized, resp.Unauthorized, "未登录")
		return
	}
	resp.OKData(c, profile)
}

// LoginUSTC POST /auth/login/ustc —— 学生学号登录（科大统一身份认证直登）。
// 账密与「课表导入」相同；本地无此学号会自动开通学生账号并回填课表。
func (h *Handler) LoginUSTC(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Identity string `json:"identity"` // undergraduate（默认）/ postgraduate
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Username == "" || req.Password == "" {
		resp.Fail(c, http.StatusBadRequest, 400, "请填写学号与密码")
		return
	}
	out, err := h.Svc.LoginUSTC(c.Request.Context(), req.Username, req.Password, req.Identity)
	if err != nil {
		msg := "统一身份认证登录失败，请检查学号密码"
		if strings.Contains(err.Error(), "验证码") {
			msg = "登录触发验证码/风控，请稍后再试或在浏览器完成一次登录"
		}
		if strings.Contains(err.Error(), "ustc: 访问") || strings.Contains(err.Error(), "ustc: 提交") {
			msg = "无法连接学校认证服务，请稍后再试"
		}
		resp.Fail(c, http.StatusUnauthorized, resp.USTCLoginFailed, msg)
		return
	}
	resp.OKData(c, gin.H{
		"access_token":      out.Pair.AccessToken,
		"refresh_token":     out.Pair.RefreshToken,
		"role":              out.Pair.Role,
		"user":              out.Pair.User,
		"provisioned":       out.Provisioned,
		"timetable_synced":  out.TimetableSynced,
		"timetable_courses": out.TimetableCourses,
	})
}

func bindFail(c *gin.Context, err error) {
	if errors.Is(err, ErrOAuthTaken) {
		resp.Fail(c, http.StatusConflict, 400, "该第三方账号已绑定其他用户")
		return
	}
	if errors.Is(err, ErrBadProvider) {
		resp.Fail(c, http.StatusBadRequest, 400, "不支持的登录方式")
		return
	}
	resp.Fail(c, http.StatusInternalServerError, 500, "绑定失败")
}
