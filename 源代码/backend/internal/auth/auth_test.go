package auth_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"classmonitor/internal/auth"
	"classmonitor/internal/config"
	"classmonitor/internal/model"
	"classmonitor/internal/pkg/resp"
	"classmonitor/internal/router"

	sqlite "github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setup(t *testing.T) (*gorm.DB, http.Handler) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.User{}, &model.SMSCode{}, &model.EmailCode{}, &model.OAuthBinding{}, &model.RefreshToken{},
		&model.Class{}, &model.StudentProfile{}, &model.StaffProfile{},
	); err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("Pass123456"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := []model.User{
		{Role: "student", LoginName: "2023001", PasswordHash: string(hash), Name: "学生甲", Age: 20, Gender: "男", Phone: "13800000001", Status: 1},
		{Role: "teacher", LoginName: "T1001", PasswordHash: string(hash), Name: "教师甲", Age: 35, Gender: "女", Phone: "13800000002", Status: 1},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}
	cls := model.Class{Grade: "2023级", Name: "软件2301", Major: "软件工程"}
	if err := db.Create(&cls).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.StudentProfile{
		UserID: users[0].ID, StudentNo: "2023001", Grade: "2023级", ClassID: cls.ID, Major: "软件工程",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.StaffProfile{UserID: users[1].ID, StaffNo: "T1001"}).Error; err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.App.JWTSecret = "test-secret"
	cfg.App.JWTAccessHours = 2
	cfg.App.JWTRefreshDays = 7
	cfg.App.FrontendOrigin = "http://oauth.test"
	return db, router.New(cfg, db)
}

func postJSON(t *testing.T, h http.Handler, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestPasswordLoginSuccess(t *testing.T) {
	_, h := setup(t)
	w := postJSON(t, h, "/api/v1/auth/login/password", map[string]string{
		"login_name": "2023001",
		"password":   "Pass123456",
	}, "")
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var out resp.Body
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Code != 0 {
		t.Fatalf("code=%d", out.Code)
	}
	data := out.Data.(map[string]any)
	if data["role"] != "student" || data["access_token"] == "" {
		t.Fatalf("unexpected data %#v", data)
	}
}

func TestPasswordLoginFail(t *testing.T) {
	_, h := setup(t)
	w := postJSON(t, h, "/api/v1/auth/login/password", map[string]string{
		"login_name": "2023001",
		"password":   "wrong",
	}, "")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", w.Code)
	}
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if out.Code != resp.Unauthorized {
		t.Fatalf("code=%d", out.Code)
	}
}

func TestStudentForbiddenOnTeacherAPI(t *testing.T) {
	_, h := setup(t)
	w := postJSON(t, h, "/api/v1/auth/login/password", map[string]string{
		"login_name": "2023001",
		"password":   "Pass123456",
	}, "")
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	token := out.Data.(map[string]any)["access_token"].(string)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/stats/current", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var denied resp.Body
	_ = json.Unmarshal(rec.Body.Bytes(), &denied)
	if denied.Code != resp.Forbidden {
		t.Fatalf("code=%d", denied.Code)
	}
}

func TestOAuthCallbackUsesOpenidColumn(t *testing.T) {
	db, h := setup(t)
	var user model.User
	if err := db.First(&user, "login_name = ?", "2023001").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.OAuthBinding{Provider: "wechat", OpenID: "mock-wechat-demo", UserID: user.ID}).Error; err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/wechat/callback?openid=mock-wechat-demo", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out resp.Body
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	data, _ := out.Data.(map[string]any)
	if out.Code != 0 || data["role"] != "student" || data["need_bind"] == true {
		t.Fatalf("oauth data=%#v body=%s", data, rec.Body.String())
	}
}

