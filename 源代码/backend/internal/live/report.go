package live

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"classmonitor/internal/model"
	"classmonitor/internal/pkg/vclock"

	"github.com/xuri/excelize/v2"
)

var reasonLabels = map[string]string{
	"cant_follow":        "听不懂",
	"too_fast":           "讲得太快",
	"too_hard":           "内容太难",
	"few_examples":       "例子太少",
	"unclear_focus":      "重点不清晰",
	"too_slow":           "节奏太慢",
	"board_unclear":      "板书看不清",
	"little_interaction": "互动太少",
}

func summarizeReasons(dist map[string]int) string {
	type pair struct {
		label string
		n     int
	}
	items := make([]pair, 0, len(dist))
	for code, n := range dist {
		if n <= 0 {
			continue
		}
		label := reasonLabels[code]
		if label == "" {
			label = code
		}
		items = append(items, pair{label, n})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].n == items[j].n {
			return items[i].label < items[j].label
		}
		return items[i].n > items[j].n
	})
	parts := make([]string, 0, len(items))
	for _, it := range items {
		parts = append(parts, fmt.Sprintf("%s×%d", it.label, it.n))
	}
	return strings.Join(parts, "，")
}

func ReasonText(raw string) string {
	codes := parseReasons(raw)
	labels := make([]string, 0, len(codes))
	for _, code := range codes {
		if label := reasonLabels[code]; label != "" {
			labels = append(labels, label)
		}
	}
	return strings.Join(labels, "、")
}

// LessonReport 一堂课表课堂的学情汇总，供历史查询与导出。
type LessonReport struct {
	LessonID      int64          `json:"lesson_id"`
	CourseName    string         `json:"course_name"`
	ClassName     string         `json:"class_name"`
	SessionStart  string         `json:"session_start"`
	WindowStart   string         `json:"window_start"`
	WindowEnd     string         `json:"window_end"`
	IsCurrent     bool           `json:"is_current"`
	SubmitCount   int            `json:"submit_count"`
	ExpectedCount int            `json:"expected_count"`
	ScoreDist     map[string]int `json:"score_dist"`
	Avg           *float64       `json:"avg"`
	Variance      *float64       `json:"variance"`
	ReasonSummary string         `json:"reason_summary"`
	CourseMatched bool           `json:"course_matched"`
}

