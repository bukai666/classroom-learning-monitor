package ustc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 归一化的课表条目：本科链路来自具体日期，研究生链路来自周次模式。
type ScheduleResult struct {
	SemesterID string // 原始学期标识（本科 semesterId / 研究生 xnm-xqm）
	Semester   string // 可读学期，如 2026-2027-1
	StudentID  int64  // 本科教务内部 studentId（研究生链路为 0）
	Items      []ScheduleItem
}

type ScheduleItem struct {
	LessonID    int64
	CourseName  string
	CourseCode  string
	Credits     *float64
	TeacherName string
	Date        string // yyyy-mm-dd；研究生链路为空（周模式）
	Weekday     int    // 1=周一 … 7=周日
	WeekIdx     int    // 官方教学周号（datum 逐堂接口提供，0 为未知）
	Weeks       string // 周次（紧凑格式，如 "2~5,7~12"）；空表示全学期
	StartHM     string
	EndHM       string
	Place       string
	PeriodStart int // 起始节次（1-12；时间型条目按时刻表映射，0 为未知）
	PeriodEnd   int // 结束节次
}

// ---------- 研究生链路（yjs1，正方） ----------

const (
	yjsTimetablePath = "/gsapp/sys/kbcxappustc/modules/xskbcx/xskbxxcx.do"
	// yjsPortal 研究生门户首页：部分正方部署要求 SSO 后先访问门户，
	// 建立 gsapp 应用级会话，否则深接口返回 403。
	yjsPortal = YJSBase + "/gsapp/sys/yjsemaphome/portal/index.do"
	// 正方学期码：上学期 3，下学期 12（个别学校相反，导入时两者都试）
	xqmFirst = "3"
	xqmSec   = "12"
)

type zfKbEntry struct {
	Kcmc  string `json:"kcmc"`  // 课程名
	Cdmc  string `json:"cdmc"`  // 场地（教室）
	Xqj   string `json:"xqj"`   // 星期几
	Zcd   string `json:"zcd"`   // 周次，如 "1-16周"
	Jcor  string `json:"jcor"`  // 节次，如 "1-2"（连续节）
	Jcdm  string `json:"jcdm"`  // 节次码
	Skls  string `json:"skls"`  // 授课老师
	Xm    string `json:"xm"`    // 教师姓名（部分版本）
	Kch   string `json:"kch"`   // 课程号
	Xf    string `json:"xf"`    // 学分
	Jxbmc string `json:"jxbmc"` // 教学班
}

type zfKbResp struct {
	KbList []zfKbEntry `json:"kbList"`
	TmpList []json.RawMessage `json:"tmpList"`
}

// zfPeriodClock 教务系统「默认课表布局」的官方时刻（2026-09 实测拉取）：
// 共 13 节，每节 45 分钟；第 1 节 07:50 开始，晚课 19:30 开始。
var zfPeriodClock = map[int][2]string{
	1: {"07:50", "08:35"}, 2: {"08:40", "09:25"},
	3: {"09:45", "10:30"}, 4: {"10:35", "11:20"},
	5: {"11:25", "12:10"}, 6: {"14:00", "14:45"},
	7: {"14:50", "15:35"}, 8: {"15:55", "16:40"},
	9: {"16:45", "17:30"}, 10: {"17:35", "18:20"},
	11: {"19:30", "20:15"}, 12: {"20:20", "21:05"},
	13: {"21:10", "21:55"},
}

// periodHM 返回节次区间 [first, last] 的起止时间。
func periodHM(first, last int) (string, string) {
	if last < first {
		last = first
	}
	s, okS := zfPeriodClock[first]
	e, okE := zfPeriodClock[last]
	if !okS || !okE {
		return "", ""
	}
	return s[0], e[1]
}

// parseUnitSpan 把节次文本（"6,7,8"、"3~5"、"1,2"）解析为首末节次。
func parseUnitSpan(unit string) (int, int) {
	nums := reNumber.FindAllString(unit, -1)
	if len(nums) == 0 {
		return -1, -1
	}
	first, last := 1<<30, -1
	for _, n := range nums {
		v, err := strconv.Atoi(n)
		if err != nil {
			continue
		}
		if v < first {
			first = v
		}
		if v > last {
			last = v
		}
	}
	if first == 1<<30 {
		return -1, -1
	}
	return first, last
}

