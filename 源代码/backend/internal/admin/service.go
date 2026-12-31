package admin

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"classmonitor/internal/model"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	ErrDuplicate = errors.New("duplicate login")
	ErrBadPeriod = errors.New("bad period")
	ErrForbidden = errors.New("forbidden")
	ErrNotFound  = errors.New("not found")
	ErrBadInput  = errors.New("bad input")
)

type Service struct {
	DB *gorm.DB
}

type UserIn struct {
	Role      string `json:"role"`
	LoginName string `json:"login_name"`
	Password  string `json:"password"`
	Name      string `json:"name"`
	Age       int    `json:"age"`
	Gender    string `json:"gender"`
	Phone     string `json:"phone"`
	Grade     string `json:"grade"`
	ClassID   int64  `json:"class_id"`
	Major     string `json:"major"`
	Status    *int   `json:"status"`
}

type UserOut struct {
	ID        int64     `json:"id"`
	Role      string    `json:"role"`
	LoginName string    `json:"login_name"`
	Name      string    `json:"name"`
	Age       int       `json:"age"`
	Gender    string    `json:"gender"`
	Phone     string    `json:"phone"`
	Status    int       `json:"status"`
	Grade     string    `json:"grade,omitempty"`
	ClassID   int64     `json:"class_id,omitempty"`
	Major     string    `json:"major,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Service) ListUsers(role, keyword string) ([]UserOut, error) {
	q := s.DB.Model(&model.User{})
	if role != "" {
		q = q.Where("role = ?", role)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("login_name LIKE ? OR name LIKE ?", like, like)
	}
	var rows []model.User
	if err := q.Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]UserOut, 0, len(rows))
	for _, u := range rows {
		item := UserOut{
			ID: u.ID, Role: u.Role, LoginName: u.LoginName, Name: u.Name,
			Age: u.Age, Gender: u.Gender, Phone: u.Phone, Status: u.Status,
			CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
		}
		if u.Role == "student" {
			var p model.StudentProfile
			if s.DB.First(&p, "user_id = ?", u.ID).Error == nil {
				item.Grade, item.ClassID, item.Major = p.Grade, p.ClassID, p.Major
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) CreateUser(in UserIn) (*model.User, error) {
	in.Role = strings.TrimSpace(in.Role)
	in.LoginName = strings.TrimSpace(in.LoginName)
	if in.Role == "" || in.LoginName == "" || in.Name == "" || in.Password == "" {
		return nil, ErrBadInput
	}
	if in.Role != "student" && in.Role != "teacher" && in.Role != "admin" {
		return nil, ErrBadInput
	}
	if s.existsLogin(in.LoginName, 0) {
		return nil, ErrDuplicate
	}
	if in.Role == "student" && s.existsStudentNo(in.LoginName, 0) {
		return nil, ErrDuplicate
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	status := 1
	if in.Status != nil {
		status = *in.Status
	}
	user := model.User{
		Role: in.Role, LoginName: in.LoginName, PasswordHash: string(hash),
		Name: in.Name, Age: in.Age, Gender: in.Gender, Phone: in.Phone, Status: status,
	}
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			if isDup(err) {
				return ErrDuplicate
			}
			return err
		}
		if in.Role == "student" {
			if in.ClassID == 0 {
				return ErrBadInput
			}
			return tx.Create(&model.StudentProfile{
				UserID: user.ID, StudentNo: in.LoginName, Grade: in.Grade, ClassID: in.ClassID, Major: in.Major,
			}).Error
		}
		if err := tx.Create(&model.StaffProfile{UserID: user.ID, StaffNo: in.LoginName}).Error; err != nil {
			return err
		}
		if in.Role == "teacher" {
			return assignExistingCourses(tx, user.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *Service) UpdateUser(id int64, in UserIn) error {
	var user model.User
	if err := s.DB.First(&user, id).Error; err != nil {
		return ErrNotFound
	}
	if in.LoginName != "" && in.LoginName != user.LoginName {
		if s.existsLogin(in.LoginName, id) {
			return ErrDuplicate
		}
		if user.Role == "student" && s.existsStudentNo(in.LoginName, id) {
			return ErrDuplicate
		}
		user.LoginName = in.LoginName
	}
	if in.Name != "" {
		user.Name = in.Name
	}
	if in.Age != 0 {
		user.Age = in.Age
	}
	if in.Gender != "" {
		user.Gender = in.Gender
	}
	if in.Phone != "" {
		user.Phone = in.Phone
	}
	if in.Status != nil {
		user.Status = *in.Status
	}
	if in.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		user.PasswordHash = string(hash)
	}
	if err := s.DB.Save(&user).Error; err != nil {
		if isDup(err) {
			return ErrDuplicate
		}
		return err
	}
	if user.Role == "student" {
		upd := map[string]any{}
		if in.LoginName != "" {
			upd["student_no"] = in.LoginName
		}
		if in.Grade != "" {
			upd["grade"] = in.Grade
		}
		if in.Major != "" {
			upd["major"] = in.Major
		}
		if in.ClassID != 0 {
			upd["class_id"] = in.ClassID
		}
		if len(upd) > 0 {
			if err := s.DB.Model(&model.StudentProfile{}).Where("user_id = ?", id).Updates(upd).Error; err != nil {
				if isDup(err) {
					return ErrDuplicate
				}
				return err
			}
		}
	}
	return nil
}

func (s *Service) DeleteUser(actorID, targetID int64) error {
	if actorID == targetID {
		return ErrForbidden
	}
	var user model.User
	if err := s.DB.First(&user, targetID).Error; err != nil {
		return ErrNotFound
	}
	if user.Role == "admin" {
		var n int64
		s.DB.Model(&model.User{}).Where("role = ? AND status = 1 AND id <> ?", "admin", targetID).Count(&n)
		if n == 0 {
			return ErrForbidden
		}
	}
	if user.Role == "student" {
		var n int64
		s.DB.Model(&model.Feedback{}).Where("student_user_id = ?", targetID).Count(&n)
		if n > 0 {
			user.Status = 0
			if err := s.DB.Save(&user).Error; err != nil {
				return err
			}
			return s.DB.Where("user_id = ?", targetID).Delete(&model.RefreshToken{}).Error
		}
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if user.Role == "student" {
			if err := tx.Where("user_id = ?", targetID).Delete(&model.StudentProfile{}).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Where("user_id = ?", targetID).Delete(&model.StaffProfile{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("user_id = ?", targetID).Delete(&model.OAuthBinding{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", targetID).Delete(&model.RefreshToken{}).Error; err != nil {
			return err
		}
		return tx.Delete(&user).Error
	})
}

func (s *Service) Period() (int, error) {
	var st model.Setting
	if err := s.DB.First(&st, "`key` = ?", "stat_period_minutes").Error; err != nil {
		return 5, nil
	}
	n, _ := strconv.Atoi(st.Value)
	if n == 0 {
		return 5, nil
	}
	return n, nil
}

func (s *Service) SetPeriod(minutes int) error {
	if minutes < 5 || minutes > 10 {
		return ErrBadPeriod
	}
	st := model.Setting{Key: "stat_period_minutes", Value: strconv.Itoa(minutes)}
	return s.DB.Save(&st).Error
}

func (s *Service) ListClasses() ([]model.Class, error) {
	var rows []model.Class
	err := s.DB.Order("id ASC").Find(&rows).Error
	return rows, err
}

func (s *Service) SaveClass(id int64, in model.Class) (*model.Class, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, ErrBadInput
	}
	if id == 0 {
		if err := s.DB.Create(&in).Error; err != nil {
			return nil, err
		}
		return &in, nil
	}
	var row model.Class
	if err := s.DB.First(&row, id).Error; err != nil {
		return nil, ErrNotFound
	}
	row.Grade, row.Name, row.Major = in.Grade, in.Name, in.Major
	if err := s.DB.Save(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Service) DeleteClass(id int64) error {
	return s.DB.Delete(&model.Class{}, id).Error
}

func (s *Service) ListCourses() ([]model.Course, error) {
	var rows []model.Course
	err := s.DB.Order("id ASC").Find(&rows).Error
	return rows, err
}

func (s *Service) SaveCourse(id int64, in model.Course) (*model.Course, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, ErrBadInput
	}
	if id == 0 {
		if err := s.DB.Create(&in).Error; err != nil {
			return nil, err
		}
		if err := assignCourseToTeachers(s.DB, in.ID); err != nil {
			return nil, err
		}
		return &in, nil
	}
	var row model.Course
	if err := s.DB.First(&row, id).Error; err != nil {
		return nil, ErrNotFound
	}
	row.Name, row.Description = in.Name, in.Description
	if err := s.DB.Save(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Service) DeleteCourse(id int64) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("course_id = ?", id).Delete(&model.TeacherCourse{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Course{}, id).Error
	})
}

func (s *Service) existsLogin(name string, exceptID int64) bool {
	var n int64
	q := s.DB.Model(&model.User{}).Where("login_name = ?", name)
	if exceptID > 0 {
		q = q.Where("id <> ?", exceptID)
	}
	q.Count(&n)
	return n > 0
}

func (s *Service) existsStudentNo(no string, exceptUserID int64) bool {
	var n int64
	q := s.DB.Model(&model.StudentProfile{}).Where("student_no = ?", no)
	if exceptUserID > 0 {
		q = q.Where("user_id <> ?", exceptUserID)
	}
	q.Count(&n)
	return n > 0
}

func assignCourseToTeachers(tx *gorm.DB, courseID int64) error {
	var teachers []model.User
	if err := tx.Where("role = ? AND status = 1 AND deleted_at IS NULL", "teacher").Find(&teachers).Error; err != nil {
		return err
	}
	for _, t := range teachers {
		row := model.TeacherCourse{TeacherUserID: t.ID, CourseID: courseID}
		if err := tx.Where("teacher_user_id = ? AND course_id = ?", t.ID, courseID).FirstOrCreate(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func assignExistingCourses(tx *gorm.DB, teacherID int64) error {
	var courses []model.Course
	if err := tx.Find(&courses).Error; err != nil {
		return err
	}
	for _, c := range courses {
		row := model.TeacherCourse{TeacherUserID: teacherID, CourseID: c.ID}
		if err := tx.Where("teacher_user_id = ? AND course_id = ?", teacherID, c.ID).FirstOrCreate(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func isDup(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}
