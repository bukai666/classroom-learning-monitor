package classroom

import "strconv"

func sprintf2(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}