func (s *Service) Reports(teacherID int64, from, to *time.Time, courseName string) ([]LessonReport, error) {
	q := s.DB.Model(&model.LiveLesson{}).Where("teacher_user_id = ?", teacherID)
	if courseName != "" {
		q = q.Where("course_name LIKE ?", "%"+courseName+"%")
	}
	var lessons []model.LiveLesson
	if err := q.Order("date DESC, start_hm DESC, id DESC").Find(&lessons).Error; err != nil {
		return nil, err
	}
	out := make([]LessonReport, 0, len(lessons))
	seen := map[string]int{}
	for i := range lessons {
		start, err := time.ParseInLocation("2006-01-02 15:04", lessons[i].Date+" "+lessons[i].StartHM, time.Local)
		if err != nil {
			continue
		}
		if from != nil && start.Before(*from) {
			continue
		}
		if to != nil && start.After(*to) {
			continue
		}
		row := s.reportOf(teacherID, &lessons[i])
		key := lessons[i].Date + "|" + lessons[i].StartHM + "|" + lessons[i].CourseName
		if idx, ok := seen[key]; ok {
			if row.SubmitCount > out[idx].SubmitCount {
				out[idx] = row
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, row)
	}
	return out, nil
}

func (s *Service) reportOf(teacherID int64, ll *model.LiveLesson) LessonReport {
	dto := &TeacherLessonDTO{}
	fillLessonStats(dto, fbsOf(s, ll.ID))
	place := ll.Place
	if place == "" {
		place = "课表课堂"
	}
	return LessonReport{
		LessonID: ll.ID, CourseName: ll.CourseName, ClassName: place,
		SessionStart: ll.Date + " " + ll.StartHM,
		WindowStart:  ll.Date + " " + ll.StartHM,
		WindowEnd:    ll.Date + " " + ll.EndHM,
		IsCurrent:    ll.Status == "ongoing" || ll.Status == "collecting",
		SubmitCount:  dto.SubmitCount, ExpectedCount: s.expectedCount(ll),
		ScoreDist: dto.ScoreDist, Avg: dto.Avg, Variance: dto.Variance,
		ReasonSummary: dto.ReasonSummary, CourseMatched: s.courseMatched(teacherID, ll.CourseName),
	}
}

func ExportReports(rows []LessonReport) ([]byte, error) {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	headers := []string{"课程", "地点", "上课时间", "下课时间", "应到", "提交人数", "均分", "方差", "1分", "2分", "3分", "4分", "5分", "6分", "低分原因", "课程已关联"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	for r, row := range rows {
		avg, variance := "", ""
		if row.Avg != nil {
			avg = fmt.Sprintf("%.2f", *row.Avg)
		}
		if row.Variance != nil {
			variance = fmt.Sprintf("%.2f", *row.Variance)
		}
		matched := "否"
		if row.CourseMatched {
			matched = "是"
		}
		vals := []any{
			row.CourseName, row.ClassName, row.SessionStart, row.WindowEnd,
			row.ExpectedCount, row.SubmitCount, avg, variance,
			row.ScoreDist["1"], row.ScoreDist["2"], row.ScoreDist["3"],
			row.ScoreDist["4"], row.ScoreDist["5"], row.ScoreDist["6"],
			row.ReasonSummary, matched,
		}
		for i, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(i+1, r+2)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type RosterStudent struct {
	UserID    int64  `json:"user_id"`
	Name      string `json:"name"`
	StudentNo string `json:"student_no"`
	Slots     int    `json:"slots"`
}

func (s *Service) CourseRoster(teacherID int64, courseName string) ([]RosterStudent, []string, error) {
	sem := guessSemester(vclock.Now())
	var names []string
	s.DB.Model(&model.TimetableEntry{}).
		Where("user_id = ? AND semester = ?", teacherID, sem).
		Distinct("course_name").Order("course_name").Pluck("course_name", &names)
	if courseName == "" && len(names) > 0 {
		courseName = names[0]
	}
	if courseName == "" {
		return []RosterStudent{}, names, nil
	}
	var entries []model.TimetableEntry
	s.DB.Where("semester = ? AND course_name = ? AND user_id <> ?", sem, courseName, teacherID).Find(&entries)
	counts := map[int64]int{}
	for _, e := range entries {
		counts[e.UserID]++
	}
	out := make([]RosterStudent, 0, len(counts))
	for uid, n := range counts {
		var u model.User
		if s.DB.First(&u, uid).Error != nil || u.Role != "student" {
			continue
		}
		var prof model.StudentProfile
		s.DB.First(&prof, "user_id = ?", uid)
		no := prof.StudentNo
		if no == "" {
			no = u.LoginName
		}
		out = append(out, RosterStudent{UserID: uid, Name: u.Name, StudentNo: no, Slots: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StudentNo < out[j].StudentNo })
	return out, names, nil
}

// EnrollStudent 把该教师这门课的课表时段复制给学生。课堂由课表产生，不另建会话。
func (s *Service) EnrollStudent(teacherID int64, courseName, studentNo string) (int, error) {
	courseName = strings.TrimSpace(courseName)
	studentNo = strings.TrimSpace(studentNo)
	if courseName == "" || studentNo == "" {
		return 0, ErrBadScore
	}
	var stu model.User
	if err := s.DB.Where("role = ? AND status = 1 AND (login_name = ?)", "student", studentNo).First(&stu).Error; err != nil {
		var prof model.StudentProfile
		if s.DB.Where("student_no = ?", studentNo).First(&prof).Error != nil {
			return 0, ErrNoStudent
		}
		if s.DB.First(&stu, prof.UserID).Error != nil || stu.Role != "student" {
			return 0, ErrNoStudent
		}
	}
	sem := guessSemester(vclock.Now())
	var slots []model.TimetableEntry
	if err := s.DB.Where("user_id = ? AND semester = ? AND course_name = ?", teacherID, sem, courseName).Find(&slots).Error; err != nil {
		return 0, err
	}
	if len(slots) == 0 {
		return 0, ErrNoLesson
	}
	added := 0
	for _, slot := range slots {
		var n int64
		s.DB.Model(&model.TimetableEntry{}).
			Where("user_id = ? AND semester = ? AND course_name = ? AND weekday = ? AND start_hm = ?",
				stu.ID, sem, courseName, slot.Weekday, slot.StartHM).
			Count(&n)
		if n > 0 {
			continue
		}
		row := slot
		row.ID = 0
		row.UserID = stu.ID
		row.Source = "teacher"
		if err := s.DB.Create(&row).Error; err != nil {
			return added, err
		}
		added++
	}
	return added, nil
}
