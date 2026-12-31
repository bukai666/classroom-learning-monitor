// Package live 实现课表驱动的"当堂课"学情收集：
//
//   - 学生端学情页按学生课表定位当前时段的课，上课中锁定提交，
//     到下课时间或教师提前下课后解锁，方可提交 1–6 分反馈；
//   - 教师端首页按教师课表定位当前课，可"提前下课"进入收集状态，
//     此时给选了这门课的全体学生推送站内提醒。
//
// 课堂实例 LiveLesson 在访问时惰性物化（当天同一时段同课程只建一条），
// 状态机：ongoing → collecting（自然到点或提前下课）→ closed（超时或教师结束）。
package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"classmonitor/internal/model"
	"classmonitor/internal/notify"
	"classmonitor/internal/pkg/vclock"
	"classmonitor/internal/stat"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrNoLesson   = errors.New("no current lesson")
	ErrLocked     = errors.New("feedback locked")
	ErrBadScore   = errors.New("bad score")
	ErrNeedReason = errors.New("low score needs reason")
	ErrBadReason  = errors.New("bad reason")
	ErrForbidden  = errors.New("forbidden")
	ErrNotFound   = errors.New("not found")
	ErrNotOngoing = errors.New("lesson not ongoing")
	ErrNoStudent  = errors.New("student not found")
)

// collectWindow 自然到点后允许提交的时长；超过视为过期自动关闭。
const collectWindow = 2 * time.Hour

// lowScoreMax 及以下视为较低分，必须附带至少一项原因标签。
const lowScoreMax = 3

// reasonCodes 低分原因白名单，与前端 REASON_TAGS 对齐。
var reasonCodes = map[string]struct{}{
	"cant_follow":        {},
	"too_fast":           {},
	"too_hard":           {},
	"few_examples":       {},
	"unclear_focus":      {},
	"too_slow":           {},
	"board_unclear":      {},
	"little_interaction": {},
}

type Service struct {
	DB  *gorm.DB
	Hub *notify.Hub
	// OnLessonClose 在课堂转入 closed 后回调（学情预警等模块挂载点）。
	OnLessonClose func(lessonID int64)
}

// ---------- 周次与时段匹配 ----------

// week1OfFall 秋季学期第 1 周周一 = 9 月 1 日所在周。
func week1OfFall(year int) time.Time {
	sep1 := time.Date(year, time.September, 1, 0, 0, 0, 0, time.Local)
	dow := int(sep1.Weekday())
	if dow == 0 {
		dow = 7
	}
	return time.Date(year, time.September, 2-dow, 0, 0, 0, 0, time.Local)
}

func firstMondayAfter(year int, month, day int) time.Time {
	d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.Local)
	dow := int(d.Weekday())
	if dow == 0 {
		dow = 7
	}
	if dow != 1 {
		d = d.AddDate(0, 0, 8-dow)
	}
	return d
}

// CurrentWeek 推算当前教学周（秋季：9/1 所在周；春季近似：2/15 后首个周一）。
// 两边都取本地零点再相减：只对一边 Truncate 会因时区偏移在整周边界（周一）少算一周。
func CurrentWeek(now time.Time) int {
	var week1 time.Time
	y, m := now.Year(), now.Month()
	switch {
	case m >= time.August:
		week1 = week1OfFall(y)
	case m >= time.February:
		week1 = firstMondayAfter(y, 2, 15)
	default:
		week1 = week1OfFall(y - 1)
	}
	w0 := time.Date(week1.Year(), week1.Month(), week1.Day(), 0, 0, 0, 0, time.Local)
	d0 := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	days := int(d0.Sub(w0).Hours() / 24)
	w := days/7 + 1
	if w < 1 {
		w = 1
	}
	return w
}

func entryActiveInWeek(e model.TimetableEntry, week int) bool {
	if e.Weeks == "" {
		return true
	}
	for _, part := range strings.Split(e.Weeks, ",") {
		bounds := strings.SplitN(strings.TrimSpace(part), "~", 2)
		a, err := strconv.Atoi(strings.TrimSpace(bounds[0]))
		if err != nil {
			continue
		}
		b := a
		if len(bounds) == 2 {
			if v, err := strconv.Atoi(strings.TrimSpace(bounds[1])); err == nil {
				b = v
			}
		}
		if week >= a && week <= b {
			return true
		}
	}
	return false
}

