// Package alert 学情预警：
//
//   - 规则类型：student_low_streak（连续低分）、class_avg_low（班级均分过低）、
//     quiz_low（测验得分率低）、absence_high（缺勤率高）；
//   - 旧手动开课流程（class_session + stat_window）与课表课堂（live_lesson）
//     两条数据链路都会触发检测；
//   - 产生记录时通过 notify hub 向学生实时推送。
package alert

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"classmonitor/internal/model"
	"classmonitor/internal/notify"

	"gorm.io/gorm"
)

var (
	ErrForbidden = errors.New("forbidden")
	ErrNotFound  = errors.New("not found")
	ErrBadInput  = errors.New("bad input")
)

type Service struct {
	DB  *gorm.DB
	Hub *notify.Hub
}

type RuleIn struct {
	CourseID        int64   `json:"course_id"`
	Type            string  `json:"type"`
	ThresholdScore  float64 `json:"threshold_score"`
	StreakN         int     `json:"streak_n"`
	CooldownWindows int     `json:"cooldown_windows"`
	Enabled         *int    `json:"enabled"`
}

// RecordDTO 统一两类预警记录的展示（kind: session=旧流程 / lesson=课表课堂）。
type RecordDTO struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	RuleID        int64  `json:"rule_id"`
	SessionID     int64  `json:"session_id,omitempty"`
	WindowID      int64  `json:"window_id,omitempty"`
	LessonID      int64  `json:"lesson_id,omitempty"`
	CourseName    string `json:"course_name,omitempty"`
	StudentUserID *int64 `json:"student_user_id,omitempty"`
	StudentName   string `json:"student_name,omitempty"`
	StudentNo     string `json:"student_no,omitempty"`
	Reason        string `json:"reason"`
	Status        string `json:"status"`
	TeacherNote   string `json:"teacher_note,omitempty"`
	CreatedAt     string `json:"created_at,omitempty"`
}

var ruleTypes = map[string]bool{
	"student_low_streak": true,
	"class_avg_low":      true,
	"quiz_low":           true,
	"absence_high":       true,
}

func (s *Service) ListRules(teacherID int64) ([]model.AlertRule, error) {
	var rows []model.AlertRule
	err := s.DB.Where("teacher_user_id = ?", teacherID).Order("id DESC").Find(&rows).Error
	return rows, err
}

