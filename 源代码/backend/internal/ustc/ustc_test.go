package ustc

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

// 期望值由 Node crypto（AES-ECB + 自动 PKCS7 填充）生成，
// 与登录页 CryptoJS aesEncrypt 的行为一致。
func TestEncryptPassword(t *testing.T) {
	k16 := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	k24 := base64.StdEncoding.EncodeToString([]byte("0123456789abcdefghijklmn"))
	cases := []struct {
		croypto, password, want string
	}{
		{k16, "hello", "Z0x+8454yr2c7JwSWCOmOQ=="},
		{k16, "TestPass123!", "3ZoKhF6QYx2uLd7FbCB6mQ=="},
		{k24, "hello", "+Gft4pjWZ5Ae4V0S13ReSA=="},
		{"huNJDl5PwJoIEuo2ds8y9g==", "TestPass123!", "zHDVkIJZIGBDEV33WY0osA=="},
	}
	for _, tc := range cases {
		got, err := encryptPassword(tc.croypto, tc.password)
		if err != nil {
			t.Fatalf("encrypt(%q): %v", tc.password, err)
		}
		if got != tc.want {
			t.Errorf("encrypt key=%s plain=%q\n got  %s\n want %s", tc.croypto, tc.password, got, tc.want)
		}
	}
}

func TestFirstSubmatchCroypto(t *testing.T) {
	page := []byte(`<p
      id="login-croypto"
    >huNJDl5PwJoIEuo2ds8y9g==</p>`)
	if got := firstSubmatch(reCroypto, page); got != "huNJDl5PwJoIEuo2ds8y9g==" {
		t.Fatalf("reCroypto got %q", got)
	}
}

func TestExtractNumbers(t *testing.T) {
	got := extractNumbers("123, 456 ,789")
	if len(got) != 3 || got[0] != 123 || got[1] != 456 || got[2] != 789 {
		t.Fatalf("got %v", got)
	}
}

func TestParseDTPText(t *testing.T) {
	// 解析样例（虚构数据）
	text := "东区教学楼 A201: 2(6,7,8);东区计算机楼 305 机房: 2(18:30~21:30);东区教学楼 A201: 3(3,4,5)"
	segs := parseDTPText(text)
	if len(segs) != 3 {
		t.Fatalf("want 3 segments, got %d: %+v", len(segs), segs)
	}
	want := []dtpSegment{
		{place: "东区教学楼 A201", weekday: 2, startHM: "14:00", endHM: "16:40", periodStart: 6, periodEnd: 8},
		{place: "东区计算机楼 305 机房", weekday: 2, startHM: "18:30", endHM: "21:30", periodStart: 11, periodEnd: 13},
		{place: "东区教学楼 A201", weekday: 3, startHM: "09:45", endHM: "12:10", periodStart: 3, periodEnd: 5},
	}
	for i, w := range want {
		if segs[i] != w {
			t.Errorf("seg[%d] = %+v, want %+v", i, segs[i], w)
		}
	}
}

func TestSelectedLessonsParse(t *testing.T) {
	raw := `[{
		"id": 900001, "nameZh": "全校", "code": "DEMO-ALG101.01",
		"teachers": [{"id": 9002, "nameZh": "林知远", "nameEn": "Lin Zhiyuan"}],
		"course": {"id": 9003, "nameZh": "算法设计与分析", "nameEn": "Design and Analysis of Algorithms", "code": "DEMO-ALG101", "credits": 3.0},
		"dateTimePlace": {"textZh": "东区教学楼 A201: 2(6,7,8);东区计算机楼 305 机房: 2(18:30~21:30)", "text": "东区教学楼 A201: 2(6,7,8);东区计算机楼 305 机房: 2(18:30~21:30)"},
		"weekText": {"text": "2~5,7~12;7~13"}
	}]`
	var lessons []jwSelectedLesson
	if err := json.Unmarshal([]byte(raw), &lessons); err != nil {
		t.Fatal(err)
	}
	if len(lessons) != 1 {
		t.Fatalf("lessons len=%d", len(lessons))
	}
	l := lessons[0]
	if l.ID != 900001 || l.Course.NameZh != "算法设计与分析" || l.Course.Code != "DEMO-ALG101" || l.Course.Credits != 3.0 {
		t.Fatalf("lesson parsed wrong: %+v", l)
	}
	if len(l.Teachers) != 1 || l.Teachers[0].NameZh != "林知远" {
		t.Fatalf("teachers parsed wrong: %+v", l.Teachers)
	}
	if len(parseDTPText(l.DateTimePlace.Text)) != 2 {
		t.Fatalf("dtp segments wrong")
	}
}

