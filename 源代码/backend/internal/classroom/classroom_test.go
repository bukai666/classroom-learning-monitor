package classroom_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"classmonitor/internal/config"
	"classmonitor/internal/model"
	"classmonitor/internal/pkg/resp"
	"classmonitor/internal/router"

	sqlite "github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setupClass(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.User{}, &model.Class{}, &model.StudentProfile{}, &model.StaffProfile{},
		&model.Course{}, &model.TeacherCourse{}, &model.ClassSession{}, &model.StatWindow{},
		&model.Feedback{}, &model.Setting{}, &model.RefreshToken{},
	); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("Pass123456"), bcrypt.MinCost)
	teacher := model.User{Role: "teacher", LoginName: "T1001", PasswordHash: string(hash), Name: "王老师", Age: 35, Gender: "女", Phone: "13800000002", Status: 1}
	s1 := model.User{Role: "student", LoginName: "2023001", PasswordHash: string(hash), Name: "甲", Age: 20, Gender: "男", Phone: "13800000001", Status: 1}
	s2 := model.User{Role: "student", LoginName: "2023002", PasswordHash: string(hash), Name: "乙", Age: 19, Gender: "女", Phone: "13800000003", Status: 1}
	s3 := model.User{Role: "student", LoginName: "2023003", PasswordHash: string(hash), Name: "丙", Age: 20, Gender: "男", Phone: "13800000004", Status: 1}
	for _, u := range []*model.User{&teacher, &s1, &s2, &s3} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	cls := model.Class{Grade: "2023级", Name: "软件2301", Major: "软件工程"}
	if err := db.Create(&cls).Error; err != nil {
		t.Fatal(err)
	}
	course := model.Course{Name: "软件工程", Description: "demo"}
	if err := db.Create(&course).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.TeacherCourse{TeacherUserID: teacher.ID, CourseID: course.ID}).Error; err != nil {
		t.Fatal(err)
	}
	for _, u := range []model.User{s1, s2, s3} {
		if err := db.Create(&model.StudentProfile{UserID: u.ID, StudentNo: u.LoginName, Grade: "2023级", ClassID: cls.ID, Major: "软件工程"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	sess := model.ClassSession{
		CourseID: course.ID, ClassID: cls.ID, TeacherUserID: teacher.ID,
		StartAt: time.Now(), Status: "pending", PeriodMinutesSnapshot: 5,
	}
	if err := db.Create(&sess).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Setting{Key: "stat_period_minutes", Value: "5"}).Error; err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.App.JWTSecret = "test-secret"
	cfg.App.JWTAccessHours = 2
	cfg.App.JWTRefreshDays = 7
	return router.New(cfg, db), db
}

func itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}

