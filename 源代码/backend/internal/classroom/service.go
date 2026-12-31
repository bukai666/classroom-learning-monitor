package classroom

import (
	"errors"
	"os"
	"strconv"
	"time"

	"classmonitor/internal/model"
	"classmonitor/internal/stat"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrNoSession  = errors.New("no ongoing session")
	ErrBadScore   = errors.New("bad score")
	ErrForbidden  = errors.New("forbidden")
	ErrNotFound   = errors.New("not found")
	ErrClassBusy  = errors.New("class already has ongoing session")
	ErrNotPending = errors.New("session not pending")
	ErrNotEnded   = errors.New("session not ended")
)

type Service struct {
	DB       *gorm.DB
	OnSettle func(sessionID, windowID int64)
}

type SessionDTO struct {
	ID         int64  `json:"id"`
	CourseName string `json:"course_name"`
	ClassName  string `json:"class_name"`
	Status     string `json:"status"`
	StartAt    string `json:"start_at"`
}

type StatsDTO struct {
	SessionID     int64          `json:"session_id"`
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
	Previous      *PrevHint      `json:"previous,omitempty"`
}

type PrevHint struct {
	SubmitCount int      `json:"submit_count"`
	Avg         *float64 `json:"avg,omitempty"`
	WindowStart string   `json:"window_start"`
	WindowEnd   string   `json:"window_end"`
}

func (s *Service) periodMinutes() int {
	var st model.Setting
	if err := s.DB.First(&st, "`key` = ?", "stat_period_minutes").Error; err != nil {
		return 5
	}
	n, err := strconv.Atoi(st.Value)
	if err != nil || n < 5 || n > 10 {
		return 5
	}
	return n
}

func (s *Service) Start(teacherID, sessionID int64) error {
	var sess model.ClassSession
	if err := s.DB.First(&sess, sessionID).Error; err != nil {
		return ErrNotFound
	}
	if sess.TeacherUserID != teacherID {
		return ErrForbidden
	}
	if sess.Status == "ended" {
		return ErrNotPending
	}
	if sess.Status == "ongoing" {
		return nil
	}
	var other int64
	s.DB.Model(&model.ClassSession{}).
		Where("class_id = ? AND status = ? AND id <> ?", sess.ClassID, "ongoing", sess.ID).
		Count(&other)
	if other > 0 {
		return ErrClassBusy
	}
	now := time.Now()
	sess.Status = "ongoing"
	sess.StartAt = now
	if sess.PeriodMinutesSnapshot == 0 {
		sess.PeriodMinutesSnapshot = s.periodMinutes()
	}
	if err := s.DB.Save(&sess).Error; err != nil {
		return err
	}
	return s.ensureWindow(&sess, now)
}

func (s *Service) End(teacherID, sessionID int64) error {
	var sess model.ClassSession
	if err := s.DB.First(&sess, sessionID).Error; err != nil {
		return ErrNotFound
	}
	if sess.TeacherUserID != teacherID {
		return ErrForbidden
	}
	now := time.Now()
	sess.Status = "ended"
	sess.EndAt = &now
	if err := s.DB.Save(&sess).Error; err != nil {
		return err
	}
	return s.settleOpenWindows(sess.ID)
}

func (s *Service) Reopen(teacherID, sessionID int64) (*model.ClassSession, error) {
	var sess model.ClassSession
	if err := s.DB.First(&sess, sessionID).Error; err != nil {
		return nil, ErrNotFound
	}
	if sess.TeacherUserID != teacherID {
		return nil, ErrForbidden
	}
	if sess.Status != "ended" {
		return nil, ErrNotEnded
	}
	return s.Create(teacherID, sess.CourseID, sess.ClassID)
}

func (s *Service) CurrentForStudent(studentID int64) (*SessionDTO, error) {
	var prof model.StudentProfile
	if err := s.DB.First(&prof, "user_id = ?", studentID).Error; err != nil {
		return nil, ErrNoSession
	}
	var sess model.ClassSession
	if err := s.DB.Where("class_id = ? AND status = ?", prof.ClassID, "ongoing").
		Order("id DESC").First(&sess).Error; err != nil {
		return nil, ErrNoSession
	}
	return s.toDTO(&sess)
}

func (s *Service) Create(teacherID, courseID, classID int64) (*model.ClassSession, error) {
	var tc model.TeacherCourse
	if err := s.DB.Where("teacher_user_id = ? AND course_id = ?", teacherID, courseID).First(&tc).Error; err != nil {
		return nil, ErrForbidden
	}
	var cls model.Class
	if err := s.DB.First(&cls, classID).Error; err != nil {
		return nil, ErrNotFound
	}
	sess := model.ClassSession{
		CourseID: courseID, ClassID: classID, TeacherUserID: teacherID,
		StartAt: time.Now(), Status: "pending", PeriodMinutesSnapshot: s.periodMinutes(),
	}
	if err := s.DB.Create(&sess).Error; err != nil {
		return nil, err
	}
	return &sess, nil
}

