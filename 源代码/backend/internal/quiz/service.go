// Package quiz 随堂测验/课堂练习：
//
//   - 教师当堂建卷（单选/多选/判断，支持主观题占位），发布后推送给选课学生；
//   - 学生限时答题、一次交卷，客观题即时判分；
//   - 教师查看每题正确率、成绩分布并导出 Excel；测验均分可触发学情预警。
package quiz

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"classmonitor/internal/live"
	"classmonitor/internal/model"
	"classmonitor/internal/notify"
	"classmonitor/internal/pkg/vclock"

	"gorm.io/gorm"
)

// endGrace 收卷宽限：超过时长后再宽限 60 秒才置 ended（网络延迟兜底）。
const endGrace = 60 * time.Second

var (
	ErrForbidden  = errors.New("forbidden")
	ErrNotFound   = errors.New("not found")
	ErrBadPaper   = errors.New("bad paper")
	ErrNotLive    = errors.New("quiz not live")
	ErrSubmitted  = errors.New("already submitted")
	ErrNotRoster  = errors.New("not in roster")
)

type Service struct {
	DB   *gorm.DB
	Hub  *notify.Hub
	Live *live.Service
	// OnQuizEnded 测验收卷后回调（测验低分预警挂载点）。
	OnQuizEnded func(quizID int64)
}

// ---------- 建卷与发布 ----------

type QuestionIn struct {
	Type    string   `json:"type"` // single / multi / judge / short
	Stem    string   `json:"stem"`
	Options []string `json:"options"`
	Answer  string   `json:"answer"` // 选项下标："0" / "0,2"；判断 "0"/"1"；主观题为空
	Score   float64  `json:"score"`
}

type QuizIn struct {
	LessonID    int64        `json:"lesson_id"`
	Title       string       `json:"title"`
	DurationSec int          `json:"duration_sec"`
	Publish     bool         `json:"publish"` // true=保存并立即发布
	Questions   []QuestionIn `json:"questions"`
}

func (s *Service) Create(teacherID int64, in QuizIn) (*QuizDTO, error) {
	var ll model.LiveLesson
	if err := s.DB.First(&ll, in.LessonID).Error; err != nil {
		return nil, ErrNotFound
	}
	if ll.TeacherUserID != teacherID {
		return nil, ErrForbidden
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || len(in.Questions) == 0 || len(in.Questions) > 50 {
		return nil, ErrBadPaper
	}
	if in.DurationSec < 30 {
		in.DurationSec = 30
	}
	if in.DurationSec > 3600 {
		in.DurationSec = 3600
	}
	quiz := model.Quiz{
		LessonID: ll.ID, TeacherUserID: teacherID, Title: title,
		DurationSec: in.DurationSec, Status: "draft",
	}
	full := 0.0
	questions := make([]model.QuizQuestion, 0, len(in.Questions))
	for i, q := range in.Questions {
		if err := validateQuestion(q); err != nil {
			return nil, err
		}
		opts, _ := json.Marshal(q.Options)
		row := model.QuizQuestion{
			Seq: i + 1, Type: q.Type, Stem: strings.TrimSpace(q.Stem),
			Options: string(opts), Answer: q.Answer,
		}
		if q.Score > 0 {
			row.Score = q.Score
		} else {
			row.Score = 1
		}
		if q.Type != "short" {
			full += row.Score
		}
		questions = append(questions, row)
	}
	quiz.FullScore = full
	quiz.QuestionCount = len(questions)
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&quiz).Error; err != nil {
			return err
		}
		for i := range questions {
			questions[i].QuizID = quiz.ID
		}
		return tx.Create(&questions).Error
	})
	if err != nil {
		return nil, err
	}
	if in.Publish {
		if err := s.publish(teacherID, &quiz); err != nil {
			return &QuizDTO{ID: quiz.ID, Status: quiz.Status}, err
		}
	}
	return s.detail(teacherID, quiz.ID)
}

