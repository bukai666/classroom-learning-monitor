package quiz

import (
	"fmt"

	"github.com/xuri/excelize/v2"
)

// ExportXLSX 导出测验成绩单：Sheet1 成绩单，Sheet2 逐题分析。
func (s *Service) ExportXLSX(teacherID, quizID int64) ([]byte, error) {
	dto, err := s.detail(teacherID, quizID)
	if err != nil {
		return nil, err
	}
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	put := func(sheet string, col, row int, v any) {
		cell, _ := excelize.CoordinatesToCellName(col, row)
		_ = f.SetCellValue(sheet, cell, v)
	}
	headers := []string{"学号", "姓名", "得分", "满分", "百分比", "提交时间"}
	for i, h := range headers {
		put(sheet, i+1, 1, h)
	}
	for r, sub := range dto.Submissions {
		vals := []any{
			sub.StudentNo, sub.Name, sub.Score, dto.FullScore,
			fmt.Sprintf("%.1f%%", sub.Percent), sub.SubmittedAt,
		}
		for i, v := range vals {
			put(sheet, i+1, r+2, v)
		}
	}
	_ = f.SetColWidth(sheet, "A", "F", 18)

	if _, err := f.NewSheet("逐题分析"); err != nil {
		return nil, err
	}
	typeName := map[string]string{"single": "单选", "multi": "多选", "judge": "判断", "short": "简答"}
	heads2 := []string{"题号", "题型", "正确率", "平均得分", "满分"}
	for i, h := range heads2 {
		put("逐题分析", i+1, 1, h)
	}
	for r, st := range dto.QuestionStats {
		full := 0.0
		for _, q := range dto.Questions {
			if q.Seq == st.Seq {
				full = q.Score
			}
		}
		vals := []any{st.Seq, typeName[st.Type], fmt.Sprintf("%.1f%%", st.CorrectRate), st.AvgScore, full}
		for i, v := range vals {
			put("逐题分析", i+1, r+2, v)
		}
	}
	_ = f.SetColWidth("逐题分析", "A", "E", 14)

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
