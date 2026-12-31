package timetable_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"classmonitor/internal/config"
	"classmonitor/internal/model"
	"classmonitor/internal/pkg/resp"
	"classmonitor/internal/router"

	sqlite "github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setupTimetable(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.RefreshToken{}, &model.TimetableEntry{}); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("Pass123456"), bcrypt.MinCost)
	student := model.User{Role: "student", LoginName: "2023001", PasswordHash: string(hash), Name: "甲", Age: 20, Gender: "男", Phone: "13800000001", Status: 1}
	if err := db.Create(&student).Error; err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.App.JWTSecret = "test-secret"
	cfg.App.JWTAccessHours = 1
	cfg.App.JWTRefreshDays = 7
	return router.New(cfg, db), db
}

func login(t *testing.T, h http.Handler, name string) string {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"login_name": name, "password": "Pass123456"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login/password", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Data.(map[string]any)["access_token"].(string)
}

func doReq(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestListAndClear(t *testing.T) {
	h, db := setupTimetable(t)
	var student model.User
	db.Where("login_name = ?", "2023001").First(&student)
	db.Create(&model.TimetableEntry{
		UserID: student.ID, Semester: "2025-2026-1", CourseName: "操作系统",
		Weekday: 1, StartHM: "08:30", EndHM: "10:05", Place: "3B101",
	})
	token := login(t, h, "2023001")

	w := doReq(t, h, http.MethodGet, "/api/v1/student/timetable?semester=2025-2026-1", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list status %d: %s", w.Code, w.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	items := out.Data.(map[string]any)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("want 1 item, got %d", len(items))
	}

	w = doReq(t, h, http.MethodDelete, "/api/v1/student/timetable?semester=2025-2026-1", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("clear status %d: %s", w.Code, w.Body.String())
	}
	var count int64
	db.Model(&model.TimetableEntry{}).Where("user_id = ?", student.ID).Count(&count)
	if count != 0 {
		t.Fatalf("expected 0 rows after clear, got %d", count)
	}
}

func TestImportRejectsEmptyCredentials(t *testing.T) {
	h, _ := setupTimetable(t)
	token := login(t, h, "2023001")
	w := doReq(t, h, http.MethodPost, "/api/v1/student/timetable/import-ustc", token, map[string]string{"username": "", "password": ""})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// TestImportRejectsBadCredentialsWithoutLeaking 会真实访问科大认证服务（集成测试），
// 离线或 short 模式跳过。
func TestImportRejectsBadCredentialsWithoutLeaking(t *testing.T) {
	if testing.Short() {
		t.Skip("network test skipped in short mode")
	}
	h, _ := setupTimetable(t)
	token := login(t, h, "2023001")
	w := doReq(t, h, http.MethodPost, "/api/v1/student/timetable/import-ustc", token, map[string]string{"username": "PB00000000", "password": "wrong-password"})
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code == http.StatusOK {
		t.Fatalf("unexpected success: %s", w.Body.String())
	}
	if bytes.Contains(w.Body.Bytes(), []byte("wrong-password")) {
		t.Fatalf("password leaked in response: %s", w.Body.String())
	}
}
