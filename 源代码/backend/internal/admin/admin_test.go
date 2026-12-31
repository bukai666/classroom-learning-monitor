package admin_test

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

func setupAdmin(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.User{}, &model.Class{}, &model.StudentProfile{}, &model.StaffProfile{},
		&model.Course{}, &model.TeacherCourse{}, &model.Setting{}, &model.RefreshToken{}, &model.Feedback{}, &model.OAuthBinding{},
	); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("Pass123456"), bcrypt.MinCost)
	admin := model.User{Role: "admin", LoginName: "A1001", PasswordHash: string(hash), Name: "管理员", Age: 40, Gender: "男", Phone: "13800000000", Status: 1}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	_ = db.Create(&model.StaffProfile{UserID: admin.ID, StaffNo: "A1001"}).Error
	_ = db.Create(&model.Class{Grade: "2023级", Name: "软件2301", Major: "软件工程"}).Error
	_ = db.Create(&model.Setting{Key: "stat_period_minutes", Value: "5"}).Error
	cfg := &config.Config{}
	cfg.App.JWTSecret = "test-secret"
	cfg.App.JWTAccessHours = 2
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

func doJSON(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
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

func TestCreateStudentAndRejectDuplicate(t *testing.T) {
	h, db := setupAdmin(t)
	tok := login(t, h, "A1001")
	var cls model.Class
	_ = db.First(&cls).Error
	body := map[string]any{
		"role": "student", "login_name": "2023888", "password": "Pass123456",
		"name": "新学生", "age": 19, "gender": "女", "phone": "13900000001",
		"grade": "2023级", "class_id": cls.ID, "major": "软件工程",
	}
	if w := doJSON(t, h, http.MethodPost, "/api/v1/admin/users", tok, body); w.Code != http.StatusOK {
		t.Fatalf("create=%s", w.Body.String())
	}
	w := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/password", "", map[string]string{
		"login_name": "2023888", "password": "Pass123456",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("login new student=%s", w.Body.String())
	}
	dup := doJSON(t, h, http.MethodPost, "/api/v1/admin/users", tok, body)
	var out resp.Body
	_ = json.Unmarshal(dup.Body.Bytes(), &out)
	if out.Code != resp.DuplicateLogin {
		t.Fatalf("dup code=%d body=%s", out.Code, dup.Body.String())
	}
}

func TestListStudentIncludesClassFields(t *testing.T) {
	h, db := setupAdmin(t)
	tok := login(t, h, "A1001")
	var cls model.Class
	_ = db.First(&cls).Error
	if w := doJSON(t, h, http.MethodPost, "/api/v1/admin/users", tok, map[string]any{
		"role": "student", "login_name": "2023555", "password": "Pass123456",
		"name": "带班学生", "age": 19, "gender": "女", "phone": "13900000555",
		"grade": "2023级", "class_id": cls.ID, "major": "软件工程",
	}); w.Code != http.StatusOK {
		t.Fatalf("create=%s", w.Body.String())
	}
	w := doJSON(t, h, http.MethodGet, "/api/v1/admin/users?role=student", tok, nil)
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	items := out.Data.(map[string]any)["items"].([]any)
	var found map[string]any
	for _, it := range items {
		row := it.(map[string]any)
		if row["login_name"] == "2023555" {
			found = row
		}
	}
	if found == nil {
		t.Fatalf("missing student in list: %v", items)
	}
	if found["grade"] != "2023级" || found["major"] != "软件工程" {
		t.Fatalf("profile fields=%v", found)
	}
	if int64(found["class_id"].(float64)) != cls.ID {
		t.Fatalf("class_id=%v want %d", found["class_id"], cls.ID)
	}
}

func TestPeriodBoundsAndDeleteSelf(t *testing.T) {
	h, db := setupAdmin(t)
	tok := login(t, h, "A1001")
	var admin model.User
	_ = db.First(&admin, "login_name = ?", "A1001").Error
	bad := doJSON(t, h, http.MethodPut, "/api/v1/admin/settings/stat-period", tok, map[string]int{"minutes": 4})
	var out resp.Body
	_ = json.Unmarshal(bad.Body.Bytes(), &out)
	if out.Code != resp.BadPeriod {
		t.Fatalf("period4 code=%d body=%s", out.Code, bad.Body.String())
	}
	if w := doJSON(t, h, http.MethodPut, "/api/v1/admin/settings/stat-period", tok, map[string]int{"minutes": 5}); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	if w := doJSON(t, h, http.MethodPut, "/api/v1/admin/settings/stat-period", tok, map[string]int{"minutes": 10}); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	got := doJSON(t, h, http.MethodGet, "/api/v1/admin/settings/stat-period", tok, nil)
	_ = json.Unmarshal(got.Body.Bytes(), &out)
	if out.Data.(map[string]any)["minutes"].(float64) != 10 {
		t.Fatalf("minutes=%v", out.Data)
	}
	del := doJSON(t, h, http.MethodDelete, "/api/v1/admin/users/"+itoa(admin.ID), tok, nil)
	if del.Code == http.StatusOK {
		t.Fatal("should not delete self")
	}
}

func TestDeleteStudentRemovesProfile(t *testing.T) {
	h, db := setupAdmin(t)
	tok := login(t, h, "A1001")
	var cls model.Class
	_ = db.First(&cls).Error
	w := doJSON(t, h, http.MethodPost, "/api/v1/admin/users", tok, map[string]any{
		"role": "student", "login_name": "2023999", "password": "Pass123456",
		"name": "待删", "age": 19, "gender": "女", "phone": "13900000099",
		"grade": "2023级", "class_id": cls.ID, "major": "软件工程",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create=%s", w.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	id := int64(out.Data.(map[string]any)["id"].(float64))
	del := doJSON(t, h, http.MethodDelete, "/api/v1/admin/users/"+itoa(id), tok, nil)
	if del.Code != http.StatusOK {
		t.Fatalf("delete=%s", del.Body.String())
	}
	var profiles int64
	db.Model(&model.StudentProfile{}).Where("user_id = ?", id).Count(&profiles)
	if profiles != 0 {
		t.Fatalf("profile leftover=%d", profiles)
	}
}

func TestNewCourseAssignedToTeacher(t *testing.T) {
	h, db := setupAdmin(t)
	tok := login(t, h, "A1001")
	w := doJSON(t, h, http.MethodPost, "/api/v1/admin/users", tok, map[string]any{
		"role": "teacher", "login_name": "T2001", "password": "Pass123456",
		"name": "新教师", "age": 30, "gender": "男", "phone": "13900000001",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("teacher=%s", w.Body.String())
	}
	cw := doJSON(t, h, http.MethodPost, "/api/v1/admin/courses", tok, map[string]any{
		"name": "数据结构", "description": "新课",
	})
	if cw.Code != http.StatusOK {
		t.Fatalf("course=%s", cw.Body.String())
	}
	var n int64
	db.Model(&model.TeacherCourse{}).Count(&n)
	if n == 0 {
		t.Fatal("new course should be assigned to existing teachers")
	}
}

func itoa(id int64) string {
	return jsonNumber(id)
}

func jsonNumber(id int64) string {
	b, _ := json.Marshal(id)
	return string(b)
}
