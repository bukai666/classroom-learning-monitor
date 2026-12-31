// Package discuss 课堂互动：文字/图片消息、回复、点赞。
// 消息可挂在两类课堂上：scope=session 指向手动开课（class_session），
// scope=lesson 指向课表课堂（live_lesson）；lesson 作用域额外支持
// 弹幕式实时推送、「提问」语义（匿名提问、教师标记已答、置顶）。
package discuss

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"classmonitor/internal/model"
	"classmonitor/internal/timetable"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const maxUpload = 5 << 20

// sendInterval 学生发言最小间隔（弹幕防刷屏）。
const sendInterval = 2 * time.Second

var (
	ErrForbidden    = errors.New("forbidden")
	ErrNoSession    = errors.New("no session")
	ErrBadFile      = errors.New("bad file")
	ErrBadText      = errors.New("bad text")
	ErrNotFound     = errors.New("not found")
	ErrTooFast      = errors.New("too fast")
	ErrLessonClosed = errors.New("lesson closed")
)

type Service struct {
	DB        *gorm.DB
	UploadDir string
	Hub       *Hub // session 房间
	LessonHub *Hub // lesson 房间（独立实例，键空间互不影响）

	mu       sync.Mutex
	lastSend map[int64]time.Time
}

func NewService(db *gorm.DB, uploadDir string, sessionHub, lessonHub *Hub) *Service {
	return &Service{DB: db, UploadDir: uploadDir, Hub: sessionHub, LessonHub: lessonHub, lastSend: map[int64]time.Time{}}
}

type MessageDTO struct {
	ID         int64  `json:"id"`
	Scope      string `json:"scope"` // session / lesson
	SessionID  *int64 `json:"session_id"`
	LessonID   *int64 `json:"lesson_id"`
	SenderID   int64  `json:"sender_id"`
	SenderName string `json:"sender_name"`
	SenderRole string `json:"sender_role"`
	Type       string `json:"type"`
	Content    string `json:"content"`
	FileID     *int64 `json:"file_id"`
	ParentID   *int64 `json:"parent_id"`
	ParentName string `json:"parent_name,omitempty"`
	LikeCount  int    `json:"like_count"`
	Liked      bool   `json:"liked"`
	IsQuestion int    `json:"is_question"`
	Resolved   int    `json:"resolved"`
	Anonymous  int    `json:"anonymous"`
	Pinned     int    `json:"pinned"`
	CreatedAt  string `json:"created_at"`
}

// SendInput 发送消息入参（两种作用域共用）。
type SendInput struct {
	Type       string `json:"type"`
	Content    string `json:"content"`
	FileID     *int64 `json:"file_id"`
	ParentID   *int64 `json:"parent_id"`
	IsQuestion bool   `json:"is_question"`
	Anonymous  bool   `json:"anonymous"`
}

// ---------- 权限 ----------

func (s *Service) canAccessSession(userID int64, role string, sess *model.ClassSession) error {
	if role == "admin" {
		return ErrForbidden
	}
	if role == "teacher" {
		if sess.TeacherUserID != userID {
			return ErrForbidden
		}
		return nil
	}
	if role != "student" {
		return ErrForbidden
	}
	var prof model.StudentProfile
	if err := s.DB.First(&prof, "user_id = ?", userID).Error; err != nil {
		return ErrForbidden
	}
	if prof.ClassID != sess.ClassID {
		return ErrForbidden
	}
	return nil
}

// canAccessLesson 教师须是本课授课人；学生须课表中选了这门课（同学期同时段同名课程）。
func (s *Service) canAccessLesson(userID int64, role string, ll *model.LiveLesson) error {
	if role == "admin" {
		return ErrForbidden
	}
	if role == "teacher" {
		if ll.TeacherUserID == 0 {
			return ErrForbidden
		}
		if ll.TeacherUserID != userID {
			return ErrForbidden
		}
		return nil
	}
	if role != "student" {
		return ErrForbidden
	}
	var n int64
	s.DB.Model(&model.TimetableEntry{}).
		Where("user_id = ? AND semester = ? AND weekday = ? AND start_hm = ? AND course_name = ?",
			userID, timetable.GuessSemester(time.Now()), ll.Weekday, ll.StartHM, ll.CourseName).
		Count(&n)
	if n == 0 {
		return ErrForbidden
	}
	return nil
}

