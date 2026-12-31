package timetable

// foldToEntries 周次推导的单元测试（内部包，直接访问未导出函数）。

import (
	"testing"
	"time"

	"classmonitor/internal/ustc"
)

func TestSemesterWeek1(t *testing.T) {
	// 2026-09-01 是周二 → 2026-2027-1 第 1 周周一 = 2026-08-31
	w1 := SemesterWeek1("2026-2027-1")
	if y, m, d := w1.Date(); y != 2026 || m != time.August || d != 31 {
		t.Fatalf("fall week1 = %s", w1)
	}
	// 春季：2027-02-15 后首个周一 = 2027-02-15（恰为周一则当天）
	w2 := SemesterWeek1("2026-2027-2")
	if w2.Weekday() != time.Monday || w2.Before(time.Date(2027, 2, 15, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("spring week1 = %s", w2)
	}
}

func TestWeekOfDate(t *testing.T) {
	w1 := SemesterWeek1("2026-2027-1") // 2026-08-31
	cases := map[string]int{
		"2026-08-31": 1, // 学期第 1 周周一
		"2026-09-06": 1, // 第 1 周周日
		"2026-09-07": 2,
		"2026-09-15": 3, // 周二
		"2026-09-22": 4, // 今天对应的周
		"2026-08-20": 1, // 学期开始前钳到第 1 周
	}
	for date, want := range cases {
		if got := weekOfDate(date, w1); got != want {
			t.Errorf("weekOfDate(%s) = %d, want %d", date, got, want)
		}
	}
}

func TestFoldDerivesWeeksFromDate(t *testing.T) {
	// datum 链路：只有具体日期、没有 Weeks。
	// 若不按日期推算周次，Weeks 为空会被渲染层当成"全学期"，不在本周的课也会出现。
	schedule := &ustc.ScheduleResult{
		Semester: "2026-2027-1",
		Items: []ustc.ScheduleItem{
			{CourseName: "线性代数", Date: "2026-09-08", StartHM: "08:00", EndHM: "09:35", Weekday: 2},
			{CourseName: "线性代数", Date: "2026-09-15", StartHM: "08:00", EndHM: "09:35", Weekday: 2},
			{CourseName: "线性代数", Date: "2026-09-22", StartHM: "08:00", EndHM: "09:35", Weekday: 2},
		},
	}
	entries := foldToEntries(schedule)
	if len(entries) != 1 {
		t.Fatalf("folded=%d entries, want 1: %+v", len(entries), entries)
	}
	if entries[0].Weeks != "2~4" {
		t.Fatalf("weeks = %q, want 2~4（3 个日期分别在第 2/3/4 周）", entries[0].Weeks)
	}
	if entries[0].FirstDate != "2026-09-08" {
		t.Fatalf("first_date = %q", entries[0].FirstDate)
	}
}

func TestFoldKeepsExplicitWeeks(t *testing.T) {
	// yjs 链路：显式 Weeks 优先，不被日期推导覆盖。
	schedule := &ustc.ScheduleResult{
		Semester: "2026-2027-1",
		Items: []ustc.ScheduleItem{
			{CourseName: "算法", Date: "2026-09-08", Weeks: "7~13", StartHM: "18:30", EndHM: "21:30", Weekday: 2},
			{CourseName: "算法", Date: "2026-10-13", Weeks: "7~13", StartHM: "18:30", EndHM: "21:30", Weekday: 2},
		},
	}
	entries := foldToEntries(schedule)
	if len(entries) != 1 || entries[0].Weeks != "7~13" {
		t.Fatalf("entries=%+v", entries)
	}
}

func TestFoldPrefersOfficialWeekIdx(t *testing.T) {
	// datum 逐堂接口的官方 weekIndex 是最高优先级周次来源。
	schedule := &ustc.ScheduleResult{
		Semester: "2026-2027-1",
		Items: []ustc.ScheduleItem{
			{CourseName: "算法设计与分析", Weekday: 2, StartHM: "14:00", EndHM: "16:40", WeekIdx: 2},
			{CourseName: "算法设计与分析", Weekday: 2, StartHM: "14:00", EndHM: "16:40", WeekIdx: 3},
			{CourseName: "算法设计与分析", Weekday: 2, StartHM: "14:00", EndHM: "16:40", WeekIdx: 4},
			{CourseName: "算法设计与分析", Weekday: 2, StartHM: "14:00", EndHM: "16:40", WeekIdx: 5},
			{CourseName: "算法设计与分析", Weekday: 2, StartHM: "14:00", EndHM: "16:40", WeekIdx: 7},
			{CourseName: "算法设计与分析", Weekday: 2, StartHM: "14:00", EndHM: "16:40", WeekIdx: 8},
		},
	}
	entries := foldToEntries(schedule)
	if len(entries) != 1 {
		t.Fatalf("entries=%+v", entries)
	}
	if entries[0].Weeks != "2~5,7~8" {
		t.Fatalf("weeks=%q, want 2~5,7~8", entries[0].Weeks)
	}
}
