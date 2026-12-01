// Package gantt parses and lays out Mermaid Gantt charts.
package gantt

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type chart struct {
	title, accTitle, description string
	format                       dateFormat
	axisFormat, interval         string
	weekday, weekend             time.Weekday
	includes, excludes           []string
	inclusiveEnd, topAxis        bool
	today                        marker
	settings                     layoutSettings
	sections                     []string
	tasks                        []task
	byID                         map[string]int
}

type task struct {
	id, label, href string
	section         int
	flags           taskFlags
	start, end      timing
	at              source
}

type taskFlags uint8

const (
	active taskFlags = 1 << iota
	done
	critical
	milestone
	vertical
	clickable
)

func (t task) has(flag taskFlags) bool { return t.flags&flag != 0 }

func (t task) scheduleError(code, message string) error {
	return t.at.diagnostic(code, fmt.Sprintf("Task %q: %s", t.label, message))
}

type timing struct {
	date string
	refs []string
}

// Parse reads the chart and its scheduling rules. Layout resolves dates using
// the supplied clock, including dates whose format leaves fields implicit.
func Parse(in syntax.Input) (scene.Model, error) {
	header := newSource(syntax.Line{Number: in.HeaderLine, Text: in.Header}, 0)
	word, _ := splitWord(header.text())
	word, _, _ = strings.Cut(word, "%")
	if !strings.EqualFold(word, "gantt") {
		return nil, header.diagnostic(syntax.CodeSyntax, "Expected a gantt header.")
	}
	lines := append([]syntax.Line{header.line}, in.Lines...)
	m := newChart(in)
	format := "YYYY-MM-DD"
	formatAt := header
	autoID := 0
	for i := 0; i < len(lines); i++ {
		offset := 0
		if i == 0 {
			offset = header.offset + len(word)
		}
		at := newSource(lines[i], offset)
		text := at.text()
		if text == "" || strings.HasPrefix(text, "%") {
			continue
		}
		key, arg := splitWord(text)
		// The accessibility keywords also take punctuation without a separating space.
		if split := strings.IndexAny(key, ":{"); split >= 0 {
			switch strings.ToLower(key[:split]) {
			case "acctitle", "accdescr":
				key, arg = key[:split], text[split:]
			}
		}
		raw := arg
		if !strings.EqualFold(key, "axisFormat") && !strings.EqualFold(key, "click") {
			arg = withoutComment(arg)
		}
		switch strings.ToLower(key) {
		case "title":
			if arg != "" {
				m.title = arg
			}
		case "acctitle":
			value, ok := strings.CutPrefix(arg, ":")
			if !ok {
				return nil, at.diagnostic(syntax.CodeSyntax, "Expected ':' after accTitle.")
			}
			m.accTitle = strings.TrimSpace(value)
		case "accdescr":
			if value, ok := strings.CutPrefix(arg, ":"); ok {
				m.description = strings.TrimSpace(value)
				continue
			}
			value, ok := strings.CutPrefix(raw, "{")
			if !ok {
				return nil, at.diagnostic(syntax.CodeSyntax, "Expected ':' or '{' after accDescr.")
			}
			var err error
			i, m.description, err = readDescription(lines, i, at, value)
			if err != nil {
				return nil, err
			}
		case "topaxis", "inclusiveenddates":
			if arg != "" {
				return nil, at.diagnostic(syntax.CodeSyntax, key+" does not take a value.")
			}
			if strings.EqualFold(key, "topAxis") {
				m.topAxis = true
			} else {
				m.inclusiveEnd = true
			}
		case "dateformat", "axisformat", "tickinterval", "weekend", "weekday", "excludes", "includes", "todaymarker", "section":
			if arg == "" {
				return nil, at.diagnostic(syntax.CodeSyntax, "Expected a value after "+key+".")
			}
			switch strings.ToLower(key) {
			case "dateformat":
				format, formatAt = arg, at
			case "axisformat":
				m.axisFormat = arg
			case "tickinterval":
				m.interval = arg
			case "excludes":
				m.excludes = append(m.excludes, calendarTokens(arg)...)
			case "includes":
				m.includes = append(m.includes, calendarTokens(arg)...)
			case "todaymarker":
				m.today = readMarker(arg)
			case "section":
				m.sections = append(m.sections, arg)
			case "weekday", "weekend":
				day, ok := weekday(arg)
				isWeekend := strings.EqualFold(key, "weekend")
				if !ok || isWeekend && day != time.Friday && day != time.Saturday {
					return nil, at.diagnostic(syntax.CodeSyntax, fmt.Sprintf("Invalid %s %q.", key, arg))
				}
				if isWeekend {
					m.weekend = day
				} else {
					m.weekday = day
				}
			}
		case "click":
			if err := m.readClick(at, arg); err != nil {
				return nil, err
			}
		default:
			t, err := readTask(at, len(m.sections)-1)
			if err != nil {
				return nil, err
			}
			if t.id == "" {
				autoID++
				t.id = "task" + strconv.Itoa(autoID)
			}
			m.byID[t.id] = len(m.tasks)
			m.tasks = append(m.tasks, t)
		}
	}
	var err error
	m.format, err = compileDateFormat(format)
	if err != nil {
		return nil, formatAt.diagnostic(syntax.CodeSyntax, fmt.Sprintf("Invalid dateFormat %q.", format))
	}
	return m, nil
}

