package gantt

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	dayMillis = 86_400_000
	dateLimit = 8_640_000_000_000_000 // Millisecond range of the reference calendar.
)

type dateFormat struct {
	template string
	pattern  *regexp.Regexp
	tokens   []string
}

var dateToken = regexp.MustCompile(`\[[^\]]*\]|YYYY|YY?|MMMM|MMM|MM?|Do|DD?|HH?|hh?|mm?|ss?|S{1,3}|ZZ?|[AaQ]`)

func compileDateFormat(template string) (dateFormat, error) {
	format := dateFormat{template: template}
	if template == "X" || template == "x" {
		return format, nil
	}
	var pattern strings.Builder
	pattern.WriteByte('^')
	end := 0
	for _, match := range dateToken.FindAllStringIndex(template, -1) {
		pattern.WriteString(regexp.QuoteMeta(template[end:match[0]]))
		token := template[match[0]:match[1]]
		end = match[1]
		if token[0] == '[' {
			pattern.WriteString(regexp.QuoteMeta(token[1 : len(token)-1]))
			continue
		}
		format.tokens = append(format.tokens, token)
		pattern.WriteByte('(')
		pattern.WriteString(tokenPattern(token))
		pattern.WriteByte(')')
	}
	pattern.WriteString(regexp.QuoteMeta(template[end:]))
	pattern.WriteByte('$')
	var err error
	format.pattern, err = regexp.Compile(pattern.String())
	return format, err
}

func tokenPattern(token string) string {
	switch token {
	case "YYYY":
		return `[0-9]{4}`
	case "Y":
		return `[+-]?[0-9]{1,6}`
	case "YY", "MM", "DD", "HH", "hh", "mm", "ss", "SS":
		return `[0-9]{2}`
	case "S", "Q":
		return `[0-9]`
	case "SSS":
		return `[0-9]{3}`
	case "MMM":
		return `[A-Za-z]{3}`
	case "MMMM":
		return `[A-Za-z]+`
	case "Do":
		return `[0-9]{1,2}(?:st|nd|rd|th)`
	case "Z":
		return `Z|[+-][0-9]{2}:[0-9]{2}`
	case "ZZ":
		return `Z|[+-][0-9]{4}`
	case "a", "A":
		return `(?i:am|pm)`
	default:
		return `[0-9]{1,2}`
	}
}

// clockFields are completed with the injected date when the template omits
// part of the calendar, as with HH:mm or D.
type clockFields struct {
	year, month, day   int
	hour, min, sec, ms int
	zone, period       string
	longHour           bool
}

func (f dateFormat) parse(text string, now time.Time) (time.Time, bool) {
	if f.template == "X" || f.template == "x" {
		n, err := strconv.ParseInt(text, 10, 64)
		if f.template == "X" {
			if n < -dateLimit/1000 || n > dateLimit/1000 {
				return time.Time{}, false
			}
			n *= 1000
		}
		if err != nil || n < -dateLimit || n > dateLimit {
			return time.Time{}, false
		}
		return time.UnixMilli(n).In(now.Location()), true
	}
	if len(f.tokens) == 0 {
		return time.Time{}, false
	}
	matches := f.pattern.FindStringSubmatch(text)
	if matches == nil {
		return time.Time{}, false
	}
	fields := clockFields{year: now.Year(), month: int(now.Month()), day: now.Day()}
	var hasYear, hasMonth, hasDay bool
	for i, token := range f.tokens {
		value := matches[i+1]
		n, _ := strconv.Atoi(value)
		switch token {
		case "Y", "YY", "YYYY":
			if token == "YY" {
				if n <= 68 {
					n += 2000
				} else {
					n += 1900
				}
			}
			fields.year, hasYear = n, true
		case "M", "MM", "MMM", "MMMM", "Q":
			switch token {
			case "MMM", "MMMM":
				n = int(monthNumber(value))
			case "Q":
				n = (n-1)*3 + 1
				if n > 12 {
					return time.Time{}, false
				}
			}
			fields.month, hasMonth = n, true
		case "D", "DD", "Do":
			if token == "Do" {
				n, _ = strconv.Atoi(value[:len(value)-2])
				if value[len(value)-2:] != ordinalSuffix(n) {
					return time.Time{}, false
				}
			}
			fields.day, hasDay = n, true
		case "H", "HH", "h", "hh":
			fields.hour, fields.longHour = n, token[0] == 'H'
		case "m", "mm":
			fields.min = n
		case "s", "ss":
			fields.sec = n
		case "S":
			fields.ms = n * 100
		case "SS":
			fields.ms = n * 10
		case "SSS":
			fields.ms = n
		case "a", "A":
			fields.period = strings.ToLower(value)
		case "Z", "ZZ":
			fields.zone = value
		}
	}
	if hasYear && !hasMonth {
		fields.month = 1
	}
	if !hasDay && (hasYear || hasMonth) {
		fields.day = 1
	}
	return fields.time(now.Location())
}

