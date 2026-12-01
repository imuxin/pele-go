package gantt

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type tickUnit uint8

const (
	millisecond tickUnit = iota
	second
	minute
	hour
	day
	week
	month
	year
)

type tickInterval struct {
	unit tickUnit
	step int
}

var intervalPattern = regexp.MustCompile(`^([1-9][0-9]*)(millisecond|second|minute|hour|day|week|month)$`)

func parseInterval(text string) tickInterval {
	m := intervalPattern.FindStringSubmatch(text)
	if m == nil {
		return tickInterval{}
	}
	n, err := strconv.ParseUint(m[1], 10, 32)
	if err != nil {
		return tickInterval{}
	}
	for u, name := range [...]string{"millisecond", "second", "minute", "hour", "day", "week", "month"} {
		if m[2] == name {
			return tickInterval{tickUnit(u), int(n)}
		}
	}
	return tickInterval{}
}

func axisTicks(start, stop time.Time, interval string, weekday time.Weekday, count, limit int) []time.Time {
	if stop.Equal(start) {
		return []time.Time{start}
	}
	if explicit := parseInterval(interval); explicit.step > 0 {
		if ticks := explicit.ticks(start, stop, weekday, limit); len(ticks) > 0 {
			return ticks
		}
	}
	spacing := float64(stop.UnixMilli()-start.UnixMilli()) / float64(count)
	choices := [...]tickInterval{
		{millisecond, 1}, {millisecond, 5}, {millisecond, 10}, {millisecond, 50}, {millisecond, 100}, {millisecond, 250}, {millisecond, 500},
		{second, 1}, {second, 5}, {second, 15}, {second, 30}, {minute, 1}, {minute, 5}, {minute, 15}, {minute, 30},
		{hour, 1}, {hour, 3}, {hour, 6}, {hour, 12}, {day, 1}, {day, 2}, {week, 1}, {month, 1}, {month, 3}, {year, 1},
	}
	selected, distance := choices[0], math.Inf(1)
	for _, choice := range choices {
		ms := [...]float64{1, 1000, 60_000, 3_600_000, dayMillis, 7 * dayMillis, 30 * dayMillis, 365 * dayMillis}[choice.unit]
		if d := math.Abs(math.Log(max(1, spacing) / (ms * float64(choice.step)))); d < distance {
			selected, distance = choice, d
		}
	}
	if years := spacing / (365 * dayMillis); years > 1 {
		power := math.Pow(10, math.Floor(math.Log10(years)))
		switch n := years / power; {
		case n >= math.Sqrt(50):
			power *= 10
		case n >= math.Sqrt(10):
			power *= 5
		case n >= math.Sqrt2:
			power *= 2
		}
		selected = tickInterval{year, int(power)}
	}
	if ticks := selected.ticks(start, stop, time.Sunday, 4*count+8); len(ticks) > 0 {
		return ticks
	}
	return []time.Time{start}
}

func (iv tickInterval) ticks(start, stop time.Time, weekday time.Weekday, limit int) []time.Time {
	var ticks []time.Time
	for t := iv.floor(start, weekday); !t.After(stop); {
		if !t.Before(start) && iv.matches(t) {
			if len(ticks) == limit {
				return nil
			}
			ticks = append(ticks, t)
		}
		next := iv.next(t)
		if !next.After(t) {
			break
		}
		t = next
	}
	return ticks
}

func (iv tickInterval) floor(t time.Time, weekday time.Weekday) time.Time {
	y, m, _ := t.Date()
	switch iv.unit {
	case millisecond:
		ms := t.UnixMilli()
		return time.UnixMilli(ms - mod(ms, int64(iv.step))).In(t.Location())
	case second:
		return t.Truncate(time.Second)
	case minute:
		return t.Add(-time.Duration(t.Second())*time.Second - time.Duration(t.Nanosecond()))
	case hour:
		return t.Add(-time.Duration(t.Minute())*time.Minute - time.Duration(t.Second())*time.Second - time.Duration(t.Nanosecond()))
	case day:
		return midnight(t)
	case week:
		start := weekStart(t, weekday)
		if iv.step == 1 {
			return start
		}
		epoch := weekStart(time.Unix(0, 0).In(t.Location()), weekday)
		weeks := (dateOrdinal(start) - dateOrdinal(epoch)) / 7
		return start.AddDate(0, 0, -int(mod(weeks, int64(iv.step)))*7)
	case month:
		return time.Date(y, m, 1, 0, 0, 0, 0, t.Location())
	default:
		y -= int(mod(int64(y), int64(iv.step)))
		return time.Date(y, time.January, 1, 0, 0, 0, 0, t.Location())
	}
}

