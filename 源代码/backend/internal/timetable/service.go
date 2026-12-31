// Package timetable 提供学生课表的导入与查询。
// 导入链路：统一身份认证模拟登录 → 教务课表接口 → 折叠为周课表入库。
// 学号密码仅在内存中完成认证，不做任何持久化。
package timetable

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"classmonitor/internal/model"
	"classmonitor/internal/pkg/vclock"
	"classmonitor/internal/ustc"

	"gorm.io/gorm"
)

var (
	ErrBadInput  = errors.New("bad input")
	ErrUSTCLogin = errors.New("ustc login failed")
	ErrUSTCFetch = errors.New("ustc schedule fetch failed")
)

// IdentityPostgraduate 研究生（yjs1 正方系统）；
// IdentityUndergraduate 本科生（jw 金智 EAMS）。
const (
	IdentityPostgraduate  = "postgraduate"
	IdentityUndergraduate = "undergraduate"
)

type Service struct {
	DB *gorm.DB
}

// ImportResult 导入结果摘要。
type ImportResult struct {
	Identity  string `json:"identity"`
	Semester  string `json:"semester"`
	Courses   int    `json:"courses"`
	Entries   int    `json:"entries"`
	StudentID int64  `json:"student_id,omitempty"`
}

type ImportInput struct {
	Username string
	Password string
}

// ImportFromUSTC 用统一身份认证账密拉取课表并覆盖当前用户旧数据。
func (s *Service) ImportFromUSTC(ctx context.Context, userID int64, identity string, in ImportInput) (*ImportResult, error) {
	schedule, resolved, err := s.FetchSchedule(ctx, identity, in)
	if err != nil {
		return nil, err
	}
	return s.StoreSchedule(userID, resolved, schedule)
}

// FetchSchedule 走统一身份认证拉取课表（不写库），
// 供学号登录等链路在认证成功后复用同一次会话。
func (s *Service) FetchSchedule(ctx context.Context, identity string, in ImportInput) (*ustc.ScheduleResult, string, error) {
	if in.Username == "" || in.Password == "" {
		return nil, "", ErrBadInput
	}
	if identity != IdentityPostgraduate && identity != IdentityUndergraduate {
		// 研究生课表同样挂在综合教务系统（jw）中，默认走 jw 链路
		identity = IdentityUndergraduate
	}

	client, err := ustc.NewClient()
	if err != nil {
		return nil, "", err
	}
	var schedule *ustc.ScheduleResult
	if identity == IdentityPostgraduate {
		if err := client.Login(ctx, ustc.YJSTimetableEntry, in.Username, in.Password); err != nil {
			return nil, "", fmt.Errorf("%w: %v", ErrUSTCLogin, err)
		}
		schedule, err = client.FetchScheduleYJS(ctx)
	} else {
		if err := client.Login(ctx, ustc.JWEntry, in.Username, in.Password); err != nil {
			return nil, "", fmt.Errorf("%w: %v", ErrUSTCLogin, err)
		}
		schedule, err = client.FetchScheduleJW(ctx)
	}
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrUSTCFetch, err)
	}
	return schedule, identity, nil
}

// StoreSchedule 把抓取到的课表折叠入库（覆盖该用户该学期旧数据）。
func (s *Service) StoreSchedule(userID int64, identity string, schedule *ustc.ScheduleResult) (*ImportResult, error) {
	entries := foldToEntries(schedule)
	semester := schedule.Semester
	if semester == "" {
		semester = GuessSemester(vclock.Now())
	}

	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND semester = ?", userID, semester).
			Delete(&model.TimetableEntry{}).Error; err != nil {
			return err
		}
		for i := range entries {
			entries[i].UserID = userID
			entries[i].Semester = semester
			entries[i].Source = identity
		}
		return tx.Create(&entries).Error
	})
	if err != nil {
		return nil, err
	}

	courseSet := map[string]struct{}{}
	for _, e := range entries {
		courseSet[e.CourseName] = struct{}{}
	}
	return &ImportResult{
		Identity:  identity,
		Semester:  semester,
		Courses:   len(courseSet),
		Entries:   len(entries),
		StudentID: schedule.StudentID,
	}, nil
}

// ---------- 学期周次锚点 ----------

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

// SemesterWeek1 学期「第 1 周」的周一：
// 秋季（2026-2027-1）= 2026 年 9 月 1 日所在周；春季（-2）= 次年 2 月 15 日后首个周一。
// 解析失败时按当前日期推断学期（与 GuessSemester 同一套规则）。
func SemesterWeek1(semester string) time.Time {
	parts := strings.Split(semester, "-")
	if len(parts) == 3 {
		if y, err := strconv.Atoi(parts[0]); err == nil {
			if term, err2 := strconv.Atoi(parts[2]); err2 == nil {
				if term == 2 {
					return firstMondayAfter(y+1, 2, 15)
				}
				return week1OfFall(y)
			}
		}
	}
	now := vclock.Now()
	y, m := now.Year(), int(now.Month())
	if m >= int(time.February) && m <= int(time.July) {
		return firstMondayAfter(y, 2, 15)
	}
	if m >= int(time.August) {
		return week1OfFall(y)
	}
	return week1OfFall(y - 1)
}

