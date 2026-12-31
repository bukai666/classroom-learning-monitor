package auth

import (
	"context"
	"errors"
	"time"

	"classmonitor/internal/config"
	"classmonitor/internal/model"
	"classmonitor/internal/timetable"
	"classmonitor/internal/ustc"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	ErrBadCredential = errors.New("bad credential")
	ErrSMSInvalid    = errors.New("sms invalid")
	ErrSMSTooSoon    = errors.New("sms too soon")
	ErrUserDisabled  = errors.New("user disabled")
	ErrOAuthTaken    = errors.New("oauth taken")
	ErrWeakPassword  = errors.New("weak password")
	ErrBadProvider   = errors.New("bad provider")
	ErrBadEmail      = errors.New("bad email")
	ErrEmailTaken    = errors.New("email taken")
	ErrEmailNotBound = errors.New("email not bound")
	ErrUSTCAuth      = errors.New("ustc auth failed")
)

type Profile struct {
	ID        int64           `json:"id"`
	Role      string          `json:"role"`
	LoginName string          `json:"login_name"`
	Name      string          `json:"name"`
	Age       int             `json:"age"`
	Gender    string          `json:"gender"`
	Phone     string          `json:"phone"`
	Email     string          `json:"email"`
	Grade     string          `json:"grade,omitempty"`
	ClassName string          `json:"class_name,omitempty"`
	Major     string          `json:"major,omitempty"`
	StaffNo   string          `json:"staff_no,omitempty"`
	Bindings  map[string]bool `json:"bindings"`
}

type Service struct {
	DB             *gorm.DB
	JWTSecret      string
	AccessHours    int
	RefreshDays    int
	FrontendOrigin string
	WeChat         config.OAuthApp
	QQ             config.OAuthApp
	SMTP           config.SMTP
	// TT 学号登录依赖的课表抓取/入库（统一身份认证复用；测试可注入桩）。
	TT USTCGateway
}

// USTCGateway 学号登录所需的课表网关，生产实现为 *timetable.Service。
type USTCGateway interface {
	FetchSchedule(ctx context.Context, identity string, in timetable.ImportInput) (*ustc.ScheduleResult, string, error)
	StoreSchedule(userID int64, identity string, schedule *ustc.ScheduleResult) (*timetable.ImportResult, error)
}

type TokenPair struct {
	AccessToken  string      `json:"access_token"`
	RefreshToken string      `json:"refresh_token"`
	Role         string      `json:"role"`
	User         *model.User `json:"user"`
}

func (s *Service) LoginPassword(loginName, password string) (*TokenPair, error) {
	var user model.User
	err := s.DB.Where("login_name = ? AND deleted_at IS NULL", loginName).First(&user).Error
	if err != nil {
		return nil, ErrBadCredential
	}
	if user.Status != 1 {
		return nil, ErrUserDisabled
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, ErrBadCredential
	}
	return s.issue(&user)
}

func (s *Service) SendSMS(phone string) (string, error) {
	var last model.SMSCode
	err := s.DB.Where("phone = ?", phone).Order("id DESC").First(&last).Error
	if err == nil && time.Since(last.CreatedAt) < 60*time.Second {
		return "", ErrSMSTooSoon
	}
	code := "123456"
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	rec := model.SMSCode{
		Phone:    phone,
		CodeHash: string(hash),
		ExpireAt: time.Now().Add(5 * time.Minute),
	}
	if err := s.DB.Create(&rec).Error; err != nil {
		return "", err
	}
	return code, nil
}

func (s *Service) LoginSMS(phone, code string) (*TokenPair, error) {
	var rec model.SMSCode
	err := s.DB.Where("phone = ? AND used = 0", phone).Order("id DESC").First(&rec).Error
	if err != nil {
		return nil, ErrSMSInvalid
	}
	if time.Now().After(rec.ExpireAt) || rec.FailCount >= 5 {
		return nil, ErrSMSInvalid
	}
	if bcrypt.CompareHashAndPassword([]byte(rec.CodeHash), []byte(code)) != nil {
		_ = s.DB.Model(&rec).Update("fail_count", rec.FailCount+1).Error
		return nil, ErrSMSInvalid
	}
	var user model.User
	if err := s.DB.Where("phone = ? AND deleted_at IS NULL", phone).First(&user).Error; err != nil {
		return nil, ErrBadCredential
	}
	if user.Status != 1 {
		return nil, ErrUserDisabled
	}
	_ = s.DB.Model(&rec).Update("used", 1).Error
	return s.issue(&user)
}

