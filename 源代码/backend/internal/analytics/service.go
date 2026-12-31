// Package analytics 学生个人学情历史追踪：
//
// 聚合课表课堂反馈、手动开课反馈、随堂测验、签到考勤与学情预警五类数据，
// 输出按课程分组的纵向统计（趋势、出勤率、得分率、预警数）与时间线。
// 数据量级小，采用服务层内存合并而非 SQL UNION。
package analytics

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"classmonitor/internal/model"

	"gorm.io/gorm"
)

type Service struct {
	DB *gorm.DB
}

type TrendPoint struct {
	Date  string  `json:"date"` // yyyy-mm-dd
	Label string  `json:"label"`
	Score float64 `json:"score"`
}

type AttendanceStat struct {
	Total   int     `json:"total"`
	Present int     `json:"present"`
	Late    int     `json:"late"`
	Absent  int     `json:"absent"`
	Rate    float64 `json:"rate"` // 出勤率（present+late）/total
}

type CourseStat struct {
	CourseName     string         `json:"course_name"`
	FeedbackCount  int            `json:"feedback_count"`
	FeedbackAvg    *float64       `json:"feedback_avg"`
	FeedbackTrend  []TrendPoint   `json:"feedback_trend"`
	QuizCount      int            `json:"quiz_count"`
	QuizAvgPercent *float64       `json:"quiz_avg_percent"`
	Attendance     AttendanceStat `json:"attendance"`
	AlertCount     int            `json:"alert_count"`
}

type StudentDTO struct {
	UserID    int64         `json:"user_id"`
	Name      string        `json:"name"`
	StudentNo string        `json:"student_no"`
	Grade     string        `json:"grade,omitempty"`
	ClassName string        `json:"class_name,omitempty"`
	Courses   []CourseStat  `json:"courses"`
	Overall   OverallStat   `json:"overall"`
	Timeline  []TimelineRow `json:"timeline"`
}

type OverallStat struct {
	FeedbackAvg    *float64 `json:"feedback_avg"`
	QuizAvgPercent *float64 `json:"quiz_avg_percent"`
	AttendanceRate *float64 `json:"attendance_rate"`
	AlertTotal     int      `json:"alert_total"`
}

type TimelineRow struct {
	Date       string  `json:"date"`
	Type       string  `json:"type"` // feedback / quiz / attendance / alert
	CourseName string  `json:"course_name"`
	Title      string  `json:"title"`
	Score      float64 `json:"score,omitempty"`
	Detail     string  `json:"detail,omitempty"`
}