func (s *Service) session(id int64) (*model.ClassSession, error) {
	var sess model.ClassSession
	if err := s.DB.First(&sess, id).Error; err != nil {
		return nil, ErrNotFound
	}
	return &sess, nil
}

func (s *Service) lesson(id int64) (*model.LiveLesson, error) {
	var ll model.LiveLesson
	if err := s.DB.First(&ll, id).Error; err != nil {
		return nil, ErrNotFound
	}
	return &ll, nil
}

// ---------- 查询 ----------

func (s *Service) List(userID int64, role string, scope string, id int64) ([]MessageDTO, error) {
	switch scope {
	case "lesson":
		ll, err := s.lesson(id)
		if err != nil {
			return nil, err
		}
		if err := s.canAccessLesson(userID, role, ll); err != nil {
			return nil, err
		}
		return s.listBy(userID, "lesson_id = ?", id)
	default:
		sess, err := s.session(id)
		if err != nil {
			return nil, err
		}
		if err := s.canAccessSession(userID, role, sess); err != nil {
			return nil, err
		}
		return s.listBy(userID, "session_id = ?", id)
	}
}

func (s *Service) listBy(userID int64, cond string, id int64) ([]MessageDTO, error) {
	var rows []model.DiscussMessage
	if err := s.DB.Where(cond, id).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	liked := map[int64]bool{}
	var likes []model.DiscussLike
	if err := s.DB.Where("user_id = ?", userID).Find(&likes).Error; err == nil {
		for _, l := range likes {
			liked[l.MessageID] = true
		}
	}
	out := make([]MessageDTO, 0, len(rows))
	for i := range rows {
		dto := s.toDTO(&rows[i], userID)
		dto.Liked = liked[rows[i].ID]
		s.fillParent(&rows[i], &dto)
		out = append(out, dto)
	}
	return out, nil
}

func (s *Service) fillParent(msg *model.DiscussMessage, dto *MessageDTO) {
	if msg.ParentID == nil {
		return
	}
	var parent model.DiscussMessage
	if err := s.DB.First(&parent, *msg.ParentID).Error; err != nil {
		return
	}
	var pu model.User
	_ = s.DB.First(&pu, parent.SenderUserID).Error
	dto.ParentName = pu.Name
	if parent.Anonymous == 1 {
		dto.ParentName = "匿名同学"
	}
}

// ---------- 发送 ----------

func (s *Service) Send(userID int64, role string, scope string, id int64, in SendInput) (*MessageDTO, error) {
	if role != "student" && role != "teacher" {
		return nil, ErrForbidden
	}
	msg := model.DiscussMessage{SenderUserID: userID, Type: in.Type}
	var hub *Hub
	switch scope {
	case "lesson":
		ll, err := s.lesson(id)
		if err != nil {
			return nil, err
		}
		if err := s.canAccessLesson(userID, role, ll); err != nil {
			return nil, err
		}
		// 课上弹幕与课后讨论共用课表课堂；关闭后仍可发讨论。
		lid := id
		msg.LessonID = &lid
		hub = s.LessonHub
	default:
		sess, err := s.session(id)
		if err != nil {
			return nil, err
		}
		if err := s.canAccessSession(userID, role, sess); err != nil {
			return nil, err
		}
		if sess.Status != "ongoing" {
			return nil, ErrNoSession
		}
		sid := id
		msg.SessionID = &sid
		hub = s.Hub
	}
	if in.ParentID != nil && *in.ParentID > 0 {
		var parent model.DiscussMessage
		if err := s.DB.First(&parent, *in.ParentID).Error; err != nil {
			return nil, ErrNotFound
		}
		if (msg.SessionID == nil) != (parent.SessionID == nil) ||
			(msg.SessionID != nil && *msg.SessionID != *parent.SessionID) ||
			(msg.LessonID != nil && *msg.LessonID != *parent.LessonID) {
			return nil, ErrNotFound
		}
		msg.ParentID = in.ParentID
	}
	switch in.Type {
	case "text":
		content := strings.TrimSpace(in.Content)
		n := utf8.RuneCountInString(content)
		if n < 1 || n > 500 {
			return nil, ErrBadText
		}
		msg.Content = content
	case "image":
		if in.FileID == nil || *in.FileID == 0 {
			return nil, ErrBadFile
		}
		var f model.UploadFile
		if err := s.DB.First(&f, *in.FileID).Error; err != nil || f.UploaderID != userID {
			return nil, ErrBadFile
		}
		msg.FileID = in.FileID
	default:
		return nil, ErrBadText
	}
	// 提问语义：学生可标记提问与匿名；教师消息不匿名。
	if in.IsQuestion && in.Type == "text" {
		msg.IsQuestion = 1
	}
	if in.Anonymous && role == "student" && in.Type == "text" {
		msg.Anonymous = 1
	}
	if err := s.throttle(userID, role); err != nil {
		return nil, err
	}
	if err := s.DB.Create(&msg).Error; err != nil {
		return nil, err
	}
	dto := s.toDTO(&msg, userID)
	s.fillParent(&msg, &dto)
	s.publish(hub, id, "discuss.message", &dto)
	return &dto, nil
}

