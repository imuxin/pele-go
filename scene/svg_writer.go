package scene

import (
	"strings"
	"unicode/utf8"
)

// svgWriter counts the escaped bytes actually written, including markup.
// No caller has to assemble a complete escaped attribute or label first.
type svgWriter struct {
	output strings.Builder
	limit  int
	err    error
}

func (w *svgWriter) write(s string) {
	if w.err != nil {
		return
	}
	if len(s) > w.limit-w.output.Len() {
		w.err = ErrOutputLimit
		return
	}
	w.output.WriteString(s)
}

func (w *svgWriter) attr(name, value string) {
	w.write(" " + name + "=\"")
	w.escaped(value, true)
	w.write("\"")
}

func (w *svgWriter) text(raw string) {
	for w.err == nil {
		at := textEntity.FindStringIndex(raw)
		if at == nil {
			w.escaped(raw, false)
			return
		}
		w.escaped(raw[:at[0]], false)
		if w.err != nil {
			return
		}
		w.escaped(decodeEntity(raw[at[0]:at[1]]), false)
		raw = raw[at[1]:]
	}
}

func (w *svgWriter) escaped(s string, attribute bool) {
	start := 0
	for i := 0; i < len(s) && w.err == nil; {
		r, n := utf8.DecodeRuneInString(s[i:])
		escape := xmlEscape(r, attribute)
		if escape != "" || !xmlChar(r) || (r == utf8.RuneError && n == 1) {
			w.write(s[start:i])
			w.write(escape)
			start = i + n
		}
		i += n
		if i-start > w.limit-w.output.Len() {
			w.err = ErrOutputLimit
		}
	}
	w.write(s[start:])
}

func xmlEscape(r rune, attribute bool) string {
	switch r {
	case '&':
		return "&amp;"
	case '<':
		return "&lt;"
	case '>':
		return "&gt;"
	case '"':
		return "&quot;"
	case '\r':
		return "&#xD;"
	case '\t':
		if attribute {
			return "&#x9;"
		}
	case '\n':
		if attribute {
			return "&#xA;"
		}
	}
	return ""
}
