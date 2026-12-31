package model

import "time"

type User struct {
	ID           int64      `gorm:"primaryKey" json:"id"`
	Role         string     `gorm:"size:16;not null" json:"role"`
	LoginName    string     `gorm:"size:64;uniqueIndex;not null" json:"login_name"`
	PasswordHash string     `gorm:"size:255;not null" json:"-"`
	Name         string     `gorm:"size:64;not null" json:"name"`
	Age          int        `gorm:"not null" json:"age"`
	Gender       string     `gorm:"size:8;not null" json:"gender"`
	Phone        string     `gorm:"size:20;uniqueIndex;not null" json:"phone"`
	Email        string     `gorm:"size:128;index" json:"email"`
	Status       int        `gorm:"not null;default:1" json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	DeletedAt    *time.Time `gorm:"index" json:"-"`
}

func (User) TableName() string { return "sys_user" }

type Class struct {
	ID        int64      `gorm:"primaryKey" json:"id"`
	Grade     string     `gorm:"size:32;not null" json:"grade"`
	Name      string     `gorm:"size:64;not null" json:"name"`
	Major     string     `gorm:"size:64;not null" json:"major"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `gorm:"index" json:"-"`
}

func (Class) TableName() string { return "class" }

type StudentProfile struct {
	UserID    int64     `gorm:"primaryKey" json:"user_id"`
	StudentNo string    `gorm:"size:64;uniqueIndex;not null" json:"student_no"`
	Grade     string    `gorm:"size:32;not null" json:"grade"`
	ClassID   int64     `gorm:"index;not null" json:"class_id"`
	Major     string    `gorm:"size:64;not null" json:"major"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (StudentProfile) TableName() string { return "student_profile" }

type StaffProfile struct {
	UserID    int64     `gorm:"primaryKey" json:"user_id"`
	StaffNo   string    `gorm:"size:64;uniqueIndex;not null" json:"staff_no"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (StaffProfile) TableName() string { return "staff_profile" }

type Course struct {
	ID          int64      `gorm:"primaryKey" json:"id"`
	Name        string     `gorm:"size:128;not null;index" json:"name"`
	Description string     `gorm:"size:255" json:"description"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `gorm:"index" json:"-"`
}

func (Course) TableName() string { return "course" }

type TeacherCourse struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	TeacherUserID int64     `gorm:"not null;uniqueIndex:uk_tc" json:"teacher_user_id"`
	CourseID      int64     `gorm:"not null;uniqueIndex:uk_tc" json:"course_id"`
	CreatedAt     time.Time `json:"created_at"`
}

func (TeacherCourse) TableName() string { return "teacher_course" }

type ClassSession struct {
	ID                    int64      `gorm:"primaryKey" json:"id"`
	CourseID              int64      `gorm:"index;not null" json:"course_id"`
	ClassID               int64      `gorm:"index;not null" json:"class_id"`
	TeacherUserID         int64      `gorm:"index;not null" json:"teacher_user_id"`
	StartAt               time.Time  `json:"start_at"`
	EndAt                 *time.Time `json:"end_at"`
	Status                string     `gorm:"size:16;not null;default:pending" json:"status"`
	PeriodMinutesSnapshot int        `gorm:"not null" json:"period_minutes_snapshot"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

func (ClassSession) TableName() string { return "class_session" }

type StatWindow struct {
	ID          int64      `gorm:"primaryKey" json:"id"`
	SessionID   int64      `gorm:"uniqueIndex:uk_ws;not null" json:"session_id"`
	Seq         int        `gorm:"uniqueIndex:uk_ws;not null" json:"seq"`
	WindowStart time.Time  `json:"window_start"`
	WindowEnd   time.Time  `json:"window_end"`
	SubmitCount *int       `json:"submit_count"`
	Cnt1        *int       `json:"cnt_1"`
	Cnt2        *int       `json:"cnt_2"`
	Cnt3        *int       `json:"cnt_3"`
	Cnt4        *int       `json:"cnt_4"`
	Cnt5        *int       `json:"cnt_5"`
	Cnt6        *int       `json:"cnt_6"`
	Avg         *float64   `json:"avg"`
	Variance    *float64   `json:"variance"`
	Settled     int        `gorm:"not null;default:0" json:"settled"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (StatWindow) TableName() string { return "stat_window" }

type Feedback struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	SessionID     int64     `gorm:"index;not null" json:"session_id"`
	WindowID      int64     `gorm:"uniqueIndex:uk_fw;not null" json:"window_id"`
	StudentUserID int64     `gorm:"uniqueIndex:uk_fw;not null" json:"student_user_id"`
	Score         int       `gorm:"not null" json:"score"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (Feedback) TableName() string { return "feedback" }

type UploadFile struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	UploaderID  int64     `gorm:"not null" json:"uploader_id"`
	Mime         string    `gorm:"size:64;not null" json:"mime"`
	Size         int       `gorm:"not null" json:"size"`
	StoragePath  string    `gorm:"size:255;not null" json:"storage_path"`
	OriginalName string    `gorm:"size:255" json:"original_name"`
	CreatedAt   time.Time `json:"created_at"`
}

func (UploadFile) TableName() string { return "upload_file" }

// DiscussMessage 课堂互动消息：session_id 指向旧手动开课（class_session），
// lesson_id 指向课表课堂（live_lesson），二者取一。
// is_question/resolved/anonymous/pinned 支撑「实时提问」语义，pinned 供教师置顶。
type DiscussMessage struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	SessionID    *int64    `gorm:"index" json:"session_id"`
	LessonID     *int64    `gorm:"index" json:"lesson_id"`
	SenderUserID int64     `gorm:"not null" json:"sender_user_id"`
	Type         string    `gorm:"size:16;not null" json:"type"`
	Content      string    `gorm:"size:1000" json:"content"`
	FileID       *int64    `json:"file_id"`
	ParentID     *int64    `gorm:"index" json:"parent_id"`
	LikeCount    int       `gorm:"not null;default:0" json:"like_count"`
	IsQuestion   int       `gorm:"not null;default:0" json:"is_question"`
	Resolved     int       `gorm:"not null;default:0" json:"resolved"`
	Anonymous    int       `gorm:"not null;default:0" json:"anonymous"`
	Pinned       int       `gorm:"not null;default:0" json:"pinned"`
	CreatedAt    time.Time `json:"created_at"`
}

func (DiscussMessage) TableName() string { return "discuss_message" }

type DiscussLike struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	MessageID int64     `gorm:"uniqueIndex:uk_like;not null" json:"message_id"`
	UserID    int64     `gorm:"uniqueIndex:uk_like;not null" json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

func (DiscussLike) TableName() string { return "discuss_like" }

type SMSCode struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Phone     string    `gorm:"size:20;index;not null" json:"phone"`
	CodeHash  string    `gorm:"size:255;not null" json:"-"`
	ExpireAt  time.Time `json:"expire_at"`
	Used      int       `gorm:"not null;default:0" json:"used"`
	FailCount int       `gorm:"not null;default:0" json:"fail_count"`
	CreatedAt time.Time `json:"created_at"`
}

func (SMSCode) TableName() string { return "sms_code" }

type EmailCode struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Email     string    `gorm:"size:128;index;not null" json:"email"`
	Purpose   string    `gorm:"size:16;not null" json:"purpose"`
	CodeHash  string    `gorm:"size:255;not null" json:"-"`
	ExpireAt  time.Time `json:"expire_at"`
	Used      int       `gorm:"not null;default:0" json:"used"`
	FailCount int       `gorm:"not null;default:0" json:"fail_count"`
	CreatedAt time.Time `json:"created_at"`
}

func (EmailCode) TableName() string { return "email_code" }

type OAuthBinding struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Provider  string    `gorm:"size:16;uniqueIndex:uk_oauth;not null" json:"provider"`
	OpenID    string    `gorm:"column:openid;size:128;uniqueIndex:uk_oauth;not null" json:"openid"`
	UserID    int64     `gorm:"not null" json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

func (OAuthBinding) TableName() string { return "oauth_binding" }

type RefreshToken struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	UserID    int64     `gorm:"index;not null" json:"user_id"`
	TokenHash string    `gorm:"size:255;not null" json:"-"`
	ExpireAt  time.Time `json:"expire_at"`
	Revoked   int       `gorm:"not null;default:0" json:"revoked"`
	CreatedAt time.Time `json:"created_at"`
}