// throttle 学生发言限流：每 2 秒最多一条，防止弹幕刷屏。
func (s *Service) throttle(userID int64, role string) error {
	if role != "student" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if last, ok := s.lastSend[userID]; ok && now.Sub(last) < sendInterval {
		return ErrTooFast
	}
	s.lastSend[userID] = now
	return nil
}

// ---------- 点赞 / 提问标记 ----------

func (s *Service) ToggleLike(userID int64, role string, messageID int64) (*MessageDTO, error) {
	var msg model.DiscussMessage
	if err := s.DB.First(&msg, messageID).Error; err != nil {
		return nil, ErrNotFound
	}
	if err := s.checkMsgScope(userID, role, &msg); err != nil {
		return nil, err
	}
	var existing model.DiscussLike
	err := s.DB.Where("message_id = ? AND user_id = ?", messageID, userID).First(&existing).Error
	if err == nil {
		if err := s.DB.Delete(&existing).Error; err != nil {
			return nil, err
		}
		s.DB.Model(&msg).Update("like_count", gorm.Expr("like_count - 1"))
	} else {
		if err := s.DB.Create(&model.DiscussLike{MessageID: messageID, UserID: userID}).Error; err != nil {
			return nil, err
		}
		s.DB.Model(&msg).Update("like_count", gorm.Expr("like_count + 1"))
	}
	s.DB.First(&msg, messageID)
	dto := s.toDTO(&msg, userID)
	dto.Liked = err != nil
	s.fillParent(&msg, &dto)
	s.publishMsgScope(&msg, "discuss.like", &dto)
	return &dto, nil
}

// SetFlag 教师对消息的操作：resolve（标记提问已答）/ pin（置顶）。
func (s *Service) SetFlag(teacherID int64, messageID int64, action string) (*MessageDTO, error) {
	if action != "resolve" && action != "pin" {
		return nil, ErrBadText
	}
	var msg model.DiscussMessage
	if err := s.DB.First(&msg, messageID).Error; err != nil {
		return nil, ErrNotFound
	}
	if err := s.checkMsgScope(teacherID, "teacher", &msg); err != nil {
		return nil, err
	}
	col := "resolved"
	if action == "pin" {
		col = "pinned"
	}
	val := 1
	if col == "resolved" && msg.Resolved == 1 || col == "pinned" && msg.Pinned == 1 {
		val = 0
	}
	if err := s.DB.Model(&msg).Update(col, val).Error; err != nil {
		return nil, err
	}
	s.DB.First(&msg, messageID)
	dto := s.toDTO(&msg, teacherID)
	s.fillParent(&msg, &dto)
	s.publishMsgScope(&msg, "discuss.update", &dto)
	return &dto, nil
}

// checkMsgScope 按消息自身归属校验访问权。
func (s *Service) checkMsgScope(userID int64, role string, msg *model.DiscussMessage) error {
	if msg.LessonID != nil {
		ll, err := s.lesson(*msg.LessonID)
		if err != nil {
			return err
		}
		return s.canAccessLesson(userID, role, ll)
	}
	sess, err := s.session(*msg.SessionID)
	if err != nil {
		return err
	}
	return s.canAccessSession(userID, role, sess)
}

func (s *Service) publishMsgScope(msg *model.DiscussMessage, event string, dto *MessageDTO) {
	if msg.LessonID != nil {
		s.publish(s.LessonHub, *msg.LessonID, event, dto)
		return
	}
	if msg.SessionID != nil {
		s.publish(s.Hub, *msg.SessionID, event, dto)
	}
}

