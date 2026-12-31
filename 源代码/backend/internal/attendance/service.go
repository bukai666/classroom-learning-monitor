// Package attendance 课堂签到/考勤：
//
//   - 教师当堂发起签到场次（6 位数字验证码，短时效），实时查看已签名单；
//   - 学生输码签到，超时补签记迟到；场次关闭时按课表花名册物化缺勤记录，
//     出勤历史与出勤率随即可查。
package attendance

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

	"classmonitor/internal/live"
	"classmonitor/internal/model"
	"classmonitor/internal/notify"
	"classmonitor/internal/pkg/vclock"
	"classmonitor/internal/timetable"

	"gorm.io/gorm"
)

// lateGrace 截止后仍可补签的宽限期，补签记 late。
const lateGrace = 5 * time.Minute

var (
	ErrForbidden = errors.New("forbidden")
	ErrNotFound  = errors.New("not found")
	ErrNotOngoing = errors.New("lesson not ongoing")
	ErrClosed    = errors.New("slot closed")
	ErrBadCode   = errors.New("bad code")
	ErrDup       = errors.New("already signed")
	ErrNotRoster = errors.New("not in roster")
)

type Service struct {
	DB   *gorm.DB
	Hub  *notify.Hub
	Live *live.Service
	// OnSlotClosed 签到场次关闭后回调（缺勤预警等挂载点）。
	OnSlotClosed func(slotID int64)
}

// SlotDTO 教师端签到场次视图。
type SlotDTO struct {
	ID           int64      `json:"id"`
	LessonID     int64      `json:"lesson_id"`
	CourseName   string     `json:"course_name"`
	ClassName    string     `json:"class_name,omitempty"`
	Code         string     `json:"code"`
	DurationSec  int        `json:"duration_sec"`
	Status       string     `json:"status"`
	StartedAt    string     `json:"started_at"`
	Deadline     string     `json:"deadline"`
	SecondsLeft  int        `json:"seconds_left"`
	RosterSize   int        `json:"roster_size"`
	PresentCount int        `json:"present_count"`
	LateCount    int        `json:"late_count"`
	AbsentCount  int        `json:"absent_count"`
	Signed       []SignedRow `json:"signed"`
}

type SignedRow struct {
	StudentUserID int64  `json:"student_user_id"`
	Name          string `json:"name"`
	StudentNo     string `json:"student_no"`
	Status        string `json:"status"`
	SignedAt      string `json:"signed_at"`
}

// StudentSlotDTO 学生端当前签到场次（不含验证码）。
type StudentSlotDTO struct {
	SlotID      int64  `json:"slot_id"`
	LessonID    int64  `json:"lesson_id"`
	CourseName  string `json:"course_name"`
	TeacherName string `json:"teacher_name"`
	Status      string `json:"status"`
	Deadline    string `json:"deadline"`
	SecondsLeft int    `json:"seconds_left"`
	MyStatus    string `json:"my_status"` // present / late / absent / ""
}

func (s *Service) deadline(slot *model.AttendanceSlot) time.Time {
	return slot.StartedAt.Add(time.Duration(slot.DurationSec) * time.Second)
}

func (s *Service) lateDeadline(slot *model.AttendanceSlot) time.Time {
	return s.deadline(slot).Add(lateGrace)
}

// Start 教师发起签到：验证课堂归属后生成验证码并推送提醒。
func (s *Service) Start(teacherID, lessonID int64, durationSec int) (*SlotDTO, error) {
	var ll model.LiveLesson
	if err := s.DB.First(&ll, lessonID).Error; err != nil {
		return nil, ErrNotFound
	}
	if ll.TeacherUserID != teacherID {
		return nil, ErrForbidden
	}
	if ll.Status != "ongoing" {
		return nil, ErrNotOngoing
	}
	// 同一堂课只保留一个进行中的场次
	var open model.AttendanceSlot
	if err := s.DB.Where("lesson_id = ? AND status = ?", lessonID, "open").First(&open).Error; err == nil {
		return s.slotDTO(&open, true)
	}
	if durationSec < 30 {
		durationSec = 30
	}
	if durationSec > 600 {
		durationSec = 600
	}
	code, err := randomCode()
	if err != nil {
		return nil, err
	}
	slot := model.AttendanceSlot{
		LessonID: lessonID, TeacherUserID: teacherID,
		Code: code, DurationSec: durationSec, StartedAt: vclock.Now(), Status: "open",
	}
	if err := s.DB.Create(&slot).Error; err != nil {
		return nil, err
	}
	s.pushOpen(&ll, &slot)
	return s.slotDTO(&slot, true)
}

