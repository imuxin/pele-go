package gantt

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

type calendar struct {
	days          [7]bool
	omit, include map[string]bool
	format        []datePart
}

func (m *chart) calendar() calendar {
	c := calendar{omit: make(map[string]bool), include: make(map[string]bool)}
	for _, token := range m.excludes {
		token = strings.ToLower(token)
		c.omit[token] = true
		if token == "weekends" {
			c.days[m.weekend], c.days[(m.weekend+1)%7] = true, true
		} else if day, ok := weekday(token); ok {
			c.days[day] = true
		}
	}
	for _, token := range m.includes {
		c.include[strings.ToLower(token)] = true
	}
	if c.hasExclusions() && m.format.template != "YYYY-MM-DD" {
		c.format = calendarFormat(m.format.template)
	}
	return c
}

func (c calendar) hasExclusions() bool { return len(c.omit) > 0 }

// Compare each candidate by its full date and by its chart format. Parsing
// the tokens against Now would turn a recurring value such as D=15 into one date.
func (c calendar) excluded(t time.Time) bool {
	weekday := c.days[t.Weekday()]
	if weekday && len(c.include) == 0 {
		return true
	}
	var buf [64]byte
	iso := t.AppendFormat(buf[:0], time.DateOnly)
	if c.include[string(iso)] {
		return false
	}
	excluded := weekday || c.omit[string(iso)]
	if len(c.format) == 0 || excluded && len(c.include) == 0 {
		return excluded
	}
	shown := buf[:0]
	for _, part := range c.format {
		shown = part.append(shown, t)
	}
	for i, b := range shown {
		if 'A' <= b && b <= 'Z' {
			shown[i] = b + ('a' - 'A')
		}
	}
	return !c.include[string(shown)] && (excluded || c.omit[string(shown)])
}

type datePart struct {
	literal string
	token   string
}

// The formatter recognizes fields such as dddd and WW even when the task date
// parser cannot read them. A task can still specify an ISO date in that chart.
var formattedDateToken = regexp.MustCompile(`\[[^\]]+\]|YYYY|YY|M{1,4}|Do|DD?|d{1,4}|HH?|hh?|mm?|ss?|SSS|ZZ?|GGGG|gggg|WW?|wo|ww?|zzz|z|kk?|[AaQXx]`)

func calendarFormat(template string) []datePart {
	var parts []datePart
	end := 0
	for _, match := range formattedDateToken.FindAllStringIndex(template, -1) {
		literal := template[end:match[0]]
		end = match[1]
		token := template[match[0]:end]
		switch token {
		case "w", "ww", "wo", "gggg", "z", "zzz":
			return nil // These fields need plugins the reference calendar does not load.
		}
		if token[0] == '[' {
			literal += token[1 : len(token)-1]
			token = ""
		}
		parts = append(parts, datePart{literal: strings.ToLower(literal), token: token})
	}
	if literal := template[end:]; literal != "" {
		parts = append(parts, datePart{literal: strings.ToLower(literal)})
	}
	return parts
}

func (p datePart) append(dst []byte, t time.Time) []byte {
	dst = append(dst, p.literal...)
	var layout string
	switch p.token {
	case "YYYY":
		layout = "2006"
	case "YY":
		layout = "06"
	case "M":
		layout = "1"
	case "MM":
		layout = "01"
	case "MMM":
		layout = "Jan"
	case "MMMM":
		layout = "January"
	case "D":
		layout = "2"
	case "DD":
		layout = "02"
	case "Do":
		return append(strconv.AppendInt(dst, int64(t.Day()), 10), ordinalSuffix(t.Day())...)
	case "d":
		return strconv.AppendInt(dst, int64(t.Weekday()), 10)
	case "dd":
		return append(dst, t.Weekday().String()[:2]...)
	case "ddd":
		layout = "Mon"
	case "dddd":
		layout = "Monday"
	case "H", "HH":
		if p.token == "H" {
			return strconv.AppendInt(dst, int64(t.Hour()), 10)
		}
		layout = "15"
	case "h":
		layout = "3"
	case "hh":
		layout = "03"
	case "m":
		layout = "4"
	case "mm":
		layout = "04"
	case "s":
		layout = "5"
	case "ss":
		layout = "05"
	case "a":
		layout = "pm"
	case "A":
		layout = "PM"
	case "SSS":
		return append(dst, axisField('L', '0', t)...)
	case "Z":
		layout = "-07:00"
	case "ZZ":
		layout = "-0700"
	case "Q":
		return append(dst, axisField('q', '0', t)...)
	case "X":
		return strconv.AppendInt(dst, t.Unix(), 10)
	case "x":
		return strconv.AppendInt(dst, t.UnixMilli(), 10)
	case "W":
		_, week := t.ISOWeek()
		return strconv.AppendInt(dst, int64(week), 10)
	case "WW":
		return append(dst, axisField('V', '0', t)...)
	case "GGGG":
		year, _ := t.ISOWeek()
		return strconv.AppendInt(dst, int64(year), 10)
	case "k", "kk":
		hour := (t.Hour()+23)%24 + 1
		if p.token == "kk" && hour < 10 {
			dst = append(dst, '0')
		}
		return strconv.AppendInt(dst, int64(hour), 10)
	default:
		return dst
	}
	return t.AppendFormat(dst, layout)
}