func firstSessionID(t *testing.T, _ http.Handler, db *gorm.DB) string {
	t.Helper()
	var sess model.ClassSession
	if err := db.First(&sess).Error; err != nil {
		t.Fatal(err)
	}
	return itoa(sess.ID)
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

func TestStartSessionAndStudentSeesCurrent(t *testing.T) {
	h, db := setupClass(t)
	var sess model.ClassSession
	if err := db.First(&sess).Error; err != nil {
		t.Fatal(err)
	}
	tt := login(t, h, "T1001")
	st := login(t, h, "2023001")
	w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+itoa(sess.ID)+"/start", tt, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("start status=%d body=%s", w.Code, w.Body.String())
	}
	cur := doJSON(t, h, http.MethodGet, "/api/v1/student/current-session", st, nil)
	if cur.Code != http.StatusOK {
		t.Fatalf("current status=%d body=%s", cur.Code, cur.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(cur.Body.Bytes(), &out)
	data := out.Data.(map[string]any)
	if data["course_name"] != "软件工程" {
		t.Fatalf("course=%v", data)
	}
}

func TestFeedbackOverwriteAndStats(t *testing.T) {
	h, db := setupClass(t)
	tt := login(t, h, "T1001")
	a := login(t, h, "2023001")
	b := login(t, h, "2023002")
	c := login(t, h, "2023003")
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+firstSessionID(t, h, db)+"/start", tt, nil); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	if w := doJSON(t, h, http.MethodPost, "/api/v1/student/feedbacks", a, map[string]int{"score": 2}); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	if w := doJSON(t, h, http.MethodPost, "/api/v1/student/feedbacks", a, map[string]int{"score": 6}); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	doJSON(t, h, http.MethodPost, "/api/v1/student/feedbacks", b, map[string]int{"score": 4})
	doJSON(t, h, http.MethodPost, "/api/v1/student/feedbacks", c, map[string]int{"score": 2})
	cur := doJSON(t, h, http.MethodGet, "/api/v1/teacher/stats/current", tt, nil)
	if cur.Code != http.StatusOK {
		t.Fatalf("stats=%s", cur.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(cur.Body.Bytes(), &out)
	data := out.Data.(map[string]any)
	if data["is_current"] != true {
		t.Fatalf("is_current=%v", data["is_current"])
	}
	if data["submit_count"].(float64) != 3 {
		t.Fatalf("submit=%v", data["submit_count"])
	}
	if data["avg"].(float64) != 4 {
		t.Fatalf("avg=%v", data["avg"])
	}
	if data["variance"].(float64) != 2.67 {
		t.Fatalf("variance=%v", data["variance"])
	}
	dist := data["score_dist"].(map[string]any)
	if dist["6"].(float64) != 1 || dist["4"].(float64) != 1 || dist["2"].(float64) != 1 {
		t.Fatalf("dist=%v", dist)
	}
}

func TestNoSessionAndEndedRejectFeedback(t *testing.T) {
	h, db := setupClass(t)
	st := login(t, h, "2023001")
	w := doJSON(t, h, http.MethodPost, "/api/v1/student/feedbacks", st, map[string]int{"score": 4})
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code == http.StatusOK || out.Code != resp.NoSession {
		t.Fatalf("expect 13001 got status=%d code=%d body=%s", w.Code, out.Code, w.Body.String())
	}
	tt := login(t, h, "T1001")
	sid := firstSessionID(t, h, db)
	doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+sid+"/start", tt, nil)
	doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+sid+"/end", tt, nil)
	w2 := doJSON(t, h, http.MethodPost, "/api/v1/student/feedbacks", st, map[string]int{"score": 4})
	_ = json.Unmarshal(w2.Body.Bytes(), &out)
	if out.Code != resp.NoSession {
		t.Fatalf("ended code=%d body=%s", out.Code, w2.Body.String())
	}
	_ = db
}

func TestCreateListSessionsAndMyFeedback(t *testing.T) {
	h, db := setupClass(t)
	var course model.Course
	var cls model.Class
	if err := db.First(&course).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&cls).Error; err != nil {
		t.Fatal(err)
	}
	tt := login(t, h, "T1001")
	st := login(t, h, "2023001")
	created := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions", tt, map[string]int64{"course_id": course.ID, "class_id": cls.ID})
	if created.Code != http.StatusOK {
		t.Fatalf("create=%s", created.Body.String())
	}
	var createdBody resp.Body
	_ = json.Unmarshal(created.Body.Bytes(), &createdBody)
	id := int64(createdBody.Data.(map[string]any)["id"].(float64))
	if id == 0 {
		t.Fatal("missing session id")
	}
	listed := doJSON(t, h, http.MethodGet, "/api/v1/teacher/sessions", tt, nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list=%s", listed.Body.String())
	}
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+itoa(id)+"/start", tt, nil); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	if w := doJSON(t, h, http.MethodPost, "/api/v1/student/feedbacks", st, map[string]int{"score": 5}); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	me := doJSON(t, h, http.MethodGet, "/api/v1/student/feedbacks/me", st, nil)
	if me.Code != http.StatusOK {
		t.Fatalf("me=%s", me.Body.String())
	}
	var meBody resp.Body
	_ = json.Unmarshal(me.Body.Bytes(), &meBody)
	if meBody.Data.(map[string]any)["score"].(float64) != 5 {
		t.Fatalf("my score=%v", meBody.Data)
	}
}

