// Package journey parses and lays out Mermaid user journeys.
package journey

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type journey struct {
	title, accTitle, description string
	sections                     []string
	tasks                        []task
}

type task struct {
	text, section string
	score         float64
	people        []string
}

// Parse reads the stages and tasks of a journey in source order.
func Parse(in syntax.Input) (scene.Model, error) {
	src := newSource(in)
	rest := strings.TrimLeftFunc(src.text, isSpace)
	if !keyword(rest, "journey") {
		return nil, src.fail(rest, "Expected a journey header.")
	}
	m := journey{title: in.Title}
	for rest = nextStatement(rest[7:]); rest != ""; rest = nextStatement(rest) {
		if keyword(rest, "journey") {
			return nil, src.fail(rest, "Unexpected journey header in the body.")
		}
		var err error
		rest, err = m.readStatement(src, rest)
		if err != nil {
			return nil, err
		}
	}
	return m, nil
}

func (m *journey) readStatement(src source, text string) (string, error) {
	if keyword(text, "title") && startsSpace(text[5:]) {
		value := text[5:]
		line, tail, _ := strings.Cut(value, "\n")
		if strings.TrimFunc(line, isSpace) == "" {
			return tail, nil
		}
		_, n := utf8.DecodeRuneInString(value)
		value = value[n:]
		if end := textEnd(value, false); end > 0 {
			m.title = value[:end]
			return value[end:], nil
		}
	}
	if len(text) >= 8 {
		value := strings.TrimLeftFunc(text[8:], isSpace)
		switch {
		case strings.EqualFold(text[:8], "acctitle") && strings.HasPrefix(value, ":"):
			m.accTitle, value = readAccessibleLine(value[1:])
			return value, nil
		case strings.EqualFold(text[:8], "accdescr") && strings.HasPrefix(value, ":"):
			m.description, value = readAccessibleLine(value[1:])
			return value, nil
		case strings.EqualFold(text[:8], "accdescr") && strings.HasPrefix(value, "{"):
			body, tail, closed := strings.Cut(value[1:], "}")
			if !closed {
				return "", src.fail(text, "Unterminated accessibility description.")
			}
			if body = strings.TrimFunc(body, isSpace); body != "" {
				m.description = descriptionIndent.ReplaceAllString(body, "\n")
			}
			return tail, nil
		}
	}
	if len(text) > 7 && strings.EqualFold(text[:7], "section") && startsSpace(text[7:]) {
		_, n := utf8.DecodeRuneInString(text[7:])
		value := text[7+n:]
		if end := textEnd(value, true); end > 0 {
			m.sections = append(m.sections, value[:end])
			return value[end:], nil
		}
	}
	return m.readTask(src, text)
}

func (m *journey) readTask(src source, text string) (string, error) {
	end := textEnd(text, true)
	if end == 0 {
		return "", src.fail(text, "Expected a task name followed by ':' and a score.")
	}
	name := text[:end]
	text = skipTrivia(text[end:])
	if !strings.HasPrefix(text, ":") {
		return "", src.fail(text, "Expected ':' and score data after the task name.")
	}
	end = textEnd(text[1:], false) + 1
	if end == 1 {
		return "", src.fail(text, "Expected score data after ':'.")
	}
	value, actors, hasActors := strings.Cut(text[1:end], ":")
	t := task{text: name, score: scoreNumber(value)}
	if len(m.sections) > 0 {
		t.section = m.sections[len(m.sections)-1]
	}
	if hasActors {
		// The grammar's data token includes the full suffix. The database uses
		// its first two fields, the score and the comma-separated actors.
		actors, _, _ = strings.Cut(actors, ":")
		for person := range strings.SplitSeq(actors, ",") {
			t.people = append(t.people, strings.TrimFunc(person, isSpace))
		}
	}
	m.tasks = append(m.tasks, t)
	return text[end:], nil
}

var decimalScore = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

// Journey scores follow JavaScript Number, including blank, nonnumeric, and
// out-of-range values. Layout maps them onto the finite five-point scale.
func scoreNumber(value string) float64 {
	value = strings.TrimFunc(value, isSpace)
	switch value {
	case "":
		return 0
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if decimalScore.MatchString(value) {
		n, _ := strconv.ParseFloat(value, 64)
		return n
	}
	if len(value) >= 3 && value[0] == '0' && value[2] != '+' && value[2] != '-' {
		var base int
		switch value[1] | 32 {
		case 'b':
			base = 2
		case 'o':
			base = 8
		case 'x':
			base = 16
		}
		if base > 0 {
			if n, ok := new(big.Int).SetString(value[2:], base); ok {
				f, _ := n.Float64()
				return f
			}
		}
	}
	return math.NaN()
}

var hashEntity = regexp.MustCompile(`^#[A-Za-z0-9_]+;`)
var descriptionIndent = regexp.MustCompile(`\n[\s\p{Zs}\x{feff}]+`)

func textEnd(text string, stopAtColon bool) int {
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n', ';':
			return i
		case ':':
			if stopAtColon {
				return i
			}
		case '#':
			if entity := hashEntity.FindString(text[i:]); entity != "" {
				i += len(entity) - 1
			} else {
				return i
			}
		}
	}
	return len(text)
}

func readAccessibleLine(text string) (string, string) {
	value, tail, _ := strings.Cut(strings.TrimLeftFunc(text, isSpace), "\n")
	return strings.TrimFunc(value, isSpace), tail
}

func nextStatement(text string) string {
	for {
		text = skipTrivia(text)
		if !strings.HasPrefix(text, "\n") {
			return text
		}
		text = text[1:]
	}
}

func skipTrivia(text string) string {
	for text != "" && text[0] != '\n' {
		switch {
		case startsSpace(text):
			text = strings.TrimLeftFunc(text, isSpace)
		case text[0] == '#' && !hashEntity.MatchString(text), text[0] == '%' && !strings.HasPrefix(text, "%{"):
			end := strings.IndexByte(text, '\n')
			if end == -1 {
				return ""
			}
			text = text[end:]
		default:
			return text
		}
	}
	return text
}

func keyword(text, word string) bool {
	n := len(word)
	if len(text) < n || !strings.EqualFold(text[:n], word) {
		return false
	}
	if len(text) == n {
		return true
	}
	c := text[n]
	return !(c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z')
}

func startsSpace(text string) bool {
	r, _ := utf8.DecodeRuneInString(text)
	return isSpace(r)
}

func isSpace(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) }

type source struct {
	text  string
	lines []syntax.Line
}

func newSource(in syntax.Input) source {
	lines := append([]syntax.Line{{Number: in.HeaderLine, Text: in.Header}}, in.Lines...)
	var text strings.Builder
	for _, line := range lines {
		text.WriteString(line.Text)
		text.WriteByte('\n')
	}
	return source{text: text.String(), lines: lines}
}

func (s source) fail(rest, message string) error {
	at := len(s.text) - len(rest)
	for _, line := range s.lines {
		if at <= len(line.Text) {
			return syntax.At(line, utf8.RuneCountInString(line.Text[:at])+1, message)
		}
		at -= len(line.Text) + 1
	}
	last := s.lines[len(s.lines)-1]
	return syntax.At(last, utf8.RuneCountInString(last.Text)+1, message)
}