func (s *Service) pushOpen(ll *model.LiveLesson, slot *model.AttendanceSlot) {
	if s.Hub == nil {
		return
	}
	ids := s.rosterIDs(ll)
	if len(ids) == 0 {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"type": "attendance_open", "slot_id": slot.ID, "lesson_id": ll.ID,
		"course_name": ll.CourseName, "teacher_name": ll.TeacherName,
		"duration_sec": slot.DurationSec,
		"deadline": s.deadline(slot).Format(time.RFC3339),
	})
	s.Hub.SendMany(ids, payload)
}

func (s *Service) rosterIDs(ll *model.LiveLesson) []int64 {
	if s.Live != nil {
		return s.Live.RosterIDs(ll)
	}
	return nil
}

// Close 教师手动关闭签到（物化缺勤）。
func (s *Service) Close(teacherID, slotID int64) (*SlotDTO, error) {
	var slot model.AttendanceSlot
	if err := s.DB.First(&slot, slotID).Error; err != nil {
		return nil, ErrNotFound
	}
	if slot.TeacherUserID != teacherID {
		return nil, ErrForbidden
	}
	if err := s.closeSlot(&slot); err != nil {
		return nil, err
	}
	return s.slotDTO(&slot, false)
}

// ensureFresh 惰性推进：超过宽限期自动关闭并物化缺勤。
func (s *Service) ensureFresh(slot *model.AttendanceSlot) {
	if slot.Status != "open" {
		return
	}
	if vclock.Now().After(s.lateDeadline(slot)) {
		_ = s.closeSlot(slot)
	}
}

// closeSlot 关闭场次并把花名册中未签学生物化为 absent。
func (s *Service) closeSlot(slot *model.AttendanceSlot) error {
	if slot.Status == "closed" {
		return nil
	}
	var ll model.LiveLesson
	if err := s.DB.First(&ll, slot.LessonID).Error; err != nil {
		return ErrNotFound
	}
	now := vclock.Now()
	slot.Status = "closed"
	slot.EndedAt = &now
	if err := s.DB.Save(slot).Error; err != nil {
		return err
	}
	ids := s.rosterIDs(&ll)
	if len(ids) == 0 {
		return nil
	}
	var signed []int64
	s.DB.Model(&model.AttendanceRecord{}).Where("slot_id = ?", slot.ID).
		Pluck("student_user_id", &signed)
	have := map[int64]struct{}{}
	for _, id := range signed {
		have[id] = struct{}{}
	}
	rows := make([]model.AttendanceRecord, 0, len(ids))
	for _, id := range ids {
		if _, ok := have[id]; ok {
			continue
		}
		rows = append(rows, model.AttendanceRecord{
			SlotID: slot.ID, LessonID: slot.LessonID,
			StudentUserID: id, Status: "absent",
		})
	}
	if len(rows) > 0 {
		if err := s.DB.Create(&rows).Error; err != nil {
			return err
		}
	}
	if s.OnSlotClosed != nil {
		go s.OnSlotClosed(slot.ID)
	}
	return nil
}

// Status 教师查看场次实时状态。
func (s *Service) Status(teacherID, slotID int64) (*SlotDTO, error) {
	var slot model.AttendanceSlot
	if err := s.DB.First(&slot, slotID).Error; err != nil {
		return nil, ErrNotFound
	}
	if slot.TeacherUserID != teacherID {
		return nil, ErrForbidden
	}
	s.ensureFresh(&slot)
	return s.slotDTO(&slot, true)
}