func (s *Service) List(teacherID int64) ([]SessionDTO, error) {
	var rows []model.ClassSession
	if err := s.DB.Where("teacher_user_id = ?", teacherID).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]SessionDTO, 0, len(rows))
	for i := range rows {
		dto, err := s.toDTO(&rows[i])
		if err != nil {
			continue
		}
		out = append(out, *dto)
	}
	return out, nil
}

func (s *Service) MyFeedback(studentID int64) (int, bool, error) {
	cur, err := s.CurrentForStudent(studentID)
	if err != nil {
		return 0, false, err
	}
	var win model.StatWindow
	if err := s.DB.Where("session_id = ? AND settled = 0", cur.ID).Order("seq DESC").First(&win).Error; err != nil {
		return 0, false, nil
	}
	var rec model.Feedback
	if err := s.DB.Where("window_id = ? AND student_user_id = ?", win.ID, studentID).First(&rec).Error; err != nil {
		return 0, false, nil
	}
	return rec.Score, true, nil
}

func (s *Service) ListClasses() ([]model.Class, error) {
	var list []model.Class
	err := s.DB.Order("id asc").Find(&list).Error
	return list, err
}

func (s *Service) TeacherCourses(teacherID int64) ([]model.Course, error) {
	var courses []model.Course
	err := s.DB.Joins("JOIN teacher_course tc ON tc.course_id = course.id").
		Where("tc.teacher_user_id = ?", teacherID).Find(&courses).Error
	return courses, err
}

func (s *Service) Submit(studentID int64, score int) error {
	if score < 1 || score > 6 {
		return ErrBadScore
	}
	cur, err := s.CurrentForStudent(studentID)
	if err != nil {
		return err
	}
	var sess model.ClassSession
	if err := s.DB.First(&sess, cur.ID).Error; err != nil {
		return ErrNoSession
	}
	if sess.Status != "ongoing" {
		return ErrNoSession
	}
	if err := s.ensureWindow(&sess, time.Now()); err != nil {
		return err
	}
	var win model.StatWindow
	if err := s.DB.Where("session_id = ? AND settled = 0", sess.ID).Order("seq DESC").First(&win).Error; err != nil {
		return err
	}
	rec := model.Feedback{
		SessionID: sess.ID, WindowID: win.ID, StudentUserID: studentID, Score: score,
	}
	return s.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "window_id"}, {Name: "student_user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"score", "updated_at"}),
	}).Create(&rec).Error
}

func (s *Service) CurrentStats(teacherID int64) (*StatsDTO, error) {
	var sess model.ClassSession
	if err := s.DB.Where("teacher_user_id = ? AND status = ?", teacherID, "ongoing").
		Order("id DESC").First(&sess).Error; err != nil {
		return nil, ErrNoSession
	}
	if err := s.ensureWindow(&sess, time.Now()); err != nil {
		return nil, err
	}
	var win model.StatWindow
	if err := s.DB.Where("session_id = ? AND settled = 0", sess.ID).Order("seq DESC").First(&win).Error; err != nil {
		return nil, err
	}
	dto, err := s.statsOf(&sess, &win, true)
	if err != nil || dto.SubmitCount > 0 {
		return dto, err
	}
	var prev model.StatWindow
	if s.DB.Where("session_id = ? AND settled = 1", sess.ID).Order("seq DESC").First(&prev).Error != nil {
		return dto, nil
	}
	scores, err := s.scores(prev.ID)
	if err != nil || len(scores) == 0 {
		return dto, nil
	}
	m := stat.Compute(scores)
	dto.Previous = &PrevHint{
		SubmitCount: m.SubmitCount, Avg: m.Avg,
		WindowStart: prev.WindowStart.Format(time.RFC3339),
		WindowEnd:   prev.WindowEnd.Format(time.RFC3339),
	}
	return dto, nil
}

func (s *Service) History(teacherID int64, from, to *time.Time, courseName string) ([]StatsDTO, error) {
	q := s.DB.Model(&model.StatWindow{}).
		Joins("JOIN class_session cs ON cs.id = stat_window.session_id").
		Joins("JOIN course c ON c.id = cs.course_id").
		Where("cs.teacher_user_id = ?", teacherID)
	if from != nil {
		q = q.Where("cs.start_at >= ?", *from)
	}
	if to != nil {
		q = q.Where("cs.start_at <= ?", *to)
	}
	if courseName != "" {
		q = q.Where("c.name LIKE ?", "%"+courseName+"%")
	}
	var wins []model.StatWindow
	if err := q.Order("stat_window.id DESC").Find(&wins).Error; err != nil {
		return nil, err
	}
	out := make([]StatsDTO, 0, len(wins))
	for i := range wins {
		var sess model.ClassSession
		if err := s.DB.First(&sess, wins[i].SessionID).Error; err != nil {
			continue
		}
		if wins[i].Settled == 1 {
			scores, err := s.scores(wins[i].ID)
			if err != nil || len(scores) == 0 {
				continue
			}
		}
		dto, err := s.statsOf(&sess, &wins[i], wins[i].Settled == 0)
		if err != nil {
			continue
		}
		out = append(out, *dto)
	}
	return out, nil
}