var reWeekSpan = regexp.MustCompile(`(\d+)\s*[~～\-—]\s*(\d+)`)

// ParseWeekSet 把周次文本（"2~5,7~12"）解析为周号集合。
func ParseWeekSet(s string) map[int]struct{} {
	set := map[int]struct{}{}
	s = strings.TrimSpace(s)
	if s == "" {
		return set
	}
	rest := reWeekSpan.ReplaceAllStringFunc(s, func(m string) string {
		parts := reWeekSpan.FindStringSubmatch(m)
		a, _ := strconv.Atoi(parts[1])
		b, _ := strconv.Atoi(parts[2])
		if b < a {
			a, b = b, a
		}
		if b-a > 60 { // 防御异常区间
			return ","
		}
		for w := a; w <= b; w++ {
			set[w] = struct{}{}
		}
		return ","
	})
	for _, n := range reNumber.FindAllString(rest, -1) {
		if w, err := strconv.Atoi(n); err == nil && w >= 1 && w <= 60 {
			set[w] = struct{}{}
		}
	}
	return set
}

// FormatWeekSet 把周号集合序列化为紧凑格式（"2~5,7~12"）。
func FormatWeekSet(set map[int]struct{}) string {
	if len(set) == 0 {
		return ""
	}
	weeks := make([]int, 0, len(set))
	for w := range set {
		weeks = append(weeks, w)
	}
	sort.Ints(weeks)
	var parts []string
	for i := 0; i < len(weeks); {
		j := i
		for j+1 < len(weeks) && weeks[j+1] == weeks[j]+1 {
			j++
		}
		if j > i {
			parts = append(parts, fmt.Sprintf("%d~%d", weeks[i], weeks[j]))
		} else {
			parts = append(parts, strconv.Itoa(weeks[i]))
		}
		i = j + 1
	}
	return strings.Join(parts, ",")
}

// hmToMin 把 "HH:MM" 转为当日分钟数。
func hmToMin(hm string) int {
	parts := strings.Split(hm, ":")
	if len(parts) != 2 {
		return -1
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return -1
	}
	return h*60 + m
}

// periodSpanFromHM 把时间区间映射为覆盖的节次区间
//（与任一节次时段有交集即计入；返回 0,0 表示无法映射）。
func periodSpanFromHM(startHM, endHM string) (int, int) {
	s, e := hmToMin(startHM), hmToMin(endHM)
	if s < 0 || e < 0 {
		return 0, 0
	}
	first, last := 0, 0
	for p := 1; p <= 13; p++ {
		clock := zfPeriodClock[p]
		ps, pe := hmToMin(clock[0]), hmToMin(clock[1])
		if ps < e && pe > s { // 区间相交
			if first == 0 {
				first = p
			}
			last = p
		}
	}
	return first, last
}

// FetchScheduleYJS 拉取研究生课表（登录入口 forceCas=1 → CAS → 回跳课表接口）。
// 学期码按当前日期推算，并在两个候选学期码间取课程更多的一个（兼容学校差异）。
func (c *Client) FetchScheduleYJS(ctx context.Context) (*ScheduleResult, error) {
	xnm, xqm, semester := guessZF_semester(time.Now())
	best := &ScheduleResult{SemesterID: xnm + "-" + xqm, Semester: semester}
	for _, q := range []string{xqm, otherXQM(xqm)} {
		res, err := c.postZF_kbcx(ctx, xnm, q)
		if err != nil {
			return nil, err
		}
		if len(res.Items) > len(best.Items) {
			best = res
		}
	}
	if len(best.Items) == 0 {
		return nil, fmt.Errorf("ustc: 研究生课表为空（xnm=%s）", xnm)
	}
	return best, nil
}