func (s *Service) slotDTO(slot *model.AttendanceSlot, withSigned bool) (*SlotDTO, error) {
	var ll model.LiveLesson
	if err := s.DB.First(&ll, slot.LessonID).Error; err != nil {
		return nil, ErrNotFound
	}
	dto := &SlotDTO{
		ID: slot.ID, LessonID: slot.LessonID, CourseName: ll.CourseName,
		Code: slot.Code, DurationSec: slot.DurationSec, Status: slot.Status,
		StartedAt: slot.StartedAt.Format(time.RFC3339),
		Deadline:  s.deadline(slot).Format(time.RFC3339),
	}
	if slot.Status == "open" {
		left := int(time.Until(s.deadline(slot)).Seconds())
		if left < 0 {
			left = 0
		}
		dto.SecondsLeft = left
	}
	dto.RosterSize = len(s.rosterIDs(&ll))
	var recs []model.AttendanceRecord
	s.DB.Where("slot_id = ?", slot.ID).Order("signed_at IS NULL, signed_at ASC").Find(&recs)
	dto.Signed = make([]SignedRow, 0, len(recs))
	for _, r := range recs {
		switch r.Status {
		case "present":
			dto.PresentCount++
		case "late":
			dto.LateCount++
		case "absent":
			dto.AbsentCount++
		}
		if withSigned {
			row := SignedRow{StudentUserID: r.StudentUserID, Status: r.Status}
			var u model.User
			if s.DB.First(&u, r.StudentUserID).Error == nil {
				row.Name = u.Name
			}
			var p model.StudentProfile
			if s.DB.First(&p, "user_id = ?", r.StudentUserID).Error == nil {
				row.StudentNo = p.StudentNo
			}
			if r.SignedAt != nil {
				row.SignedAt = r.SignedAt.Format(time.RFC3339)
			}
			dto.Signed = append(dto.Signed, row)
		}
	}
	return dto, nil
}

// TeacherHistory 教师的签到历史（按场次倒序）。
func (s *Service) TeacherHistory(teacherID int64) ([]SlotDTO, error) {
	var slots []model.AttendanceSlot
	if err := s.DB.Where("teacher_user_id = ?", teacherID).
		Order("id DESC").Limit(50).Find(&slots).Error; err != nil {
		return nil, err
	}
	out := make([]SlotDTO, 0, len(slots))
	for i := range slots {
		dto, err := s.slotDTO(&slots[i], false)
		if err != nil {
			continue
		}
		dto.Code = ""
		out = append(out, *dto)
	}
	return out, nil
}

// StudentCurrent 学生当前课堂的进行中签到场次。
func (s *Service) StudentCurrent(studentID int64) (*StudentSlotDTO, error) {
	if s.Live == nil {
		return nil, ErrNotFound
	}
	ll, err := s.Live.LessonOfStudent(studentID)
	if err != nil {
		return nil, ErrNotFound
	}
	var slot model.AttendanceSlot
	if err := s.DB.Where("lesson_id = ? AND status = ?", ll.ID, "open").
		Order("id DESC").First(&slot).Error; err != nil {
		return nil, ErrNotFound
	}
	s.ensureFresh(&slot)
	if slot.Status != "open" {
		return nil, ErrNotFound
	}
	dto := &StudentSlotDTO{
		SlotID: slot.ID, LessonID: ll.ID, CourseName: ll.CourseName,
		TeacherName: ll.TeacherName, Status: "open",
		Deadline: s.deadline(&slot).Format(time.RFC3339),
	}
	left := int(time.Until(s.deadline(&slot)).Seconds())
	if left < 0 {
		left = 0
	}
	dto.SecondsLeft = left
	var rec model.AttendanceRecord
	if err := s.DB.Where("slot_id = ? AND student_user_id = ?", slot.ID, studentID).
		First(&rec).Error; err == nil {
		dto.MyStatus = rec.Status
	}
	return dto, nil
}

