// 学号登录：学生直接用中国科学技术大学统一身份认证（与课表导入相同的账密）
// 登录本系统。CAS 认证成功即视为本人；本地无此学号则自动开通学生账号，
// 并顺带回填当学期课表。凭证只在内存中完成认证，不做任何持久化。
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"classmonitor/internal/model"
	"classmonitor/internal/timetable"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// USTCLoginResult 学号登录返回：令牌 + 课表同步情况。
type USTCLoginResult struct {
	Pair             *TokenPair
	Provisioned      bool // 本次自动开通了新账号
	TimetableSynced  bool
	TimetableCourses int
}

// LoginUSTC 用统一身份认证账密登录。
// 认证成功但课表抓取失败时仍可登录（TimetableSynced=false）。
func (s *Service) LoginUSTC(ctx context.Context, username, password, identity string) (*USTCLoginResult, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, ErrBadCredential
	}
	schedule, resolved, err := s.TT.FetchSchedule(ctx, identity, timetable.ImportInput{
		Username: username, Password: password,
	})
	if errors.Is(err, timetable.ErrBadInput) {
		return nil, ErrBadCredential
	}
	if errors.Is(err, timetable.ErrUSTCLogin) {
		return nil, fmt.Errorf("%w: %v", ErrUSTCAuth, err)
	}
	if err != nil && !errors.Is(err, timetable.ErrUSTCFetch) {
		return nil, fmt.Errorf("%w: %v", ErrUSTCAuth, err)
	}

	user, provisioned, err := s.findOrProvisionStudent(username, resolved)
	if err != nil {
		return nil, err
	}
	if user.Status != 1 {
		return nil, ErrUserDisabled
	}
	pair, err := s.issue(user)
	if err != nil {
		return nil, err
	}
	out := &USTCLoginResult{Pair: pair, Provisioned: provisioned}
	if schedule != nil {
		if res, err := s.TT.StoreSchedule(user.ID, resolved, schedule); err == nil {
			out.TimetableSynced = true
			out.TimetableCourses = res.Courses
		}
	}
	return out, nil
}

// findOrProvisionStudent 按学号找学生：先匹配登录名，再匹配 student_profile.student_no；
// 都没有则自动开通（默认班级「科大导入班」，随机本地密码——后续仍用科大账密登录，
// 也可在个人中心绑定邮箱/微信/QQ 后用绑定方式登录）。
func (s *Service) findOrProvisionStudent(studentNo string, identity string) (*model.User, bool, error) {
	var user model.User
	err := s.DB.Where("login_name = ? AND deleted_at IS NULL", studentNo).First(&user).Error
	if err == nil {
		if user.Role != "student" {
			return nil, false, ErrBadCredential
		}
		return &user, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}
	var prof model.StudentProfile
	if err := s.DB.Where("student_no = ?", studentNo).First(&prof).Error; err == nil {
		var u model.User
		if err := s.DB.First(&u, prof.UserID).Error; err == nil {
			if u.Role != "student" || u.Status != 1 {
				return nil, false, ErrUserDisabled
			}
			return &u, false, nil
		}
	}

	// 自动开通
	cls := model.Class{}
	if err := s.DB.Where("name = ?", "科大导入班").First(&cls).Error; err != nil {
		cls = model.Class{Grade: gradeOfNow(), Name: "科大导入班", Major: "未分配"}
		if err := s.DB.Create(&cls).Error; err != nil {
			return nil, false, err
		}
	}
	raw := make([]byte, 12)
	_, _ = rand.Read(raw)
	hash, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(raw)+identity), bcrypt.MinCost)
	if err != nil {
		return nil, false, err
	}
	user = model.User{
		Role: "student", LoginName: studentNo, PasswordHash: string(hash),
		Name: studentNo, Age: 18, Gender: "未知", Phone: "ustc-" + studentNo,
		Email: "", Status: 1,
	}
	if err := s.DB.Create(&user).Error; err != nil {
		return nil, false, err
	}
	if err := s.DB.Create(&model.StudentProfile{
		UserID: user.ID, StudentNo: studentNo, Grade: gradeOfNow(),
		ClassID: cls.ID, Major: "未分配",
	}).Error; err != nil {
		return nil, false, err
	}
	return &user, true, nil
}

func gradeOfNow() string {
	_, m, _ := time.Now().Date()
	if m >= time.September {
		return fmt.Sprintf("%d级", time.Now().Year())
	}
	return fmt.Sprintf("%d级", time.Now().Year()-1)
}