func (s *Service) SendEmail(email, purpose string, userID int64) (string, bool, error) {
	addr, err := NormalizeEmail(email)
	if err != nil {
		return "", false, err
	}
	if purpose != "login" && purpose != "bind" {
		purpose = "login"
	}
	if purpose == "login" {
		var user model.User
		if err := s.DB.Where("email = ? AND deleted_at IS NULL", addr).First(&user).Error; err != nil {
			return "", false, ErrEmailNotBound
		}
	}
	if purpose == "bind" && userID == 0 {
		return "", false, ErrBadCredential
	}
	var last model.EmailCode
	err = s.DB.Where("email = ?", addr).Order("id DESC").First(&last).Error
	if err == nil && time.Since(last.CreatedAt) < 60*time.Second {
		return "", false, ErrSMSTooSoon
	}
	code := "123456"
	if s.smtpReady() {
		code = randomDigits(6)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		return "", false, err
	}
	rec := model.EmailCode{
		Email: addr, Purpose: purpose, CodeHash: string(hash),
		ExpireAt: time.Now().Add(5 * time.Minute),
	}
	if err := s.DB.Create(&rec).Error; err != nil {
		return "", false, err
	}
	if err := s.deliverEmailCode(addr, code); err != nil {
		_ = s.DB.Delete(&rec).Error
		return "", false, err
	}
	return code, !s.smtpReady(), nil
}

func (s *Service) consumeEmailCode(email, purpose, code string) (*model.EmailCode, error) {
	var rec model.EmailCode
	err := s.DB.Where("email = ? AND purpose = ? AND used = 0", email, purpose).Order("id DESC").First(&rec).Error
	if err != nil {
		return nil, ErrSMSInvalid
	}
	if time.Now().After(rec.ExpireAt) || rec.FailCount >= 5 {
		return nil, ErrSMSInvalid
	}
	if bcrypt.CompareHashAndPassword([]byte(rec.CodeHash), []byte(code)) != nil {
		_ = s.DB.Model(&rec).Update("fail_count", rec.FailCount+1).Error
		return nil, ErrSMSInvalid
	}
	if err := s.DB.Model(&rec).Update("used", 1).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) LoginEmail(email, code string) (*TokenPair, error) {
	addr, err := NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	if _, err := s.consumeEmailCode(addr, "login", code); err != nil {
		return nil, err
	}
	var user model.User
	if err := s.DB.Where("email = ? AND deleted_at IS NULL", addr).First(&user).Error; err != nil {
		return nil, ErrEmailNotBound
	}
	if user.Status != 1 {
		return nil, ErrUserDisabled
	}
	return s.issue(&user)
}

func (s *Service) BindEmail(userID int64, email, code string) error {
	addr, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	rec, err := s.consumeEmailCode(addr, "bind", code)
	if err != nil {
		return err
	}
	var other model.User
	err = s.DB.Where("email = ? AND id <> ? AND deleted_at IS NULL", addr, userID).First(&other).Error
	if err == nil {
		return ErrEmailTaken
	}
	if err := s.DB.Model(&model.User{}).Where("id = ?", userID).Update("email", addr).Error; err != nil {
		return err
	}
	// 换绑成功后同一验证码可立刻登录，避免再点一次「获取验证码」打架
	return s.DB.Create(&model.EmailCode{
		Email: addr, Purpose: "login", CodeHash: rec.CodeHash, ExpireAt: rec.ExpireAt,
	}).Error
}

func (s *Service) UnbindEmail(userID int64) error {
	return s.DB.Model(&model.User{}).Where("id = ?", userID).Update("email", "").Error
}

func mockOpenID(provider, loginName string) string {
	if loginName == "" {
		return "mock-" + provider + "-demo"
	}
	return "mock-" + provider + "-" + loginName
}

func (s *Service) lookupOAuthUser(provider, openid string) (*model.User, error) {
	var bind model.OAuthBinding
	if err := s.DB.Where(&model.OAuthBinding{Provider: provider, OpenID: openid}).First(&bind).Error; err != nil {
		return nil, ErrBadCredential
	}
	var user model.User
	if err := s.DB.First(&user, bind.UserID).Error; err != nil {
		return nil, ErrBadCredential
	}
	if user.Status != 1 {
		return nil, ErrUserDisabled
	}
	return &user, nil
}