func (f clockFields) time(loc *time.Location) (time.Time, bool) {
	if f.period != "" && !f.longHour {
		if f.hour < 1 || f.hour > 12 {
			return time.Time{}, false
		}
		f.hour %= 12
		if f.period == "pm" {
			f.hour += 12
		}
	}
	if f.month < 1 || f.month > 12 || f.day < 1 || f.day > monthDays(f.year, time.Month(f.month)) ||
		f.hour > 23 || f.min > 59 || f.sec > 59 {
		return time.Time{}, false
	}
	zone := loc
	if f.zone != "" {
		layout := "Z0700"
		if strings.ContainsRune(f.zone, ':') {
			layout = "Z07:00"
		}
		offset, err := time.Parse(layout, f.zone)
		if err != nil {
			return time.Time{}, false
		}
		zone = offset.Location()
	}
	t := time.Date(f.year, time.Month(f.month), f.day, f.hour, f.min, f.sec, f.ms*int(time.Millisecond), zone)
	return t.In(loc), t.Day() == f.day && t.Hour() == f.hour && validTime(t)
}

func monthNumber(text string) time.Month {
	for month := time.January; month <= time.December; month++ {
		name := month.String()
		if len(text) == 3 {
			name = name[:3]
		}
		if strings.EqualFold(text, name) {
			return month
		}
	}
	return 0
}

func ordinalSuffix(day int) string {
	if day >= 11 && day <= 13 {
		return "th"
	}
	switch day % 10 {
	case 1:
		return "st"
	case 2:
		return "nd"
	case 3:
		return "rd"
	default:
		return "th"
	}
}

var isoDate = regexp.MustCompile(`^([0-9]{3,4})[-/]([0-9]{1,2})[-/]([0-9]{1,2})$`)

func readAbsolute(text string, now time.Time) (time.Time, bool) {
	// Mermaid gives long-form dates a fallback even when the chart uses a custom template.
	if m := isoDate.FindStringSubmatch(text); m != nil {
		year, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		day, _ := strconv.Atoi(m[3])
		return (clockFields{year: year, month: month, day: day}).time(now.Location())
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if d, err := time.ParseInLocation(layout, text, now.Location()); err == nil {
			return d.In(now.Location()), true
		}
	}
	return time.Time{}, false
}

func validTime(t time.Time) bool {
	if t.Year() < -300_000 || t.Year() > 300_000 {
		return false
	}
	return t.UnixMilli() >= -dateLimit && t.UnixMilli() <= dateLimit
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func monthDays(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

type duration struct {
	amount float64
	unit   string
}

var durationPattern = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(ms|[smhdwMy])$`)

func readDuration(text string) (duration, bool) {
	m := durationPattern.FindStringSubmatch(text)
	if m == nil {
		return duration{}, false
	}
	amount, _ := strconv.ParseFloat(m[1], 64)
	return duration{amount: amount, unit: m[2]}, true
}

func (d duration) add(start time.Time) (time.Time, bool) {
	var end time.Time
	switch d.unit {
	case "y", "M":
		months := d.amount
		if d.unit == "y" {
			months = math.Trunc(months) * 12
		}
		if months > 7_000_000 {
			return time.Time{}, false
		}
		base := start.AddDate(0, int(months), 1-start.Day())
		end = base.AddDate(0, 0, min(start.Day(), monthDays(base.Year(), base.Month()))-1)
	case "d", "w":
		days := d.amount
		if d.unit == "w" {
			days *= 7
		}
		if days > 2*dateLimit/dayMillis {
			return time.Time{}, false
		}
		end = start.AddDate(0, 0, int(math.Round(days)))
	default:
		amount := d.amount
		switch d.unit {
		case "h":
			amount *= 3_600_000
		case "m":
			amount *= 60_000
		case "s":
			amount *= 1_000
		}
		if amount > 2*dateLimit {
			return time.Time{}, false
		}
		end = time.UnixMilli(start.UnixMilli() + int64(amount)).In(start.Location())
	}
	return end, validTime(end)
}