func TestWeekSet(t *testing.T) {
	set := ParseWeekSet("2~5,7~12")
	if len(set) != 10 {
		t.Fatalf("ParseWeekSet(2~5,7~12) got %d weeks", len(set))
	}
	if got := FormatWeekSet(set); got != "2~5,7~12" {
		t.Fatalf("FormatWeekSet = %q", got)
	}
	if got := FormatWeekSet(ParseWeekSet("8~18")); got != "8~18" {
		t.Fatalf("single span = %q", got)
	}
	if got := FormatWeekSet(ParseWeekSet("")); got != "" {
		t.Fatalf("empty = %q", got)
	}
}

func TestPeriodSpanFromHM(t *testing.T) {
	if ps, pe := periodSpanFromHM("18:30", "21:30"); ps != 11 || pe != 13 {
		t.Fatalf("18:30-21:30 => %d-%d", ps, pe)
	}
	if ps, pe := periodSpanFromHM("08:00", "09:30"); ps != 1 || pe != 2 {
		t.Fatalf("08:00-09:40 => %d-%d", ps, pe)
	}
}

func TestParseUnitSpan(t *testing.T) {
	cases := map[string][2]int{
		"6,7,8": {6, 8},
		"3~5":   {3, 5},
		"1,2":   {1, 2},
		"7":     {7, 7},
	}
	for in, want := range cases {
		f, l := parseUnitSpan(in)
		if f != want[0] || l != want[1] {
			t.Errorf("parseUnitSpan(%q) = %d,%d want %d,%d", in, f, l, want[0], want[1])
		}
	}
}