func todayEndAt(date string, endHM string) time.Time {
	day, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return time.Time{}
	}
	h, _ := strconv.Atoi(endHM[:2])
	m, _ := strconv.Atoi(endHM[3:5])
	return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, time.Local)
}

// findEntry 在用户课表中定位"当前时段"的课：
// 正在进行（start ≤ now < end）或刚结束但在收集窗口内（end ≤ now < end + collectWindow）。
// 多个命中时取开始时间最晚的一门。
func (s *Service) findEntry(userID int64, now time.Time) (*model.TimetableEntry, bool) {
	var entries []model.TimetableEntry
	semester := guessSemester(now)
	if err := s.DB.Where("user_id = ? AND semester = ?", userID, semester).
		Find(&entries).Error; err != nil {
		return nil, false
	}
	wd := int(now.Weekday())
	if wd == 0 {
		wd = 7
	}
	hm := now.Format("15:04")
	week := CurrentWeek(now)
	var best *model.TimetableEntry
	for i := range entries {
		e := &entries[i]
		if e.Weekday != wd || !entryActiveInWeek(*e, week) {
			continue
		}
		if e.StartHM <= hm && hm < e.EndHM {
			if best == nil || e.StartHM > best.StartHM {
				best = e
			}
			continue
		}
		// 刚下课的课：收集窗口内仍可见（用于学生补交/教师查看）
		if e.EndHM <= hm {
			endAt := todayEndAt(now.Format("2006-01-02"), e.EndHM)
			if now.Before(endAt.Add(collectWindow)) {
				if best == nil {
					best = e
				}
			}
		}
	}
	return best, best != nil
}

// guessSemester 与 timetable 包的推算保持一致。
func guessSemester(now time.Time) string {
	y := now.Year()
	m := now.Month()
	if m >= time.February && m <= time.July {
		return fmt.Sprintf("%d-%d-2", y-1, y)
	}
	if m >= time.August {
		return fmt.Sprintf("%d-%d-1", y, y+1)
	}
	return fmt.Sprintf("%d-%d-1", y-1, y)
}

// ---------- 课堂实例物化与状态机 ----------

// materialize 按课表条目物化当天课堂实例并推进惰性状态。
func (s *Service) materialize(e *model.TimetableEntry, now time.Time) (*model.LiveLesson, error) {
	date := now.Format("2006-01-02")
	var ll model.LiveLesson
	err := s.DB.Where("date = ? AND weekday = ? AND start_hm = ? AND course_name = ?",
		date, e.Weekday, e.StartHM, e.CourseName).First(&ll).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		teacherID := s.teacherIDByName(e.TeacherName)
		ll = model.LiveLesson{
			CourseName:    e.CourseName,
			TeacherUserID: teacherID,
			TeacherName:   e.TeacherName,
			Place:         e.Place,
			Date:          date,
			Weekday:       e.Weekday,
			StartHM:       e.StartHM,
			EndHM:         e.EndHM,
			Status:        "ongoing",
		}
		if err := s.DB.Create(&ll).Error; err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	s.advance(&ll, now)
	return &ll, nil
}

// advance 惰性推进状态：到下课时间转收集，收集超时转关闭。
func (s *Service) advance(ll *model.LiveLesson, now time.Time) {
	if ll.Status != "ongoing" {
		return
	}
	endAt := todayEndAt(ll.Date, ll.EndHM)
	if !now.Before(endAt) {
		ll.Status = "collecting"
		s.DB.Model(ll).Updates(map[string]any{"status": "collecting"})
	}
	if ll.Status == "collecting" && now.After(endAt.Add(collectWindow)) {
		ll.Status = "closed"
		s.DB.Model(ll).Updates(map[string]any{"status": "closed"})
		s.fireClosed(ll.ID)
	}
}

// fireClosed 触发课堂关闭回调（预警检测等）。
func (s *Service) fireClosed(lessonID int64) {
	if s.OnLessonClose != nil {
		go s.OnLessonClose(lessonID)
	}
}