// StudentAnalytics 学生本人的学情全景。
func (s *Service) StudentAnalytics(studentID int64) (*StudentDTO, error) {
	dto := &StudentDTO{UserID: studentID, Courses: []CourseStat{}, Timeline: []TimelineRow{}}
	var u model.User
	if err := s.DB.First(&u, studentID).Error; err != nil {
		return nil, gorm.ErrRecordNotFound
	}
	dto.Name = u.Name
	var prof model.StudentProfile
	if err := s.DB.First(&prof, "user_id = ?", studentID).Error; err == nil {
		dto.StudentNo = prof.StudentNo
		dto.Grade = prof.Grade
		var cls model.Class
		if s.DB.First(&cls, prof.ClassID).Error == nil {
			dto.ClassName = cls.Name
		}
	}
	courses := map[string]*CourseStat{}
	get := func(name string) *CourseStat {
		if cs, ok := courses[name]; ok {
			return cs
		}
		cs := &CourseStat{CourseName: name, FeedbackTrend: []TrendPoint{}}
		courses[name] = cs
		return cs
	}

	// 1. 课表课堂反馈
	type lessonFb struct {
		Score   int
		Date    string
		Course  string
		Reasons string
	}
	var lfs []lessonFb
	s.DB.Raw(`SELECT lf.score AS score, ll.date AS date, ll.course_name AS course, lf.reasons AS reasons
		FROM lesson_feedback lf JOIN live_lesson ll ON ll.id = lf.lesson_id
		WHERE lf.student_user_id = ? ORDER BY ll.date ASC, ll.start_hm ASC`, studentID).Scan(&lfs)
	allFbScores := []float64{}
	for _, r := range lfs {
		cs := get(r.Course)
		cs.FeedbackCount++
		cs.FeedbackTrend = append(cs.FeedbackTrend, TrendPoint{Date: r.Date, Score: float64(r.Score)})
		allFbScores = append(allFbScores, float64(r.Score))
		dto.Timeline = append(dto.Timeline, TimelineRow{
			Date: r.Date, Type: "feedback", CourseName: r.Course,
			Title: "课堂反馈", Score: float64(r.Score), Detail: reasonDetail(r.Reasons),
		})
	}
	// 2. 手动开课反馈（旧流程）
	type sessionFb struct {
		Score  int
		Start  time.Time
		Course string
	}
	var sfs []sessionFb
	s.DB.Raw(`SELECT f.score AS score, cs.start_at AS start, co.name AS course
		FROM feedback f
		JOIN class_session cs ON cs.id = f.session_id
		JOIN course co ON co.id = cs.course_id
		WHERE f.student_user_id = ? ORDER BY cs.start_at ASC`, studentID).Scan(&sfs)
	for _, r := range sfs {
		cs := get(r.Course)
		cs.FeedbackCount++
		cs.FeedbackTrend = append(cs.FeedbackTrend, TrendPoint{Date: r.Start.Format("2006-01-02"), Score: float64(r.Score)})
		allFbScores = append(allFbScores, float64(r.Score))
		dto.Timeline = append(dto.Timeline, TimelineRow{
			Date: r.Start.Format("2006-01-02"), Type: "feedback", CourseName: r.Course,
			Title: "课堂反馈（课堂会话）", Score: float64(r.Score),
		})
	}
	// 3. 随堂测验
	type quizRow struct {
		Score  float64
		Full   float64
		Date   string
		Course string
		Title  string
	}
	var qs []quizRow
	s.DB.Raw(`SELECT qsub.score AS score, q.full_score AS full, ll.date AS date,
		ll.course_name AS course, q.title AS title
		FROM quiz_submission qsub
		JOIN quiz q ON q.id = qsub.quiz_id
		JOIN live_lesson ll ON ll.id = q.lesson_id
		WHERE qsub.student_user_id = ? ORDER BY ll.date ASC`, studentID).Scan(&qs)
	allQuizPct := []float64{}
	for _, r := range qs {
		pct := 0.0
		if r.Full > 0 {
			pct = round2(r.Score / r.Full * 100)
		}
		cs := get(r.Course)
		cs.QuizCount++
		allQuizPct = append(allQuizPct, pct)
		dto.Timeline = append(dto.Timeline, TimelineRow{
			Date: r.Date, Type: "quiz", CourseName: r.Course,
			Title: "随堂测验「" + r.Title + "」", Score: pct, Detail: percentText(pct),
		})
	}
	// 4. 签到考勤（按天聚合：present/late 记出勤，absent 记缺勤）
	type attRow struct {
		Status string
		Date   string
		Course string
	}
	var atts []attRow
	s.DB.Raw(`SELECT ar.status AS status, ll.date AS date, ll.course_name AS course
		FROM attendance_record ar JOIN live_lesson ll ON ll.id = ar.lesson_id
		WHERE ar.student_user_id = ? ORDER BY ll.date ASC`, studentID).Scan(&atts)
	attTotal := 0
	attPresent := 0
	for _, r := range atts {
		cs := get(r.Course)
		cs.Attendance.Total++
		attTotal++
		switch r.Status {
		case "present":
			cs.Attendance.Present++
			attPresent++
		case "late":
			cs.Attendance.Late++
			attPresent++
		case "absent":
			cs.Attendance.Absent++
		}
		if r.Status != "absent" {
			dto.Timeline = append(dto.Timeline, TimelineRow{
				Date: r.Date, Type: "attendance", CourseName: r.Course,
				Title: "签到·" + statusText(r.Status),
			})
		} else {
			dto.Timeline = append(dto.Timeline, TimelineRow{
				Date: r.Date, Type: "attendance", CourseName: r.Course,
				Title: "缺勤",
			})
		}
	}
	// 5. 学情预警（两条链路）
	type alertRow struct {
		Created time.Time
		Course  string
	}
	var alerts1 []alertRow
	s.DB.Raw(`SELECT ar.created_at AS created, co.name AS course
		FROM alert_record ar
		JOIN alert_rule ru ON ru.id = ar.rule_id
		JOIN course co ON co.id = ru.course_id
		WHERE ar.student_user_id = ?`, studentID).Scan(&alerts1)
	var alerts2 []alertRow
	s.DB.Raw(`SELECT lar.created_at AS created, ll.course_name AS course
		FROM lesson_alert_record lar JOIN live_lesson ll ON ll.id = lar.lesson_id
		WHERE lar.student_user_id = ?`, studentID).Scan(&alerts2)
	alertTotal := len(alerts1) + len(alerts2)
	for _, r := range append(alerts1, alerts2...) {
		if r.Course != "" {
			get(r.Course).AlertCount++
		}
		dto.Timeline = append(dto.Timeline, TimelineRow{
			Date: r.Created.Format("2006-01-02"), Type: "alert", CourseName: r.Course,
			Title: "学情预警", Detail: "老师关注到你的近期学情，建议课后复习或找老师答疑",
		})
	}

	// 课程级汇总
	for _, cs := range courses {
		if cs.FeedbackCount > 0 {
			sum := 0.0
			for _, p := range cs.FeedbackTrend {
				sum += p.Score
			}
			avg := round2(sum / float64(cs.FeedbackCount))
			cs.FeedbackAvg = &avg
		}
		if cs.Attendance.Total > 0 {
			cs.Attendance.Rate = round2(float64(cs.Attendance.Present+cs.Attendance.Late) / float64(cs.Attendance.Total) * 100)
		}
		dto.Courses = append(dto.Courses, *cs)
	}
	sort.Slice(dto.Courses, func(i, j int) bool { return dto.Courses[i].CourseName < dto.Courses[j].CourseName })

	// 全局 KPI
	if len(allFbScores) > 0 {
		sum := 0.0
		for _, v := range allFbScores {
			sum += v
		}
		avg := round2(sum / float64(len(allFbScores)))
		dto.Overall.FeedbackAvg = &avg
	}
	if len(allQuizPct) > 0 {
		sum := 0.0
		for _, v := range allQuizPct {
			sum += v
		}
		avg := round2(sum / float64(len(allQuizPct)))
		dto.Overall.QuizAvgPercent = &avg
	}
	if attTotal > 0 {
		rate := round2(float64(attPresent) / float64(attTotal) * 100)
		dto.Overall.AttendanceRate = &rate
	}
	dto.Overall.AlertTotal = alertTotal

	sort.Slice(dto.Timeline, func(i, j int) bool {
		if dto.Timeline[i].Date != dto.Timeline[j].Date {
			return dto.Timeline[i].Date > dto.Timeline[j].Date
		}
		return dto.Timeline[i].Type < dto.Timeline[j].Type
	})
	if len(dto.Timeline) > 200 {
		dto.Timeline = dto.Timeline[:200]
	}
	return dto, nil
}

func reasonDetail(raw string) string {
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

func statusText(s string) string {
	switch s {
	case "present":
		return "已到"
	case "late":
		return "迟到"
	case "absent":
		return "缺勤"
	}
	return s
}

func percentText(p float64) string {
	return fmt.Sprintf("%.1f%%", p)
}

func round2(v float64) float64 { return float64(int64(v*100+0.5)) / 100 }