func TestPathTrailingID(t *testing.T) {
	cases := map[string]string{
		"https://jw.ustc.edu.cn/for-std/course-table/123456":             "123456",
		"https://jw.ustc.edu.cn/for-std/course-table/123456?semesterId=1": "123456",
		"https://jw.ustc.edu.cn/for-std/course-table":                     "",
		"https://jw.ustc.edu.cn/for-std/course-select/654321/":            "654321",
	}
	for in, want := range cases {
		if got := pathTrailingID(in); got != want {
			t.Errorf("pathTrailingID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestScheduleHM(t *testing.T) {
	s := jwSchedule{StartTime: 830, EndTime: 1605}
	if jwHM(s.StartTime) != "08:30" || jwHM(s.EndTime) != "16:05" {
		t.Fatalf("got %s-%s", jwHM(s.StartTime), jwHM(s.EndTime))
	}
}

func TestZFPeriodRange(t *testing.T) {
	start, end := zfPeriodRange("1-2", "")
	if start != "07:50" || end != "09:25" {
		t.Fatalf("jcor 1-2 => %s-%s", start, end)
	}
	start, end = zfPeriodRange("", "7")
	if start != "14:50" || end != "15:35" {
		t.Fatalf("jcdm 7 => %s-%s", start, end)
	}
}

func TestZFKbParse(t *testing.T) {
	raw := `{"kbList":[{"kcmc":"高等工程数学","cdmc":"东区二教201","xqj":"1","zcd":"1-16周",
		"jcor":"3-4","skls":"张老师","kch":"MATH1001","xf":"3.0"}]}`
	var parsed zfKbResp
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.KbList) != 1 {
		t.Fatalf("kbList len=%d", len(parsed.KbList))
	}
	e := parsed.KbList[0]
	if e.Kcmc != "高等工程数学" || e.Zcd != "1-16周" {
		t.Fatalf("parsed %+v", e)
	}
	s, _ := zfPeriodRange(e.Jcor, e.Jcdm)
	if s != "09:45" {
		t.Fatalf("period start=%s", s)
	}
}

// TestAlignWeeks 一致时一一对应、不一致时按官方 App 口径取并集。
// 样例（虚构数据）：算法课 3 个时段、2 组周次（2~5,7~12;7~13）。
// 对这种「组覆盖哪些时段不明」的课，按并集展示。
func TestAlignWeeks(t *testing.T) {
	dtp := "东区教学楼 A201: 2(6,7,8);东区计算机楼 305 机房: 2(18:30~21:30);东区教学楼 A201: 3(3,4,5)"
	week := "2~5,7~12;7~13"
	segs := parseDTPText(dtp)
	if len(segs) != 3 {
		t.Fatalf("segs=%d", len(segs))
	}
	// 3 段 vs 2 组：并集 2~5,7~13
	got := alignWeeks(splitSegments(week), len(segs))
	if len(got) != 3 {
		t.Fatalf("aligned=%v", got)
	}
	for i, g := range got {
		if w := FormatWeekSet(ParseWeekSet(g)); w != "2~5,7~13" {
			t.Fatalf("seg%d weeks=%q, want union 2~5,7~13", i, w)
		}
	}
	// 2 段 vs 2 组：一一对应（虚构样例）
	segs2 := parseDTPText("东区教学楼 A201: 2(6,7,8);东区计算机楼 305 机房: 2(18:30~21:30)")
	got2 := alignWeeks(splitSegments(week), len(segs2))
	if w := FormatWeekSet(ParseWeekSet(got2[0])); w != "2~5,7~12" {
		t.Fatalf("1:1 seg0 weeks=%q, want 2~5,7~12", w)
	}
	if w := FormatWeekSet(ParseWeekSet(got2[1])); w != "7~13" {
		t.Fatalf("1:1 seg1 weeks=%q, want 7~13", w)
	}
	// 3 段 vs 1 组：课程级周次共用
	got3 := alignWeeks(splitSegments("8~18"), 3)
	for i, g := range got3 {
		if w := FormatWeekSet(ParseWeekSet(g)); w != "8~18" {
			t.Fatalf("single seg%d weeks=%q", i, w)
		}
	}
}

// TestSplitSegmentsNormalizesSeparators 全/半角分号与换行都视为分段符。
func TestSplitSegmentsNormalizesSeparators(t *testing.T) {
	if got := splitSegments("2~5周；7~12周\n9周"); len(got) != 3 {
		t.Fatalf("got=%v", got)
	}
	if got := splitSegments("1-16周"); len(got) != 1 {
		t.Fatalf("single got=%v", got)
	}
}

// TestJWDatumParseUsesOfficialWeekIndex 用虚构的 datum 响应结构验证：
// startTime/endTime 是数字 HHMM（若结构体声明为 string 会导致整体解析失败回退文本链路），
// weekIndex/weekday 为教学周与星期，是逐堂周次的权威来源。
func TestJWDatumParseUsesOfficialWeekIndex(t *testing.T) {
	raw := `{"result":{
		"lessonList":[{"id":900001,"courseName":"算法设计与分析","courseCode":"DEMO-ALG101"}],
		"scheduleList":[
			{"lessonId":900001,"date":"2026-09-08","startTime":1400,"endTime":1640,"weekday":2,"weekIndex":2,"personName":"林知远","customPlace":"东区教学楼 A201","room":null},
			{"lessonId":900001,"date":"2026-10-27","startTime":1400,"endTime":1640,"weekday":2,"weekIndex":8,"personName":"林知远","customPlace":"东区教学楼 A201","room":null}
		]}}`
	var resp jwDatumResp
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Result.ScheduleList) != 2 {
		t.Fatalf("scheduleList=%d", len(resp.Result.ScheduleList))
	}
	s0 := resp.Result.ScheduleList[0]
	if s0.StartTime != 1400 || s0.EndTime != 1640 {
		t.Fatalf("times=%d-%d", s0.StartTime, s0.EndTime)
	}
	if got := jwHM(s0.StartTime); got != "14:00" {
		t.Fatalf("jwHM=%q", got)
	}
	if got := jwHM(s0.EndTime); got != "16:40" {
		t.Fatalf("jwHM end=%q", got)
	}
	if s0.WeekIndex != 2 || s0.Weekday != 2 {
		t.Fatalf("weekIndex=%d weekday=%d", s0.WeekIndex, s0.Weekday)
	}
	if got := jwHM(99999); got != "" {
		t.Fatalf("invalid HM should be empty, got %q", got)
	}
}