func TestOAuthStartAndConfirmBindLogin(t *testing.T) {
	_, h := setup(t)
	tok := loginToken(t, h, "2023001")
	start := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/qq/start?mode=bind&access_token="+tok, nil)
	sw := httptest.NewRecorder()
	h.ServeHTTP(sw, start)
	if sw.Code != http.StatusFound {
		t.Fatalf("start status=%d body=%s", sw.Code, sw.Body.String())
	}
	loc := sw.Header().Get("Location")
	if !strings.Contains(loc, "/oauth-gate/qq?state=") {
		t.Fatalf("location=%s", loc)
	}
	u, _ := url.Parse(loc)
	state := u.Query().Get("state")
	conf := postJSON(t, h, "/api/v1/auth/oauth/qq/confirm", map[string]string{"state": state, "account": "123456789"}, "")
	if conf.Code != http.StatusOK {
		t.Fatalf("confirm=%s", conf.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(conf.Body.Bytes(), &out)
	redir := out.Data.(map[string]any)["redirect"].(string)
	if !strings.Contains(redir, "bound=qq") {
		t.Fatalf("bind redirect=%s", redir)
	}
	loginStart := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/qq/start?mode=login&login_name=2023001&role=student", nil)
	lw := httptest.NewRecorder()
	h.ServeHTTP(lw, loginStart)
	lu, _ := url.Parse(lw.Header().Get("Location"))
	again := postJSON(t, h, "/api/v1/auth/oauth/qq/confirm", map[string]string{
		"state": lu.Query().Get("state"), "account": "123456789",
	}, "")
	_ = json.Unmarshal(again.Body.Bytes(), &out)
	loginTo := out.Data.(map[string]any)["redirect"].(string)
	if !strings.Contains(loginTo, "access_token=") || !strings.Contains(loginTo, "role=student") {
		t.Fatalf("login redirect=%s", loginTo)
	}
}

func TestOAuthURLAndLoginFollowsBoundAccount(t *testing.T) {
	_, h := setup(t)
	tok := loginToken(t, h, "2023001")
	bind := postJSON(t, h, "/api/v1/auth/oauth/bind-me", map[string]string{"provider": "wechat"}, tok)
	if bind.Code != http.StatusOK {
		t.Fatalf("bind-me=%s", bind.Body.String())
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/wechat/url?login_name=2023001", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var urlOut resp.Body
	_ = json.Unmarshal(rec.Body.Bytes(), &urlOut)
	info := urlOut.Data.(map[string]any)
	if info["openid"] != "mock-wechat-2023001" {
		t.Fatalf("url openid=%#v", info)
	}
	cb := httptest.NewRequest(http.MethodGet, info["url"].(string), nil)
	cw := httptest.NewRecorder()
	h.ServeHTTP(cw, cb)
	var out resp.Body
	_ = json.Unmarshal(cw.Body.Bytes(), &out)
	if out.Code != 0 || out.Data.(map[string]any)["role"] != "student" {
		t.Fatalf("login after personal bind=%s", cw.Body.String())
	}
}

func TestOAuthNeedBindThenPasswordBind(t *testing.T) {
	_, h := setup(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/qq/url?login_name=2023001", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var urlOut resp.Body
	_ = json.Unmarshal(rec.Body.Bytes(), &urlOut)
	cb := httptest.NewRequest(http.MethodGet, urlOut.Data.(map[string]any)["url"].(string), nil)
	cw := httptest.NewRecorder()
	h.ServeHTTP(cw, cb)
	var pending resp.Body
	_ = json.Unmarshal(cw.Body.Bytes(), &pending)
	data := pending.Data.(map[string]any)
	if data["need_bind"] != true {
		t.Fatalf("want need_bind, got %#v", data)
	}
	bound := postJSON(t, h, "/api/v1/auth/oauth/bind", map[string]string{
		"login_name": "2023001",
		"password":   "Pass123456",
		"provider":   "qq",
		"openid":     data["openid"].(string),
	}, "")
	if bound.Code != http.StatusOK {
		t.Fatalf("password bind=%s", bound.Body.String())
	}
	again := httptest.NewRecorder()
	h.ServeHTTP(again, httptest.NewRequest(http.MethodGet, urlOut.Data.(map[string]any)["url"].(string), nil))
	var out resp.Body
	_ = json.Unmarshal(again.Body.Bytes(), &out)
	if out.Code != 0 || out.Data.(map[string]any)["role"] != "student" {
		t.Fatalf("login after password bind=%s", again.Body.String())
	}
}

func TestOAuthFallsBackToDemoBinding(t *testing.T) {
	db, h := setup(t)
	var user model.User
	if err := db.First(&user, "login_name = ?", "2023001").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.OAuthBinding{Provider: "wechat", OpenID: "mock-wechat-demo", UserID: user.ID}).Error; err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/wechat/callback?openid=mock-wechat-2023001&login_name=2023001", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out resp.Body
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Code != 0 || out.Data.(map[string]any)["role"] != "student" {
		t.Fatalf("demo fallback=%s", rec.Body.String())
	}
}

func loginToken(t *testing.T, h http.Handler, name string) string {
	t.Helper()
	w := postJSON(t, h, "/api/v1/auth/login/password", map[string]string{
		"login_name": name, "password": "Pass123456",
	}, "")
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Data.(map[string]any)["access_token"].(string)
}

func TestMeIncludesStudentProfile(t *testing.T) {
	_, h := setup(t)
	tok := loginToken(t, h, "2023001")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	data := out.Data.(map[string]any)
	if data["login_name"] != "2023001" || data["grade"] != "2023级" || data["class_name"] != "软件2301" || data["major"] != "软件工程" {
		t.Fatalf("me=%#v", data)
	}
	binds, _ := data["bindings"].(map[string]any)
	if binds["wechat"] != false || binds["qq"] != false {
		t.Fatalf("bindings=%#v", binds)
	}
}

func TestBindAndUnbindSelf(t *testing.T) {
	_, h := setup(t)
	tok := loginToken(t, h, "2023001")
	w := postJSON(t, h, "/api/v1/auth/oauth/bind-me", map[string]string{"provider": "wechat"}, tok)
	if w.Code != http.StatusOK {
		t.Fatalf("bind status=%d body=%s", w.Code, w.Body.String())
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/wechat/callback?openid=mock-wechat-2023001", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out resp.Body
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Code != 0 || out.Data.(map[string]any)["role"] != "student" {
		t.Fatalf("login after bind=%s", rec.Body.String())
	}
	del := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/oauth/wechat", nil)
	del.Header.Set("Authorization", "Bearer "+tok)
	dw := httptest.NewRecorder()
	h.ServeHTTP(dw, del)
	if dw.Code != http.StatusOK {
		t.Fatalf("unbind=%s", dw.Body.String())
	}
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oauth/wechat/callback?openid=mock-wechat-2023001", nil)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	_ = json.Unmarshal(rec2.Body.Bytes(), &out)
	data, _ := out.Data.(map[string]any)
	if data["need_bind"] != true {
		t.Fatalf("after unbind want need_bind, got %#v", data)
	}
	other := loginToken(t, h, "T1001")
	postJSON(t, h, "/api/v1/auth/oauth/bind-me", map[string]string{"provider": "wechat"}, tok)
	stolen := postJSON(t, h, "/api/v1/auth/oauth/bind", map[string]string{
		"login_name": "T1001", "password": "Pass123456", "provider": "wechat", "openid": "mock-wechat-2023001",
	}, other)
	var denied resp.Body
	_ = json.Unmarshal(stolen.Body.Bytes(), &denied)
	if stolen.Code == http.StatusOK && denied.Code == 0 {
		t.Fatal("openid should not be stolen")
	}
}

func TestChangePassword(t *testing.T) {
	_, h := setup(t)
	tok := loginToken(t, h, "2023001")
	bad := postJSON(t, h, "/api/v1/auth/password", map[string]string{
		"old_password": "wrong", "new_password": "Newpass123",
	}, tok)
	if bad.Code == http.StatusOK {
		t.Fatal("wrong old password should fail")
	}
	short := postJSON(t, h, "/api/v1/auth/password", map[string]string{
		"old_password": "Pass123456", "new_password": "123",
	}, tok)
	if short.Code == http.StatusOK {
		t.Fatal("short password should fail")
	}
	okw := postJSON(t, h, "/api/v1/auth/password", map[string]string{
		"old_password": "Pass123456", "new_password": "Newpass123",
	}, tok)
	if okw.Code != http.StatusOK {
		t.Fatalf("change=%s", okw.Body.String())
	}
	oldLogin := postJSON(t, h, "/api/v1/auth/login/password", map[string]string{
		"login_name": "2023001", "password": "Pass123456",
	}, "")
	if oldLogin.Code == http.StatusOK {
		t.Fatal("old password should fail")
	}
	neu := postJSON(t, h, "/api/v1/auth/login/password", map[string]string{
		"login_name": "2023001", "password": "Newpass123",
	}, "")
	if neu.Code != http.StatusOK {
		t.Fatalf("new password login=%s", neu.Body.String())
	}
}

func TestDisabledUserRejectedOnAuthedAPI(t *testing.T) {
	db, h := setup(t)
	tok := loginToken(t, h, "2023001")
	if err := db.Model(&model.User{}).Where("login_name = ?", "2023001").Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("disabled user should be rejected: %s", rec.Body.String())
	}
}

func TestSendEmailSMTPFailureAllowsRetry(t *testing.T) {
	db, _ := setup(t)
	svc := &auth.Service{
		DB: db,
		SMTP: config.SMTP{
			Host: "127.0.0.1", Port: 1, User: "demo@demo.edu", Password: "x",
		},
	}
	_, _, err := svc.SendEmail("stu@demo.edu", "bind", 1)
	if err == nil {
		t.Fatal("smtp to closed port should fail")
	}
	_, _, err = svc.SendEmail("stu@demo.edu", "bind", 1)
	if errors.Is(err, auth.ErrSMSTooSoon) {
		t.Fatal("failed send must not start 60s cooldown")
	}
}

func TestEmailBindAndLogin(t *testing.T) {
	_, h := setup(t)
	tok := loginToken(t, h, "2023001")
	unbound := postJSON(t, h, "/api/v1/auth/email/send", map[string]string{
		"email": "stu@demo.edu", "purpose": "login",
	}, "")
	if unbound.Code == http.StatusOK {
		t.Fatal("login send should fail before bind")
	}
	send := postJSON(t, h, "/api/v1/auth/email/send", map[string]string{
		"email": "stu@demo.edu", "purpose": "bind",
	}, tok)
	if send.Code != http.StatusOK {
		t.Fatalf("bind send=%s", send.Body.String())
	}
	var sent resp.Body
	_ = json.Unmarshal(send.Body.Bytes(), &sent)
	code := sent.Data.(map[string]any)["mock_code"].(string)
	bind := postJSON(t, h, "/api/v1/auth/email/bind", map[string]string{
		"email": "stu@demo.edu", "code": code,
	}, tok)
	if bind.Code != http.StatusOK {
		t.Fatalf("bind=%s", bind.Body.String())
	}
	tooSoon := postJSON(t, h, "/api/v1/auth/email/send", map[string]string{
		"email": "stu@demo.edu", "purpose": "login",
	}, "")
	if tooSoon.Code != http.StatusTooManyRequests {
		t.Fatalf("login send right after bind should cool down: %s", tooSoon.Body.String())
	}
	got := postJSON(t, h, "/api/v1/auth/login/email", map[string]string{
		"email": "stu@demo.edu", "code": code,
	}, "")
	if got.Code != http.StatusOK {
		t.Fatalf("email login=%s", got.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(got.Body.Bytes(), &out)
	if out.Data.(map[string]any)["role"] != "student" {
		t.Fatalf("role=%v", out.Data)
	}
}

func TestAnonymousTeacherStatsUnauthorized(t *testing.T) {
	_, h := setup(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/stats/current", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rec.Code)
	}
}