func validateQuestion(q QuestionIn) error {
	stem := strings.TrimSpace(q.Stem)
	if stem == "" || len([]rune(stem)) > 1000 {
		return fmt.Errorf("%w: 题干不能为空", ErrBadPaper)
	}
	switch q.Type {
	case "single":
		if len(q.Options) < 2 {
			return fmt.Errorf("%w: 单选题至少两个选项", ErrBadPaper)
		}
		if _, err := strconv.Atoi(q.Answer); err != nil || parseInt(q.Answer) >= len(q.Options) {
			return fmt.Errorf("%w: 单选题答案应为选项下标", ErrBadPaper)
		}
	case "multi":
		if len(q.Options) < 3 {
			return fmt.Errorf("%w: 多选题至少三个选项", ErrBadPaper)
		}
		parts := strings.Split(q.Answer, ",")
		if len(parts) < 2 {
			return fmt.Errorf("%w: 多选题答案至少两个下标", ErrBadPaper)
		}
		for _, p := range parts {
			if _, err := strconv.Atoi(strings.TrimSpace(p)); err != nil {
				return fmt.Errorf("%w: 多选题答案格式非法", ErrBadPaper)
			}
		}
	case "judge":
		if q.Answer != "0" && q.Answer != "1" {
			return fmt.Errorf("%w: 判断题答案应为 0/1", ErrBadPaper)
		}
	case "short":
		// 主观题暂不判分
	default:
		return fmt.Errorf("%w: 题型 %s 不支持", ErrBadPaper, q.Type)
	}
	return nil
}

// Publish 发布测验并推送提醒。
func (s *Service) Publish(teacherID, quizID int64) (*QuizDTO, error) {
	var quiz model.Quiz
	if err := s.DB.First(&quiz, quizID).Error; err != nil {
		return nil, ErrNotFound
	}
	if quiz.TeacherUserID != teacherID {
		return nil, ErrForbidden
	}
	if err := s.publish(teacherID, &quiz); err != nil {
		return nil, err
	}
	return s.detail(teacherID, quizID)
}

func (s *Service) publish(teacherID int64, quiz *model.Quiz) error {
	if quiz.Status != "draft" {
		return ErrNotLive
	}
	var ll model.LiveLesson
	if err := s.DB.First(&ll, quiz.LessonID).Error; err != nil {
		return ErrNotFound
	}
	if ll.Status == "closed" {
		return ErrNotLive
	}
	now := vclock.Now()
	quiz.Status = "published"
	quiz.PublishedAt = &now
	if err := s.DB.Save(quiz).Error; err != nil {
		return err
	}
	if s.Hub != nil {
		ids := s.rosterIDs(&ll)
		if len(ids) > 0 {
			payload, _ := json.Marshal(map[string]any{
				"type": "quiz_start", "quiz_id": quiz.ID, "lesson_id": ll.ID,
				"course_name": ll.CourseName, "title": quiz.Title,
				"duration_sec": quiz.DurationSec,
				"deadline": now.Add(time.Duration(quiz.DurationSec) * time.Second).Format(time.RFC3339),
			})
			s.Hub.SendMany(ids, payload)
		}
	}
	return nil
}

func (s *Service) rosterIDs(ll *model.LiveLesson) []int64 {
	if s.Live != nil {
		return s.Live.RosterIDs(ll)
	}
	return nil
}

// ensureEnded 惰性收卷：超时自动置 ended 并触发回调（一次）。
func (s *Service) ensureEnded(quiz *model.Quiz) {
	if quiz.Status != "published" || quiz.PublishedAt == nil {
		return
	}
	deadline := quiz.PublishedAt.Add(time.Duration(quiz.DurationSec)*time.Second + endGrace)
	if vclock.Now().After(deadline) {
		quiz.Status = "ended"
		if err := s.DB.Save(quiz).Error; err == nil && s.OnQuizEnded != nil {
			go s.OnQuizEnded(quiz.ID)
		}
	}
}

