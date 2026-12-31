package auth

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var accountOK = regexp.MustCompile(`^[A-Za-z0-9_\-]{3,32}$`)

func (s *Service) oauthApp(provider string) (id, secret, redirect string, ok bool) {
	switch provider {
	case "wechat":
		id, secret, redirect = s.WeChat.AppID, s.WeChat.AppSecret, s.WeChat.RedirectURI
	case "qq":
		id, secret, redirect = s.QQ.AppID, s.QQ.AppSecret, s.QQ.RedirectURI
	default:
		return "", "", "", false
	}
	return id, secret, redirect, id != "" && secret != ""
}

func (s *Service) OfficialOAuth(provider string) bool {
	_, _, _, ok := s.oauthApp(provider)
	return ok
}

func (s *Service) frontendOrigin() string {
	if s.FrontendOrigin != "" {
		return strings.TrimRight(s.FrontendOrigin, "/")
	}
	return "http://localhost:5173"
}

func (s *Service) callbackURI(provider, redirect string) string {
	if redirect != "" {
		return redirect
	}
	return fmt.Sprintf("http://localhost:8080/api/v1/auth/oauth/%s/callback", provider)
}

func (s *Service) OfficialAuthorizeURL(provider, state string) (string, error) {
	id, secret, redirect, ok := s.oauthApp(provider)
	if !ok || secret == "" {
		return "", ErrBadProvider
	}
	cb := url.QueryEscape(s.callbackURI(provider, redirect))
	st := url.QueryEscape(state)
	if provider == "wechat" {
		return fmt.Sprintf("https://open.weixin.qq.com/connect/qrconnect?appid=%s&redirect_uri=%s&response_type=code&scope=snsapi_login&state=%s#wechat_redirect",
			url.QueryEscape(id), cb, st), nil
	}
	return fmt.Sprintf("https://graph.qq.com/oauth2.0/authorize?response_type=code&client_id=%s&redirect_uri=%s&state=%s&scope=get_user_info",
		url.QueryEscape(id), cb, st), nil
}

func (s *Service) GateURL(provider, state string) string {
	return s.frontendOrigin() + "/oauth-gate/" + provider + "?state=" + url.QueryEscape(state)
}

func (s *Service) DoneURL(q url.Values) string {
	return s.frontendOrigin() + "/oauth-done?" + q.Encode()
}

func AccountOpenID(provider, account string) (string, error) {
	acc := strings.TrimSpace(account)
	if !accountOK.MatchString(acc) {
		return "", ErrBadCredential
	}
	if strings.EqualFold(acc, "demo") {
		return mockOpenID(provider, ""), nil
	}
	return "live-" + provider + "-" + acc, nil
}

func (s *Service) ExchangeOfficialOpenID(provider, code string) (string, error) {
	id, secret, redirect, ok := s.oauthApp(provider)
	if !ok {
		return "", ErrBadProvider
	}
	client := &http.Client{Timeout: 10 * time.Second}
	if provider == "wechat" {
		u := fmt.Sprintf("https://api.weixin.qq.com/sns/oauth2/access_token?appid=%s&secret=%s&code=%s&grant_type=authorization_code",
			url.QueryEscape(id), url.QueryEscape(secret), url.QueryEscape(code))
		raw, err := getBody(client, u)
		if err != nil {
			return "", err
		}
		var out struct {
			OpenID  string `json:"openid"`
			ErrCode int    `json:"errcode"`
			ErrMsg  string `json:"errmsg"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return "", err
		}
		if out.ErrCode != 0 || out.OpenID == "" {
			return "", fmt.Errorf("wechat oauth: %s", out.ErrMsg)
		}
		return out.OpenID, nil
	}
	tokenURL := fmt.Sprintf("https://graph.qq.com/oauth2.0/token?grant_type=authorization_code&client_id=%s&client_secret=%s&code=%s&redirect_uri=%s",
		url.QueryEscape(id), url.QueryEscape(secret), url.QueryEscape(code), url.QueryEscape(s.callbackURI(provider, redirect)))
	raw, err := getBody(client, tokenURL)
	if err != nil {
		return "", err
	}
	vals, _ := url.ParseQuery(string(raw))
	access := vals.Get("access_token")
	if access == "" {
		return "", fmt.Errorf("qq oauth token failed")
	}
	me, err := getBody(client, "https://graph.qq.com/oauth2.0/me?access_token="+url.QueryEscape(access))
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(me))
	text = strings.TrimPrefix(text, "callback(")
	text = strings.TrimSuffix(text, ");")
	text = strings.TrimSpace(text)
	var out struct {
		OpenID string `json:"openid"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil || out.OpenID == "" {
		return "", fmt.Errorf("qq openid failed")
	}
	return out.OpenID, nil
}

func getBody(client *http.Client, rawURL string) ([]byte, error) {
	res, err := client.Get(rawURL)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

func (s *Service) CompleteOAuth(st *OAuthStateClaims, openid string) url.Values {
	q := url.Values{}
	if st.Provider != "wechat" && st.Provider != "qq" {
		q.Set("error", "不支持的登录方式")
		return q
	}
	if st.Mode == "bind" {
		if st.UserID == 0 {
			q.Set("error", "未登录无法绑定")
			return q
		}
		if err := s.BindOAuth(st.UserID, st.Provider, openid); err != nil {
			if err == ErrOAuthTaken {
				q.Set("error", "该第三方账号已绑定其他用户")
			} else {
				q.Set("error", "绑定失败")
			}
			return q
		}
		q.Set("bound", st.Provider)
		return q
	}
	pair, err := s.MockOAuthLogin(st.Provider, openid, st.LoginName)
	if err != nil {
		q.Set("need_bind", "1")
		q.Set("provider", st.Provider)
		q.Set("openid", openid)
		if st.LoginName != "" {
			q.Set("login_name", st.LoginName)
		}
		return q
	}
	if st.Role != "" && pair.Role != st.Role {
		q.Set("error", "这个账号与所选身份不一致")
		return q
	}
	q.Set("access_token", pair.AccessToken)
	q.Set("refresh_token", pair.RefreshToken)
	q.Set("role", pair.Role)
	return q
}
