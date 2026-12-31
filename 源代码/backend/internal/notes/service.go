// Package notes 课堂笔记共享：
//
//   - 学生按课写笔记，默认私有；可一键共享到班级（选课同学与教师可见）；
//   - 点赞、教师置顶/标精选；按课程筛选与关键词检索。
package notes

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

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

type NoteIn struct {
	LessonID   *int64 `json:"lesson_id"`
	CourseName string `json:"course_name"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	FileID     *int64 `json:"file_id"`
	Visibility string `json:"visibility"` // private / class
}

type NoteDTO struct {
	ID           int64     `json:"id"`
	LessonID     *int64    `json:"lesson_id"`
	CourseName   string    `json:"course_name"`
	AuthorUserID int64     `json:"author_user_id"`
	AuthorName   string    `json:"author_name"`
	AuthorNo     string    `json:"author_no,omitempty"` // 学号（教师视图）
	Title        string    `json:"title"`
	Content      string    `json:"content"`
	FileID       *int64    `json:"file_id"`
	FileMime     string    `json:"file_mime,omitempty"`
	FileName     string    `json:"file_name,omitempty"`
	Visibility   string    `json:"visibility"`
	Pinned       int       `json:"pinned"`
	LikeCount    int       `json:"like_count"`
	Liked        bool      `json:"liked"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ---------- 学生侧 ----------

// ListMine 我的笔记（含私有）。
func (s *Service) ListMine(userID int64) ([]NoteDTO, error) {
	var rows []model.Note
	if err := s.DB.Where("author_user_id = ?", userID).
		Order("pinned DESC, updated_at DESC").Limit(200).Find(&rows).Error; err != nil {
		return nil, err
	}
	return s.toDTOs(rows, userID, true), nil
}

// ListShared 共享笔记：学生只能看到自己选了的课（课表匹配）；
// course 为空时返回全部可见课程，keyword 按标题模糊检索。
func (s *Service) ListShared(userID int64, role string, course, keyword string) ([]NoteDTO, error) {
	q := s.DB.Model(&model.Note{}).Where("visibility = ? AND deleted_at IS NULL", "class")
	if keyword != "" {
		q = q.Where("title LIKE ?", "%"+keyword+"%")
	}
	var rows []model.Note
	if err := q.Order("pinned DESC, like_count DESC, updated_at DESC").Limit(200).Find(&rows).Error; err != nil {
		return nil, err
	}
	var courses map[string]struct{}
	if role == "student" {
		courses = s.myCourses(userID)
	}
	filtered := make([]model.Note, 0, len(rows))
	for _, r := range rows {
		if course != "" && r.CourseName != course {
			continue
		}
		if courses != nil {
			if _, ok := courses[r.CourseName]; !ok {
				continue
			}
		}
		filtered = append(filtered, r)
	}
	return s.toDTOs(filtered, userID, role == "teacher"), nil
}

// myCourses 学生本学期课表里的课程名集合。
func (s *Service) myCourses(userID int64) map[string]struct{} {
	set := map[string]struct{}{}
	var rows []model.TimetableEntry
	s.DB.Select("DISTINCT course_name").Where("user_id = ? AND semester = ?",
		userID, timetable.GuessSemester(time.Now())).Find(&rows)
	for _, r := range rows {
		set[r.CourseName] = struct{}{}
	}
	return set
}

// Create 写笔记（学生/教师均可）。
func (s *Service) Create(userID int64, role string, in NoteIn) (*NoteDTO, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" || utf8.RuneCountInString(title) > 128 {
		return nil, ErrBadInput
	}
	if utf8.RuneCountInString(in.Content) > 20000 {
		return nil, ErrBadInput
	}
	if strings.TrimSpace(in.Content) == "" && (in.FileID == nil || *in.FileID == 0) {
		return nil, ErrBadInput
	}
	if in.FileID != nil && *in.FileID > 0 {
		var f model.UploadFile
		if err := s.DB.First(&f, *in.FileID).Error; err != nil || f.UploaderID != userID {
			return nil, ErrForbidden
		}
	}
	note := model.Note{AuthorUserID: userID, Title: title, Content: in.Content, FileID: in.FileID}
	if in.LessonID != nil && *in.LessonID > 0 {
		var ll model.LiveLesson
		if err := s.DB.First(&ll, *in.LessonID).Error; err != nil {
			return nil, ErrNotFound
		}
		if role == "teacher" && ll.TeacherUserID != userID {
			return nil, ErrForbidden
		}
		note.LessonID = in.LessonID
		note.CourseName = ll.CourseName
	} else {
		note.CourseName = strings.TrimSpace(in.CourseName)
		if note.CourseName == "" {
			return nil, ErrBadInput
		}
	}
	if in.Visibility == "class" {
		note.Visibility = "class"
	} else {
		note.Visibility = "private"
	}
	if err := s.DB.Create(&note).Error; err != nil {
		return nil, err
	}
	dto := s.toDTO(&note, false)
	return &dto, nil
}

