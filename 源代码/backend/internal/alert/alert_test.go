package alert_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"classmonitor/internal/alert"
	"classmonitor/internal/config"
	"classmonitor/internal/model"
	"classmonitor/internal/pkg/resp"
	"classmonitor/internal/router"

	sqlite "github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setupAlert(t *testing.T) (http.Handler, *gorm.DB, model.ClassSession, model.User) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.User{}, &model.Class{}, &model.StudentProfile{}, &model.StaffProfile{},
		&model.Course{}, &model.TeacherCourse{}, &model.ClassSession{}, &model.StatWindow{},
		&model.Feedback{}, &model.Setting{}, &model.RefreshToken{}, &model.AlertRule{}, &model.AlertRecord{},
		&model.LiveLesson{}, &model.LessonFeedback{}, &model.TimetableEntry{},
		&model.AttendanceSlot{}, &model.AttendanceRecord{}, &model.Quiz{}, &model.QuizSubmission{},
		&model.CourseMatch{}, &model.LessonAlertRecord{},
	); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("Pass123456"), bcrypt.MinCost)
	teacher := model.User{Role: "teacher", LoginName: "T1001", PasswordHash: string(hash), Name: "王老师", Age: 35, Gender: "女", Phone: "13800000002", Status: 1}
	s1 := model.User{Role: "student", LoginName: "2023001", PasswordHash: string(hash), Name: "甲", Age: 20, Gender: "男", Phone: "13800000001", Status: 1}
	_ = db.Create(&teacher).Error
	_ = db.Create(&s1).Error
	cls := model.Class{Grade: "2023级", Name: "软件2301", Major: "软件工程"}
	_ = db.Create(&cls).Error
	course := model.Course{Name: "软件工程"}
	_ = db.Create(&course).Error
	_ = db.Create(&model.TeacherCourse{TeacherUserID: teacher.ID, CourseID: course.ID}).Error
	_ = db.Create(&model.StudentProfile{UserID: s1.ID, StudentNo: s1.LoginName, Grade: "2023级", ClassID: cls.ID, Major: "软件工程"}).Error
	sess := model.ClassSession{
		CourseID: course.ID, ClassID: cls.ID, TeacherUserID: teacher.ID,
		StartAt: time.Now(), Status: "ongoing", PeriodMinutesSnapshot: 5,
	}
	_ = db.Create(&sess).Error
	_ = db.Create(&model.Setting{Key: "stat_period_minutes", Value: "5"}).Error
	cfg := &config.Config{}
	cfg.App.JWTSecret = "test-secret"
	cfg.App.JWTAccessHours = 2
	cfg.App.JWTRefreshDays = 7
	return router.New(cfg, db), db, sess, s1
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

func TestLowStreakCreatesUnreadAndStudentMasked(t *testing.T) {
	h, db, sess, student := setupAlert(t)
	tt := login(t, h, "T1001")
	st := login(t, h, "2023001")
	created := doJSON(t, h, http.MethodPost, "/api/v1/teacher/alert-rules", tt, map[string]any{
		"course_id": sess.CourseID, "type": "student_low_streak",
		"threshold_score": 2, "streak_n": 2, "cooldown_windows": 2, "enabled": 1,
	})
	if created.Code != http.StatusOK {
		t.Fatalf("rule=%s", created.Body.String())
	}
	now := time.Now()
	w1 := model.StatWindow{SessionID: sess.ID, Seq: 1, WindowStart: now.Add(-10 * time.Minute), WindowEnd: now.Add(-5 * time.Minute), Settled: 1}
	w2 := model.StatWindow{SessionID: sess.ID, Seq: 2, WindowStart: now.Add(-5 * time.Minute), WindowEnd: now, Settled: 1}
	_ = db.Create(&w1).Error
	_ = db.Create(&w2).Error
	_ = db.Create(&model.Feedback{SessionID: sess.ID, WindowID: w1.ID, StudentUserID: student.ID, Score: 1}).Error
	_ = db.Create(&model.Feedback{SessionID: sess.ID, WindowID: w2.ID, StudentUserID: student.ID, Score: 1}).Error
	(&alert.Service{DB: db}).OnWindowSettled(sess.ID, w2.ID)
	list := doJSON(t, h, http.MethodGet, "/api/v1/teacher/alerts", tt, nil)
	if list.Code != http.StatusOK {
		t.Fatalf("teacher alerts=%s", list.Body.String())
	}
	var out resp.Body
	_ = json.Unmarshal(list.Body.Bytes(), &out)
	items := out.Data.(map[string]any)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("want 1 alert got %v", items)
	}
	row := items[0].(map[string]any)
	if row["status"] != "unread" {
		t.Fatalf("status=%v", row["status"])
	}
	id := int64(row["id"].(float64))
	mine := doJSON(t, h, http.MethodGet, "/api/v1/student/alerts", st, nil)
	_ = json.Unmarshal(mine.Body.Bytes(), &out)
	sitems := out.Data.(map[string]any)["items"].([]any)
	if len(sitems) != 1 {
		t.Fatalf("student items=%v", sitems)
	}
	reason := sitems[0].(map[string]any)["reason"].(string)
	if reason == "" || containsOtherStudent(reason) {
		t.Fatalf("reason not masked: %s", reason)
	}
	if w := doJSON(t, h, http.MethodPost, "/api/v1/teacher/alerts/"+strconv.FormatInt(id, 10)+"/status", tt, map[string]string{"status": "handled"}); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
}

func containsOtherStudent(s string) bool {
	return s == "乙" || s == "丙"
}