func (RefreshToken) TableName() string { return "refresh_token" }

type Setting struct {
	Key       string    `gorm:"column:key;primaryKey;size:64" json:"key"`
	Value     string    `gorm:"column:value;size:255;not null" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Setting) TableName() string { return "sys_setting" }

type AlertRule struct {
	ID             int64     `gorm:"primaryKey" json:"id"`
	TeacherUserID  int64     `gorm:"index;not null" json:"teacher_user_id"`
	CourseID       int64     `gorm:"index;not null" json:"course_id"`
	Type           string    `gorm:"size:32;not null" json:"type"`
	ThresholdScore float64   `gorm:"not null" json:"threshold_score"`
	StreakN        int       `gorm:"not null;default:0" json:"streak_n"`
	CooldownWindows int      `gorm:"not null;default:2" json:"cooldown_windows"`
	Enabled        int       `gorm:"not null;default:1" json:"enabled"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (AlertRule) TableName() string { return "alert_rule" }

type AlertRecord struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	RuleID        int64     `gorm:"uniqueIndex:uk_alert;not null" json:"rule_id"`
	SessionID     int64     `gorm:"not null" json:"session_id"`
	WindowID      int64     `gorm:"uniqueIndex:uk_alert;not null" json:"window_id"`
	StudentUserID *int64    `gorm:"uniqueIndex:uk_alert" json:"student_user_id"`
	Reason        string    `gorm:"size:255;not null" json:"reason"`
	Status        string    `gorm:"size:16;not null;default:unread" json:"status"`
	TeacherNote   string    `gorm:"size:255" json:"teacher_note"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (AlertRecord) TableName() string { return "alert_record" }

type TimetableEntry struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	UserID      int64     `gorm:"index;not null" json:"user_id"`
	Semester    string    `gorm:"size:32;index;not null" json:"semester"`
	Source      string    `gorm:"size:16;not null;default:ustc" json:"source"`
	CourseName  string    `gorm:"size:128;not null" json:"course_name"`
	CourseCode  string    `gorm:"size:64" json:"course_code"`
	TeacherName string    `gorm:"size:128" json:"teacher_name"`
	Place       string    `gorm:"size:255" json:"place"`
	Weekday     int       `gorm:"not null" json:"weekday"` // 1=周一 … 7=周日
	StartHM     string    `gorm:"size:5;not null" json:"start_hm"`
	EndHM       string    `gorm:"size:5;not null" json:"end_hm"`
	PeriodStart int       `gorm:"not null;default:0" json:"period_start"` // 起始节次（1-12，0 未知）
	PeriodEnd   int       `gorm:"not null;default:0" json:"period_end"`   // 结束节次
	FirstDate   string    `gorm:"size:10" json:"first_date"`              // 首次上课日期 yyyy-mm-dd（周模式为空）
	Weeks       string    `gorm:"size:64" json:"weeks"`                   // 周次（紧凑格式如 "2~5,7~12"；空为全学期）
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (TimetableEntry) TableName() string { return "timetable_entry" }

// LiveLesson 课表驱动的一次课堂实例：学生/教师访问时按当天课表惰性物化。
// 状态机：ongoing（上课中）→ collecting（下课时间到或教师提前下课，收集反馈）→ closed。
type LiveLesson struct {
	ID            int64      `gorm:"primaryKey" json:"id"`
	CourseName    string     `gorm:"size:128;not null" json:"course_name"`
	TeacherUserID int64      `gorm:"index" json:"teacher_user_id"`
	TeacherName   string     `gorm:"size:128" json:"teacher_name"`
	Place         string     `gorm:"size:255" json:"place"`
	Date          string     `gorm:"size:10;index;not null" json:"date"` // yyyy-mm-dd
	Weekday       int        `gorm:"not null" json:"weekday"`
	StartHM       string     `gorm:"size:5;not null" json:"start_hm"`
	EndHM         string     `gorm:"size:5;not null" json:"end_hm"`
	Status        string     `gorm:"size:16;not null;default:ongoing" json:"status"`
	EndedAt       *time.Time `json:"ended_at"` // 教师提前下课时间（自然到点为空）
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (LiveLesson) TableName() string { return "live_lesson" }

// LessonFeedback 课后学情反馈：一堂课每人一票，可改选。
type LessonFeedback struct {
	ID             int64     `gorm:"primaryKey" json:"id"`
	LessonID       int64     `gorm:"uniqueIndex:uk_lf;not null" json:"lesson_id"`
	StudentUserID  int64     `gorm:"uniqueIndex:uk_lf;not null" json:"student_user_id"`
	Score          int       `gorm:"not null" json:"score"`
	Reasons        string    `gorm:"size:512;not null;default:''" json:"reasons"` // 低分原因标签，JSON 数组
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (LessonFeedback) TableName() string { return "lesson_feedback" }

// ---------- 扩展模块：签到考勤 ----------

// AttendanceSlot 一次签到场次：教师当堂发起，验证码短时效。
type AttendanceSlot struct {
	ID            int64      `gorm:"primaryKey" json:"id"`
	LessonID      int64      `gorm:"index;not null" json:"lesson_id"`
	TeacherUserID int64      `gorm:"not null" json:"teacher_user_id"`
	Code          string     `gorm:"size:8;not null" json:"code"`
	DurationSec   int        `gorm:"not null" json:"duration_sec"`
	StartedAt     time.Time  `json:"started_at"`
	EndedAt       *time.Time `json:"ended_at"`
	Status        string     `gorm:"size:16;not null;default:open" json:"status"` // open / closed
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (AttendanceSlot) TableName() string { return "attendance_slot" }

// AttendanceRecord 签到结果：present / late 在签到时写入，absent 在场次关闭时按名册物化。
type AttendanceRecord struct {
	ID            int64      `gorm:"primaryKey" json:"id"`
	SlotID        int64      `gorm:"uniqueIndex:uk_ar;not null" json:"slot_id"`
	LessonID      int64      `gorm:"index;not null" json:"lesson_id"`
	StudentUserID int64      `gorm:"uniqueIndex:uk_ar;not null" json:"student_user_id"`
	Status        string     `gorm:"size:16;not null" json:"status"` // present / late / absent
	SignedAt      *time.Time `json:"signed_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (AttendanceRecord) TableName() string { return "attendance_record" }

// ---------- 扩展模块：随堂测验 ----------

// Quiz 一场随堂测验，挂在当堂课（live_lesson）上。
type Quiz struct {
	ID            int64      `gorm:"primaryKey" json:"id"`
	LessonID      int64      `gorm:"index;not null" json:"lesson_id"`
	TeacherUserID int64      `gorm:"not null" json:"teacher_user_id"`
	Title         string     `gorm:"size:128;not null" json:"title"`
	Status        string     `gorm:"size:16;not null;default:draft" json:"status"` // draft / published / ended
	DurationSec   int        `gorm:"not null" json:"duration_sec"`
	FullScore     float64    `gorm:"not null;default:0" json:"full_score"`
	QuestionCount int        `gorm:"not null;default:0" json:"question_count"`
	PublishedAt   *time.Time `json:"published_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (Quiz) TableName() string { return "quiz" }

// QuizQuestion 题目：options/answer 存 JSON（客观题 answer 与选项下标比对）。
type QuizQuestion struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	QuizID    int64     `gorm:"index;not null" json:"quiz_id"`
	Seq       int       `gorm:"not null" json:"seq"`
	Type      string    `gorm:"size:16;not null" json:"type"` // single / multi / judge / short
	Stem      string    `gorm:"size:1000;not null" json:"stem"`
	Options   string    `gorm:"type:text" json:"options"` // JSON 数组，如 ["A..","B.."]
	Answer    string    `gorm:"size:255" json:"answer"`   // JSON，如 "0" / "0,2" / "1"
	Score     float64   `gorm:"not null;default:1" json:"score"`
	CreatedAt time.Time `json:"created_at"`
}

func (QuizQuestion) TableName() string { return "quiz_question" }

// QuizSubmission 学生交卷记录，一人一卷。
type QuizSubmission struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	QuizID        int64     `gorm:"uniqueIndex:uk_qs;not null" json:"quiz_id"`
	StudentUserID int64     `gorm:"uniqueIndex:uk_qs;not null" json:"student_user_id"`
	Score         *float64  `json:"score"` // 客观题自动判分后的得分
	SubmittedAt   time.Time `json:"submitted_at"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (QuizSubmission) TableName() string { return "quiz_submission" }

// QuizAnswer 每题作答：correct 为 nil 表示未判分（主观题）。
type QuizAnswer struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	SubmissionID int64     `gorm:"index;not null" json:"submission_id"`
	QuestionID   int64     `gorm:"not null" json:"question_id"`
	Answer       string    `gorm:"size:1000" json:"answer"`
	Correct      *int      `json:"correct"`
	Score        float64   `gorm:"not null;default:0" json:"score"`
	CreatedAt    time.Time `json:"created_at"`
}

func (QuizAnswer) TableName() string { return "quiz_answer" }

// ---------- 扩展模块：课堂笔记 ----------

// Note 课堂笔记：lesson_id 为空时按课程归档；visibility=class 共享给选课同学。
type Note struct {
	ID           int64      `gorm:"primaryKey" json:"id"`
	LessonID     *int64     `gorm:"index" json:"lesson_id"`
	CourseName   string     `gorm:"size:128;index;not null" json:"course_name"`
	AuthorUserID int64      `gorm:"index;not null" json:"author_user_id"`
	Title        string     `gorm:"size:128;not null" json:"title"`
	Content      string     `gorm:"type:text" json:"content"`
	FileID       *int64     `json:"file_id"`
	Visibility   string     `gorm:"size:16;not null;default:private" json:"visibility"` // private / class
	Pinned       int        `gorm:"not null;default:0" json:"pinned"`
	LikeCount    int        `gorm:"not null;default:0" json:"like_count"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	DeletedAt    *time.Time `gorm:"index" json:"-"`
}

func (Note) TableName() string { return "note" }

type NoteLike struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	NoteID    int64     `gorm:"uniqueIndex:uk_nl;not null" json:"note_id"`
	UserID    int64     `gorm:"uniqueIndex:uk_nl;not null" json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

func (NoteLike) TableName() string { return "note_like" }

// ---------- 扩展模块：课程与班级管理 ----------

// CourseMatch 把课表里的课程名映射到正式课程，
// 供签到 / 测验 / 预警按 course_id 聚合统计。
type CourseMatch struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	TeacherUserID int64     `gorm:"not null" json:"teacher_user_id"`
	CourseName    string     `gorm:"size:128;uniqueIndex:uk_cm;not null" json:"course_name"`
	CourseID      int64     `gorm:"uniqueIndex:uk_cm;not null" json:"course_id"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (CourseMatch) TableName() string { return "course_match" }

// Enrollment 学生↔课程名册（source: timetable / manual）。
type Enrollment struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	CourseID      int64     `gorm:"uniqueIndex:uk_en;not null" json:"course_id"`
	StudentUserID int64     `gorm:"uniqueIndex:uk_en;not null" json:"student_user_id"`
	Source        string    `gorm:"size:16;not null;default:manual" json:"source"`
	CreatedAt     time.Time `json:"created_at"`
}

func (Enrollment) TableName() string { return "enrollment" }

// ---------- 扩展模块：预警（课表课堂世界） ----------

// LessonAlertRecord 课表课堂（live_lesson）触发的预警记录，
// 与旧 class_session 流程的 alert_record 并存，接口层合并展示。
type LessonAlertRecord struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	RuleID        int64     `gorm:"not null" json:"rule_id"`
	LessonID      int64     `gorm:"uniqueIndex:uk_lar;not null" json:"lesson_id"`
	StudentUserID *int64    `gorm:"uniqueIndex:uk_lar" json:"student_user_id"`
	Reason        string    `gorm:"size:255;not null" json:"reason"`
	Status        string    `gorm:"size:16;not null;default:unread" json:"status"`
	TeacherNote   string    `gorm:"size:255" json:"teacher_note"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (LessonAlertRecord) TableName() string { return "lesson_alert_record" }