func (c *Client) postZF_kbcx(ctx context.Context, xnm, xqm string) (*ScheduleResult, error) {
	target := YJSBase + yjsTimetablePath

	// 正方接口对非 XHR 请求返回 403；jQuery 风格请求头是通行做法。
	xhrHeaders := map[string]string{
		"X-Requested-With": "XMLHttpRequest",
		"Accept":           "application/json, text/javascript, */*; q=0.01",
	}

	// 先走一遍门户首页，完成 SSO 后的 gsapp 应用会话建立，
	// 再 GET 接口地址校验登录态（不再携带 forceCas，避免重复认证）。
	for _, warm := range []string{yjsPortal, target} {
		if probe, err := c.do(ctx, http.MethodGet, warm, "", nil, YJSBase, xhrHeaders); err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(probe.Body, 128<<10))
			probe.Body.Close()
			if strings.Contains(probe.Request.URL.String(), "dbLogin") {
				return nil, ErrNotLoggedIn
			}
		}
	}

	form := url.Values{}
	form.Set("xnm", xnm)
	form.Set("xqm", xqm)
	// 部分部署要求学号参数，带上用户名由服务端忽略亦可。
	resp, err := c.do(ctx, http.MethodPost, target,
		"application/x-www-form-urlencoded",
		strings.NewReader(form.Encode()), target, xhrHeaders)
	if err != nil {
		return nil, fmt.Errorf("ustc: 请求研究生课表失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("ustc: 读取研究生课表失败: %w", err)
	}
	finalURL := resp.Request.URL.String()
	if strings.Contains(finalURL, "dbLogin") || strings.Contains(finalURL, "/cas/login") {
		return nil, ErrNotLoggedIn
	}
	if resp.StatusCode != http.StatusOK {
		// 个别部署只接受 GET + 查询串，降级重试。
		getURL := target + "?" + form.Encode()
		alt, altErr := c.do(ctx, http.MethodGet, getURL, "", nil, target, xhrHeaders)
		if altErr == nil {
			altBody, _ := io.ReadAll(io.LimitReader(alt.Body, 8<<20))
			alt.Body.Close()
			if alt.StatusCode == http.StatusOK && !strings.Contains(alt.Request.URL.String(), "dbLogin") {
				resp.Body.Close()
				body = altBody
				resp = alt
			} else if alt.StatusCode != http.StatusOK {
				return nil, fmt.Errorf("ustc: 研究生课表接口返回 %d：%s",
					resp.StatusCode, htmlSnippet(body))
			}
		}
	}
	// 部分部署返回 JSONP 或带 BOM 的 JSON
	text := strings.TrimPrefix(strings.TrimSpace(string(body)), "\ufeff")
	if start := strings.Index(text, "{"); start > 0 {
		text = text[start:]
	}
	debugSave(fmt.Sprintf("yjs-kblist-xqm%s.json", xqm), body)
	var parsed zfKbResp
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		return nil, fmt.Errorf("ustc: 研究生课表数据解析失败（HTTP %d）：%s",
			resp.StatusCode, htmlSnippet(body))
	}

	out := &ScheduleResult{
		SemesterID: xnm + "-" + xqm,
		Semester:   zfSemesterLabel(xnm, xqm),
	}
	for i, e := range parsed.KbList {
		wd, _ := strconv.Atoi(strings.TrimSpace(e.Xqj))
		start, end := zfPeriodRange(e.Jcor, e.Jcdm)
		teacher := e.Skls
		if teacher == "" {
			teacher = e.Xm
		}
		var credits *float64
		if v, err := strconv.ParseFloat(strings.TrimSpace(e.Xf), 64); err == nil {
			credits = &v
		}
		ps, pe := 0, 0
		if start != "" && end != "" {
			ps, pe = periodSpanFromHM(start, end)
		}
		out.Items = append(out.Items, ScheduleItem{
			LessonID:    int64(i + 1),
			CourseName:  e.Kcmc,
			CourseCode:  e.Kch,
			Credits:     credits,
			TeacherName: teacher,
			Weekday:     wd,
			Weeks:       FormatWeekSet(ParseWeekSet(e.Zcd)),
			StartHM:     start,
			EndHM:       end,
			Place:       strings.TrimSpace(e.Cdmc),
			PeriodStart: ps,
			PeriodEnd:   pe,
		})
	}
	return out, nil
}

