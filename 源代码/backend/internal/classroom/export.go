package classroom

import "github.com/xuri/excelize/v2"

func ExportXLSX(rows []StatsDTO) ([]byte, error) {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	headers := []string{"课程", "班级", "上课时间", "时段开始", "时段结束", "提交人数", "均分", "方差", "1分", "2分", "3分", "4分", "5分", "6分"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	for r, row := range rows {
		avg, variance := "", ""
		if row.Avg != nil {
			avg = formatPtr(*row.Avg)
		}
		if row.Variance != nil {
			variance = formatPtr(*row.Variance)
		}
		vals := []any{
			row.CourseName, row.ClassName, row.SessionStart, row.WindowStart, row.WindowEnd,
			row.SubmitCount, avg, variance,
			row.ScoreDist["1"], row.ScoreDist["2"], row.ScoreDist["3"],
			row.ScoreDist["4"], row.ScoreDist["5"], row.ScoreDist["6"],
		}
		for i, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(i+1, r+2)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func formatPtr(v float64) string {
	return strconvFormat(v)
}

func strconvFormat(v float64) string {
	return sprintf2(v)
}