func newChart(in syntax.Input) chart {
	config, _ := in.Config["gantt"].(map[string]any)
	axis, _ := config["axisFormat"].(string)
	interval, _ := config["tickInterval"].(string)
	w, _ := config["weekday"].(string)
	firstDay, _ := weekday(w)
	topAxis, _ := config["topAxis"].(bool)
	return chart{
		title: in.Title, axisFormat: axis, interval: interval, weekday: firstDay, weekend: time.Saturday,
		today: readMarker(""), topAxis: topAxis, settings: newLayoutSettings(config),
		sections: []string{""}, byID: make(map[string]int),
	}
}

func readTask(at source, section int) (task, error) {
	name, values, ok := strings.Cut(at.text(), ":")
	if !ok || strings.TrimSpace(name) == "" {
		return task{}, at.diagnostic(syntax.CodeSyntax, "Expected a gantt directive or a task followed by ':'.")
	}
	t := task{label: strings.TrimSpace(name), section: section, at: at}
	fields := strings.Split(withoutComment(values), ",")
	for i := range fields {
		fields[i] = strings.TrimSpace(fields[i])
	}
	for len(fields) > 0 {
		flag, ok := parseTaskFlag(fields[0])
		if !ok {
			break
		}
		t.flags |= flag
		fields = fields[1:]
	}
	if len(fields) == 0 || fields[len(fields)-1] == "" {
		return task{}, at.diagnostic(syntax.CodeSyntax, "A gantt task needs a duration or an end date.")
	}
	if len(fields) > 3 {
		return task{}, at.diagnostic(syntax.CodeSyntax, "A gantt task takes at most an ID, a start, and an end or duration.")
	}
	if len(fields) == 3 {
		t.id = fields[0]
		if t.id == "" {
			return task{}, at.diagnostic(syntax.CodeSyntax, "Expected a task ID before the start date.")
		}
	}
	if len(fields) >= 2 {
		start, err := readTiming(fields[len(fields)-2], "after", at)
		if err != nil || start.date == "" && len(start.refs) == 0 {
			if err == nil {
				err = at.diagnostic(syntax.CodeSyntax, "Expected a task start date or an after dependency.")
			}
			return task{}, err
		}
		t.start = start
	}
	var err error
	t.end, err = readTiming(fields[len(fields)-1], "until", at)
	return t, err
}

func parseTaskFlag(text string) (taskFlags, bool) {
	switch text {
	case "active":
		return active, true
	case "done":
		return done, true
	case "crit":
		return critical, true
	case "milestone":
		return milestone, true
	case "vert":
		return vertical, true
	default:
		return 0, false
	}
}

var taskReference = regexp.MustCompile(`^[\p{L}\p{N}\p{M}_.-]+$`)

func readTiming(text, relation string, at source) (timing, error) {
	word, rest := splitWord(text)
	if word != "after" && word != "until" {
		return timing{date: text}, nil
	}
	if word != relation {
		return timing{}, at.diagnostic(syntax.CodeSyntax, fmt.Sprintf("Use %q in this task field.", relation))
	}
	refs := strings.Fields(rest)
	if len(refs) == 0 {
		return timing{}, at.diagnostic(syntax.CodeSyntax, "Expected a task ID after "+relation+".")
	}
	for _, id := range refs {
		if !taskReference.MatchString(id) {
			return timing{}, at.diagnostic(syntax.CodeSyntax, fmt.Sprintf("Invalid task reference %q.", id))
		}
	}
	return timing{refs: refs}, nil
}

