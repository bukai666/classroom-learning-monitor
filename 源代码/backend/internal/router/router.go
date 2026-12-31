package router

import (
	"classmonitor/internal/admin"
	"classmonitor/internal/alert"
	"classmonitor/internal/analytics"
	"classmonitor/internal/attendance"
	"classmonitor/internal/auth"
	"classmonitor/internal/classroom"
	"classmonitor/internal/config"
	"classmonitor/internal/coursemgmt"
	"classmonitor/internal/discuss"
	"classmonitor/internal/live"
	"classmonitor/internal/middleware"
	"classmonitor/internal/notes"
	"classmonitor/internal/notify"
	"classmonitor/internal/pkg/resp"
	"classmonitor/internal/quiz"
	"classmonitor/internal/timetable"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func New(cfg *config.Config, db *gorm.DB) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), middleware.CORS(cfg.App.CORSOrigins))

	notifyHub := notify.NewHub()
	timetableSvc := &timetable.Service{DB: db}
	timetableH := &timetable.Handler{Svc: timetableSvc}
	authSvc := &auth.Service{
		DB:             db,
		JWTSecret:      cfg.App.JWTSecret,
		AccessHours:    cfg.App.JWTAccessHours,
		RefreshDays:    cfg.App.JWTRefreshDays,
		FrontendOrigin: cfg.App.FrontendOrigin,
		WeChat:         cfg.OAuth.WeChat,
		QQ:             cfg.OAuth.QQ,
		SMTP:           cfg.SMTP,
		TT:             timetableSvc,
	}
	authH := &auth.Handler{Svc: authSvc}
	alertSvc := &alert.Service{DB: db, Hub: notifyHub}
	alertH := &alert.Handler{Svc: alertSvc}
	liveSvc := &live.Service{DB: db, Hub: notifyHub, OnLessonClose: alertSvc.OnLessonSettled}
	liveH := &live.Handler{Svc: liveSvc}
	classH := &classroom.Handler{Svc: &classroom.Service{DB: db, OnSettle: alertSvc.OnWindowSettled}}
	sessionHub := discuss.NewHub()
	lessonHub := discuss.NewHub()
	discussSvc := discuss.NewService(db, cfg.App.UploadDir, sessionHub, lessonHub)
	discussH := &discuss.Handler{Svc: discussSvc, Secret: cfg.App.JWTSecret}
	adminH := &admin.Handler{Svc: &admin.Service{DB: db}}
	attendanceSvc := &attendance.Service{
		DB: db, Hub: notifyHub, Live: liveSvc,
		OnSlotClosed: alertSvc.OnAttendanceClosed,
	}
	attendanceH := &attendance.Handler{Svc: attendanceSvc}
	quizSvc := &quiz.Service{
		DB: db, Hub: notifyHub, Live: liveSvc,
		OnQuizEnded: alertSvc.OnQuizEnded,
	}
	quizH := &quiz.Handler{Svc: quizSvc}
	notesH := &notes.Handler{Svc: &notes.Service{DB: db}}
	courseH := &coursemgmt.Handler{Svc: &coursemgmt.Service{DB: db}}
	analyticsH := &analytics.Handler{Svc: &analytics.Service{DB: db}}

	r.GET("/health", func(c *gin.Context) {
		resp.OKData(c, gin.H{"status": "ok"})
	})

	v1 := r.Group("/api/v1")
	{
		v1.POST("/auth/login/password", authH.LoginPassword)
		v1.POST("/auth/login/ustc", authH.LoginUSTC)
		v1.POST("/auth/sms/send", authH.SendSMS)
		v1.POST("/auth/login/sms", authH.LoginSMS)
		v1.POST("/auth/email/send", authH.SendEmail)
		v1.POST("/auth/login/email", authH.LoginEmail)
		v1.GET("/auth/oauth/:provider/url", authH.OAuthURL)
		v1.GET("/auth/oauth/:provider/start", authH.OAuthStart)
		v1.GET("/auth/oauth/:provider/callback", authH.OAuthCallback)
		v1.POST("/auth/oauth/:provider/confirm", authH.OAuthConfirm)
		v1.POST("/auth/oauth/bind", authH.BindOAuth)

		authed := v1.Group("")
		authed.Use(middleware.JWT(cfg.App.JWTSecret, db))
		authed.GET("/auth/me", authH.Me)
		authed.POST("/auth/oauth/bind-me", authH.BindMe)
		authed.DELETE("/auth/oauth/:provider", authH.UnbindOAuth)
		authed.POST("/auth/password", authH.ChangePassword)
		authed.POST("/auth/email/bind", authH.BindEmail)
		authed.DELETE("/auth/email", authH.UnbindEmail)

		student := authed.Group("/student")
		student.Use(middleware.Role("student"))
		student.GET("/current-session", classH.CurrentSession)
		student.POST("/feedbacks", classH.Submit)
		student.GET("/feedbacks/me", classH.MyFeedback)
		student.GET("/alerts", alertH.ListStudent)
		student.GET("/timetable", timetableH.List)
		student.POST("/timetable/import-ustc", timetableH.ImportFromUSTC)
		student.DELETE("/timetable", timetableH.Clear)
		student.GET("/live-lesson", liveH.CurrentStudent)
		student.POST("/live-lesson/feedback", liveH.Submit)
		// 签到考勤
		student.GET("/attendance/current", attendanceH.StudentCurrent)
		student.POST("/attendance/sign", attendanceH.Sign)
		student.GET("/attendance/me", attendanceH.MyRecords)
		// 随堂测验
		student.GET("/quiz/current", quizH.StudentCurrent)
		student.GET("/quizzes/:id", quizH.StudentGet)
		student.POST("/quizzes/:id/submit", quizH.Submit)
		// 笔记
		student.GET("/notes/mine", notesH.ListMine)
		student.POST("/notes", notesH.Create)
		student.PUT("/notes/:id", notesH.Update)
		student.DELETE("/notes/:id", notesH.Delete)
		// 学情历史追踪
		student.GET("/analytics", analyticsH.StudentMe)

		teacher := authed.Group("/teacher")
		teacher.Use(middleware.Role("teacher"))
		teacher.GET("/courses", classH.TeacherCourses)
		teacher.GET("/classes", classH.TeacherClasses)
		teacher.GET("/classes/:id/students", courseH.ClassRoster)
		teacher.GET("/live-lesson", liveH.CurrentTeacher)
		teacher.POST("/live-lesson/:id/end-early", liveH.EndEarly)
		teacher.POST("/live-lesson/:id/close", liveH.Close)
		teacher.GET("/timetable-lessons", liveH.Timetable)
		teacher.GET("/lesson-reports", liveH.Reports)
		teacher.GET("/lesson-reports/export", liveH.ExportReports)
		teacher.GET("/course-roster", liveH.Roster)
		teacher.POST("/course-roster", liveH.Enroll)
		teacher.GET("/sessions", classH.List)
		teacher.POST("/sessions", classH.Create)
		teacher.POST("/sessions/:id/start", classH.Start)
		teacher.POST("/sessions/:id/end", classH.End)
		teacher.POST("/sessions/:id/reopen", classH.Reopen)
		teacher.GET("/stats/current", classH.CurrentStats)
		teacher.GET("/stats/history", classH.History)
		teacher.GET("/stats/history/export", classH.Export)
		// 签到考勤
		teacher.POST("/attendance/start", attendanceH.Start)
		teacher.GET("/attendance/slots/:id", attendanceH.Status)
		teacher.POST("/attendance/slots/:id/close", attendanceH.Close)
		teacher.GET("/attendance/lessons", attendanceH.History)
		// 随堂测验
		teacher.GET("/quizzes", quizH.List)
		teacher.POST("/quizzes", quizH.Create)
		teacher.GET("/quizzes/:id", quizH.Detail)
		teacher.POST("/quizzes/:id/publish", quizH.Publish)
		teacher.GET("/quizzes/:id/export", quizH.Export)
		// 课程与班级管理
		teacher.GET("/my-courses", courseH.ListMyCourses)
		teacher.POST("/my-courses", courseH.CreateCourse)
		teacher.PUT("/my-courses/:id", courseH.UpdateCourse)
		teacher.GET("/course-matches", courseH.ListMatches)
		teacher.POST("/course-matches", courseH.SetMatch)
		teacher.DELETE("/course-matches/:id", courseH.DeleteMatch)
		teacher.GET("/my-courses/:id/roster", courseH.Roster)
		teacher.POST("/my-courses/:id/roster/import", courseH.ImportRoster)
		teacher.DELETE("/my-courses/:id/roster/:sid", courseH.RemoveFromRoster)
		// 笔记精选
		teacher.POST("/notes/:id/pin", notesH.SetPin)
		// 学情预警
		teacher.GET("/alert-rules", alertH.ListRules)
		teacher.POST("/alert-rules", alertH.CreateRule)
		teacher.PUT("/alert-rules/:id", alertH.UpdateRule)
		teacher.GET("/alerts", alertH.ListTeacher)
		teacher.POST("/alerts/:id/status", alertH.SetStatus)
		teacher.POST("/alerts/:id/note", alertH.SetNote)
		// 学生画像钻取
		teacher.GET("/students/:id/analytics", analyticsH.TeacherStudent)

		room := authed.Group("")
		room.Use(middleware.Role("student", "teacher"))
		room.GET("/sessions/:id/messages", discussH.List)
		room.POST("/sessions/:id/messages", discussH.Send)
		room.GET("/lessons/:id/messages", discussH.ListLesson)
		room.POST("/lessons/:id/messages", discussH.SendLesson)
		room.POST("/messages/:id/like", discussH.ToggleLike)
		room.POST("/messages/:id/flag", discussH.SetFlag)
		room.POST("/files", discussH.Upload)
		room.GET("/files/:id", discussH.Download)
		room.GET("/notes", notesH.ListShared)
		room.GET("/notes/:id", notesH.Get)
		room.POST("/notes/:id/like", notesH.ToggleLike)
		room.GET("/ws", discussH.WS)
		room.GET("/lesson-ws", discussH.LessonWS)
		room.GET("/notify/ws", liveH.NotifyWS)

		adm := authed.Group("/admin")
		adm.Use(middleware.Role("admin"))
		adm.GET("/users", adminH.ListUsers)
		adm.POST("/users", adminH.CreateUser)
		adm.PUT("/users/:id", adminH.UpdateUser)
		adm.DELETE("/users/:id", adminH.DeleteUser)
		adm.GET("/settings/stat-period", adminH.GetPeriod)
		adm.PUT("/settings/stat-period", adminH.PutPeriod)
		adm.GET("/settings/virtual-now", adminH.GetVirtualNow)
		adm.PUT("/settings/virtual-now", adminH.PutVirtualNow)
		adm.GET("/classes", adminH.ListClasses)
		adm.POST("/classes", adminH.CreateClass)
		adm.PUT("/classes/:id", adminH.UpdateClass)
		adm.DELETE("/classes/:id", adminH.DeleteClass)
		adm.GET("/courses", adminH.ListCourses)
		adm.POST("/courses", adminH.CreateCourse)
		adm.PUT("/courses/:id", adminH.UpdateCourse)
		adm.DELETE("/courses/:id", adminH.DeleteCourse)
	}
	return r
}