// Sign 学生签到：截止前 present，宽限期内 late。
func (s *Service) Sign(studentID, slotID int64, code string) (*StudentSlotDTO, error) {
	var slot model.AttendanceSlot
	if err := s.DB.First(&slot, slotID).Error; err != nil {
		return nil, ErrNotFound
	}
	s.ensureFresh(&slot)
	if slot.Status != "open" {
		return nil, ErrClosed
	}
	var ll model.LiveLesson
	if err := s.DB.First(&ll, slot.LessonID).Error; err != nil {
		return nil, ErrNotFound
	}
	if !s.inRoster(studentID, &ll) {
		return nil, ErrNotRoster
	}
	if code != slot.Code {
		return nil, ErrBadCode
	}
	var exist model.AttendanceRecord
	err := s.DB.Where("slot_id = ? AND student_user_id = ?", slot.ID, studentID).First(&exist).Error
	if err == nil {
		return nil, ErrDup
	}
	now := vclock.Now()
	status := "present"
	if now.After(s.deadline(&slot)) {
		status = "late"
	}
	rec := model.AttendanceRecord{
		SlotID: slot.ID, LessonID: slot.LessonID,
		StudentUserID: studentID, Status: status, SignedAt: &now,
	}
	if err := s.DB.Create(&rec).Error; err != nil {
		return nil, err
	}
	// 给教师端实时反馈
	if s.Hub != nil {
		payload, _ := json.Marshal(map[string]any{
			"type": "attendance_signed", "slot_id": slot.ID,
			"student_id": studentID, "status": status,
		})
		s.Hub.Send(slot.TeacherUserID, payload)
	}
	return &StudentSlotDTO{
		SlotID: slot.ID, LessonID: ll.ID, CourseName: ll.CourseName,
		TeacherName: ll.TeacherName, Status: slot.Status, MyStatus: status,
		Deadline: s.deadline(&slot).Format(time.RFC3339),
	}, nil
}

func (s *Service) inRoster(studentID int64, ll *model.LiveLesson) bool {
	var n int64
	s.DB.Model(&model.TimetableEntry{}).
		Where("user_id = ? AND semester = ? AND weekday = ? AND start_hm = ? AND course_name = ?",
			studentID, timetable.GuessSemester(vclock.Now()), ll.Weekday, ll.StartHM, ll.CourseName).
		Count(&n)
	return n > 0
}

// MyRecords 学生的考勤历史与出勤率。
type MySummary struct {
	Total   int     `json:"total"`
	Present int     `json:"present"`
	Late    int     `json:"late"`
	Absent  int     `json:"absent"`
	Rate    float64 `json:"rate"` // (present+late)/total
}

type MyRow struct {
	SlotID     int64  `json:"slot_id"`
	LessonID   int64  `json:"lesson_id"`
	CourseName string `json:"course_name"`
	Date       string `json:"date"`
	StartHM    string `json:"start_hm"`
	Status     string `json:"status"`
	SignedAt   string `json:"signed_at,omitempty"`
}

func (s *Service) MyRecords(studentID int64) ([]MyRow, MySummary, error) {
	var recs []model.AttendanceRecord
	if err := s.DB.Where("student_user_id = ?", studentID).
		Order("id DESC").Limit(200).Find(&recs).Error; err != nil {
		return nil, MySummary{}, err
	}
	lessonIDs := make([]int64, 0, len(recs))
	for _, r := range recs {
		lessonIDs = append(lessonIDs, r.LessonID)
	}
	lessons := map[int64]model.LiveLesson{}
	if len(lessonIDs) > 0 {
		var lls []model.LiveLesson
		if err := s.DB.Where("id IN ?", lessonIDs).Find(&lls).Error; err == nil {
			for _, ll := range lls {
				lessons[ll.ID] = ll
			}
		}
	}
	out := make([]MyRow, 0, len(recs))
	sum := MySummary{}
	for _, r := range recs {
		ll := lessons[r.LessonID]
		row := MyRow{
			SlotID: r.SlotID, LessonID: r.LessonID, CourseName: ll.CourseName,
			Date: ll.Date, StartHM: ll.StartHM, Status: r.Status,
		}
		if r.SignedAt != nil {
			row.SignedAt = r.SignedAt.Format("01-02 15:04")
		}
		out = append(out, row)
		sum.Total++
		switch r.Status {
		case "present":
			sum.Present++
		case "late":
			sum.Late++
		case "absent":
			sum.Absent++
		}
	}
	if sum.Total > 0 {
		sum.Rate = round2(float64(sum.Present+sum.Late) / float64(sum.Total) * 100)
	}
	return out, sum, nil
}

func randomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