func (s *Service) deadline(quiz *model.Quiz) time.Time {
	if quiz.PublishedAt == nil {
		return time.Time{}
	}
	return quiz.PublishedAt.Add(time.Duration(quiz.DurationSec) * time.Second)
}

// ---------- 教师查询 ----------

type QuizDTO struct {
	ID             int64            `json:"id"`
	LessonID       int64            `json:"lesson_id"`
	CourseName     string           `json:"course_name"`
	LessonDate     string           `json:"lesson_date"`
	Title          string           `json:"title"`
	Status         string           `json:"status"`
	DurationSec    int              `json:"duration_sec"`
	FullScore      float64          `json:"full_score"`
	QuestionCount  int              `json:"question_count"`
	PublishedAt    string           `json:"published_at,omitempty"`
	Deadline       string           `json:"deadline,omitempty"`
	SecondsLeft    int              `json:"seconds_left"`
	SubmittedCount int              `json:"submitted_count"`
	RosterCount    int              `json:"roster_count"`
	AvgScore       *float64         `json:"avg_score"`
	AvgPercent     *float64         `json:"avg_percent"`
	Questions      []QuestionDTO    `json:"questions,omitempty"`
	QuestionStats  []QuestionStat   `json:"question_stats,omitempty"`
	Submissions    []SubmissionRow  `json:"submissions,omitempty"`
}

type QuestionDTO struct {
	ID      int64    `json:"id"`
	Seq     int      `json:"seq"`
	Type    string   `json:"type"`
	Stem    string   `json:"stem"`
	Options []string `json:"options"`
	Answer  string   `json:"answer,omitempty"` // 仅教师可见
	Score   float64  `json:"score"`
}

type QuestionStat struct {
	Seq         int     `json:"seq"`
	Type        string  `json:"type"`
	AnswerCount int     `json:"answer_count"`
	CorrectRate float64 `json:"correct_rate"` // 0-100
	AvgScore    float64 `json:"avg_score"`
}

type SubmissionRow struct {
	StudentUserID int64   `json:"student_user_id"`
	Name          string  `json:"name"`
	StudentNo     string  `json:"student_no"`
	Score         float64 `json:"score"`
	Percent       float64 `json:"percent"`
	SubmittedAt   string  `json:"submitted_at"`
}

func (s *Service) List(teacherID int64) ([]QuizDTO, error) {
	var quizzes []model.Quiz
	if err := s.DB.Where("teacher_user_id = ?", teacherID).
		Order("id DESC").Limit(100).Find(&quizzes).Error; err != nil {
		return nil, err
	}
	out := make([]QuizDTO, 0, len(quizzes))
	for i := range quizzes {
		dto, err := s.summary(&quizzes[i])
		if err != nil {
			continue
		}
		out = append(out, *dto)
	}
	return out, nil
}

func (s *Service) summary(quiz *model.Quiz) (*QuizDTO, error) {
	var ll model.LiveLesson
	if err := s.DB.First(&ll, quiz.LessonID).Error; err != nil {
		return nil, ErrNotFound
	}
	s.ensureEnded(quiz)
	dto := &QuizDTO{
		ID: quiz.ID, LessonID: quiz.LessonID, CourseName: ll.CourseName,
		LessonDate: ll.Date, Title: quiz.Title, Status: quiz.Status,
		DurationSec: quiz.DurationSec, FullScore: quiz.FullScore,
		QuestionCount: quiz.QuestionCount, RosterCount: len(s.rosterIDs(&ll)),
	}
	if quiz.PublishedAt != nil {
		dto.PublishedAt = quiz.PublishedAt.Format(time.RFC3339)
		dto.Deadline = s.deadline(quiz).Format(time.RFC3339)
	}
	var subs []model.QuizSubmission
	s.DB.Where("quiz_id = ?", quiz.ID).Find(&subs)
	dto.SubmittedCount = len(subs)
	if len(subs) > 0 && quiz.FullScore > 0 {
		sum := 0.0
		graded := 0
		for _, sub := range subs {
			if sub.Score != nil {
				sum += *sub.Score
				graded++
			}
		}
		if graded > 0 {
			avg := round2(sum / float64(graded))
			pct := round2(avg / quiz.FullScore * 100)
			dto.AvgScore = &avg
			dto.AvgPercent = &pct
		}
	}
	return dto, nil
}

