package router_test

// 扩展模块（签到/测验/弹幕提问/笔记/学情追踪/课表课堂预警）的集成测试。
// 复用 live 测试的当堂课构造手法：全天时段课表条目 + 教师姓名匹配。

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

func setupExt(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.User{}, &model.Class{}, &model.StudentProfile{}, &model.StaffProfile{},
		&model.Course{}, &model.TeacherCourse{}, &model.ClassSession{}, &model.StatWindow{},
		&model.Feedback{}, &model.Setting{}, &model.RefreshToken{}, &model.UploadFile{},
		&model.DiscussMessage{}, &model.DiscussLike{}, &model.AlertRule{}, &model.AlertRecord{},
		&model.TimetableEntry{}, &model.LiveLesson{}, &model.LessonFeedback{},
		&model.AttendanceSlot{}, &model.AttendanceRecord{},
		&model.Quiz{}, &model.QuizQuestion{}, &model.QuizSubmission{}, &model.QuizAnswer{},
		&model.Note{}, &model.NoteLike{}, &model.CourseMatch{}, &model.Enrollment{},
		&model.LessonAlertRecord{},
	); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("Pass123456"), bcrypt.MinCost)
	mk := func(role, login, name, phone string) *model.User {
		return &model.User{Role: role, LoginName: login, PasswordHash: string(hash),
			Name: name, Age: 30, Gender: "男", Phone: phone, Status: 1}
	}
	teacher := mk("teacher", "T8001", "林知远", "13800000801")
	s1 := mk("student", "2023001", "学生甲", "13800000001")
	s2 := mk("student", "2023002", "学生乙", "13800000002")
	outsider := mk("student", "2023999", "外人", "13800000999")
	for _, u := range []*model.User{teacher, s1, s2, outsider} {
		db.Create(u)
	}
	// 教师与两名学生都有「算法设计与分析」的全天课；外人没有
	for _, u := range []*model.User{teacher, s1, s2} {
		db.Create(&model.TimetableEntry{
			UserID: u.ID, Semester: extSemester(time.Now()), Source: "ustc",
			CourseName: "算法设计与分析", TeacherName: "林知远", Place: "东区教学楼 A201",
			Weekday: extWD(), StartHM: "00:01", EndHM: "23:58",
		})
	}
	cfg := &config.Config{}
	cfg.App.JWTSecret = "test-secret"
	cfg.App.JWTAccessHours = 1
	cfg.App.JWTRefreshDays = 7
	cfg.App.UploadDir = t.TempDir()
	return router.New(cfg, db), db
}

func extToken(t *testing.T, h http.Handler, login string) string {
	t.Helper()
	w := extDo(t, h, http.MethodPost, "/api/v1/auth/login/password", "", `{"login_name":"`+login+`","password":"Pass123456"}`)
	var out struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Data == nil {
		t.Fatalf("login %s: %s", login, w.Body.String())
	}
	return out.Data["access_token"].(string)
}

