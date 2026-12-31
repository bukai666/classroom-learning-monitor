// Package coursemgmt 教师端课程与班级管理：
//
//   - 我的课程：教师自助建课/改课（自动挂 teacher_course）；
//   - 课程名关联（course_match）：把课表里的课程名映射到正式课程，
//     签到/测验/预警按课程聚合的前提；
//   - 课程名册（enrollment）：一键「从课表导入」选课学生，可手工增删；
//   - 班级名册：按班级查看学生（只读）。
package coursemgmt

import (
	"errors"
	"strings"
	"time"

	"classmonitor/internal/model"
	"classmonitor/internal/timetable"

	"gorm.io/gorm"
)

var (
	ErrForbidden = errors.New("forbidden")
	ErrNotFound  = errors.New("not found")
	ErrBadInput  = errors.New("bad input")
)

type Service struct {
	DB *gorm.DB
}

// ---------- 我的课程 ----------

type CourseDTO struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
	EnrollCount  int64     `json:"enroll_count"`
	MatchCount   int64     `json:"match_count"`
	AlertRules   int64     `json:"alert_rules"`
}

func (s *Service) ListMyCourses(teacherID int64) ([]CourseDTO, error) {
	var rows []model.Course
	if err := s.DB.Joins("JOIN teacher_course tc ON tc.course_id = course.id").
		Where("tc.teacher_user_id = ?", teacherID).
		Order("course.id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]CourseDTO, 0, len(rows))
	for _, c := range rows {
		dto := CourseDTO{ID: c.ID, Name: c.Name, Description: c.Description, CreatedAt: c.CreatedAt}
		s.DB.Model(&model.Enrollment{}).Where("course_id = ?", c.ID).Count(&dto.EnrollCount)
		s.DB.Model(&model.CourseMatch{}).Where("course_id = ?", c.ID).Count(&dto.MatchCount)
		s.DB.Model(&model.AlertRule{}).Where("course_id = ?", c.ID).Count(&dto.AlertRules)
		out = append(out, dto)
	}
	return out, nil
}

func (s *Service) CreateCourse(teacherID int64, name, description string) (*CourseDTO, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 128 {
		return nil, ErrBadInput
	}
	var course model.Course
	err := s.DB.Where("name = ?", name).First(&course).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		course = model.Course{Name: name, Description: strings.TrimSpace(description)}
		if err := s.DB.Create(&course).Error; err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	var tc model.TeacherCourse
	if err := s.DB.Where("teacher_user_id = ? AND course_id = ?", teacherID, course.ID).
		First(&tc).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		if err := s.DB.Create(&model.TeacherCourse{TeacherUserID: teacherID, CourseID: course.ID}).Error; err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	dto := CourseDTO{ID: course.ID, Name: course.Name, Description: course.Description, CreatedAt: course.CreatedAt}
	return &dto, nil
}

func (s *Service) UpdateCourse(teacherID, courseID int64, name, description string) error {
	var tc model.TeacherCourse
	if err := s.DB.Where("teacher_user_id = ? AND course_id = ?", teacherID, courseID).
		First(&tc).Error; err != nil {
		return ErrForbidden
	}
	var course model.Course
	if err := s.DB.First(&course, courseID).Error; err != nil {
		return ErrNotFound
	}
	if name = strings.TrimSpace(name); name != "" {
		course.Name = name
	}
	course.Description = strings.TrimSpace(description)
	return s.DB.Save(&course).Error
}

// ---------- 课程名关联 ----------

type MatchDTO struct {
	ID         int64  `json:"id"`
	CourseName string `json:"course_name"`
	CourseID   int64  `json:"course_id"`
	CourseName2 string `json:"course_real_name"` // 正式课程名
}

// ListMatches 教师的课程名关联 + 课表里尚未关联的课程名（candidates）。
func (s *Service) ListMatches(teacherID int64) ([]MatchDTO, []string, error) {
	var rows []model.CourseMatch
	if err := s.DB.Where("teacher_user_id = ?", teacherID).
		Order("course_name ASC").Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	out := make([]MatchDTO, 0, len(rows))
	mapped := map[string]bool{}
	for _, r := range rows {
		dto := MatchDTO{ID: r.ID, CourseName: r.CourseName, CourseID: r.CourseID}
		var c model.Course
		if s.DB.First(&c, r.CourseID).Error == nil {
			dto.CourseName2 = c.Name
		}
		mapped[r.CourseName] = true
		out = append(out, dto)
	}
	// 教师课表中的课程名（去重、未关联的作为候选）
	var entries []model.TimetableEntry
	s.DB.Select("DISTINCT course_name").Where("user_id = ? AND semester = ?",
		teacherID, timetable.GuessSemester(time.Now())).Find(&entries)
	cands := make([]string, 0, len(entries))
	for _, e := range entries {
		if !mapped[e.CourseName] {
			cands = append(cands, e.CourseName)
		}
	}
	return out, cands, nil
}

func (s *Service) SetMatch(teacherID int64, courseName string, courseID int64) error {
	courseName = strings.TrimSpace(courseName)
	if courseName == "" || courseID <= 0 {
		return ErrBadInput
	}
	var tc model.TeacherCourse
	if err := s.DB.Where("teacher_user_id = ? AND course_id = ?", teacherID, courseID).
		First(&tc).Error; err != nil {
		return ErrForbidden
	}
	var row model.CourseMatch
	err := s.DB.Where("teacher_user_id = ? AND course_name = ?", teacherID, courseName).
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s.DB.Create(&model.CourseMatch{
			TeacherUserID: teacherID, CourseName: courseName, CourseID: courseID,
		}).Error
	}
	if err != nil {
		return err
	}
	row.CourseID = courseID
	return s.DB.Save(&row).Error
}

