package syntax

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	CodeUnsupportedDiagram = "unsupported-diagram"
	CodeSyntax             = "syntax"
	CodeSemantic           = "semantic"
	CodeLimit              = "limit"
)

// Error is a diagnostic with optional diagram types and source coordinates.
type Error struct {
	Code, Type, MermaidType, Message, Snippet string
	Line, Column                              int
}

func (e *Error) Error() string {
	if e.Line <= 0 {
		return e.Message
	}
	if e.Column <= 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Message)
	}
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Message)
}

// At reports a syntax error. Column is a 1-based Unicode code point position.
// A column past the line points at its end. A line numbered 0 has no location.
func At(line Line, column int, message string) error {
	return errorAt(CodeSyntax, line, column, message)
}

func errorAt(code string, line Line, column int, message string) *Error {
	err := &Error{Code: code, Message: message}
	if line.Number <= 0 {
		return err
	}
	err.Line = line.Number
	err.Column = min(max(1, column), utf8.RuneCountInString(line.Text)+1)
	var caret strings.Builder
	caret.Grow(err.Column)
	text := line.Text
	for i := 1; i < err.Column; i++ {
		r, width := utf8.DecodeRuneInString(text)
		if r == '\t' {
			caret.WriteByte('\t')
		} else {
			caret.WriteByte('-')
		}
		text = text[width:]
	}
	err.Snippet = line.Text + "\n" + caret.String() + "^"
	return err
}
