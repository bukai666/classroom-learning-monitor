package auth

// 学号登录（科大统一身份认证直登）的单元测试：
// 用桩替换真实 USTC 网关，验证账号查找/自动开通与课表回填逻辑。

import (
	"context"
	"errors"
	"testing"

	"classmonitor/internal/model"
	"classmonitor/internal/timetable"
	"classmonitor/internal/ustc"

	sqlite "github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type stubGateway struct {
	fetchErr error
	schedule *ustc.ScheduleResult
	stored   []int64
}

func (g *stubGateway) FetchSchedule(ctx context.Context, identity string, in timetable.ImportInput) (*ustc.ScheduleResult, string, error) {
	if g.fetchErr != nil {
		return nil, "", g.fetchErr
	}
	if g.schedule == nil {
		g.schedule = &ustc.ScheduleResult{
			Semester: "2026-2027-1",
			Items: []ustc.ScheduleItem{{
				CourseName: "算法设计与分析", TeacherName: "林知远", Place: "东区教学楼 A101",
				Weekday: 2, StartHM: "14:00", EndHM: "16:40", Weeks: "1~16",
			}},
		}
	}
	return g.schedule, identity, nil
}

func (g *stubGateway) StoreSchedule(userID int64, identity string, schedule *ustc.ScheduleResult) (*timetable.ImportResult, error) {
	g.stored = append(g.stored, userID)
	return &timetable.ImportResult{Courses: 1, Entries: 1}, nil
}

func setupUSTCLogin(t *testing.T) (*Service, *stubGateway, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.StudentProfile{}, &model.Class{},
		&model.TimetableEntry{}, &model.RefreshToken{}); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("Pass123456"), bcrypt.MinCost)
	// 既有学生：登录名即学号
	db.Create(&model.User{Role: "student", LoginName: "SA123456", PasswordHash: string(hash),
		Name: "老学生", Age: 21, Gender: "男", Phone: "13811112222", Status: 1})
	// 既有学生：登录名是工号风格，但学号在 student_profile
	mixed := model.User{Role: "student", LoginName: "stu-old", PasswordHash: string(hash),
		Name: "混合账号", Age: 22, Gender: "女", Phone: "13811113333", Status: 1}
	db.Create(&mixed)
	cls := model.Class{Grade: "2023级", Name: "软件2301", Major: "软件工程"}
	db.Create(&cls)
	db.Create(&model.StudentProfile{UserID: mixed.ID, StudentNo: "SB888888", Grade: "2023级", ClassID: cls.ID, Major: "软件工程"})

	gw := &stubGateway{}
	svc := &Service{DB: db, JWTSecret: "test-secret", AccessHours: 1, RefreshDays: 7, TT: gw}
	return svc, gw, db
}

func TestLoginUSTCExistingByLoginName(t *testing.T) {
	svc, gw, _ := setupUSTCLogin(t)
	out, err := svc.LoginUSTC(context.Background(), "SA123456", "whatever", "undergraduate")
	if err != nil {
		t.Fatal(err)
	}
	if out.Provisioned {
		t.Fatal("should not provision existing user")
	}
	if out.Pair.User.LoginName != "SA123456" || out.Pair.Role != "student" {
		t.Fatalf("pair: %+v", out.Pair.User)
	}
	if !out.TimetableSynced || len(gw.stored) != 1 {
		t.Fatalf("timetable sync: %+v", out)
	}
}

func TestLoginUSTCExistingByStudentNo(t *testing.T) {
	svc, _, _ := setupUSTCLogin(t)
	out, err := svc.LoginUSTC(context.Background(), "SB888888", "whatever", "postgraduate")
	if err != nil {
		t.Fatal(err)
	}
	if out.Provisioned || out.Pair.User.LoginName != "stu-old" {
		t.Fatalf("by student_no: %+v", out.Pair.User)
	}
}

func TestLoginUSTCProvisionsNewStudent(t *testing.T) {
	svc, _, db := setupUSTCLogin(t)
	out, err := svc.LoginUSTC(context.Background(), "SA999999", "whatever", "undergraduate")
	if err != nil {
		t.Fatal(err)
	}
	if !out.Provisioned {
		t.Fatal("should provision")
	}
	var prof model.StudentProfile
	if err := db.Where("student_no = ?", "SA999999").First(&prof).Error; err != nil {
		t.Fatalf("profile: %v", err)
	}
	var cls model.Class
	db.First(&cls, prof.ClassID)
	if cls.Name != "科大导入班" {
		t.Fatalf("default class: %+v", cls)
	}
	// 再次登录走既有账号，不再开通
	out2, err := svc.LoginUSTC(context.Background(), "SA999999", "whatever", "undergraduate")
	if err != nil || out2.Provisioned {
		t.Fatalf("second login: %+v err=%v", out2, err)
	}
}

func TestLoginUSTCRejectsBadCredential(t *testing.T) {
	svc, _, _ := setupUSTCLogin(t)
	gw := svc.TT.(*stubGateway)
	gw.fetchErr = timetable.ErrUSTCLogin
	if _, err := svc.LoginUSTC(context.Background(), "SA123456", "bad", "undergraduate"); !errors.Is(err, ErrUSTCAuth) {
		t.Fatalf("expect ErrUSTCAuth, got %v", err)
	}
	// 认证成功但课表抓取失败：仍可登录，只是不回填课表
	gw.fetchErr = timetable.ErrUSTCFetch
	out, err := svc.LoginUSTC(context.Background(), "SA123456", "good", "undergraduate")
	if err != nil {
		t.Fatal(err)
	}
	if out.TimetableSynced {
		t.Fatal("should not sync on fetch failure")
	}
}

func TestLoginUSTCRejectsTeacherCollision(t *testing.T) {
	svc, _, db := setupUSTCLogin(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	db.Create(&model.User{Role: "teacher", LoginName: "T999", PasswordHash: string(hash),
		Name: "教师", Age: 40, Gender: "男", Phone: "13899999999", Status: 1})
	if _, err := svc.LoginUSTC(context.Background(), "T999", "whatever", "undergraduate"); !errors.Is(err, ErrBadCredential) {
		t.Fatalf("expect ErrBadCredential, got %v", err)
	}
}