// Detail 教师查看测验详情（含答案、逐题正确率、成绩单）。
func (s *Service) detail(teacherID, quizID int64) (*QuizDTO, error) {
	var quiz model.Quiz
	if err := s.DB.First(&quiz, quizID).Error; err != nil {
		return nil, ErrNotFound
	}
	if quiz.TeacherUserID != teacherID {
		return nil, ErrForbidden
	}
	dto, err := s.summary(&quiz)
	if err != nil {
		return nil, err
	}
	var questions []model.QuizQuestion
	s.DB.Where("quiz_id = ?", quizID).Order("seq ASC").Find(&questions)
	dto.Questions = make([]QuestionDTO, 0, len(questions))
	for _, q := range questions {
		opts := []string{}
		_ = json.Unmarshal([]byte(q.Options), &opts)
		if q.Type == "judge" && len(opts) == 0 {
			opts = []string{"正确", "错误"}
		}
		dto.Questions = append(dto.Questions, QuestionDTO{
			ID: q.ID, Seq: q.Seq, Type: q.Type, Stem: q.Stem,
			Options: opts, Answer: q.Answer, Score: q.Score,
		})
	}
	// 逐题统计
	qmap := map[int64]int{}
	for i, q := range questions {
		qmap[q.ID] = i
	}
	dto.QuestionStats = make([]QuestionStat, len(questions))
	for i := range dto.QuestionStats {
		dto.QuestionStats[i] = QuestionStat{Seq: questions[i].Seq, Type: questions[i].Type}
	}
	type qAgg struct {
		answered int
		correct  int
		sum      float64
	}
	aggs := make([]qAgg, len(questions))
	var subs []model.QuizSubmission
	s.DB.Where("quiz_id = ?", quizID).Order("id ASC").Find(&subs)
	dto.Submissions = make([]SubmissionRow, 0, len(subs))
	for _, sub := range subs {
		row := SubmissionRow{StudentUserID: sub.StudentUserID, SubmittedAt: sub.SubmittedAt.Format(time.RFC3339)}
		var u model.User
		if s.DB.First(&u, sub.StudentUserID).Error == nil {
			row.Name = u.Name
		}
		var p model.StudentProfile
		if s.DB.First(&p, "user_id = ?", sub.StudentUserID).Error == nil {
			row.StudentNo = p.StudentNo
		}
		if sub.Score != nil {
			row.Score = *sub.Score
			if quiz.FullScore > 0 {
				row.Percent = round2(*sub.Score / quiz.FullScore * 100)
			}
		}
		dto.Submissions = append(dto.Submissions, row)
		var answers []model.QuizAnswer
		s.DB.Where("submission_id = ?", sub.ID).Find(&answers)
		for _, a := range answers {
			idx, ok := qmap[a.QuestionID]
			if !ok {
				continue
			}
			aggs[idx].answered++
			aggs[idx].sum += a.Score
			if a.Correct != nil && *a.Correct == 1 {
				aggs[idx].correct++
			}
		}
	}
	for i := range dto.QuestionStats {
		st := &dto.QuestionStats[i]
		if aggs[i].answered > 0 {
			st.AnswerCount = aggs[i].answered
			st.CorrectRate = round2(float64(aggs[i].correct) / float64(aggs[i].answered) * 100)
			st.AvgScore = round2(aggs[i].sum / float64(aggs[i].answered))
		}
	}
	return dto, nil
}

func (s *Service) Detail(teacherID, quizID int64) (*QuizDTO, error) { return s.detail(teacherID, quizID) }

// ---------- 学生作答 ----------

