package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"classmonitor/internal/config"
	"classmonitor/internal/model"
	"classmonitor/internal/pkg/vclock"
	"classmonitor/internal/router"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	// CM_VIRTUAL_NOW=YYYY-MM-DD HH:MM 启动时固定虚拟时钟（测试/演示用），重启即失效。
	if v := os.Getenv("CM_VIRTUAL_NOW"); v != "" {
		if t, err := time.ParseInLocation("2006-01-02 15:04", v, time.Local); err == nil {
			vclock.Set(t)
			log.Printf("virtual clock fixed at %s", v)
		} else {
			log.Printf("ignore invalid CM_VIRTUAL_NOW %q: %v", v, err)
		}
	}
	cfgPath := "configs/config.yaml"
	if len(os.Args) > 1 {
		cfgPath = os.Args[1]
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	dsn, err := cfg.MySQLDSN()
	if err != nil {
		log.Fatalf("mysql 配置不完整: %v", err)
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("open mysql: %v", err)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.Class{},
		&model.StudentProfile{},
		&model.StaffProfile{},
		&model.Course{},
		&model.TeacherCourse{},
		&model.ClassSession{},
		&model.StatWindow{},
		&model.Feedback{},
		&model.UploadFile{},
		&model.DiscussMessage{},
		&model.DiscussLike{},
		&model.SMSCode{},
		&model.EmailCode{},
		&model.OAuthBinding{},
		&model.RefreshToken{},
		&model.Setting{},
		&model.AlertRule{},
		&model.AlertRecord{},
		&model.TimetableEntry{},
		&model.LiveLesson{},
		&model.LessonFeedback{},
		// 扩展模块
		&model.AttendanceSlot{},
		&model.AttendanceRecord{},
		&model.Quiz{},
		&model.QuizQuestion{},
		&model.QuizSubmission{},
		&model.QuizAnswer{},
		&model.Note{},
		&model.NoteLike{},
		&model.CourseMatch{},
		&model.Enrollment{},
		&model.LessonAlertRecord{},
	); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	engine := router.New(cfg, db)
	addr := fmt.Sprintf(":%d", cfg.App.Port)
	log.Printf("classmonitor listening on %s", addr)
	if err := engine.Run(addr); err != nil {
		log.Fatal(err)
	}
}