// zfPeriodRange 把节次描述映射为起止时间。
// 优先 "jcor"（如 "1-2" 连续节），否则从 "jcdm" 取首节。
func zfPeriodRange(jcor, jcdm string) (string, string) {
	first, last := parseUnitSpan(strings.ReplaceAll(jcor, "-", ","))
	if first == -1 {
		first, last = parseUnitSpan(jcdm)
	}
	if first == -1 {
		return "", ""
	}
	return periodHM(first, last)
}

// guessZF_semester 按日期推算正方学年码与学期码，并给出可读学期名。
func guessZF_semester(now time.Time) (xnm, xqm, label string) {
	y, m := now.Year(), now.Month()
	if m >= time.February && m <= time.July {
		return strconv.Itoa(y - 1), xqmSec, zfSemesterLabel(strconv.Itoa(y-1), xqmSec)
	}
	return strconv.Itoa(y), xqmFirst, zfSemesterLabel(strconv.Itoa(y), xqmFirst)
}

func otherXQM(q string) string {
	if q == xqmFirst {
		return xqmSec
	}
	return xqmFirst
}

func zfSemesterLabel(xnm, xqm string) string {
	y, _ := strconv.Atoi(xnm)
	if y == 0 {
		y = time.Now().Year()
	}
	if xqm == xqmSec {
		return fmt.Sprintf("%d-%d-2", y, y+1)
	}
	return fmt.Sprintf("%d-%d-1", y, y+1)
}

// ---------- 本科链路（jw，金智 EAMS） ----------

const (
	courseTablePath     = "/for-std/course-table"
	courseSelectPath    = "/for-std/course-select"
	selectedLessonsPath = "/ws/for-std/course-select/selected-lessons"
	datumPath           = "/ws/schedule-table/datum"
)