func (s *Service) CreateRule(teacherID int64, in RuleIn) (*model.AlertRule, error) {
	if !ruleTypes[in.Type] {
		return nil, ErrBadInput
	}
	if in.CourseID == 0 {
		return nil, ErrBadInput
	}
	var tc model.TeacherCourse
	if err := s.DB.Where("teacher_user_id = ? AND course_id = ?", teacherID, in.CourseID).First(&tc).Error; err != nil {
		return nil, ErrForbidden
	}
	enabled := 1
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	cool := in.CooldownWindows
	if cool <= 0 {
		cool = 2
	}
	var row model.AlertRule
	err := s.DB.Where("teacher_user_id = ? AND course_id = ? AND type = ?", teacherID, in.CourseID, in.Type).First(&row).Error
	if err == nil {
		row.ThresholdScore, row.StreakN, row.CooldownWindows, row.Enabled = in.ThresholdScore, in.StreakN, cool, enabled
		if err := s.DB.Save(&row).Error; err != nil {
			return nil, err
		}
		return &row, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	row = model.AlertRule{
		TeacherUserID: teacherID, CourseID: in.CourseID, Type: in.Type,
		ThresholdScore: in.ThresholdScore, StreakN: in.StreakN,
		CooldownWindows: cool, Enabled: enabled,
	}
	if err := s.DB.Create(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Service) UpdateRule(teacherID, id int64, in RuleIn) error {
	var row model.AlertRule
	if err := s.DB.First(&row, id).Error; err != nil {
		return ErrNotFound
	}
	if row.TeacherUserID != teacherID {
		return ErrForbidden
	}
	if in.Type != "" {
		row.Type = in.Type
	}
	if in.CourseID != 0 {
		row.CourseID = in.CourseID
	}
	if in.ThresholdScore != 0 {
		row.ThresholdScore = in.ThresholdScore
	}
	if in.StreakN != 0 {
		row.StreakN = in.StreakN
	}
	if in.CooldownWindows != 0 {
		row.CooldownWindows = in.CooldownWindows
	}
	if in.Enabled != nil {
		row.Enabled = *in.Enabled
	}
	return s.DB.Save(&row).Error
}

// ---------- 记录查询 ----------

func (s *Service) TeacherAlerts(teacherID int64) ([]RecordDTO, error) {
	out := make([]RecordDTO, 0, 64)
	var rows []model.AlertRecord
	if err := s.DB.Joins("JOIN class_session cs ON cs.id = alert_record.session_id").
		Where("cs.teacher_user_id = ?", teacherID).
		Order("alert_record.id DESC").Limit(200).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		dto := RecordDTO{
			ID: r.ID, Kind: "session", RuleID: r.RuleID, SessionID: r.SessionID,
			WindowID: r.WindowID, Reason: r.Reason, Status: r.Status,
			TeacherNote: r.TeacherNote, CreatedAt: r.CreatedAt.Format(time.RFC3339),
			StudentUserID: r.StudentUserID,
		}
		s.fillStudent(&dto, r.StudentUserID, false)
		out = append(out, dto)
	}
	var lrows []model.LessonAlertRecord
	if err := s.DB.Joins("JOIN live_lesson ll ON ll.id = lesson_alert_record.lesson_id").
		Where("ll.teacher_user_id = ?", teacherID).
		Order("lesson_alert_record.id DESC").Limit(200).Find(&lrows).Error; err != nil {
		return nil, err
	}
	for _, r := range lrows {
		dto := RecordDTO{
			ID: r.ID, Kind: "lesson", RuleID: r.RuleID, LessonID: r.LessonID,
			Reason: r.Reason, Status: r.Status, TeacherNote: r.TeacherNote,
			CreatedAt: r.CreatedAt.Format(time.RFC3339), StudentUserID: r.StudentUserID,
		}
		var ll model.LiveLesson
		if s.DB.First(&ll, r.LessonID).Error == nil {
			dto.CourseName = ll.CourseName
		}
		s.fillStudent(&dto, r.StudentUserID, false)
		out = append(out, dto)
	}
	return out, nil
}

func (s *Service) StudentAlerts(studentID int64) ([]RecordDTO, error) {
	out := make([]RecordDTO, 0, 32)
	var rows []model.AlertRecord
	if err := s.DB.Where("student_user_id = ?", studentID).
		Order("id DESC").Limit(100).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		dto := RecordDTO{
			ID: r.ID, Kind: "session", RuleID: r.RuleID, SessionID: r.SessionID,
			WindowID: r.WindowID, Reason: "你近期学情偏低，请关注课堂状态",
			Status: r.Status, CreatedAt: r.CreatedAt.Format(time.RFC3339),
		}
		out = append(out, dto)
	}
	var lrows []model.LessonAlertRecord
	if err := s.DB.Where("student_user_id = ?", studentID).
		Order("id DESC").Limit(100).Find(&lrows).Error; err != nil {
		return nil, err
	}
	for _, r := range lrows {
		dto := RecordDTO{
			ID: r.ID, Kind: "lesson", RuleID: r.RuleID, LessonID: r.LessonID,
			Reason: "你近期学情偏低，请关注课堂状态",
			Status: r.Status, CreatedAt: r.CreatedAt.Format(time.RFC3339),
		}
		var ll model.LiveLesson
		if s.DB.First(&ll, r.LessonID).Error == nil {
			dto.CourseName = ll.CourseName
		}
		out = append(out, dto)
	}
	return out, nil
}

func (s *Service) fillStudent(dto *RecordDTO, studentID *int64, studentView bool) {
	if studentID == nil {
		dto.StudentName = "全班"
		return
	}
	var u model.User
	var p model.StudentProfile
	if s.DB.First(&u, *studentID).Error == nil {
		dto.StudentName = u.Name
	}
	if s.DB.First(&p, "user_id = ?", *studentID).Error == nil {
		dto.StudentNo = p.StudentNo
	}
}

// SetStatus 更新记录状态（两种链路通用）。
func (s *Service) SetStatus(teacherID, id int64, kind, status string) error {
	if status != "unread" && status != "read" && status != "handled" {
		return ErrBadInput
	}
	if kind == "lesson" {
		var row model.LessonAlertRecord
		if err := s.DB.First(&row, id).Error; err != nil {
			return ErrNotFound
		}
		var ll model.LiveLesson
		if err := s.DB.First(&ll, row.LessonID).Error; err != nil || ll.TeacherUserID != teacherID {
			return ErrForbidden
		}
		row.Status = status
		return s.DB.Save(&row).Error
	}
	var row model.AlertRecord
	if err := s.DB.First(&row, id).Error; err != nil {
		return ErrNotFound
	}
	var sess model.ClassSession
	if err := s.DB.First(&sess, row.SessionID).Error; err != nil || sess.TeacherUserID != teacherID {
		return ErrForbidden
	}
	row.Status = status
	return s.DB.Save(&row).Error
}