// RosterIDs 该课覆盖的学生 user_id 集合（同学期同时段同名课程的课表匹配）。
func (s *Service) RosterIDs(ll *model.LiveLesson) []int64 {
	var ids []int64
	s.DB.Model(&model.TimetableEntry{}).
		Joins("JOIN sys_user u ON u.id = timetable_entry.user_id AND u.role = 'student' AND u.status = 1").
		Where("timetable_entry.semester = ? AND timetable_entry.weekday = ? AND timetable_entry.start_hm = ? AND timetable_entry.course_name = ?",
			guessSemester(vclock.Now()), ll.Weekday, ll.StartHM, ll.CourseName).
		Distinct("timetable_entry.user_id").Pluck("timetable_entry.user_id", &ids)
	return ids
}

// LessonOfStudent 学生当前课堂实例（供签到 / 测验等模块定位当堂课）。
func (s *Service) LessonOfStudent(studentID int64) (*model.LiveLesson, error) {
	now := vclock.Now()
	entry, ok := s.findEntry(studentID, now)
	if !ok {
		return nil, ErrNoLesson
	}
	return s.materialize(entry, now)
}

func (s *Service) teacherIDByName(name string) int64 {
	if name == "" {
		return 0
	}
	name = strings.TrimSpace(strings.Split(name, "，")[0])
	var u model.User
	if err := s.DB.Where("name = ? AND role = ? AND status = 1", name, "teacher").First(&u).Error; err != nil {
		return 0
	}
	return u.ID
}

// ---------- 对外查询 ----------

// LessonDTO 学生端视角的当堂课。
type LessonDTO struct {
	ID          int64    `json:"id"`
	CourseName  string   `json:"course_name"`
	TeacherName string   `json:"teacher_name"`
	Place       string   `json:"place"`
	Date        string   `json:"date"`
	StartHM     string   `json:"start_hm"`
	EndHM       string   `json:"end_hm"`
	Status      string   `json:"status"` // ongoing / collecting / closed
	EndedEarly  bool     `json:"ended_early"`
	CanSubmit   bool     `json:"can_submit"`
	MyScore     *int     `json:"my_score"`
	MyReasons   []string `json:"my_reasons"`
	SecondsLeft int      `json:"seconds_left"` // 距下课秒数（ongoing 时）
}

// CurrentForStudent 学生端当前课堂。
func (s *Service) CurrentForStudent(studentID int64) (*LessonDTO, error) {
	now := vclock.Now()
	entry, ok := s.findEntry(studentID, now)
	if !ok {
		return nil, ErrNoLesson
	}
	ll, err := s.materialize(entry, now)
	if err != nil {
		return nil, err
	}
	dto := &LessonDTO{
		ID: ll.ID, CourseName: ll.CourseName, TeacherName: ll.TeacherName,
		Place: ll.Place, Date: ll.Date, StartHM: ll.StartHM, EndHM: ll.EndHM,
		Status: ll.Status, EndedEarly: ll.EndedAt != nil,
	}
	nowHM := now.Format("15:04")
	if ll.Status == "ongoing" && nowHM < ll.EndHM {
		dto.SecondsLeft = int(todayEndAt(ll.Date, ll.EndHM).Sub(now).Seconds())
	}
	dto.CanSubmit = ll.Status == "collecting"
	var fb model.LessonFeedback
	if err := s.DB.Where("lesson_id = ? AND student_user_id = ?", ll.ID, studentID).First(&fb).Error; err == nil {
		dto.MyScore = &fb.Score
		dto.MyReasons = parseReasons(fb.Reasons)
	}
	if dto.MyReasons == nil {
		dto.MyReasons = []string{}
	}
	return dto, nil
}

// Submit 学生提交反馈（仅 collecting 状态可提交，可改选）。
// 1–3 分必须带至少一项白名单内的原因；4–6 分不保留原因。
func (s *Service) Submit(studentID int64, score int, reasons []string) error {
	if score < 1 || score > 6 {
		return ErrBadScore
	}
	encoded, err := encodeReasons(score, reasons)
	if err != nil {
		return err
	}
	now := vclock.Now()
	entry, ok := s.findEntry(studentID, now)
	if !ok {
		return ErrNoLesson
	}
	ll, err := s.materialize(entry, now)
	if err != nil {
		return err
	}
	if ll.Status != "collecting" {
		return ErrLocked
	}
	rec := model.LessonFeedback{
		LessonID: ll.ID, StudentUserID: studentID, Score: score, Reasons: encoded,
	}
	return s.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "lesson_id"}, {Name: "student_user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"score", "reasons", "updated_at"}),
	}).Create(&rec).Error
}