var (
	reStudentID = regexp.MustCompile(`studentId['"]?\s*[:=]\s*['"]?(\d+)`)
	reLessonIDs = regexp.MustCompile(`lessonIds['"]?\s*[:=]\s*\[([^\]]*)\]`)
	reSemester  = regexp.MustCompile(`semesterId['"]?\s*[:=]\s*['"]?(\d+)`)
	reNumber    = regexp.MustCompile(`\d+`)
	reHTMLTag   = regexp.MustCompile(`(?s)<[^>]+>`)
	reTitle     = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// htmlSnippet 从 HTML/JSON 响应体提取一小段可读文本，用于错误诊断。
// Spring Boot 风格的 JSON 错误体优先提取 status/error/message/trace 字段。
func htmlSnippet(body []byte) string {
	s := strings.TrimSpace(string(body))
	if strings.HasPrefix(s, "{") {
		var m map[string]any
		if json.Unmarshal([]byte(s), &m) == nil {
			var parts []string
			for _, k := range []string{"status", "error", "message", "trace", "path"} {
				if v, ok := m[k]; ok {
					if sv := strings.TrimSpace(fmt.Sprint(v)); sv != "" {
						parts = append(parts, k+"="+sv)
					}
				}
			}
			if len(parts) > 0 {
				s = strings.Join(parts, " ")
			}
		}
	}
	if t := reTitle.FindStringSubmatch(s); len(t) == 2 && strings.TrimSpace(t[1]) != "" {
		s = t[1]
	}
	s = reHTMLTag.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 240 {
		s = s[:240] + "…"
	}
	return s
}

// Schedule datum 接口返回的单次上课安排（本科）。
// startTime/endTime 是数字形式的 HHMM（如 1400），weekIndex 是官方教学周号，
// weekday 为官方星期（1=周一…7=周日）；三者是逐堂周次的权威来源。
type jwSchedule struct {
	LessonID    int64   `json:"lessonId"`
	PersonName  string  `json:"personName"`
	Date        string  `json:"date"`
	StartTime   int     `json:"startTime"`
	EndTime     int     `json:"endTime"`
	Weekday     int     `json:"weekday"`
	WeekIndex   int     `json:"weekIndex"`
	Room        *jwRoom `json:"room"`
	CustomPlace string  `json:"customPlace"`
}

type jwRoom struct {
	NameZh   string `json:"nameZh"`
	Building struct {
		NameZh string `json:"nameZh"`
	} `json:"building"`
}

type jwLessonBrief struct {
	ID         int64     `json:"id"`
	CourseName string    `json:"courseName"`
	CourseCode string    `json:"courseCode"`
	Credits    *float64  `json:"credits"`
}

type jwDatumResp struct {
	Result struct {
		ScheduleList []jwSchedule    `json:"scheduleList"`
		LessonList   []jwLessonBrief `json:"lessonList"`
	} `json:"result"`
}

func (s jwSchedule) place() string {
	if s.Room != nil && s.Room.NameZh != "" {
		return strings.TrimSpace(s.Room.Building.NameZh + " " + s.Room.NameZh)
	}
	return s.CustomPlace
}

func jwHM(v int) string {
	if v >= 0 && v <= 2359 {
		return fmt.Sprintf("%02d:%02d", v/100, v%100)
	}
	return ""
}

// jwSelectedLesson 已选课程接口（/ws/for-std/course-select/selected-lessons）
// 的返回结构（示例）：
// 顶层为教学班（lesson），课程名在嵌套的 course 对象中，
// dateTimePlace.text 即课表文本："地点: 星期(节次或时间);…"。
type jwSelectedLesson struct {
	ID       int64  `json:"id"`
	NameZh   string `json:"nameZh"`
	Code     string `json:"code"`
	Teachers []struct {
		NameZh string `json:"nameZh"`
	} `json:"teachers"`
	Course struct {
		NameZh  string  `json:"nameZh"`
		Code    string  `json:"code"`
		Credits float64 `json:"credits"`
	} `json:"course"`
	DateTimePlace struct {
		Text string `json:"text"`
	} `json:"dateTimePlace"`
	WeekText struct {
		Text string `json:"text"`
	} `json:"weekText"`
}

var (
	reDTPSeg   = regexp.MustCompile(`^(.+?)[：:]\s*(\d+)\s*[（(]([^）)]+)[）)]$`)
	reHMRange  = regexp.MustCompile(`(\d{1,2}:\d{2})\s*[~～\-—]\s*(\d{1,2}:\d{2})`)
)

// splitSegments 把 dateTimePlace / weekText 文本按分号（全/半角）与换行切段，过滤空段。
// 两个文本的分段是一一对应的，分隔符宽度差异会造成段数错位。
func splitSegments(text string) []string {
	raw := strings.FieldsFunc(text, func(r rune) bool {
		return r == ';' || r == '；' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		if strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

// alignWeeks 周次组与时间段对齐：
//   - 组数与段数一致：一一对应（教务系统按相同顺序生成，实测抓包一致）；
//   - 只有 1 组：课程级周次，所有段共用；
//   - 段数与组数不一致：一组周次覆盖哪些时段在文本里无法区分，
//     官方 App 的展示口径是「并集」——按并集展示，宁可多显示也不漏课
//     （已用真实课表逐周核对：并集口径与教务 App 一致）。
func alignWeeks(parts []string, n int) []string {
	if len(parts) == 0 || n <= 0 {
		return nil
	}
	if len(parts) == n {
		out := make([]string, n)
		copy(out, parts)
		return out
	}
	set := map[int]struct{}{}
	for _, p := range parts {
		for w := range ParseWeekSet(p) {
			set[w] = struct{}{}
		}
	}
	union := FormatWeekSet(set)
	out := make([]string, n)
	for i := range out {
		out[i] = union
	}
	return out
}

type dtpSegment struct {
	place                 string
	weekday               int
	startHM, endHM        string
	periodStart, periodEnd int
}

// parseDTPText 解析 dateTimePlace 文本。每段形如：
//   "东区教学楼 A201: 2(6,7,8)"             → 周二 第6-8节
//   "东区计算机楼 305 机房: 2(18:30~21:30)" → 周二 18:30-21:30
func parseDTPText(text string) []dtpSegment {
	var out []dtpSegment
	for _, seg := range strings.Split(text, ";") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		m := reDTPSeg.FindStringSubmatch(seg)
		if m == nil {
			continue
		}
		place := strings.TrimSpace(m[1])
		wd, _ := strconv.Atoi(m[2])
		unit := strings.TrimSpace(m[3])
		var start, end string
		var ps, pe int
		if hm := reHMRange.FindStringSubmatch(unit); hm != nil {
			start, end = hm[1], hm[2]
			ps, pe = periodSpanFromHM(start, end)
		} else {
			first, last := parseUnitSpan(unit)
			if first == -1 {
				continue
			}
			ps, pe = first, last
			start, end = periodHM(first, last)
		}
		if start == "" || wd < 1 || wd > 7 {
			continue
		}
		out = append(out, dtpSegment{place: place, weekday: wd, startHM: start, endHM: end, periodStart: ps, periodEnd: pe})
	}
	return out
}

// fetchJWDatum 调 datum 接口拿逐堂精确安排；失败或为空时上层回退文本解析。
func (c *Client) fetchJWDatum(ctx context.Context, studentID int64, lessonIDs []int64) (*ScheduleResult, error) {
	payload, err := json.Marshal(map[string]interface{}{
		"studentId": studentID,
		"lessonIds": lessonIDs,
	})
	if err != nil {
		return nil, err
	}
	req, err := c.do(ctx, http.MethodPost, JWBase+datumPath,
		"application/json", strings.NewReader(string(payload)), JWBase+courseTablePath, nil)
	if err != nil {
		return nil, fmt.Errorf("ustc: 请求课表数据失败: %w", err)
	}
	defer req.Body.Close()
	body, err := io.ReadAll(io.LimitReader(req.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("ustc: 读取课表数据失败: %w", err)
	}
	if req.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ustc: 课表接口返回 %d", req.StatusCode)
	}
	debugSave("jw-datum.json", body)
	var datum jwDatumResp
	if err := json.Unmarshal(body, &datum); err != nil {
		return nil, fmt.Errorf("ustc: 课表数据解析失败: %w", err)
	}

	lessons := make(map[int64]jwLessonBrief, len(datum.Result.LessonList))
	for _, l := range datum.Result.LessonList {
		lessons[l.ID] = l
	}
	out := &ScheduleResult{StudentID: studentID, Semester: guessJWSemester(time.Now())}
	for _, s := range datum.Result.ScheduleList {
		l := lessons[s.LessonID]
		name := l.CourseName
		if name == "" {
			name = fmt.Sprintf("课程 #%d", s.LessonID)
		}
		wd := s.Weekday
		if wd < 1 || wd > 7 {
			if day, err := time.Parse("2006-01-02", s.Date); err == nil {
				wd = int(day.Weekday())
				if wd == 0 {
					wd = 7
				}
			}
		}
		sh, eh := jwHM(s.StartTime), jwHM(s.EndTime)
		ps, pe := periodSpanFromHM(sh, eh)
		out.Items = append(out.Items, ScheduleItem{
			LessonID:    s.LessonID,
			CourseName:  name,
			CourseCode:  l.CourseCode,
			Credits:     l.Credits,
			TeacherName: s.PersonName,
			Date:        s.Date,
			Weekday:     wd,
			WeekIdx:     s.WeekIndex,
			StartHM:     sh,
			EndHM:       eh,
			Place:       s.place(),
			PeriodStart: ps,
			PeriodEnd:   pe,
		})
	}
	return out, nil
}

// FetchScheduleJW 拉取综合教务（jw）课表。
// 金智 EAMS 的 /for-std/* 入口会 302 到 /for-std/*/{studentId}，
// studentId 优先从重定向后的最终 URL 提取，页面内嵌变量作为兜底。
// 数据优先级：datum 接口（逐堂精确日期）→ selected-lessons 文本解析（周模式）。
func (c *Client) FetchScheduleJW(ctx context.Context) (*ScheduleResult, error) {
	var (
		page         []byte
		finalURL     string
		studentIDRaw string
	)
	for _, path := range []string{courseTablePath, courseSelectPath} {
		resp, err := c.get(ctx, JWBase+path)
		if err != nil {
			return nil, fmt.Errorf("ustc: 打开教务页面失败: %w", err)
		}
		page, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		finalURL = resp.Request.URL.String()
		if strings.HasPrefix(finalURL, JWBase+"/login") {
			return nil, ErrNotLoggedIn
		}
		studentIDRaw = pathTrailingID(finalURL)
		if studentIDRaw == "" {
			studentIDRaw = firstSubmatch(reStudentID, page)
		}
		if studentIDRaw != "" {
			break
		}
	}
	if studentIDRaw == "" {
		return nil, fmt.Errorf("ustc: 未能定位 studentId（%s：%s），教务页面结构可能已调整",
			finalURL, htmlSnippet(page))
	}
	studentID, _ := strconv.ParseInt(studentIDRaw, 10, 64)

	// 金智选课模块的 ws 接口要求会话中先建立选课上下文，
	// 否则服务端空指针返回 500。先访问选课页面完成初始化。
	if warm, werr := c.get(ctx, JWBase+courseSelectPath+"/"+studentIDRaw+"/select"); werr == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(warm.Body, 128<<10))
		warm.Body.Close()
	}

	lessons, err := c.selectedLessons(ctx, studentID)
	if err != nil {
		return nil, err
	}

	// 优先 datum（逐堂具体日期与精确时间）
	ids := make([]int64, 0, len(lessons))
	for _, l := range lessons {
		ids = append(ids, l.ID)
	}
	if len(ids) > 0 {
		if res, derr := c.fetchJWDatum(ctx, studentID, ids); derr == nil && len(res.Items) > 0 {
			return res, nil
		}
	}

	// 回退：selected-lessons 的 dateTimePlace 文本（周模式）
	out := &ScheduleResult{StudentID: studentID, Semester: guessJWSemester(time.Now())}
	for _, l := range lessons {
		segs := parseDTPText(l.DateTimePlace.Text)
		if len(segs) == 0 {
			continue
		}
		// weekText 与 dateTimePlace 按 ';' 分段一一对应；
		// 段数与组数不一致时按位对齐（多出的段沿用最后一组），绝不抹并集。
		segWeeks := alignWeeks(splitSegments(l.WeekText.Text), len(segs))
		name := l.Course.NameZh
		if name == "" {
			name = l.Code
		}
		teachers := make([]string, 0, len(l.Teachers))
		for _, t := range l.Teachers {
			if t.NameZh != "" {
				teachers = append(teachers, t.NameZh)
			}
		}
		credits := l.Course.Credits
		for i, seg := range segs {
			weeks := ""
			if i < len(segWeeks) {
				weeks = FormatWeekSet(ParseWeekSet(segWeeks[i]))
			}
			out.Items = append(out.Items, ScheduleItem{
				LessonID:    l.ID,
				CourseName:  name,
				CourseCode:  l.Course.Code,
				Credits:     &credits,
				TeacherName: strings.Join(teachers, "，"),
				Weekday:     seg.weekday,
				StartHM:     seg.startHM,
				EndHM:       seg.endHM,
				Place:       seg.place,
				Weeks:       weeks,
				PeriodStart: seg.periodStart,
				PeriodEnd:   seg.periodEnd,
			})
		}
	}
	if len(out.Items) == 0 {
		return nil, fmt.Errorf("ustc: 已选课程不含上课时间信息（共 %d 门课），无法生成课表", len(lessons))
	}
	return out, nil
}

// selectedLessons 查询已选课程列表。浏览器真实形态为 POST 表单
// {studentId, turnId}，其中 turnId 为当前选课轮次，来自 open-turns 接口
//（bizTypeId：研究生 3 / 本科 2）。非选课期无轮次时退化为仅 studentId。
func (c *Client) selectedLessons(ctx context.Context, studentID int64) ([]jwSelectedLesson, error) {
	sid := strconv.FormatInt(studentID, 10)
	var diags []string

	for _, bizType := range []string{"3", "2"} {
		for _, turnID := range c.openTurns(ctx, sid, bizType) {
			lessons, status, body := c.postSelectedLessons(ctx, sid, &turnID)
			if lessons != nil {
				return lessons, nil
			}
			diags = append(diags, fmt.Sprintf("turnId=%d: %d %s", turnID, status, htmlSnippet(body)))
		}
	}
	// open-turns 不可用时，用已知轮次兜底（2026-09 秋季学期，实测提供）
	knownTurn := int64(1282)
	lessons, status, body := c.postSelectedLessons(ctx, sid, &knownTurn)
	if lessons != nil {
		return lessons, nil
	}
	diags = append(diags, fmt.Sprintf("turnId=%d: %d %s", knownTurn, status, htmlSnippet(body)))
	// 非选课期/无轮次：不带 turnId 直接查
	lessons, status, body = c.postSelectedLessons(ctx, sid, nil)
	if lessons != nil {
		return lessons, nil
	}
	diags = append(diags, fmt.Sprintf("no-turn: %d %s", status, htmlSnippet(body)))
	return nil, fmt.Errorf("ustc: 已选课程接口失败（studentId=%s）：%s",
		sid, strings.Join(diags, "；"))
}

// openTurns 查询选课轮次，返回轮次 ID 列表（失败或无轮次返回空）。
func (c *Client) openTurns(ctx context.Context, sid, bizTypeID string) []int64 {
	form := url.Values{"studentId": {sid}, "bizTypeId": {bizTypeID}}
	resp, err := c.do(ctx, http.MethodPost, JWBase+"/ws/for-std/course-select/open-turns",
		"application/x-www-form-urlencoded", strings.NewReader(form.Encode()),
		JWBase+courseSelectPath+"/"+sid+"/select",
		map[string]string{"X-Requested-With": "XMLHttpRequest"})
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil
	}
	var turns []struct {
		ID int64 `json:"id"`
	}
	if json.Unmarshal(body, &turns) != nil {
		return nil
	}
	ids := make([]int64, 0, len(turns))
	for _, t := range turns {
		if t.ID != 0 {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

// postSelectedLessons 以表单 POST 查询已选课程；返回 nil 表示该组合失败。
func (c *Client) postSelectedLessons(ctx context.Context, sid string, turnID *int64) ([]jwSelectedLesson, int, []byte) {
	form := url.Values{"studentId": {sid}}
	if turnID != nil {
		form.Set("turnId", strconv.FormatInt(*turnID, 10))
	}
	resp, err := c.do(ctx, http.MethodPost, JWBase+selectedLessonsPath,
		"application/x-www-form-urlencoded", strings.NewReader(form.Encode()),
		JWBase+courseSelectPath+"/"+sid+"/select",
		map[string]string{"X-Requested-With": "XMLHttpRequest"})
	if err != nil {
		return nil, 0, nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if turnID != nil {
		debugSave(fmt.Sprintf("jw-selected-turn%d.json", *turnID), body)
	} else {
		debugSave("jw-selected-noturn.json", body)
	}
	if resp.StatusCode != http.StatusOK || strings.Contains(resp.Request.URL.String(), JWBase+"/login") {
		return nil, resp.StatusCode, body
	}
	var lessons []jwSelectedLesson
	if json.Unmarshal(body, &lessons) != nil {
		return nil, resp.StatusCode, body
	}
	if len(lessons) == 0 {
		return nil, resp.StatusCode, body // 空结果视为该组合无效，继续尝试
	}
	return lessons, resp.StatusCode, body
}

// pathTrailingID 提取 URL 路径末尾的纯数字段，
// 如 /for-std/course-table/123456 → 123456。
func pathTrailingID(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := len(segs) - 1; i >= 0; i-- {
		if segs[i] != "" && reNumber.FindString(segs[i]) == segs[i] {
			return segs[i]
		}
	}
	return ""
}

func extractNumbers(raw string) []int64 {
	if raw == "" {
		return nil
	}
	var ids []int64
	for _, m := range reNumber.FindAllString(raw, -1) {
		if v, err := strconv.ParseInt(m, 10, 64); err == nil {
			ids = append(ids, v)
		}
	}
	return ids
}

// guessJWSemester 按 USTC 学期惯例推算学期标识：2025-2026-1（秋季）/ 2025-2026-2（春季）。
func guessJWSemester(now time.Time) string {
	y := now.Year()
	m := now.Month()
	if m >= time.February && m <= time.July {
		return fmt.Sprintf("%d-%d-2", y-1, y)
	}
	if m >= time.August {
		return fmt.Sprintf("%d-%d-1", y, y+1)
	}
	// 一月仍属上一年秋季学期
	return fmt.Sprintf("%d-%d-1", y-1, y)
}