// SetNote 教师填写处理备注。
func (s *Service) SetNote(teacherID, id int64, kind, note string) error {
	if len([]rune(note)) > 255 {
		return ErrBadInput
	}
	if kind == "lesson" {
		var row model.LessonAlertRecord
		if err := s.DB.First(&row, id).Error; err != nil {
			return ErrNotFound
		}
		var ll model.LiveLesson
		if err := s.DB.First(&ll, row.LessonID).Error; err != nil || ll.TeacherUserID != teacherID {
			return ErrForbidden
		}
		row.TeacherNote = note
		return s.DB.Save(&row).Error
	}
	var row model.AlertRecord
	if err := s.DB.First(&row, id).Error; err != nil {
		return ErrNotFound
	}
	var sess model.ClassSession
	if err := s.DB.First(&sess, row.SessionID).Error; err != nil || sess.TeacherUserID != teacherID {
		return ErrForbidden
	}
	row.TeacherNote = note
	return s.DB.Save(&row).Error
}

// ---------- 检测：旧手动开课链路 ----------

func (s *Service) OnWindowSettled(sessionID, windowID int64) {
	var sess model.ClassSession
	if err := s.DB.First(&sess, sessionID).Error; err != nil {
		return
	}
	var win model.StatWindow
	if err := s.DB.First(&win, windowID).Error; err != nil {
		return
	}
	var rules []model.AlertRule
	if err := s.DB.Where("course_id = ? AND enabled = 1", sess.CourseID).Find(&rules).Error; err != nil {
		return
	}
	for i := range rules {
		switch rules[i].Type {
		case "student_low_streak":
			s.detectStreak(&sess, &win, &rules[i])
		case "class_avg_low":
			s.detectClassAvg(&sess, &win, &rules[i])
		}
	}
}

func (s *Service) detectStreak(sess *model.ClassSession, win *model.StatWindow, rule *model.AlertRule) {
	n := rule.StreakN
	if n <= 0 {
		n = 2
	}
	var wins []model.StatWindow
	if err := s.DB.Where("session_id = ? AND settled = 1 AND id <= ?", sess.ID, win.ID).
		Order("id DESC").Limit(n).Find(&wins).Error; err != nil || len(wins) < n {
		return
	}
	var students []model.StudentProfile
	if err := s.DB.Where("class_id = ?", sess.ClassID).Find(&students).Error; err != nil {
		return
	}
	for _, st := range students {
		ok := true
		for _, w := range wins {
			var fb model.Feedback
			if err := s.DB.Where("window_id = ? AND student_user_id = ?", w.ID, st.UserID).First(&fb).Error; err != nil {
				ok = false
				break
			}
			if float64(fb.Score) > rule.ThresholdScore {
				ok = false
				break
			}
		}
		if !ok || s.inCooldown(rule, sess.ID, &st.UserID, wins) {
			continue
		}
		reason := fmt.Sprintf("学生连续%d个时段分数不超过%.0f", n, rule.ThresholdScore)
		s.insert(rule.ID, sess.ID, win.ID, &st.UserID, reason)
	}
}

func (s *Service) detectClassAvg(sess *model.ClassSession, win *model.StatWindow, rule *model.AlertRule) {
	if win.Avg == nil || *win.Avg >= rule.ThresholdScore {
		return
	}
	var wins []model.StatWindow
	_ = s.DB.Where("session_id = ? AND settled = 1 AND id <= ?", sess.ID, win.ID).
		Order("id DESC").Limit(rule.CooldownWindows).Find(&wins)
	if s.inCooldown(rule, sess.ID, nil, wins) {
		return
	}
	reason := fmt.Sprintf("班级均分%.2f低于阈值%.2f", *win.Avg, rule.ThresholdScore)
	s.insert(rule.ID, sess.ID, win.ID, nil, reason)
}