// weekOfDate 日期 → 教学周号（学期开始前记第 1 周，超出 60 周视为异常丢弃）。
// 两边都取本地零点再相减：只对一边 Truncate 会因时区偏移在整周边界（周一）少算一周。
func weekOfDate(date string, week1 time.Time) int {
	day, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return 0
	}
	d0 := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local)
	w0 := time.Date(week1.Year(), week1.Month(), week1.Day(), 0, 0, 0, 0, time.Local)
	days := int(d0.Sub(w0).Hours() / 24)
	w := days/7 + 1
	if w < 1 {
		w = 1
	}
	if w > 60 {
		return 0
	}
	return w
}

// List 返回用户指定学期（默认当前学期）的课表条目。
func (s *Service) List(userID int64, semester string) ([]model.TimetableEntry, error) {
	if semester == "" {
		semester = GuessSemester(vclock.Now())
	}
	var rows []model.TimetableEntry
	err := s.DB.Where("user_id = ? AND semester = ?", userID, semester).
		Order("weekday, start_hm").Find(&rows).Error
	return rows, err
}

// Clear 清空用户某学期的课表。
func (s *Service) Clear(userID int64, semester string) error {
	if semester == "" {
		semester = GuessSemester(vclock.Now())
	}
	return s.DB.Where("user_id = ? AND semester = ?", userID, semester).
		Delete(&model.TimetableEntry{}).Error
}

// foldToEntries 把课表归一为"周课表"条目：
//   - 本科链路（逐堂具体日期）：按 (课程, 星期, 时段) 折叠，FirstDate 记最早日期，
//     并把每个日期换算成教学周号累进 Weeks——空 Weeks 会被当成"全学期"渲染，
//     必须由日期推导，否则不在本周的课也会显示；
//   - 研究生链路（周次模式）：本身即周模式，仅合并完全重复的条目。
func foldToEntries(schedule *ustc.ScheduleResult) []model.TimetableEntry {
	week1 := SemesterWeek1(schedule.Semester)
	if schedule.Semester == "" {
		week1 = SemesterWeek1(GuessSemester(vclock.Now()))
	}
	type key struct {
		name    string
		weekday int
		start   string
		end     string
		place   string
	}
	folded := map[key]*model.TimetableEntry{}
	weekSets := map[key]map[int]struct{}{}
	for _, it := range schedule.Items {
		wd := it.Weekday
		if wd < 1 || wd > 7 {
			if day, err := time.Parse("2006-01-02", it.Date); err == nil {
				wd = int(day.Weekday())
				if wd == 0 {
					wd = 7
				}
			}
		}
		if wd < 1 || wd > 7 {
			continue
		}
		k := key{it.CourseName, wd, it.StartHM, it.EndHM, it.Place}
		if _, ok := weekSets[k]; !ok {
			weekSets[k] = map[int]struct{}{}
		}
		// 周次来源优先级：datum 逐堂接口的官方 weekIndex >
		// 文本链路的显式 Weeks > 具体日期推算教学周。
		// weekText 文本表达不了「周次组↔时段」的覆盖关系（按教学安排分组），
		// 只有官方逐堂数据是权威的。
		if it.WeekIdx > 0 {
			weekSets[k][it.WeekIdx] = struct{}{}
		} else if set := ustc.ParseWeekSet(it.Weeks); len(set) > 0 {
			for w := range set {
				weekSets[k][w] = struct{}{}
			}
		} else if it.Date != "" {
			if w := weekOfDate(it.Date, week1); w > 0 {
				weekSets[k][w] = struct{}{}
			}
		}
		if e, ok := folded[k]; ok {
			if it.Date != "" && (e.FirstDate == "" || it.Date < e.FirstDate) {
				e.FirstDate = it.Date
			}
			if it.TeacherName != "" && !strings.Contains(e.TeacherName, it.TeacherName) {
				e.TeacherName = strings.TrimSpace(e.TeacherName + "，" + it.TeacherName)
			}
			continue
		}
		folded[k] = &model.TimetableEntry{
			CourseName:  it.CourseName,
			CourseCode:  it.CourseCode,
			TeacherName: it.TeacherName,
			Place:       it.Place,
			Weekday:     wd,
			StartHM:     it.StartHM,
			EndHM:       it.EndHM,
			PeriodStart: it.PeriodStart,
			PeriodEnd:   it.PeriodEnd,
			FirstDate:   it.Date,
		}
	}
	entries := make([]model.TimetableEntry, 0, len(folded))
	for k, e := range folded {
		e.Weeks = ustc.FormatWeekSet(weekSets[k])
		entries = append(entries, *e)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Weekday != entries[j].Weekday {
			return entries[i].Weekday < entries[j].Weekday
		}
		return entries[i].StartHM < entries[j].StartHM
	})
	return entries
}

// GuessSemester 按 USTC 学期惯例推算学期标识：2025-2026-1（秋季）/ 2025-2026-2（春季）。
func GuessSemester(now time.Time) string {
	y := now.Year()
	m := now.Month()
	if m >= time.February && m <= time.July {
		return fmt.Sprintf("%d-%d-2", y-1, y)
	}
	if m >= time.August {
		return fmt.Sprintf("%d-%d-1", y, y+1)
	}
	// 一月仍属上一年秋季学期
	return fmt.Sprintf("%d-%d-1", y-1, y)
}
