package optlab

import "math"

// Stat summarises repeated measurements: mean, sample SD and a 95% Student-t interval of the mean.
type Stat struct {
	N      int     `json:"n"`
	Mean   float64 `json:"mean"`
	SD     float64 `json:"sd"`
	CILow  float64 `json:"ci_low"`
	CIHigh float64 `json:"ci_high"`
}

var tCrit = map[int]float64{4: 2.776, 9: 2.262, 14: 2.145, 19: 2.093, 24: 2.064, 29: 2.045, 39: 2.023, 49: 2.009, 99: 1.984}

// tValue is the two-sided 95% critical value for df degrees of freedom: the table entry at or below df
// (slightly conservative between entries), 3.18 for df < 4, and 1.96 beyond the table.
func tValue(df int) float64 {
	if df < 4 {
		return 3.18
	}
	best, v := 0, 1.96
	for d, c := range tCrit {
		if d <= df && d >= best {
			best, v = d, c
		}
	}
	return v
}

func Summarise(x []float64) Stat {
	s := Stat{N: len(x)}
	if len(x) == 0 {
		return s
	}
	for _, v := range x {
		s.Mean += v
	}
	s.Mean /= float64(len(x))
	if len(x) > 1 {
		for _, v := range x {
			s.SD += (v - s.Mean) * (v - s.Mean)
		}
		s.SD = math.Sqrt(s.SD / float64(len(x)-1))
		h := tValue(len(x)-1) * s.SD / math.Sqrt(float64(len(x)))
		s.CILow, s.CIHigh = s.Mean-h, s.Mean+h
	} else {
		s.CILow, s.CIHigh = s.Mean, s.Mean
	}
	return s
}