func (s *Service) ensureWindow(sess *model.ClassSession, now time.Time) error {
	var win model.StatWindow
	err := s.DB.Where("session_id = ? AND settled = 0", sess.ID).Order("seq DESC").First(&win).Error
	if err == nil {
		if !now.Before(win.WindowEnd) {
			if err := s.freeze(&win); err != nil {
				return err
			}
			return s.openWindow(sess, win.Seq+1, win.WindowEnd)
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	start := sess.StartAt
	if start.IsZero() {
		start = now
	}
	return s.openWindow(sess, 1, start)
}

func windowLength(sess *model.ClassSession) time.Duration {
	if v := os.Getenv("STAT_PERIOD_OVERRIDE_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return time.Duration(n) * time.Second
		}
	}
	p := sess.PeriodMinutesSnapshot
	if p <= 0 {
		p = 5
	}
	return time.Duration(p) * time.Minute
}

func (s *Service) openWindow(sess *model.ClassSession, seq int, start time.Time) error {
	win := model.StatWindow{
		SessionID: sess.ID, Seq: seq,
		WindowStart: start, WindowEnd: start.Add(windowLength(sess)),
		Settled: 0,
	}
	return s.DB.Create(&win).Error
}

func (s *Service) settleOpenWindows(sessionID int64) error {
	var wins []model.StatWindow
	if err := s.DB.Where("session_id = ? AND settled = 0", sessionID).Find(&wins).Error; err != nil {
		return err
	}
	for i := range wins {
		if err := s.freeze(&wins[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) freeze(win *model.StatWindow) error {
	scores, err := s.scores(win.ID)
	if err != nil {
		return err
	}
	m := stat.Compute(scores)
	win.SubmitCount = &m.SubmitCount
	c1, c2, c3, c4, c5, c6 := m.Dist[1], m.Dist[2], m.Dist[3], m.Dist[4], m.Dist[5], m.Dist[6]
	win.Cnt1, win.Cnt2, win.Cnt3, win.Cnt4, win.Cnt5, win.Cnt6 = &c1, &c2, &c3, &c4, &c5, &c6
	win.Avg, win.Variance = m.Avg, m.Variance
	win.Settled = 1
	if err := s.DB.Save(win).Error; err != nil {
		return err
	}
	if s.OnSettle != nil {
		s.OnSettle(win.SessionID, win.ID)
	}
	return nil
}

func (s *Service) scores(windowID int64) ([]int, error) {
	var rows []model.Feedback
	if err := s.DB.Where("window_id = ?", windowID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]int, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Score)
	}
	return out, nil
}

func (s *Service) statsOf(sess *model.ClassSession, win *model.StatWindow, current bool) (*StatsDTO, error) {
	scores, err := s.scores(win.ID)
	if err != nil {
		return nil, err
	}
	m := stat.Compute(scores)
	var expected int64
	s.DB.Model(&model.StudentProfile{}).Where("class_id = ?", sess.ClassID).Count(&expected)
	dto, err := s.toDTO(sess)
	if err != nil {
		return nil, err
	}
	dist := map[string]int{
		"1": m.Dist[1], "2": m.Dist[2], "3": m.Dist[3],
		"4": m.Dist[4], "5": m.Dist[5], "6": m.Dist[6],
	}
	return &StatsDTO{
		SessionID: sess.ID, CourseName: dto.CourseName, ClassName: dto.ClassName,
		SessionStart: sess.StartAt.Format(time.RFC3339),
		WindowStart:  win.WindowStart.Format(time.RFC3339), WindowEnd: win.WindowEnd.Format(time.RFC3339),
		IsCurrent: current, SubmitCount: m.SubmitCount, ExpectedCount: int(expected),
		ScoreDist: dist, Avg: m.Avg, Variance: m.Variance,
	}, nil
}

func (s *Service) toDTO(sess *model.ClassSession) (*SessionDTO, error) {
	var course model.Course
	var class model.Class
	if err := s.DB.First(&course, sess.CourseID).Error; err != nil {
		return nil, err
	}
	if err := s.DB.First(&class, sess.ClassID).Error; err != nil {
		return nil, err
	}
	return &SessionDTO{
		ID: sess.ID, CourseName: course.Name, ClassName: class.Name,
		Status: sess.Status, StartAt: sess.StartAt.Format(time.RFC3339),
	}, nil
}
