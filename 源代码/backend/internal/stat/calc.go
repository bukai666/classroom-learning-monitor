package stat

import "math"

type Metrics struct {
	SubmitCount int
	Dist        map[int]int
	Avg         *float64
	Variance    *float64
}

func Compute(scores []int) Metrics {
	m := Metrics{Dist: map[int]int{1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0}}
	n := len(scores)
	m.SubmitCount = n
	if n == 0 {
		return m
	}
	sum := 0.0
	for _, s := range scores {
		m.Dist[s]++
		sum += float64(s)
	}
	avg := round2(sum / float64(n))
	m.Avg = &avg
	if n == 1 {
		zero := 0.0
		m.Variance = &zero
		return m
	}
	acc := 0.0
	mean := sum / float64(n)
	for _, s := range scores {
		d := float64(s) - mean
		acc += d * d
	}
	v := round2(acc / float64(n))
	m.Variance = &v
	return m
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