func (s *Service) inCooldown(rule *model.AlertRule, sessionID int64, studentID *int64, recent []model.StatWindow) bool {
	if len(recent) == 0 {
		return false
	}
	ids := make([]int64, 0, len(recent))
	limit := rule.CooldownWindows
	if limit <= 0 {
		limit = 2
	}
	for i, w := range recent {
		if i >= limit {
			break
		}
		ids = append(ids, w.ID)
	}
	q := s.DB.Model(&model.AlertRecord{}).Where("rule_id = ? AND session_id = ? AND window_id IN ?", rule.ID, sessionID, ids)
	if studentID == nil {
		q = q.Where("student_user_id IS NULL")
	} else {
		q = q.Where("student_user_id = ?", *studentID)
	}
	var n int64
	q.Count(&n)
	return n > 0
}

func (s *Service) insert(ruleID, sessionID, windowID int64, studentID *int64, reason string) {
	rec := model.AlertRecord{
		RuleID: ruleID, SessionID: sessionID, WindowID: windowID,
		StudentUserID: studentID, Reason: reason, Status: "unread",
	}
	if err := s.DB.Create(&rec).Error; err == nil {
		s.pushStudent(studentID, reason)
	}
}

// ---------- 检测：课表课堂链路 ----------

// resolveCourseID 课表课程名 → 正式课程：优先教师配置的 course_match，退回同名课程。
func (s *Service) resolveCourseID(teacherID int64, courseName string) int64 {
	var cm model.CourseMatch
	if err := s.DB.Where("teacher_user_id = ? AND course_name = ?", teacherID, courseName).
		First(&cm).Error; err == nil {
		return cm.CourseID
	}
	var c model.Course
	if err := s.DB.Where("name = ?", courseName).First(&c).Error; err == nil {
		return c.ID
	}
	return 0
}

// courseLessons 某教师某课程（按课程名）的历史课堂，最新在前。
func (s *Service) courseLessons(teacherID int64, courseName string, limit int) []model.LiveLesson {
	var lls []model.LiveLesson
	s.DB.Where("teacher_user_id = ? AND course_name = ?", teacherID, courseName).
		Order("date DESC, start_hm DESC, id DESC").Limit(limit).Find(&lls)
	return lls
}

// OnLessonSettled 课表课堂关闭后：对课后反馈跑 student_low_streak / class_avg_low。
func (s *Service) OnLessonSettled(lessonID int64) {
	var ll model.LiveLesson
	if err := s.DB.First(&ll, lessonID).Error; err != nil {
		return
	}
	if ll.TeacherUserID == 0 {
		return
	}
	courseID := s.resolveCourseID(ll.TeacherUserID, ll.CourseName)
	if courseID == 0 {
		return
	}
	var rules []model.AlertRule
	if err := s.DB.Where("teacher_user_id = ? AND course_id = ? AND enabled = 1", ll.TeacherUserID, courseID).
		Find(&rules).Error; err != nil {
		return
	}
	var fbs []model.LessonFeedback
	s.DB.Where("lesson_id = ?", lessonID).Find(&fbs)
	if len(fbs) == 0 {
		return
	}
	for i := range rules {
		switch rules[i].Type {
		case "student_low_streak":
			s.detectLessonStreak(&ll, &rules[i], fbs)
		case "class_avg_low":
			s.detectLessonAvg(&ll, &rules[i], fbs)
		}
	}
}

func (s *Service) detectLessonStreak(ll *model.LiveLesson, rule *model.AlertRule, cur []model.LessonFeedback) {
	n := rule.StreakN
	if n <= 0 {
		n = 2
	}
	lessons := s.courseLessons(ll.TeacherUserID, ll.CourseName, n)
	if len(lessons) < n {
		return
	}
	for _, fb := range cur {
		if float64(fb.Score) > rule.ThresholdScore {
			continue
		}
		ok := true
		for _, past := range lessons[1:] { // lessons[0] 是当前课
			var pf model.LessonFeedback
			if err := s.DB.Where("lesson_id = ? AND student_user_id = ?", past.ID, fb.StudentUserID).
				First(&pf).Error; err != nil || float64(pf.Score) > rule.ThresholdScore {
				ok = false
				break
			}
		}
		if !ok || s.lessonCooldown(rule, ll.ID, &fb.StudentUserID) {
			continue
		}
		reason := fmt.Sprintf("%s：学生连续%d次课反馈不超过%.0f分", ll.CourseName, n, rule.ThresholdScore)
		if tags := liveReasonText(fb.Reasons); tags != "" {
			reason += "（" + tags + "）"
		}
		s.insertLesson(rule.ID, ll.ID, &fb.StudentUserID, reason)
	}
}