func encodeReasons(score int, reasons []string) (string, error) {
	if score > lowScoreMax {
		return "", nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(reasons))
	for _, r := range reasons {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if _, ok := reasonCodes[r]; !ok {
			return "", ErrBadReason
		}
		if _, dup := seen[r]; dup {
			continue
		}
		seen[r] = struct{}{}
		out = append(out, r)
	}
	if len(out) == 0 {
		return "", ErrNeedReason
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func parseReasons(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}

// TeacherLessonDTO 教师端视角的当堂课（含实时统计）。
type TeacherLessonDTO struct {
	LessonDTO
	SubmitCount   int            `json:"submit_count"`
	ExpectedCount int            `json:"expected_count"`
	ScoreDist     map[string]int `json:"score_dist"`
	ReasonDist    map[string]int `json:"reason_dist"`
	Avg           *float64       `json:"avg"`
	Variance      *float64       `json:"variance"`
	CourseMatched bool           `json:"course_matched"`
	ReasonSummary string         `json:"reason_summary"`
}

// CurrentForTeacher 教师端当前课堂。
func (s *Service) CurrentForTeacher(teacherID int64) (*TeacherLessonDTO, error) {
	now := vclock.Now()
	entry, ok := s.findEntry(teacherID, now)
	if !ok {
		return nil, ErrNoLesson
	}
	ll, err := s.materialize(entry, now)
	if err != nil {
		return nil, err
	}
	if ll.TeacherUserID == 0 {
		s.DB.Model(ll).Update("teacher_user_id", teacherID)
		ll.TeacherUserID = teacherID
	}
	dto := &TeacherLessonDTO{}
	dto.LessonDTO = LessonDTO{
		ID: ll.ID, CourseName: ll.CourseName, TeacherName: ll.TeacherName,
		Place: ll.Place, Date: ll.Date, StartHM: ll.StartHM, EndHM: ll.EndHM,
		Status: ll.Status, EndedEarly: ll.EndedAt != nil,
	}
	nowHM := now.Format("15:04")
	if ll.Status == "ongoing" && nowHM < ll.EndHM {
		dto.SecondsLeft = int(todayEndAt(ll.Date, ll.EndHM).Sub(now).Seconds())
	}
	dto.CanSubmit = false
	dto.ExpectedCount = s.expectedCount(ll)
	dto.CourseMatched = s.courseMatched(teacherID, ll.CourseName)
	fillLessonStats(dto, fbsOf(s, ll.ID))
	return dto, nil
}

func fbsOf(s *Service, lessonID int64) []model.LessonFeedback {
	var fbs []model.LessonFeedback
	s.DB.Where("lesson_id = ?", lessonID).Find(&fbs)
	return fbs
}

func fillLessonStats(dto *TeacherLessonDTO, fbs []model.LessonFeedback) {
	dto.ScoreDist = map[string]int{"1": 0, "2": 0, "3": 0, "4": 0, "5": 0, "6": 0}
	dto.ReasonDist = map[string]int{}
	scores := make([]int, 0, len(fbs))
	for _, fb := range fbs {
		dto.ScoreDist[strconv.Itoa(fb.Score)]++
		scores = append(scores, fb.Score)
		for _, code := range parseReasons(fb.Reasons) {
			if _, ok := reasonCodes[code]; ok {
				dto.ReasonDist[code]++
			}
		}
	}
	m := stat.Compute(scores)
	dto.SubmitCount = m.SubmitCount
	dto.Avg = m.Avg
	dto.Variance = m.Variance
	dto.ReasonSummary = summarizeReasons(dto.ReasonDist)
}

func (s *Service) courseMatched(teacherID int64, name string) bool {
	var n int64
	if s.DB.Model(&model.Course{}).Where("name = ?", name).Count(&n).Error == nil && n > 0 {
		return true
	}
	n = 0
	s.DB.Model(&model.CourseMatch{}).Where("teacher_user_id = ? AND course_name = ?", teacherID, name).Count(&n)
	return n > 0
}

// expectedCount 该课覆盖的学生数（课表中含该时段课程的学生）。
func (s *Service) expectedCount(ll *model.LiveLesson) int {
	var n int64
	s.DB.Model(&model.TimetableEntry{}).
		Where("semester = ? AND weekday = ? AND start_hm = ? AND course_name = ?",
			guessSemester(vclock.Now()), ll.Weekday, ll.StartHM, ll.CourseName).
		Distinct("user_id").Count(&n)
	return int(n)
}

// EndEarly 教师提前下课：进入收集状态并广播提醒。
func (s *Service) EndEarly(teacherID, lessonID int64) error {
	var ll model.LiveLesson
	if err := s.DB.First(&ll, lessonID).Error; err != nil {
		return ErrNotFound
	}
	if ll.TeacherUserID != teacherID {
		return ErrForbidden
	}
	if ll.Status != "ongoing" {
		return ErrNotOngoing
	}
	now := vclock.Now()
	ll.Status = "collecting"
	ll.EndedAt = &now
	if err := s.DB.Save(&ll).Error; err != nil {
		return err
	}
	s.broadcastLessonEnd(&ll)
	return nil
}

// Close 教师结束收集。
func (s *Service) Close(teacherID, lessonID int64) error {
	var ll model.LiveLesson
	if err := s.DB.First(&ll, lessonID).Error; err != nil {
		return ErrNotFound
	}
	if ll.TeacherUserID != teacherID {
		return ErrForbidden
	}
	if ll.Status == "closed" {
		return nil
	}
	ll.Status = "closed"
	if err := s.DB.Save(&ll).Error; err != nil {
		return err
	}
	s.fireClosed(ll.ID)
	return nil
}

// broadcastLessonEnd 给选了这门课的全体学生推送下课提醒。
func (s *Service) broadcastLessonEnd(ll *model.LiveLesson) {
	var ids []int64
	s.DB.Model(&model.TimetableEntry{}).
		Joins("JOIN sys_user u ON u.id = timetable_entry.user_id AND u.role = 'student' AND u.status = 1").
		Where("timetable_entry.semester = ? AND timetable_entry.weekday = ? AND timetable_entry.start_hm = ? AND timetable_entry.course_name = ?",
			guessSemester(vclock.Now()), ll.Weekday, ll.StartHM, ll.CourseName).
		Distinct("timetable_entry.user_id").Pluck("timetable_entry.user_id", &ids)
	if len(ids) == 0 || s.Hub == nil {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"type":        "lesson_end",
		"lesson_id":   ll.ID,
		"course_name": ll.CourseName,
		"teacher":     ll.TeacherName,
		"end_hm":      ll.EndHM,
	})
	s.Hub.SendMany(ids, payload)
}

type DayGroup struct {
	Weekday int                    `json:"weekday"`
	Items   []model.TimetableEntry `json:"items"`
}

// TeacherTimetable 教师端「我的课堂」：本学期课表中当前教学周生效的课程（按星期分组）。
// 严格按周次过滤：weeks 为空的条目视为全学期，其余只保留覆盖当前周的。
func (s *Service) TeacherTimetable(teacherID int64) (week int, total int, groups []DayGroup, err error) {
	now := vclock.Now()
	week = CurrentWeek(now)
	var rows []model.TimetableEntry
	if err = s.DB.Where("user_id = ? AND semester = ?", teacherID, guessSemester(now)).
		Order("weekday, start_hm").Find(&rows).Error; err != nil {
		return
	}
	total = len(rows)
	groups = make([]DayGroup, 0, 7)
	idx := map[int]int{}
	for _, r := range rows {
		if !entryActiveInWeek(r, week) {
			continue
		}
		if _, ok := idx[r.Weekday]; !ok {
			idx[r.Weekday] = len(groups)
			groups = append(groups, DayGroup{Weekday: r.Weekday})
		}
		groups[idx[r.Weekday]].Items = append(groups[idx[r.Weekday]].Items, r)
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Weekday < groups[j].Weekday })
	return
}
