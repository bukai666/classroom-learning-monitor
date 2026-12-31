package stat

import "testing"

func TestMetricsThreeScores(t *testing.T) {
	m := Compute([]int{6, 4, 2})
	if m.SubmitCount != 3 {
		t.Fatalf("submit=%d", m.SubmitCount)
	}
	if m.Dist[2] != 1 || m.Dist[4] != 1 || m.Dist[6] != 1 {
		t.Fatalf("dist=%v", m.Dist)
	}
	if m.Avg == nil || *m.Avg != 4.00 {
		t.Fatalf("avg=%v", m.Avg)
	}
	if m.Variance == nil || *m.Variance != 2.67 {
		t.Fatalf("var=%v", m.Variance)
	}
}

func TestMetricsEmptyAndSingle(t *testing.T) {
	empty := Compute(nil)
	if empty.SubmitCount != 0 || empty.Avg != nil || empty.Variance != nil {
		t.Fatalf("empty=%+v", empty)
	}
	one := Compute([]int{5})
	if one.SubmitCount != 1 || one.Avg == nil || *one.Avg != 5 || one.Variance == nil || *one.Variance != 0 {
		t.Fatalf("one=%+v", one)
	}
}