type StudentQuizDTO struct {
	QuizID       int64              `json:"quiz_id"`
	LessonID     int64              `json:"lesson_id"`
	CourseName   string             `json:"course_name"`
	Title        string             `json:"title"`
	Status       string             `json:"status"`
	DurationSec  int                `json:"duration_sec"`
	Deadline     string             `json:"deadline"`
	SecondsLeft  int                `json:"seconds_left"`
	FullScore    float64            `json:"full_score"`
	Questions    []StudentQuestion  `json:"questions"`
	MyScore      *float64           `json:"my_score"`
	MyPercent    *float64           `json:"my_percent"`
	MyAnswers    map[string]string  `json:"my_answers"`
	MyCorrect    map[string]int     `json:"my_correct"` // 交卷后的逐题对错（主观题为 0/1 以外无值）
}

type StudentQuestion struct {
	ID      int64    `json:"id"`
	Seq     int      `json:"seq"`
	Type    string   `json:"type"`
	Stem    string   `json:"stem"`
	Options []string `json:"options"`
	Score   float64  `json:"score"`
}

// StudentCurrent 学生当堂课正在进行的测验（含自己的交卷状态）。
func (s *Service) StudentCurrent(studentID int64) (*StudentQuizDTO, error) {
	if s.Live == nil {
		return nil, ErrNotFound
	}
	ll, err := s.Live.LessonOfStudent(studentID)
	if err != nil {
		return nil, ErrNotFound
	}
	var quiz model.Quiz
	if err := s.DB.Where("lesson_id = ? AND status = ?", ll.ID, "published").
		Order("id DESC").First(&quiz).Error; err != nil {
		return nil, ErrNotFound
	}
	return s.studentView(studentID, &quiz)
}

// StudentGet 指定测验的学生视图（通知推送进入）。
func (s *Service) StudentGet(studentID, quizID int64) (*StudentQuizDTO, error) {
	var quiz model.Quiz
	if err := s.DB.First(&quiz, quizID).Error; err != nil {
		return nil, ErrNotFound
	}
	var ll model.LiveLesson
	if err := s.DB.First(&ll, quiz.LessonID).Error; err != nil {
		return nil, ErrNotFound
	}
	if !s.inRoster(studentID, &ll) {
		return nil, ErrNotRoster
	}
	return s.studentView(studentID, &quiz)
}

func (s *Service) studentView(studentID int64, quiz *model.Quiz) (*StudentQuizDTO, error) {
	var ll model.LiveLesson
	if err := s.DB.First(&ll, quiz.LessonID).Error; err != nil {
		return nil, ErrNotFound
	}
	s.ensureEnded(quiz)
	dto := &StudentQuizDTO{
		QuizID: quiz.ID, LessonID: quiz.LessonID, CourseName: ll.CourseName,
		Title: quiz.Title, Status: quiz.Status, DurationSec: quiz.DurationSec,
		Deadline: s.deadline(quiz).Format(time.RFC3339),
		FullScore: quiz.FullScore, MyAnswers: map[string]string{}, MyCorrect: map[string]int{},
	}
	if quiz.Status == "published" {
		left := int(time.Until(s.deadline(quiz)).Seconds())
		if left < 0 {
			left = 0
		}
		dto.SecondsLeft = left
	}
	var questions []model.QuizQuestion
	s.DB.Where("quiz_id = ?", quiz.ID).Order("seq ASC").Find(&questions)
	dto.Questions = make([]StudentQuestion, 0, len(questions))
	for _, q := range questions {
		opts := []string{}
		_ = json.Unmarshal([]byte(q.Options), &opts)
		if q.Type == "judge" && len(opts) == 0 {
			opts = []string{"正确", "错误"}
		}
		dto.Questions = append(dto.Questions, StudentQuestion{
			ID: q.ID, Seq: q.Seq, Type: q.Type, Stem: q.Stem, Options: opts, Score: q.Score,
		})
	}
	var sub model.QuizSubmission
	if err := s.DB.Where("quiz_id = ? AND student_user_id = ?", quiz.ID, studentID).
		First(&sub).Error; err == nil {
		if sub.Score != nil {
			score := *sub.Score
			dto.MyScore = &score
			if quiz.FullScore > 0 {
				pct := round2(score / quiz.FullScore * 100)
				dto.MyPercent = &pct
			}
		}
		var answers []model.QuizAnswer
		s.DB.Where("submission_id = ?", sub.ID).Find(&answers)
		for _, a := range answers {
			dto.MyAnswers[strconv.FormatInt(a.QuestionID, 10)] = a.Answer
			if a.Correct != nil {
				dto.MyCorrect[strconv.FormatInt(a.QuestionID, 10)] = *a.Correct
			}
		}
	}
	return dto, nil
}