func (s *Service) publish(hub *Hub, room int64, event string, dto *MessageDTO) {
	if hub == nil {
		return
	}
	raw, err := json.Marshal(map[string]any{"event": event, "data": dto})
	if err != nil {
		return
	}
	hub.Publish(room, raw)
}

// ---------- 文件 ----------

func (s *Service) SaveUpload(userID int64, role string, filename string, size int64, r io.Reader) (*model.UploadFile, error) {
	if role != "student" && role != "teacher" {
		return nil, ErrForbidden
	}
	if size > maxUpload {
		return nil, ErrBadFile
	}
	raw, err := io.ReadAll(io.LimitReader(r, maxUpload+1))
	if err != nil {
		return nil, ErrBadFile
	}
	if int64(len(raw)) > maxUpload {
		return nil, ErrBadFile
	}
	mime := http.DetectContentType(raw)
	if mime != "image/jpeg" && mime != "image/png" && mime != "image/webp" {
		ext := strings.ToLower(filepath.Ext(filename))
		switch ext {
		case ".jpg", ".jpeg":
			mime = "image/jpeg"
		case ".png":
			mime = "image/png"
		case ".webp":
			mime = "image/webp"
		case ".pdf":
			mime = "application/pdf"
		case ".doc", ".docx", ".ppt", ".pptx", ".txt":
			mime = "application/octet-stream"
		default:
			return nil, ErrBadFile
		}
		imageExt := ext == ".webp" || ext == ".png" || ext == ".jpg" || ext == ".jpeg"
		docExt := ext == ".pdf" || ext == ".doc" || ext == ".docx" || ext == ".ppt" || ext == ".pptx" || ext == ".txt"
		if http.DetectContentType(raw) != mime && !imageExt && !docExt {
			return nil, ErrBadFile
		}
	}
	if err := os.MkdirAll(s.UploadDir, 0o755); err != nil {
		return nil, err
	}
	name := uuid.NewString() + filepath.Ext(filename)
	path := filepath.Join(s.UploadDir, name)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return nil, err
	}
	rec := model.UploadFile{UploaderID: userID, Mime: mime, Size: len(raw), StoragePath: path, OriginalName: filepath.Base(filename)}
	if err := s.DB.Create(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) OpenFile(userID int64, role string, fileID int64) (*model.UploadFile, error) {
	var f model.UploadFile
	if err := s.DB.First(&f, fileID).Error; err != nil {
		return nil, ErrNotFound
	}
	var msg model.DiscussMessage
	if err := s.DB.Where("file_id = ?", fileID).First(&msg).Error; err != nil {
		var note model.Note
		if s.DB.Where("file_id = ?", fileID).First(&note).Error == nil {
			if note.AuthorUserID == userID || note.Visibility == "class" {
				return &f, nil
			}
		}
		if f.UploaderID != userID {
			return nil, ErrForbidden
		}
		return &f, nil
	}
	if err := s.checkMsgScope(userID, role, &msg); err != nil {
		return nil, err
	}
	return &f, nil
}

// ---------- DTO ----------

// toDTO 匿名消息对非本人一律显示「匿名同学」；落库保留真实发送者便于审计。
func (s *Service) toDTO(msg *model.DiscussMessage, viewerID int64) MessageDTO {
	var user model.User
	_ = s.DB.First(&user, msg.SenderUserID).Error
	name := user.Name
	if msg.Anonymous == 1 && viewerID != msg.SenderUserID {
		name = "匿名同学"
	}
	scope := "session"
	if msg.LessonID != nil {
		scope = "lesson"
	}
	return MessageDTO{
		ID: msg.ID, Scope: scope, SessionID: msg.SessionID, LessonID: msg.LessonID,
		SenderID: msg.SenderUserID, SenderName: name, SenderRole: user.Role, Type: msg.Type,
		Content: msg.Content, FileID: msg.FileID, ParentID: msg.ParentID,
		LikeCount: msg.LikeCount, IsQuestion: msg.IsQuestion, Resolved: msg.Resolved,
		Anonymous: msg.Anonymous, Pinned: msg.Pinned,
		CreatedAt: msg.CreatedAt.Format(time.RFC3339),
	}
}
