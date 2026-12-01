package sankey

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

type csvPosition struct {
	line   syntax.Line
	offset int
}

func (p csvPosition) error(code, message string) error {
	err := syntax.At(p.line, utf8.RuneCountInString(p.line.Text[:p.offset])+1, message).(*syntax.Error)
	err.Code = code
	return err
}

type csvField struct {
	text  string
	start csvPosition
}

type csvReader struct {
	lines []syntax.Line
	row   int
	at    int
}

func (r csvReader) rest() string { return r.lines[r.row].Text[r.at:] }

func (r csvReader) position() csvPosition {
	return csvPosition{line: r.lines[r.row], offset: r.at}
}

func (r *csvReader) nextRecord() bool {
	for r.row < len(r.lines) {
		text := strings.TrimSpace(r.rest())
		if text != "" && !strings.HasPrefix(text, "%%") {
			return true
		}
		r.row++
		r.at = 0
	}
	return false
}

func (r *csvReader) record() ([3]csvField, error) {
	var fields [3]csvField
	for i := range fields {
		field, err := r.field()
		if err != nil {
			return fields, err
		}
		fields[i] = field
		if i < len(fields)-1 {
			if !strings.HasPrefix(r.rest(), ",") {
				return fields, r.position().error(syntax.CodeSyntax, "Expected a comma in Sankey CSV row.")
			}
			r.at++
		}
	}
	if r.rest() != "" {
		return fields, r.position().error(syntax.CodeSyntax, "A Sankey CSV row must have exactly three fields.")
	}
	r.row++
	r.at = 0
	return fields, nil
}

func (r *csvReader) field() (csvField, error) {
	raw := r.rest()
	text := strings.TrimLeftFunc(raw, unicode.IsSpace)
	offset := len(raw) - len(text)
	start := r.position()
	start.offset += offset
	if !strings.HasPrefix(text, `"`) {
		value, _, _ := strings.Cut(raw, ",")
		if i := strings.IndexByte(value, '"'); i >= 0 {
			at := r.position()
			at.offset += i
			return csvField{}, at.error(syntax.CodeSyntax, "Unexpected quote in an unquoted Sankey field.")
		}
		r.at += len(value)
		return csvField{text: value, start: start}, nil
	}

	r.at += offset + 1
	var value strings.Builder
	for {
		rest := r.rest()
		quote := strings.IndexByte(rest, '"')
		if quote < 0 {
			value.WriteString(rest)
			if r.row+1 == len(r.lines) {
				return csvField{}, start.error(syntax.CodeSyntax, "Unclosed quoted Sankey field.")
			}
			value.WriteByte('\n')
			r.row++
			r.at = 0
			continue
		}
		value.WriteString(rest[:quote])
		r.at += quote + 1
		if strings.HasPrefix(r.rest(), `"`) {
			value.WriteByte('"')
			r.at++
			continue
		}
		r.at += len(r.rest()) - len(strings.TrimLeftFunc(r.rest(), unicode.IsSpace))
		if tail := r.rest(); tail != "" && tail[0] != ',' {
			return csvField{}, r.position().error(syntax.CodeSyntax, "Unexpected text after a quoted Sankey field.")
		}
		return csvField{text: value.String(), start: start}, nil
	}
}