func (s *Service) MockOAuthLogin(provider, openid, expectLogin string) (*TokenPair, error) {
	user, err := s.lookupOAuthUser(provider, openid)
	if err != nil {
		demo := mockOpenID(provider, "")
		if openid == demo {
			return nil, err
		}
		user, err = s.lookupOAuthUser(provider, demo)
		if err != nil || expectLogin == "" || user.LoginName != expectLogin {
			return nil, ErrBadCredential
		}
	} else if expectLogin != "" && user.LoginName != expectLogin {
		return nil, ErrBadCredential
	}
	return s.issue(user)
}

func (s *Service) BindOAuth(userID int64, provider, openid string) error {
	if provider != "wechat" && provider != "qq" {
		return ErrBadProvider
	}
	var existing model.OAuthBinding
	err := s.DB.Where("provider = ? AND openid = ?", provider, openid).First(&existing).Error
	if err == nil && existing.UserID != userID {
		return ErrOAuthTaken
	}
	if err == nil {
		return nil
	}
	_ = s.DB.Where("user_id = ? AND provider = ?", userID, provider).Delete(&model.OAuthBinding{}).Error
	return s.DB.Create(&model.OAuthBinding{Provider: provider, OpenID: openid, UserID: userID}).Error
}

func (s *Service) BindSelf(userID int64, provider string) (string, error) {
	var user model.User
	if err := s.DB.First(&user, userID).Error; err != nil {
		return "", ErrBadCredential
	}
	openid := mockOpenID(provider, user.LoginName)
	return openid, s.BindOAuth(userID, provider, openid)
}

func (s *Service) UnbindSelf(userID int64, provider string) error {
	if provider != "wechat" && provider != "qq" {
		return ErrBadProvider
	}
	return s.DB.Where("user_id = ? AND provider = ?", userID, provider).Delete(&model.OAuthBinding{}).Error
}

func (s *Service) ChangePassword(userID int64, oldPwd, newPwd string) error {
	if len(newPwd) < 8 {
		return ErrWeakPassword
	}
	var user model.User
	if err := s.DB.First(&user, userID).Error; err != nil {
		return ErrBadCredential
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPwd)) != nil {
		return ErrBadCredential
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPwd), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.DB.Model(&user).Update("password_hash", string(hash)).Error
}

func (s *Service) Profile(userID int64) (*Profile, error) {
	var user model.User
	if err := s.DB.First(&user, userID).Error; err != nil {
		return nil, ErrBadCredential
	}
	out := &Profile{
		ID: user.ID, Role: user.Role, LoginName: user.LoginName, Name: user.Name,
		Age: user.Age, Gender: user.Gender, Phone: user.Phone, Email: user.Email,
		Bindings: map[string]bool{"wechat": false, "qq": false},
	}
	var binds []model.OAuthBinding
	_ = s.DB.Where("user_id = ?", userID).Find(&binds).Error
	for _, b := range binds {
		out.Bindings[b.Provider] = true
	}
	if user.Role == "student" {
		var p model.StudentProfile
		if s.DB.First(&p, "user_id = ?", userID).Error == nil {
			out.Grade, out.Major = p.Grade, p.Major
			var cls model.Class
			if s.DB.First(&cls, p.ClassID).Error == nil {
				out.ClassName = cls.Name
			}
		}
	} else {
		var st model.StaffProfile
		if s.DB.First(&st, "user_id = ?", userID).Error == nil {
			out.StaffNo = st.StaffNo
		} else {
			out.StaffNo = user.LoginName
		}
	}
	return out, nil
}

func (s *Service) issue(user *model.User) (*TokenPair, error) {
	access, err := SignAccess(s.JWTSecret, user.ID, user.Role, s.AccessHours)
	if err != nil {
		return nil, err
	}
	refresh := NewRefreshPlain()
	rec := model.RefreshToken{
		UserID:    user.ID,
		TokenHash: HashToken(refresh),
		ExpireAt:  time.Now().Add(time.Duration(s.RefreshDays) * 24 * time.Hour),
	}
	if err := s.DB.Create(&rec).Error; err != nil {
		return nil, err
	}
	safe := *user
	safe.PasswordHash = ""
	return &TokenPair{AccessToken: access, RefreshToken: refresh, Role: user.Role, User: &safe}, nil
}