// Submit 学生交卷：answers 的键为题目 ID 字符串，值同 QuestionIn.Answer 格式。
func (s *Service) Submit(studentID, quizID int64, answers map[string]string) (*StudentQuizDTO, error) {
	var quiz model.Quiz
	if err := s.DB.First(&quiz, quizID).Error; err != nil {
		return nil, ErrNotFound
	}
	if quiz.Status != "published" {
		return nil, ErrNotLive
	}
	if vclock.Now().After(s.deadline(&quiz)) {
		s.ensureEnded(&quiz)
		return nil, ErrNotLive
	}
	var ll model.LiveLesson
	if err := s.DB.First(&ll, quiz.LessonID).Error; err != nil {
		return nil, ErrNotFound
	}
	if !s.inRoster(studentID, &ll) {
		return nil, ErrNotRoster
	}
	var exist model.QuizSubmission
	err := s.DB.Where("quiz_id = ? AND student_user_id = ?", quizID, studentID).
		First(&exist).Error
	if err == nil {
		return nil, ErrSubmitted
	}
	var questions []model.QuizQuestion
	s.DB.Where("quiz_id = ?", quizID).Order("seq ASC").Find(&questions)

	sub := model.QuizSubmission{
		QuizID: quizID, StudentUserID: studentID, SubmittedAt: vclock.Now(),
	}
	rows := make([]model.QuizAnswer, 0, len(questions))
	total := 0.0
	for _, q := range questions {
		ans := strings.TrimSpace(answers[strconv.FormatInt(q.ID, 10)])
		row := model.QuizAnswer{QuestionID: q.ID, Answer: ans}
		switch q.Type {
		case "single", "judge":
			if ans == q.Answer {
				c := 1
				row.Correct = &c
				row.Score = q.Score
				total += q.Score
			} else if ans != "" {
				c := 0
				row.Correct = &c
			}
		case "multi":
			if ans != "" && normalizeIdx(ans) == normalizeIdx(q.Answer) {
				c := 1
				row.Correct = &c
				row.Score = q.Score
				total += q.Score
			} else if ans != "" {
				c := 0
				row.Correct = &c
			}
		}
		rows = append(rows, row)
	}
	score := round2(total)
	sub.Score = &score
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&sub).Error; err != nil {
			return err
		}
		for i := range rows {
			rows[i].SubmissionID = sub.ID
		}
		return tx.Create(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	return s.studentView(studentID, &quiz)
}

func (s *Service) inRoster(studentID int64, ll *model.LiveLesson) bool {
	if s.Live != nil {
		for _, id := range s.Live.RosterIDs(ll) {
			if id == studentID {
				return true
			}
		}
		return false
	}
	return false
}

// normalizeIdx 把 "2,0,1" 归一为 "0,1,2" 便于多选比对。
func normalizeIdx(s string) string {
	parts := strings.Split(s, ",")
	ints := make([]int, 0, len(parts))
	for _, p := range parts {
		if v, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			ints = append(ints, v)
		}
	}
	sort.Ints(ints)
	out := make([]string, 0, len(ints))
	for _, v := range ints {
		out = append(out, strconv.Itoa(v))
	}
	return strings.Join(out, ",")
}

func parseInt(s string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(s))
	return v
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}