func (s *Service) DeleteMatch(teacherID, matchID int64) error {
	var row model.CourseMatch
	if err := s.DB.First(&row, matchID).Error; err != nil {
		return ErrNotFound
	}
	if row.TeacherUserID != teacherID {
		return ErrForbidden
	}
	return s.DB.Delete(&row).Error
}

// ---------- 课程名册 ----------

type RosterRow struct {
	UserID    int64  `json:"user_id"`
	Name      string `json:"name"`
	StudentNo string `json:"student_no"`
	Grade     string `json:"grade"`
	ClassName string `json:"class_name"`
	Source    string `json:"source"`
}

func (s *Service) Roster(teacherID, courseID int64) ([]RosterRow, error) {
	if err := s.ownsCourse(teacherID, courseID); err != nil {
		return nil, err
	}
	var rows []model.Enrollment
	if err := s.DB.Where("course_id = ?", courseID).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]RosterRow, 0, len(rows))
	for _, r := range rows {
		row := RosterRow{UserID: r.StudentUserID, Source: r.Source}
		var u model.User
		if s.DB.First(&u, r.StudentUserID).Error == nil {
			row.Name = u.Name
		}
		var p model.StudentProfile
		if s.DB.First(&p, "user_id = ?", r.StudentUserID).Error == nil {
			row.StudentNo = p.StudentNo
			row.Grade = p.Grade
			var cls model.Class
			if s.DB.First(&cls, p.ClassID).Error == nil {
				row.ClassName = cls.Name
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// ImportRosterFromTimetable 按课程名关联把选课学生一键导入名册。
func (s *Service) ImportRosterFromTimetable(teacherID, courseID int64) (int, error) {
	if err := s.ownsCourse(teacherID, courseID); err != nil {
		return 0, err
	}
	// 该课程的所有名字：正式名 + 教师配置的别名
	names := map[string]struct{}{}
	var course model.Course
	if err := s.DB.First(&course, courseID).Error; err != nil {
		return 0, ErrNotFound
	}
	names[course.Name] = struct{}{}
	var matches []model.CourseMatch
	s.DB.Where("teacher_user_id = ? AND course_id = ?", teacherID, courseID).Find(&matches)
	for _, m := range matches {
		names[m.CourseName] = struct{}{}
	}
	nameList := make([]string, 0, len(names))
	for n := range names {
		nameList = append(nameList, n)
	}
	// 现有名册
	var existing []model.Enrollment
	s.DB.Where("course_id = ?", courseID).Find(&existing)
	have := map[int64]struct{}{}
	for _, e := range existing {
		have[e.StudentUserID] = struct{}{}
	}
	// 课表匹配（同学期、在册学生）
	var ids []int64
	s.DB.Model(&model.TimetableEntry{}).
		Joins("JOIN sys_user u ON u.id = timetable_entry.user_id AND u.role = 'student' AND u.status = 1").
		Where("timetable_entry.semester = ? AND timetable_entry.course_name IN ?",
			timetable.GuessSemester(time.Now()), nameList).
		Distinct("timetable_entry.user_id").Pluck("timetable_entry.user_id", &ids)
	added := 0
	for _, id := range ids {
		if _, ok := have[id]; ok {
			continue
		}
		if err := s.DB.Create(&model.Enrollment{
			CourseID: courseID, StudentUserID: id, Source: "timetable",
		}).Error; err == nil {
			added++
		}
	}
	return added, nil
}

func (s *Service) RemoveFromRoster(teacherID, courseID, studentID int64) error {
	if err := s.ownsCourse(teacherID, courseID); err != nil {
		return err
	}
	return s.DB.Where("course_id = ? AND student_user_id = ?", courseID, studentID).
		Delete(&model.Enrollment{}).Error
}

// ---------- 班级名册（只读） ----------

func (s *Service) ClassRoster(classID int64) ([]RosterRow, error) {
	var profs []model.StudentProfile
	if err := s.DB.Where("class_id = ?", classID).Order("student_no ASC").Find(&profs).Error; err != nil {
		return nil, err
	}
	out := make([]RosterRow, 0, len(profs))
	for _, p := range profs {
		row := RosterRow{UserID: p.UserID, StudentNo: p.StudentNo, Grade: p.Grade, Source: "class"}
		var u model.User
		if s.DB.First(&u, p.UserID).Error == nil {
			row.Name = u.Name
		}
		var cls model.Class
		if s.DB.First(&cls, p.ClassID).Error == nil {
			row.ClassName = cls.Name
		}
		out = append(out, row)
	}
	return out, nil
}

// ---------- 私有 ----------

func (s *Service) ownsCourse(teacherID, courseID int64) error {
	var tc model.TeacherCourse
	if err := s.DB.Where("teacher_user_id = ? AND course_id = ?", teacherID, courseID).
		First(&tc).Error; err != nil {
		return ErrForbidden
	}
	return nil
}