func (iv tickInterval) next(t time.Time) time.Time {
	switch iv.unit {
	case millisecond:
		return t.Add(time.Duration(iv.step) * time.Millisecond)
	case second:
		return t.Add(time.Second)
	case minute:
		return t.Add(time.Minute)
	case hour:
		return t.Add(time.Hour)
	case day:
		return midnight(t.AddDate(0, 0, 1))
	case week:
		return midnight(t.AddDate(0, 0, 7*iv.step))
	case month:
		return t.AddDate(0, 1, 0)
	default:
		return t.AddDate(iv.step, 0, 0)
	}
}

func (iv tickInterval) matches(t time.Time) bool {
	var index int
	switch iv.unit {
	case second:
		index = t.Second()
	case minute:
		index = t.Minute()
	case hour:
		index = t.Hour()
	case day:
		index = t.Day() - 1
	case month:
		index = int(t.Month()) - 1
	}
	return index%iv.step == 0
}

func weekStart(t time.Time, first time.Weekday) time.Time {
	return midnight(t).AddDate(0, 0, -int((t.Weekday()-first+7)%7))
}

func dateOrdinal(t time.Time) int64 {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / (dayMillis / 1000)
}

func mod(n, divisor int64) int64 { return (n%divisor + divisor) % divisor }

func formatAxis(format string, t time.Time) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' || i+1 >= len(format) {
			b.WriteByte(format[i])
			continue
		}
		i++
		pad := byte('0')
		if format[i] == 'e' {
			pad = ' '
		}
		if strings.ContainsRune("-_0", rune(format[i])) && i+1 < len(format) {
			pad = format[i]
			if pad == '_' {
				pad = ' '
			}
			i++
		}
		b.WriteString(axisField(format[i], pad, t))
	}
	return b.String()
}

func axisField(field, pad byte, t time.Time) string {
	var n, width int
	switch field {
	case 'a':
		return t.Weekday().String()[:3]
	case 'A':
		return t.Weekday().String()
	case 'b':
		return t.Month().String()[:3]
	case 'B':
		return t.Month().String()
	case 'p':
		return t.Format("PM")
	case 'Z':
		return t.Format("-0700")
	case 'x':
		return t.Format("1/2/2006")
	case 'X':
		return t.Format("3:04:05 PM")
	case 'c':
		return t.Format("1/2/2006, 3:04:05 PM")
	case 'Q':
		return strconv.FormatInt(t.UnixMilli(), 10)
	case 's':
		return strconv.FormatInt(t.Unix(), 10)
	case 'd', 'e':
		n, width = t.Day(), 2
	case 'f':
		n, width = t.Nanosecond()/1000, 6
	case 'g', 'G':
		n, _ = t.ISOWeek()
		if field == 'g' {
			n, width = n%100, 2
		} else {
			width = 4
		}
	case 'H':
		n, width = t.Hour(), 2
	case 'I':
		n, width = (t.Hour()+11)%12+1, 2
	case 'j':
		n, width = t.YearDay(), 3
	case 'L':
		n, width = t.Nanosecond()/int(time.Millisecond), 3
	case 'm':
		n, width = int(t.Month()), 2
	case 'M':
		n, width = t.Minute(), 2
	case 'q':
		n = (int(t.Month())-1)/3 + 1
	case 'S':
		n, width = t.Second(), 2
	case 'u':
		n = (int(t.Weekday())+6)%7 + 1
	case 'U', 'W':
		first := time.Sunday
		if field == 'W' {
			first = time.Monday
		}
		n, width = (t.YearDay()+6-int((t.Weekday()-first+7)%7))/7, 2
	case 'V':
		_, n = t.ISOWeek()
		width = 2
	case 'w':
		n = int(t.Weekday())
	case 'y':
		n, width = t.Year()%100, 2
	case 'Y':
		n, width = t.Year()%10_000, 4
	default:
		return string(field)
	}
	if pad == '-' {
		return strconv.Itoa(n)
	}
	var sign string
	if n < 0 {
		sign, n = "-", -n
	}
	digits := strconv.Itoa(n)
	return sign + strings.Repeat(string(pad), max(0, width-len(digits))) + digits
}