func calendarTokens(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

func weekday(name string) (time.Weekday, bool) {
	for day := time.Sunday; day <= time.Saturday; day++ {
		if strings.EqualFold(day.String(), name) {
			return day, true
		}
	}
	return time.Sunday, false
}

type source struct {
	line   syntax.Line
	offset int
}

func newSource(line syntax.Line, offset int) source {
	rest := line.Text[offset:]
	trimmed := strings.TrimLeftFunc(rest, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
	return source{line: line, offset: len(line.Text) - len(trimmed)}
}

func (s source) text() string { return strings.TrimRightFunc(s.line.Text[s.offset:], unicode.IsSpace) }

func (s source) diagnostic(code, message string) error {
	err := syntax.At(s.line, utf8.RuneCountInString(s.line.Text[:s.offset])+1, message).(*syntax.Error)
	err.Code = code
	return err
}

func splitWord(text string) (word, rest string) {
	if i := strings.IndexFunc(text, unicode.IsSpace); i >= 0 {
		return text[:i], strings.TrimLeftFunc(text[i:], unicode.IsSpace)
	}
	return text, ""
}

func withoutComment(text string) string {
	for i := 0; i < len(text); {
		j := strings.Index(text[i:], "%%")
		if j < 0 {
			break
		}
		j += i
		r, _ := utf8.DecodeLastRuneInString(text[:j])
		if j == 0 || unicode.IsSpace(r) {
			text = text[:j]
			break
		}
		i = j + 2
	}
	return strings.TrimSpace(text)
}

func readDescription(lines []syntax.Line, i int, at source, value string) (int, string, error) {
	var parts []string
	for ; i < len(lines); i++ {
		part, rest, closed := strings.Cut(value, "}")
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
		if closed {
			if withoutComment(rest) != "" {
				return i, "", newSource(lines[i], len(lines[i].Text)-len(rest)).diagnostic(syntax.CodeSyntax, "Expected the end of the accessibility description.")
			}
			return i, strings.Join(parts, "\n"), nil
		}
		if i+1 < len(lines) {
			value = lines[i+1].Text
		}
	}
	return i, "", at.diagnostic(syntax.CodeSyntax, "Unterminated accessibility description.")
}

func (m *chart) readClick(at source, text string) error {
	ids, actions := splitWord(text)
	if ids == "" || actions == "" {
		return at.diagnostic(syntax.CodeSyntax, "Expected click task IDs followed by href or call.")
	}
	var href string
	var link, call bool
	for actions != "" && !strings.HasPrefix(actions, "%%") {
		action, rest := splitWord(actions)
		switch {
		case strings.EqualFold(action, "href") && !link:
			value, tail, ok := quotedValue(rest)
			if !ok {
				return at.diagnostic(syntax.CodeSyntax, "Expected a quoted URL after href.")
			}
			href, actions, link = value, tail, true
		case strings.EqualFold(action, "call") && !call:
			tail, ok := callback(rest)
			if !ok {
				return at.diagnostic(syntax.CodeSyntax, "Expected a function name and optional arguments after call.")
			}
			actions, call = tail, true
		default:
			return at.diagnostic(syntax.CodeSyntax, "Unexpected action in gantt click directive.")
		}
		actions = strings.TrimSpace(actions)
	}
	if !link && !call {
		return at.diagnostic(syntax.CodeSyntax, "Expected an href or call after click task IDs.")
	}
	for id := range strings.SplitSeq(ids, ",") {
		if id == "" {
			return at.diagnostic(syntax.CodeSyntax, "Expected a task ID between click separators.")
		}
		if i, ok := m.byID[id]; ok {
			t := &m.tasks[i]
			t.flags |= clickable
			if link {
				t.href = href
			}
		}
	}
	return nil
}

func quotedValue(text string) (value, tail string, ok bool) {
	if text == "" || text[0] != '"' && text[0] != '\'' {
		return "", "", false
	}
	for i := 1; i < len(text); i++ {
		if text[i] == text[0] {
			return text[1:i], text[i+1:], true
		}
		if text[i] == '\\' {
			i++
		}
	}
	return "", "", false
}

var callbackName = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$.]*`)

func callback(text string) (string, bool) {
	name := callbackName.FindString(text)
	if name == "" {
		return "", false
	}
	tail := text[len(name):]
	rest := strings.TrimLeftFunc(tail, unicode.IsSpace)
	if !strings.HasPrefix(rest, "(") {
		return rest, len(rest) < len(tail) || rest == "" || strings.HasPrefix(rest, "%%")
	}
	depth := 1
	for rest = rest[1:]; rest != ""; rest = rest[1:] {
		switch rest[0] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return rest[1:], true
			}
		case '"', '\'':
			_, tail, ok := quotedValue(rest)
			if !ok {
				return "", false
			}
			rest = rest[len(rest)-len(tail)-1:]
		}
	}
	return "", false
}

type marker struct {
	off   bool
	style scene.Style
}

var markerColor = regexp.MustCompile(`^(?:#[[:xdigit:]]{3,8}|[A-Za-z][A-Za-z0-9-]*|(?:rgb|hsl)a?\([0-9.%/+ ,\t]+\))$`)

func readMarker(text string) marker {
	m := marker{off: strings.EqualFold(text, "off"), style: scene.Style{Class: "pele-today", Stroke: "accent", Width: 2}}
	for declaration := range strings.FieldsFuncSeq(text, func(r rune) bool { return r == ',' || r == ';' }) {
		key, value, ok := strings.Cut(declaration, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "stroke":
			if markerColor.MatchString(value) {
				m.style.Stroke = value
			}
		case "stroke-width":
			if width, err := strconv.ParseFloat(strings.TrimSuffix(value, "px"), 64); err == nil && width > 0 && width <= 100 {
				m.style.Width = width
			}
		case "stroke-dasharray":
			var dash []float64
			for field := range strings.FieldsSeq(value) {
				n, err := strconv.ParseFloat(field, 64)
				if err != nil || math.IsNaN(n) || n < 0 || n > 1000 {
					dash = nil
					break
				}
				dash = append(dash, n)
			}
			m.style.Dash = dash
		}
	}
	return m
}
