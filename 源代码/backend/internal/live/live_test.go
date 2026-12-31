package live_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"classmonitor/internal/config"
	"classmonitor/internal/model"
	"classmonitor/internal/router"

	sqlite "github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setupLive(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.User{}, &model.RefreshToken{}, &model.TimetableEntry{},
		&model.LiveLesson{}, &model.LessonFeedback{},
	); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("Pass123456"), bcrypt.MinCost)
	teacher := model.User{Role: "teacher", LoginName: "T8001", PasswordHash: string(hash), Name: "林知远", Age: 40, Gender: "男", Phone: "13800000801", Status: 1}
	student := model.User{Role: "student", LoginName: "2023001", PasswordHash: string(hash), Name: "学生甲", Age: 20, Gender: "男", Phone: "13800000001", Status: 1}
	db.Create(&teacher)
	db.Create(&student)
	cfg := &config.Config{}
	cfg.App.JWTSecret = "test-secret"
	cfg.App.JWTAccessHours = 1
	cfg.App.JWTRefreshDays = 7
	return router.New(cfg, db), db
}

func tokenOf(t *testing.T, h http.Handler, login string) string {
	t.Helper()
	raw := `{"login_name":"` + login + `","password":"Pass123456"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login/password", jsonReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var out struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("login: %s", w.Body.String())
	}
	return out.Data["access_token"].(string)
}

func jsonReader(s string) *bytes.Reader { return bytes.NewReader([]byte(s)) }

func doJSON(t *testing.T, h http.Handler, method, path, token string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, jsonReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// 覆盖全天的固定时段，避免深夜跑测试时 now±N 分钟跨天导致字符串比较失效。
const (
	dayStart = "00:01"
	dayEnd   = "23:58"
)

func TestLiveLessonLockUntilEndOrEarly(t *testing.T) {
	h, db := setupLive(t)
	var student model.User
	db.Where("login_name = ?", "2023001").First(&student)
	db.Create(&model.TimetableEntry{
		UserID: student.ID, Semester: liveSemester(time.Now()), Source: "ustc",
		CourseName: "算法设计与分析", TeacherName: "林知远", Place: "东区教学楼 A201",
		Weekday: todayWD(), StartHM: dayStart, EndHM: dayEnd,
	})
	st := tokenOf(t, h, "2023001")
	tt := tokenOf(t, h, "T8001")

	// 上课中：可见但不可提交
	w := doJSON(t, h, http.MethodGet, "/api/v1/student/live-lesson", st, "")
	if w.Code != http.StatusOK {
		t.Fatalf("live-lesson: %s", w.Body.String())
	}
	var cur struct {
		Data struct {
			ID        int64  `json:"id"`
			Status    string `json:"status"`
			CanSubmit bool   `json:"can_submit"`
		} `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &cur)
	if cur.Data.Status != "ongoing" || cur.Data.CanSubmit {
		t.Fatalf("expect locked ongoing: %+v", cur.Data)
	}

	// 提交被拒
	w = doJSON(t, h, http.MethodPost, "/api/v1/student/live-lesson/feedback", st, `{"score":5}`)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expect 403 locked, got %d: %s", w.Code, w.Body.String())
	}

	// 教师提前下课
	w = doJSON(t, h, http.MethodPost, "/api/v1/teacher/live-lesson/1/end-early", tt, "")
	if w.Code != http.StatusOK {
		t.Fatalf("end-early: %s", w.Body.String())
	}

	// 学生解锁并可提交
	w = doJSON(t, h, http.MethodGet, "/api/v1/student/live-lesson", st, "")
	json.Unmarshal(w.Body.Bytes(), &cur)
	if !cur.Data.CanSubmit {
		t.Fatalf("expect can_submit after early end: %+v", cur.Data)
	}
	w = doJSON(t, h, http.MethodPost, "/api/v1/student/live-lesson/feedback", st, `{"score":5}`)
	if w.Code != http.StatusOK {
		t.Fatalf("submit: %s", w.Body.String())
	}
	w = doJSON(t, h, http.MethodGet, "/api/v1/student/live-lesson", st, "")
	var after struct {
		Data struct {
			MyScore *int `json:"my_score"`
		} `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &after)
	if after.Data.MyScore == nil || *after.Data.MyScore != 5 {
		t.Fatalf("my_score: %+v", after.Data)
	}
}

func TestNaturalEndUnlocks(t *testing.T) {
	h, db := setupLive(t)
	var student model.User
	db.Where("login_name = ?", "2023001").First(&student)
	// 已下课 5 分钟的课（收集窗口内）；end 至少 00:02，避免极端午夜边界
	end := time.Now().Add(-5 * time.Minute).Format("15:04")
	if end < "00:02" {
		end = "00:02"
	}
	db.Create(&model.TimetableEntry{
		UserID: student.ID, Semester: liveSemester(time.Now()), Source: "ustc",
		CourseName: "高级软件工程", TeacherName: "沈书瑶",
		Weekday: todayWD(), StartHM: dayStart, EndHM: end,
	})
	st := tokenOf(t, h, "2023001")
	w := doJSON(t, h, http.MethodGet, "/api/v1/student/live-lesson", st, "")
	var cur struct {
		Data struct {
			Status    string `json:"status"`
			CanSubmit bool   `json:"can_submit"`
		} `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &cur)
	if cur.Data.Status != "collecting" || !cur.Data.CanSubmit {
		t.Fatalf("expect collecting after natural end: %+v", cur.Data)
	}
	w = doJSON(t, h, http.MethodPost, "/api/v1/student/live-lesson/feedback", st, `{"score":3}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("low score without reason: %d %s", w.Code, w.Body.String())
	}
	w = doJSON(t, h, http.MethodPost, "/api/v1/student/live-lesson/feedback", st, `{"score":3,"reasons":["too_fast","cant_follow"]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("submit after natural end: %s", w.Body.String())
	}
	w = doJSON(t, h, http.MethodGet, "/api/v1/student/live-lesson", st, "")
	var after struct {
		Data struct {
			MyScore   *int     `json:"my_score"`
			MyReasons []string `json:"my_reasons"`
		} `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &after)
	if after.Data.MyScore == nil || *after.Data.MyScore != 3 || len(after.Data.MyReasons) != 2 {
		t.Fatalf("reasons: %+v", after.Data)
	}
}

func TestNoLessonOutsideSlot(t *testing.T) {
	h, db := setupLive(t)
	var student model.User
	db.Where("login_name = ?", "2023001").First(&student)
	// 无课表 → 404
	st := tokenOf(t, h, "2023001")
	w := doJSON(t, h, http.MethodGet, "/api/v1/student/live-lesson", st, "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("expect 404, got %d", w.Code)
	}
}

func TestWeekFilter(t *testing.T) {
	h, db := setupLive(t)
	var student model.User
	db.Where("login_name = ?", "2023001").First(&student)
	db.Create(&model.TimetableEntry{
		UserID: student.ID, Semester: liveSemester(time.Now()), Source: "ustc",
		CourseName: "软件测试方法和技术", Weekday: todayWD(), StartHM: dayStart, EndHM: dayEnd,
		Weeks: "1~2", // 当前周 > 4，不在 1~2
	})
	st := tokenOf(t, h, "2023001")
	w := doJSON(t, h, http.MethodGet, "/api/v1/student/live-lesson", st, "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("expect 404 for off-week lesson, got %d: %s", w.Code, w.Body.String())
	}
}

func todayWD() int {
	wd := int(time.Now().Weekday())
	if wd == 0 {
		wd = 7
	}
	return wd
}

func liveSemester(now time.Time) string {
	y, m := now.Year(), now.Month()
	if m >= time.February && m <= time.July {
		return fmt.Sprintf("%d-%d-2", y-1, y)
	}
	if m >= time.August {
		return fmt.Sprintf("%d-%d-1", y, y+1)
	}
	return fmt.Sprintf("%d-%d-1", y-1, y)
}

// TestTeacherTimetableFiltersByWeek 教师课表严格按周次过滤：
// 空 weeks 视为全学期恒生效；不覆盖当前周的条目（98~99）必须被过滤。
func TestTeacherTimetableFiltersByWeek(t *testing.T) {
	h, db := setupLive(t)
	var teacher model.User
	db.Where("login_name = ?", "T8001").First(&teacher)
	db.Create(&model.TimetableEntry{
		UserID: teacher.ID, Semester: liveSemester(time.Now()), Source: "ustc",
		CourseName: "全学期课", TeacherName: "林知远", Weekday: 2, StartHM: dayStart, EndHM: dayEnd,
	})
	db.Create(&model.TimetableEntry{
		UserID: teacher.ID, Semester: liveSemester(time.Now()), Source: "ustc",
		CourseName: "远期课", TeacherName: "林知远", Weekday: 3, StartHM: dayStart, EndHM: dayEnd,
		Weeks: "98~99",
	})
	tt := tokenOf(t, h, "T8001")
	w := doJSON(t, h, http.MethodGet, "/api/v1/teacher/timetable-lessons", tt, "")
	var out struct {
		Data struct {
			Week   int `json:"week"`
			Total  int `json:"total"`
			Groups []struct {
				Weekday int `json:"weekday"`
				Items   []struct {
					CourseName string `json:"course_name"`
				} `json:"items"`
			} `json:"groups"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("timetable-lessons: %s", w.Body.String())
	}
	if out.Data.Total != 2 {
		t.Fatalf("total: %+v", out.Data)
	}
	if out.Data.Week <= 0 || out.Data.Week >= 98 {
		t.Fatalf("week out of range: %+v", out.Data)
	}
	for _, g := range out.Data.Groups {
		for _, it := range g.Items {
			if it.CourseName == "远期课" {
				t.Fatalf("远期课(98~99周) 不应出现在第 %d 周: %+v", out.Data.Week, out.Data)
			}
		}
	}
	found := false
	for _, g := range out.Data.Groups {
		for _, it := range g.Items {
			if it.CourseName == "全学期课" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("全学期课(空weeks) 应恒生效: %+v", out.Data)
	}
}
