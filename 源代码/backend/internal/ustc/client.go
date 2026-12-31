// Package ustc 实现对中国科学技术大学统一身份认证（id.ustc.edu.cn）
// 的模拟登录，并登录教务系统拉取学生课表。支持两条链路：
//
//   - 研究生：yjs1.ustc.edu.cn（正方），课表接口
//     /gsapp/sys/kbcxappustc/modules/xskbcx/xskbxxcx.do
//   - 本科生：jw.ustc.edu.cn（金智 EAMS），课表接口
//     /ws/schedule-table/datum + /ws/for-std/course-select/selected-lessons
//
// 登录协议（2026-09 逆向自 id.ustc.edu.cn 前端 main bundle）：
//  1. GET 各系统的 CAS 入口逐跳 302 至统一认证登录页
//     id.ustc.edu.cn/cas/login?service=...
//  2. 登录页隐藏元素 #login-croypto 提供 Base64 的 AES 密钥，
//     #login-page-flowkey 提供 execution 流程令牌
//  3. 密码经 AES-ECB/PKCS7 加密后，以表单 POST 回 /cas/login：
//     username / password(密文) / croypto(密钥原文) / execution /
//     type=UsernamePassword / _eventId=submit / geolocation / captcha_code
//  4. 认证成功后 302 携带 ticket 回目标系统，系统写入会话 Cookie
//
// 若学校调整登录页结构或教务接口，仅需更新本包内的常量与正则。
package ustc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// JWBase 本科综合教务系统（金智 EAMS）
	JWBase = "https://jw.ustc.edu.cn"
	// YJSBase 研究生系统（正方）
	YJSBase = "https://yjs1.ustc.edu.cn"
	// JWEntry 本科教务的统一身份认证入口
	JWEntry = JWBase + "/ucas-sso/login"
	// YJSTimetableEntry 研究生课表接口，追加 forceCas=1 即重定向至统一身份认证
	YJSTimetableEntry = YJSBase + "/gsapp/sys/kbcxappustc/modules/xskbcx/xskbxxcx.do?forceCas=1"

	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var (
	ErrBadCredentials = errors.New("ustc: 学号或密码错误")
	ErrNotLoggedIn    = errors.New("ustc: 目标系统登录态未建立")

	reCroypto  = regexp.MustCompile(`<p[^>]*id="login-croypto"[^>]*>\s*([^<]+?)\s*</p>`)
	reFlowkey  = regexp.MustCompile(`<p[^>]*id="login-page-flowkey"[^>]*>\s*([^<]+?)\s*</p>`)
	reExecForm = regexp.MustCompile(`name="execution"[^>]*value="([^"]+)"`)
)

// Client 持有整条登录链路的会话 Cookie。
type Client struct {
	http *http.Client
}

// NewClient 创建带 CookieJar 的客户端。
func NewClient() (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &Client{http: &http.Client{
		Jar:     jar,
		Timeout: 30 * time.Second,
	}}, nil
}

func (c *Client) do(ctx context.Context, method, rawURL, contentType string, body io.Reader, referer string, extra map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	return c.http.Do(req)
}

func (c *Client) get(ctx context.Context, rawURL string) (*http.Response, error) {
	return c.do(ctx, http.MethodGet, rawURL, "", nil, "", nil)
}

// Login 走统一身份认证后进入 serviceEntry 指定的系统，会话保留在 Client 中。
// username/password 仅在内存中使用，不落任何存储与日志。
func (c *Client) Login(ctx context.Context, serviceEntry, username, password string) error {
	if username == "" || password == "" {
		return ErrBadCredentials
	}

	// 第一跳：进入目标系统的 CAS 入口，自动跟随 302 至 CAS 登录页。
	resp, err := c.get(ctx, serviceEntry)
	if err != nil {
		return fmt.Errorf("ustc: 访问统一身份认证失败: %w", err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	casURL := resp.Request.URL.String()
	if !strings.Contains(casURL, "/cas/login") {
		return fmt.Errorf("ustc: 未到达统一身份认证登录页（%s）", casURL)
	}

	croypto := firstSubmatch(reCroypto, page)
	if croypto == "" {
		return errors.New("ustc: 登录页缺少加密密钥，学校认证页结构可能已调整")
	}
	execution := firstSubmatch(reExecForm, page)
	if execution == "" {
		execution = firstSubmatch(reFlowkey, page)
	}
	if execution == "" {
		return errors.New("ustc: 登录页缺少 execution 令牌，学校认证页结构可能已调整")
	}

	encPassword, err := encryptPassword(croypto, password)
	if err != nil {
		return fmt.Errorf("ustc: 密码加密失败: %w", err)
	}

	form := url.Values{}
	form.Set("username", username)
	form.Set("password", encPassword)
	form.Set("croypto", croypto)
	form.Set("execution", execution)
	form.Set("type", "UsernamePassword")
	form.Set("_eventId", "submit")
	form.Set("geolocation", "")
	form.Set("captcha_code", "")

	post, err := c.do(ctx, http.MethodPost, casURL,
		"application/x-www-form-urlencoded",
		strings.NewReader(form.Encode()), casURL, nil)
	if err != nil {
		return fmt.Errorf("ustc: 提交登录失败: %w", err)
	}
	defer post.Body.Close()
	finalURL := post.Request.URL.String()

	// 认证失败时 CAS 返回 200 登录页（URL 停留在 /cas/login）；
	// 成功则 302 携带 ticket 回目标系统，URL 离开 id.ustc.edu.cn。
	if strings.Contains(finalURL, "id.ustc.edu.cn") || strings.Contains(finalURL, "/cas/login") {
		return ErrBadCredentials
	}
	return nil
}

func urlHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return strings.TrimPrefix(strings.TrimPrefix(raw, "https://"), "http://")
	}
	return u.Host
}

func firstSubmatch(re *regexp.Regexp, data []byte) string {
	m := re.FindSubmatch(data)
	if len(m) < 2 {
		return ""
	}
	return string(m[1])
}