func TestInvalidScoreAndExport(t *testing.T) {
	h, db := setupClass(t)
	tt := login(t, h, "T1001")
	st := login(t, h, "2023001")
	doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+firstSessionID(t, h, db)+"/start", tt, nil)
	bad := doJSON(t, h, http.MethodPost, "/api/v1/student/feedbacks", st, map[string]int{"score": 7})
	var out resp.Body
	_ = json.Unmarshal(bad.Body.Bytes(), &out)
	if out.Code != resp.BadScore {
		t.Fatalf("score code=%d body=%s", out.Code, bad.Body.String())
	}
	doJSON(t, h, http.MethodPost, "/api/v1/student/feedbacks", st, map[string]int{"score": 5})
	exp := doJSON(t, h, http.MethodGet, "/api/v1/teacher/stats/history/export?course_name=软件工程", tt, nil)
	if exp.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", exp.Code, exp.Body.String())
	}
	ct := exp.Header().Get("Content-Type")
	if ct == "" || (exp.Body.Len() < 4) {
		t.Fatalf("export empty ct=%s", ct)
	}
}

func TestCannotRestartEndedSession(t *testing.T) {
	h, db := setupClass(t)
	tt := login(t, h, "T1001")
	sid := firstSessionID(t, h, db)
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+sid+"/start", tt, nil); w.Code != http.StatusOK {
		t.Fatalf("start=%s", w.Body.String())
	}
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+sid+"/end", tt, nil); w.Code != http.StatusOK {
		t.Fatalf("end=%s", w.Body.String())
	}
	again := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+sid+"/start", tt, nil)
	var out resp.Body
	_ = json.Unmarshal(again.Body.Bytes(), &out)
	if again.Code == http.StatusOK || out.Code == 0 {
		t.Fatalf("ended session should not restart: %s", again.Body.String())
	}
}

func TestReopenEndedSessionCreatesPending(t *testing.T) {
	h, db := setupClass(t)
	tt := login(t, h, "T1001")
	sid := firstSessionID(t, h, db)
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+sid+"/start", tt, nil); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+sid+"/end", tt, nil); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+sid+"/reopen", tt, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("reopen=%s", w.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if out.Data.(map[string]any)["status"] != "pending" {
		t.Fatalf("reopen data=%#v", out.Data)
	}
	var n int64
	db.Model(&model.ClassSession{}).Count(&n)
	if n < 2 {
		t.Fatalf("want cloned session, count=%d", n)
	}
}

func TestHistoryOmitsEmptySettledWindows(t *testing.T) {
	h, db := setupClass(t)
	tt := login(t, h, "T1001")
	st := login(t, h, "2023001")
	sid := firstSessionID(t, h, db)
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/sessions/"+sid+"/start", tt, nil); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	if w := doJSON(t, h, http.MethodPost, "/api/v1/student/feedbacks", st, map[string]int{"score": 5}); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	var sess model.ClassSession
	if err := db.First(&sess).Error; err != nil {
		t.Fatal(err)
	}
	zero := 0
	empty := model.StatWindow{
		SessionID: sess.ID, Seq: 99,
		WindowStart: time.Now().Add(-20 * time.Minute),
		WindowEnd:   time.Now().Add(-15 * time.Minute),
		SubmitCount: &zero, Settled: 1,
	}
	if err := db.Create(&empty).Error; err != nil {
		t.Fatal(err)
	}
	hist := doJSON(t, h, http.MethodGet, "/api/v1/teacher/stats/history?course_name=软件工程", tt, nil)
	var out resp.Body
	_ = json.Unmarshal(hist.Body.Bytes(), &out)
	items := out.Data.(map[string]any)["items"].([]any)
	for _, it := range items {
		row := it.(map[string]any)
		if row["submit_count"].(float64) == 0 && row["is_current"] != true {
			t.Fatalf("empty settled window leaked into history: %v", row)
		}
	}
	if len(items) == 0 {
		t.Fatal("history should still contain the window with a submit")
	}
}