// Update 作者改笔记。
func (s *Service) Update(userID int64, id int64, in NoteIn) (*NoteDTO, error) {
	var note model.Note
	if err := s.DB.First(&note, id).Error; err != nil {
		return nil, ErrNotFound
	}
	if note.AuthorUserID != userID {
		return nil, ErrForbidden
	}
	if title := strings.TrimSpace(in.Title); title != "" {
		note.Title = title
	}
	if in.Content != "" {
		note.Content = in.Content
	}
	if in.Visibility == "class" || in.Visibility == "private" {
		note.Visibility = in.Visibility
	}
	if in.FileID != nil && *in.FileID > 0 {
		var f model.UploadFile
		if err := s.DB.First(&f, *in.FileID).Error; err != nil || f.UploaderID != userID {
			return nil, ErrForbidden
		}
		note.FileID = in.FileID
	}
	if err := s.DB.Save(&note).Error; err != nil {
		return nil, err
	}
	dto := s.toDTO(&note, false)
	return &dto, nil
}

// Delete 软删除自己的笔记。
func (s *Service) Delete(userID, id int64) error {
	var note model.Note
	if err := s.DB.First(&note, id).Error; err != nil {
		return ErrNotFound
	}
	if note.AuthorUserID != userID {
		return ErrForbidden
	}
	return s.DB.Delete(&note).Error
}

// Get 查看笔记详情：作者、共享可见者、教师可看。
func (s *Service) Get(userID int64, role string, id int64) (*NoteDTO, error) {
	var note model.Note
	if err := s.DB.First(&note, id).Error; err != nil {
		return nil, ErrNotFound
	}
	if note.AuthorUserID != userID && note.Visibility != "class" {
		return nil, ErrForbidden
	}
	if note.Visibility == "class" && note.AuthorUserID != userID && role == "student" {
		if _, ok := s.myCourses(userID)[note.CourseName]; !ok {
			return nil, ErrForbidden
		}
	}
	dto := s.toDTO(&note, role == "teacher")
	return &dto, nil
}

// ---------- 互动 ----------

func (s *Service) ToggleLike(userID int64, id int64) (*NoteDTO, error) {
	var note model.Note
	if err := s.DB.First(&note, id).Error; err != nil {
		return nil, ErrNotFound
	}
	var existing model.NoteLike
	err := s.DB.Where("note_id = ? AND user_id = ?", id, userID).First(&existing).Error
	if err == nil {
		if err := s.DB.Delete(&existing).Error; err != nil {
			return nil, err
		}
		s.DB.Model(&note).Update("like_count", gorm.Expr("like_count - 1"))
	} else {
		if err := s.DB.Create(&model.NoteLike{NoteID: id, UserID: userID}).Error; err != nil {
			return nil, err
		}
		s.DB.Model(&note).Update("like_count", gorm.Expr("like_count + 1"))
	}
	s.DB.First(&note, id)
	dto := s.toDTO(&note, false)
	dto.Liked = err != nil
	return &dto, nil
}

// SetPin 教师置顶/取消（精选笔记）。
func (s *Service) SetPin(teacherID, id int64, pinned bool) (*NoteDTO, error) {
	var note model.Note
	if err := s.DB.First(&note, id).Error; err != nil {
		return nil, ErrNotFound
	}
	val := 0
	if pinned {
		val = 1
	}
	if err := s.DB.Model(&note).Update("pinned", val).Error; err != nil {
		return nil, err
	}
	s.DB.First(&note, id)
	dto := s.toDTO(&note, true)
	return &dto, nil
}

func (s *Service) toDTOs(rows []model.Note, userID int64, teacherView bool) []NoteDTO {
	out := make([]NoteDTO, 0, len(rows))
	liked := map[int64]bool{}
	var likes []model.NoteLike
	if s.DB.Where("user_id = ?", userID).Find(&likes).Error == nil {
		for _, l := range likes {
			liked[l.NoteID] = true
		}
	}
	for _, r := range rows {
		dto := s.toDTO(&r, teacherView)
		dto.Liked = liked[r.ID]
		out = append(out, dto)
	}
	return out
}

func (s *Service) toDTO(note *model.Note, teacherView bool) NoteDTO {
	var u model.User
	_ = s.DB.First(&u, note.AuthorUserID).Error
	dto := NoteDTO{
		ID: note.ID, LessonID: note.LessonID, CourseName: note.CourseName,
		AuthorUserID: note.AuthorUserID, AuthorName: u.Name,
		Title: note.Title, Content: note.Content, FileID: note.FileID,
		FileMime: s.fileMime(note.FileID), FileName: s.fileName(note.FileID),
		Visibility: note.Visibility, Pinned: note.Pinned,
		LikeCount: note.LikeCount, CreatedAt: note.CreatedAt, UpdatedAt: note.UpdatedAt,
	}
	if teacherView {
		var p model.StudentProfile
		if s.DB.First(&p, "user_id = ?", note.AuthorUserID).Error == nil {
			dto.AuthorNo = p.StudentNo
		}
	}
	return dto
}

func (s *Service) fileMime(id *int64) string {
	f, ok := s.upload(id)
	if !ok {
		return ""
	}
	return f.Mime
}

func (s *Service) fileName(id *int64) string {
	f, ok := s.upload(id)
	if !ok {
		return ""
	}
	if name := strings.TrimSpace(f.OriginalName); name != "" && name != "." {
		return filepath.Base(name)
	}
	ext := filepath.Ext(f.StoragePath)
	if ext == "" {
		return "附件"
	}
	return "附件" + ext
}

func (s *Service) upload(id *int64) (model.UploadFile, bool) {
	if id == nil || *id == 0 {
		return model.UploadFile{}, false
	}
	var f model.UploadFile
	if s.DB.First(&f, *id).Error != nil {
		return model.UploadFile{}, false
	}
	return f, true
}