func (s *Service) detectLessonAvg(ll *model.LiveLesson, rule *model.AlertRule, fbs []model.LessonFeedback) {
	sum := 0.0
	for _, fb := range fbs {
		sum += float64(fb.Score)
	}
	avg := sum / float64(len(fbs))
	if avg >= rule.ThresholdScore {
		return
	}
	if s.lessonCooldown(rule, ll.ID, nil) {
		return
	}
	reason := fmt.Sprintf("%s：班级均分%.2f低于阈值%.2f", ll.CourseName, avg, rule.ThresholdScore)
	if tags := joinLessonReasons(fbs); tags != "" {
		reason += "。低分原因：" + tags
	}
	s.insertLesson(rule.ID, ll.ID, nil, reason)
}

// OnQuizEnded 测验收卷后：quiz_low（得分率低于阈值，连续 streak_n 次）。
func (s *Service) OnQuizEnded(quizID int64) {
	var quiz model.Quiz
	if err := s.DB.First(&quiz, quizID).Error; err != nil {
		return
	}
	var ll model.LiveLesson
	if err := s.DB.First(&ll, quiz.LessonID).Error; err != nil || ll.TeacherUserID == 0 {
		return
	}
	courseID := s.resolveCourseID(ll.TeacherUserID, ll.CourseName)
	if courseID == 0 || quiz.FullScore <= 0 {
		return
	}
	var rules []model.AlertRule
	if err := s.DB.Where("teacher_user_id = ? AND course_id = ? AND type = ? AND enabled = 1",
		ll.TeacherUserID, courseID, "quiz_low").Find(&rules).Error; err != nil || len(rules) == 0 {
		return
	}
	n := rules[0].StreakN
	if n <= 0 {
		n = 1
	}
	// 该课程最近 n 场测验（含本场）
	lessonIDs := map[int64]struct{}{}
	for _, l := range s.courseLessons(ll.TeacherUserID, ll.CourseName, 50) {
		lessonIDs[l.ID] = struct{}{}
	}
	var quizzes []model.Quiz
	if len(lessonIDs) == 0 {
		return
	}
	s.DB.Where("lesson_id IN ? AND status = ?", keysOf(lessonIDs), "ended").Order("id DESC").Limit(n).Find(&quizzes)
	var subs []model.QuizSubmission
	s.DB.Where("quiz_id = ?", quizID).Find(&subs)
	for _, sub := range subs {
		if sub.Score == nil {
			continue
		}
		if *sub.Score/quiz.FullScore*100 > rules[0].ThresholdScore {
			continue
		}
		ok := true
		counted := 1
		for _, q := range quizzes {
			if q.ID == quizID {
				continue
			}
			var ps model.QuizSubmission
			if err := s.DB.Where("quiz_id = ? AND student_user_id = ?", q.ID, sub.StudentUserID).
				First(&ps).Error; err == nil && ps.Score != nil &&
				*ps.Score/q.FullScore*100 <= rules[0].ThresholdScore {
				counted++
			}
		}
		if counted < n || s.lessonCooldown(&rules[0], ll.ID, &sub.StudentUserID) {
			ok = false
		}
		if !ok {
			continue
		}
		reason := fmt.Sprintf("%s：随堂测验「%s」得分率%.0f%%低于阈值%.0f%%",
			ll.CourseName, quiz.Title, *sub.Score/quiz.FullScore*100, rules[0].ThresholdScore)
		s.insertLesson(rules[0].ID, ll.ID, &sub.StudentUserID, reason)
	}
}

