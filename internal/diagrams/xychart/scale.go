package xychart

import (
	"math"
	"strconv"
	"strings"
)

type interval struct{ first, last float64 }

func (r interval) ordered() (lo, hi float64) {
	return min(r.first, r.last), max(r.first, r.last)
}

func (r interval) contains(value float64) bool {
	lo, hi := r.ordered()
	return lo <= value && value <= hi
}

func (r interval) clamp(value float64) float64 {
	lo, hi := r.ordered()
	return min(max(lo, value), hi)
}

func (r interval) fraction(value float64) float64 {
	if math.IsInf(r.last-r.first, 0) {
		return (value/2 - r.first/2) / (r.last/2 - r.first/2)
	}
	return (value - r.first) / (r.last - r.first)
}

func (m chart) valueRange(bars int) (interval, bool) {
	if m.y.hasRange && m.y.domain.first != m.y.domain.last {
		return m.y.domain, true
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, s := range m.series {
		for _, d := range s.data[:m.visibleCount(s)] {
			lo = min(lo, d.value)
			hi = max(hi, d.value)
		}
	}
	if bars > 0 {
		lo, hi = min(lo, 0), max(hi, 0)
	}
	if lo > hi || (lo == 0 && hi == 0) {
		return interval{0, 1}, false
	}
	if lo == hi {
		spread := math.Abs(lo) / 2
		value := lo
		lo = max(-math.MaxFloat64, lo-spread)
		hi = min(math.MaxFloat64, hi+spread)
		if lo == hi {
			lo, hi = min(value, 0), max(value, 0)
		}
	}
	return interval{lo, hi}, false
}

func (m chart) visibleCount(s series) int {
	if m.x.categories != nil {
		return min(len(m.x.categories), len(s.data))
	}
	return len(s.data)
}

func tickCount(length, spacing float64) int {
	return int(min(10, max(2, math.Floor(length/spacing))))
}

// Below one, represent the step as a negative reciprocal so labels such as
// 0.3 are computed by division and keep their decimal spelling.
func tickStep(r interval, count int) float64 {
	lo, hi := r.ordered()
	span := hi - lo
	raw := span / float64(count)
	if math.IsInf(span, 0) {
		raw = hi/float64(count) - lo/float64(count)
	}
	if raw == 0 {
		return 0
	}
	power := int(math.Floor(math.Log10(raw)))
	if power < -308 {
		return 0
	}
	unit := raw / math.Pow10(power)
	factor := 1.0
	switch {
	case unit >= 7.07:
		factor = 10
	case unit >= 3.16:
		factor = 5
	case unit >= 1.41:
		factor = 2
	}
	if power < 0 {
		return -math.Pow10(-power) / factor
	}
	return factor * math.Pow10(power)
}

func tickIndex(step, value float64) float64 {
	if step < 0 {
		return value * -step
	}
	return value / step
}

func tickValue(step, index float64) float64 {
	if step < 0 {
		return index / -step
	}
	return index * step
}

func (r interval) rounded(step float64) interval {
	if step == 0 || math.IsInf(step, 0) {
		return r
	}
	lo := tickValue(step, math.Floor(tickIndex(step, r.first)+1e-9))
	hi := tickValue(step, math.Ceil(tickIndex(step, r.last)-1e-9))
	if !math.IsInf(lo, 0) && !math.IsInf(hi, 0) {
		return interval{min(lo, r.first), max(hi, r.last)}
	}
	return r
}

func (r interval) ticks(step float64) []float64 {
	lo, hi := r.ordered()
	if lo == hi {
		return []float64{lo}
	}
	if step == 0 || math.IsInf(step, 0) {
		return []float64{lo, hi}
	}
	first, last := math.Round(tickIndex(step, lo)), math.Round(tickIndex(step, hi))
	if tickValue(step, first) < lo {
		first++
	}
	if tickValue(step, last) > hi {
		last--
	}
	var values []float64
	for offset := 0; offset < 100; offset++ {
		i := first + float64(offset)
		if i > last {
			break
		}
		value := tickValue(step, i)
		if lo <= value && value <= hi && (len(values) == 0 || values[len(values)-1] != value) {
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return []float64{lo, hi}
	}
	return values
}

func valueLabel(value float64) string {
	if value == 0 {
		return "0"
	}
	if magnitude := math.Abs(value); magnitude >= 1e-6 && magnitude < 1e21 {
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	return strings.Replace(strconv.FormatFloat(value, 'e', -1, 64), "e-0", "e-", 1)
}