func extDo(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func extData(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out struct {
		Code int          `json:"code"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad body: %s", w.Body.String())
	}
	if w.Code != http.StatusOK || out.Code != 0 {
		t.Fatalf("http=%d code=%d body=%s", w.Code, out.Code, w.Body.String())
	}
	return out.Data
}

func extWD() int {
	wd := int(time.Now().Weekday())
	if wd == 0 {
		wd = 7
	}
	return wd
}

func extSemester(now time.Time) string {
	y, m := now.Year(), now.Month()
	if m >= time.February && m <= time.July {
		return fmt.Sprintf("%d-%d-2", y-1, y)
	}
	if m >= time.August {
		return fmt.Sprintf("%d-%d-1", y, y+1)
	}
	return fmt.Sprintf("%d-%d-1", y-1, y)
}

// materializeLesson 让教师端访问一次当堂课，物化 live_lesson 并绑定教师。
func materializeLesson(t *testing.T, h http.Handler, tt string) int64 {
	t.Helper()
	w := extDo(t, h, http.MethodGet, "/api/v1/teacher/live-lesson", tt, "")
	data := extData(t, w)
	return int64(data["id"].(float64))
}

// ---------- 签到考勤 ----------

func TestAttendanceFlow(t *testing.T) {
	h, db := setupExt(t)
	tt := extToken(t, h, "T8001")
	st := extToken(t, h, "2023001")
	out := extToken(t, h, "2023999")
	lessonID := materializeLesson(t, h, tt)

	// 外人不能发起
	w := extDo(t, h, http.MethodPost, "/api/v1/teacher/attendance/start", out,
		fmt.Sprintf(`{"lesson_id":%d,"duration_sec":600}`, lessonID))
	if w.Code != http.StatusForbidden {
		t.Fatalf("outsider start: %d %s", w.Code, w.Body.String())
	}

	// 教师发起
	w = extDo(t, h, http.MethodPost, "/api/v1/teacher/attendance/start", tt,
		fmt.Sprintf(`{"lesson_id":%d,"duration_sec":600}`, lessonID))
	slot := extData(t, w)
	slotID := int64(slot["id"].(float64))
	code := slot["code"].(string)
	if len(code) != 6 || int(slot["roster_size"].(float64)) != 2 {
		t.Fatalf("slot: %+v", slot)
	}

	// 学生看到进行中的签到
	w = extDo(t, h, http.MethodGet, "/api/v1/student/attendance/current", st, "")
	cur := extData(t, w)
	if int64(cur["slot_id"].(float64)) != slotID || cur["my_status"] != "" {
		t.Fatalf("current: %+v", cur)
	}

	// 错误验证码
	w = extDo(t, h, http.MethodPost, "/api/v1/student/attendance/sign", st,
		fmt.Sprintf(`{"slot_id":%d,"code":"000000"}`, slotID))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad code: %d %s", w.Code, w.Body.String())
	}
	// 外人不在名册
	w = extDo(t, h, http.MethodPost, "/api/v1/student/attendance/sign", out,
		fmt.Sprintf(`{"slot_id":%d,"code":"%s"}`, slotID, code))
	if w.Code != http.StatusForbidden {
		t.Fatalf("outsider sign: %d %s", w.Code, w.Body.String())
	}
	// 正确签到
	w = extDo(t, h, http.MethodPost, "/api/v1/student/attendance/sign", st,
		fmt.Sprintf(`{"slot_id":%d,"code":"%s"}`, slotID, code))
	signed := extData(t, w)
	if signed["my_status"] != "present" {
		t.Fatalf("sign: %+v", signed)
	}
	// 重复签到
	w = extDo(t, h, http.MethodPost, "/api/v1/student/attendance/sign", st,
		fmt.Sprintf(`{"slot_id":%d,"code":"%s"}`, slotID, code))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("dup sign: %d %s", w.Code, w.Body.String())
	}

	// 教师关闭 → 学生乙物化为 absent
	w = extDo(t, h, http.MethodPost, fmt.Sprintf("/api/v1/teacher/attendance/slots/%d/close", slotID), tt, "")
	closed := extData(t, w)
	if int(closed["present_count"].(float64)) != 1 || int(closed["absent_count"].(float64)) != 1 {
		t.Fatalf("closed slot: %+v", closed)
	}

	// 学生端考勤历史与出勤率
	w = extDo(t, h, http.MethodGet, "/api/v1/student/attendance/me", st, "")
	mine := extData(t, w)
	if int(mine["total"].(float64)) == 0 {
		t.Fatal("attendance history empty")
	}
	summary := mine["summary"].(map[string]any)
	if summary["present"] != float64(1) {
		t.Fatalf("summary: %+v", summary)
	}
	// 名册物化了两条记录（present + absent），验证 lesson 归属
	var recs []model.AttendanceRecord
	db.Where("slot_id = ?", slotID).Find(&recs)
	if len(recs) != 2 {
		t.Fatalf("records: %d", len(recs))
	}
}

// ---------- 随堂测验 + quiz_low 预警 ----------

func TestQuizFlowAndLowAlert(t *testing.T) {
	h, db := setupExt(t)
	tt := extToken(t, h, "T8001")
	st := extToken(t, h, "2023001")
	lessonID := materializeLesson(t, h, tt)

	// 课程 + 授课关系 + quiz_low 规则
	course := model.Course{Name: "算法设计与分析"}
	db.Create(&course)
	var teacher model.User
	db.Where("login_name = ?", "T8001").First(&teacher)
	db.Create(&model.TeacherCourse{TeacherUserID: teacher.ID, CourseID: course.ID})
	w := extDo(t, h, http.MethodPost, "/api/v1/teacher/alert-rules", tt,
		fmt.Sprintf(`{"course_id":%d,"type":"quiz_low","threshold_score":60,"streak_n":1}`, course.ID))
	if w.Code != http.StatusOK {
		t.Fatalf("rule: %s", w.Body.String())
	}

	// 建卷并发布（两题：单选 2 分 + 判断 1 分）
	w = extDo(t, h, http.MethodPost, "/api/v1/teacher/quizzes", tt, fmt.Sprintf(`{
		"lesson_id":%d,"title":"第一次小测","duration_sec":600,"publish":true,"questions":[
		{"type":"single","stem":"1+1=?","options":["1","2","3"],"answer":"1","score":2},
		{"type":"judge","stem":"地球是圆的","answer":"0","score":1}]}`, lessonID))
	created := extData(t, w)
	quizID := int64(created["id"].(float64))
	if created["status"] != "published" || created["full_score"] != float64(3) {
		t.Fatalf("quiz: %+v", created)
	}

	// 学生答题（单选答错、判断答对 → 1/3 ≈ 33%）
	w = extDo(t, h, http.MethodGet, "/api/v1/student/quiz/current", st, "")
	cur := extData(t, w)
	if int64(cur["quiz_id"].(float64)) != quizID {
		t.Fatalf("current quiz: %+v", cur)
	}
	questions := cur["questions"].([]any)
	answers := map[string]string{}
	for _, q := range questions {
		row := q.(map[string]any)
		if row["type"] == "single" {
			answers[fmt.Sprint(int64(row["id"].(float64)))] = "0" // 错误选项
		} else {
			answers[fmt.Sprint(int64(row["id"].(float64)))] = "0" // 正确（正确=0）
		}
	}
	raw, _ := json.Marshal(map[string]string(answers))
	w = extDo(t, h, http.MethodPost, fmt.Sprintf("/api/v1/student/quizzes/%d/submit", quizID), st,
		fmt.Sprintf(`{"answers":%s}`, raw))
	submitted := extData(t, w)
	if submitted["my_score"] != float64(1) {
		t.Fatalf("score: %+v", submitted)
	}
	// 重复交卷
	w = extDo(t, h, http.MethodPost, fmt.Sprintf("/api/v1/student/quizzes/%d/submit", quizID), st,
		fmt.Sprintf(`{"answers":%s}`, raw))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("dup submit: %d", w.Code)
	}

	// 教师详情：提交数与逐题统计
	w = extDo(t, h, http.MethodGet, fmt.Sprintf("/api/v1/teacher/quizzes/%d", quizID), tt, "")
	detail := extData(t, w)
	if int(detail["submitted_count"].(float64)) != 1 {
		t.Fatalf("detail: %+v", detail)
	}

	// 强制超时收卷 → 触发 quiz_low 预警（异步）
	db.Model(&model.Quiz{}).Where("id = ?", quizID).
		Update("published_at", time.Now().Add(-2*time.Hour))
	w = extDo(t, h, http.MethodGet, fmt.Sprintf("/api/v1/student/quizzes/%d", quizID), st, "")
	if w.Code != http.StatusOK {
		t.Fatalf("student view after end: %s", w.Body.String())
	}
	var gotAlert bool
	for i := 0; i < 20; i++ {
		time.Sleep(100 * time.Millisecond)
		w = extDo(t, h, http.MethodGet, "/api/v1/teacher/alerts", tt, "")
		items := extData(t, w)["items"].([]any)
		for _, it := range items {
			row := it.(map[string]any)
			if row["kind"] == "lesson" && row["student_name"] == "学生甲" {
				gotAlert = true
			}
		}
		if gotAlert {
			break
		}
	}
	if !gotAlert {
		t.Fatal("quiz_low lesson alert not generated")
	}

	// 学生端预警列表 + 学情追踪聚合
	w = extDo(t, h, http.MethodGet, "/api/v1/student/alerts", st, "")
	if int(extData(t, w)["total"].(float64)) == 0 {
		t.Fatal("student alerts empty")
	}
	w = extDo(t, h, http.MethodGet, "/api/v1/student/analytics", st, "")
	an := extData(t, w)
	if an["student_no"] != "2023001" && an["student_no"] != nil {
		// 学生甲没有 student_profile，允许为空
	}
	if an["timeline"] == nil || an["courses"] == nil {
		t.Fatalf("analytics: %+v", an)
	}

	// 导出 Excel
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/teacher/quizzes/%d/export", quizID), nil)
	req.Header.Set("Authorization", "Bearer "+tt)
	ew := httptest.NewRecorder()
	h.ServeHTTP(ew, req)
	if ew.Code != http.StatusOK || len(ew.Body.Bytes()) < 1000 {
		t.Fatalf("export: %d len=%d", ew.Code, len(ew.Body.Bytes()))
	}
}

// ---------- 弹幕提问（lesson 作用域讨论） ----------

func TestLessonDiscussQuestions(t *testing.T) {
	h, _ := setupExt(t)
	tt := extToken(t, h, "T8001")
	st := extToken(t, h, "2023001")
	out := extToken(t, h, "2023999")
	lessonID := materializeLesson(t, h, tt)
	path := fmt.Sprintf("/api/v1/lessons/%d/messages", lessonID)

	// 外人不可见
	w := extDo(t, h, http.MethodGet, path, out, "")
	if w.Code != http.StatusForbidden {
		t.Fatalf("outsider list: %d", w.Code)
	}
	// 匿名提问：发送者本人的返回里保留真名（自见不匿名）
	w = extDo(t, h, http.MethodPost, path, st, `{"type":"text","content":"第三页推导没跟上","is_question":true,"anonymous":true}`)
	msg := extData(t, w)
	if msg["is_question"] != float64(1) || msg["anonymous"] != float64(1) || msg["sender_name"] != "学生甲" {
		t.Fatalf("question msg: %+v", msg)
	}
	msgID := int64(msg["id"].(float64))
	// 教师列表视角：匿名生效
	w = extDo(t, h, http.MethodGet, path, tt, "")
	items := extData(t, w)["items"].([]any)
	if items[0].(map[string]any)["sender_name"] != "匿名同学" {
		t.Fatalf("teacher view should mask: %+v", items[0])
	}
	// 限流：2 秒内第二条
	w = extDo(t, h, http.MethodPost, path, st, `{"type":"text","content":"再问一句"}`)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limit: %d %s", w.Code, w.Body.String())
	}
	// 教师标记已答
	w = extDo(t, h, http.MethodPost, fmt.Sprintf("/api/v1/messages/%d/flag", msgID), tt, `{"action":"resolve"}`)
	if extData(t, w)["resolved"] != float64(1) {
		t.Fatalf("resolve: %s", w.Body.String())
	}
	// 教师置顶
	w = extDo(t, h, http.MethodPost, fmt.Sprintf("/api/v1/messages/%d/flag", msgID), tt, `{"action":"pin"}`)
	if extData(t, w)["pinned"] != float64(1) {
		t.Fatalf("pin: %s", w.Body.String())
	}
}

// ---------- 笔记共享 ----------

func TestNotesShareAndPin(t *testing.T) {
	h, _ := setupExt(t)
	tt := extToken(t, h, "T8001")
	st := extToken(t, h, "2023001")
	st2 := extToken(t, h, "2023002")
	lessonID := materializeLesson(t, h, tt)

	// 私有笔记
	w := extDo(t, h, http.MethodPost, "/api/v1/student/notes", st,
		fmt.Sprintf(`{"lesson_id":%d,"title":"动态规划笔记","content":"dp[i] = ...","visibility":"private"}`, lessonID))
	note := extData(t, w)
	noteID := int64(note["id"].(float64))
	// 同课同学看不到
	w = extDo(t, h, http.MethodGet, "/api/v1/notes?scope=shared", st2, "")
	if int(extData(t, w)["total"].(float64)) != 0 {
		t.Fatal("private note leaked")
	}
	// 共享后可见
	w = extDo(t, h, http.MethodPut, fmt.Sprintf("/api/v1/student/notes/%d", noteID), st,
		`{"visibility":"class"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("update: %s", w.Body.String())
	}
	w = extDo(t, h, http.MethodGet, "/api/v1/notes", st2, "")
	if int(extData(t, w)["total"].(float64)) != 1 {
		t.Fatalf("shared list: %s", w.Body.String())
	}
	// 点赞
	w = extDo(t, h, http.MethodPost, fmt.Sprintf("/api/v1/notes/%d/like", noteID), st2, "")
	if extData(t, w)["like_count"] != float64(1) {
		t.Fatalf("like: %s", w.Body.String())
	}
	// 教师置顶精选
	w = extDo(t, h, http.MethodPost, fmt.Sprintf("/api/v1/teacher/notes/%d/pin", noteID), tt, `{"pinned":true}`)
	if extData(t, w)["pinned"] != float64(1) {
		t.Fatalf("pin: %s", w.Body.String())
	}
	// 我的笔记列表
	w = extDo(t, h, http.MethodGet, "/api/v1/student/notes/mine", st, "")
	if int(extData(t, w)["total"].(float64)) != 1 {
		t.Fatal("mine list")
	}
}

// ---------- 课程班级管理 ----------

func TestCourseManagement(t *testing.T) {
	h, db := setupExt(t)
	tt := extToken(t, h, "T8001")

	// 建课（同名课程幂等挂靠）
	w := extDo(t, h, http.MethodPost, "/api/v1/teacher/my-courses", tt, `{"name":"算法设计与分析","description":"研究生课程"}`)
	course := extData(t, w)
	courseID := int64(course["id"].(float64))

	// 课程名关联（把课表课程名绑到正式课程）
	w = extDo(t, h, http.MethodPost, "/api/v1/teacher/course-matches", tt,
		fmt.Sprintf(`{"course_name":"算法设计与分析","course_id":%d}`, courseID))
	if w.Code != http.StatusOK {
		t.Fatalf("match: %s", w.Body.String())
	}

	// 从课表导入名册：应导入两名学生
	w = extDo(t, h, http.MethodPost, fmt.Sprintf("/api/v1/teacher/my-courses/%d/roster/import", courseID), tt, "")
	if int(extData(t, w)["added"].(float64)) != 2 {
		t.Fatalf("import: %s", w.Body.String())
	}
	// 名册重复导入幂等
	w = extDo(t, h, http.MethodPost, fmt.Sprintf("/api/v1/teacher/my-courses/%d/roster/import", courseID), tt, "")
	if int(extData(t, w)["added"].(float64)) != 0 {
		t.Fatalf("re-import: %s", w.Body.String())
	}
	w = extDo(t, h, http.MethodGet, fmt.Sprintf("/api/v1/teacher/my-courses/%d/roster", courseID), tt, "")
	if int(extData(t, w)["total"].(float64)) != 2 {
		t.Fatalf("roster: %s", w.Body.String())
	}
	// 班级名册（只读）
	var cls model.Class
	if err := db.First(&cls).Error; err == nil {
		w = extDo(t, h, http.MethodGet, fmt.Sprintf("/api/v1/teacher/classes/%d/students", cls.ID), tt, "")
		if w.Code != http.StatusOK {
			t.Fatalf("class roster: %s", w.Body.String())
		}
	}
}

// ---------- absence_high 预警 ----------

func TestAbsenceHighAlert(t *testing.T) {
	h, db := setupExt(t)
	tt := extToken(t, h, "T8001")
	st := extToken(t, h, "2023001")
	lessonID := materializeLesson(t, h, tt)

	course := model.Course{Name: "算法设计与分析"}
	db.Create(&course)
	var teacher model.User
	db.Where("login_name = ?", "T8001").First(&teacher)
	db.Create(&model.TeacherCourse{TeacherUserID: teacher.ID, CourseID: course.ID})
	w := extDo(t, h, http.MethodPost, "/api/v1/teacher/alert-rules", tt,
		fmt.Sprintf(`{"course_id":%d,"type":"absence_high","threshold_score":50,"streak_n":1}`, course.ID))
	if w.Code != http.StatusOK {
		t.Fatalf("rule: %s", w.Body.String())
	}

	// 发起签到后立即关闭：全体缺席
	w = extDo(t, h, http.MethodPost, "/api/v1/teacher/attendance/start", tt,
		fmt.Sprintf(`{"lesson_id":%d,"duration_sec":600}`, lessonID))
	slot := extData(t, w)
	slotID := int64(slot["id"].(float64))
	_ = st
	w = extDo(t, h, http.MethodPost, fmt.Sprintf("/api/v1/teacher/attendance/slots/%d/close", slotID), tt, "")
	if w.Code != http.StatusOK {
		t.Fatalf("close: %s", w.Body.String())
	}
	var got bool
	for i := 0; i < 20; i++ {
		time.Sleep(100 * time.Millisecond)
		w = extDo(t, h, http.MethodGet, "/api/v1/teacher/alerts", tt, "")
		items := extData(t, w)["items"].([]any)
		for _, it := range items {
			row := it.(map[string]any)
			if row["kind"] == "lesson" && row["reason"].(string) != "" &&
				len(row["reason"].(string)) > 4 && row["student_name"] == "学生甲" {
				got = true
			}
		}
		if got {
			break
		}
	}
	if !got {
		t.Fatal("absence_high alert not generated")
	}
}