// OnAttendanceClosed 签到关闭后：absence_high（最近 streak_n 次课缺勤率超阈值）。
func (s *Service) OnAttendanceClosed(slotID int64) {
	var slot model.AttendanceSlot
	if err := s.DB.First(&slot, slotID).Error; err != nil {
		return
	}
	var ll model.LiveLesson
	if err := s.DB.First(&ll, slot.LessonID).Error; err != nil || ll.TeacherUserID == 0 {
		return
	}
	courseID := s.resolveCourseID(ll.TeacherUserID, ll.CourseName)
	if courseID == 0 {
		return
	}
	var rules []model.AlertRule
	if err := s.DB.Where("teacher_user_id = ? AND course_id = ? AND type = ? AND enabled = 1",
		ll.TeacherUserID, courseID, "absence_high").Find(&rules).Error; err != nil || len(rules) == 0 {
		return
	}
	n := rules[0].StreakN
	if n <= 0 {
		n = 5
	}
	// 该课程最近 n 堂课的签到场次
	lessons := s.courseLessons(ll.TeacherUserID, ll.CourseName, n)
	if len(lessons) == 0 {
		return
	}
	lessonIDs := make([]int64, 0, len(lessons))
	for _, l := range lessons {
		lessonIDs = append(lessonIDs, l.ID)
	}
	var slots []model.AttendanceSlot
	s.DB.Where("lesson_id IN ?", lessonIDs).Order("id DESC").Find(&slots)
	slotIDs := make([]int64, 0, len(slots))
	for _, sl := range slots {
		slotIDs = append(slotIDs, sl.ID)
	}
	if len(slotIDs) == 0 {
		return
	}
	var recs []model.AttendanceRecord
	s.DB.Where("slot_id IN ?", slotIDs).Find(&recs)
	// 学生 → 状态聚合
	type agg struct {
		total  int
		absent int
	}
	students := map[int64]*agg{}
	for _, r := range recs {
		if students[r.StudentUserID] == nil {
			students[r.StudentUserID] = &agg{}
		}
		students[r.StudentUserID].total++
		if r.Status == "absent" {
			students[r.StudentUserID].absent++
		}
	}
	for id, a := range students {
		if a.total == 0 {
			continue
		}
		rate := float64(a.absent) / float64(a.total) * 100
		if rate < rules[0].ThresholdScore {
			continue
		}
		sid := id
		if s.lessonCooldown(&rules[0], ll.ID, &sid) {
			continue
		}
		reason := fmt.Sprintf("%s：近%d次签到缺勤%d次（%.0f%%），超过阈值%.0f%%",
			ll.CourseName, a.total, a.absent, rate, rules[0].ThresholdScore)
		s.insertLesson(rules[0].ID, ll.ID, &sid, reason)
	}
}

// lessonCooldown 课表课堂链路的冷却：同一规则同一学生在最近 cooldown 堂课内已有记录则跳过。
func (s *Service) lessonCooldown(rule *model.AlertRule, lessonID int64, studentID *int64) bool {
	var cur model.LiveLesson
	if err := s.DB.First(&cur, lessonID).Error; err != nil {
		return false
	}
	limit := rule.CooldownWindows
	if limit <= 0 {
		limit = 2
	}
	lessons := s.courseLessons(cur.TeacherUserID, cur.CourseName, limit)
	ids := make([]int64, 0, len(lessons))
	for _, l := range lessons {
		ids = append(ids, l.ID)
	}
	if len(ids) == 0 {
		return false
	}
	q := s.DB.Model(&model.LessonAlertRecord{}).Where("rule_id = ? AND lesson_id IN ?", rule.ID, ids)
	if studentID == nil {
		q = q.Where("student_user_id IS NULL")
	} else {
		q = q.Where("student_user_id = ?", *studentID)
	}
	var n int64
	q.Count(&n)
	return n > 0
}

func (s *Service) insertLesson(ruleID, lessonID int64, studentID *int64, reason string) {
	rec := model.LessonAlertRecord{
		RuleID: ruleID, LessonID: lessonID, StudentUserID: studentID,
		Reason: reason, Status: "unread",
	}
	if err := s.DB.Create(&rec).Error; err == nil {
		s.pushStudent(studentID, reason)
	}
}

func liveReasonText(raw string) string {
	labels := map[string]string{
		"cant_follow": "听不懂", "too_fast": "讲得太快", "too_hard": "内容太难",
		"few_examples": "例子太少", "unclear_focus": "重点不清晰", "too_slow": "节奏太慢",
		"board_unclear": "板书看不清", "little_interaction": "互动太少",
	}
	var codes []string
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &codes) != nil {
		return ""
	}
	out := make([]string, 0, len(codes))
	for _, code := range codes {
		if label := labels[code]; label != "" {
			out = append(out, label)
		}
	}
	return strings.Join(out, "、")
}

func joinLessonReasons(fbs []model.LessonFeedback) string {
	seen := map[string]struct{}{}
	parts := []string{}
	for _, fb := range fbs {
		for _, label := range strings.Split(liveReasonText(fb.Reasons), "、") {
			if label == "" {
				continue
			}
			if _, ok := seen[label]; ok {
				continue
			}
			seen[label] = struct{}{}
			parts = append(parts, label)
		}
	}
	return strings.Join(parts, "、")
}

// pushStudent 预警产生时给学生实时推送（站内信通道）。
func (s *Service) pushStudent(studentID *int64, reason string) {
	if s.Hub == nil || studentID == nil {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"type": "alert_new", "reason": "学情预警：" + reason,
	})
	s.Hub.Send(*studentID, payload)
}

func keysOf(m map[int64]struct{}) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
