package pele

import (
	"errors"
	"fmt"

	"github.com/imuxin/pele-go/internal/syntax"
)

// Error is a diagram diagnostic. Positions, when available, are one-based in
// the original source. Code describes the error independently of its message.
type Error struct {
	Code, Type, MermaidType, Message, Snippet string
	Line, Column                              int
	cause                                     error
}

func (e *Error) Error() string {
	message := e.Message
	if e.Line > 0 {
		if e.Column > 0 {
			message = fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, message)
		} else {
			message = fmt.Sprintf("line %d: %s", e.Line, message)
		}
	}
	if e.Snippet != "" {
		message += "\n" + e.Snippet
	}
	return message
}

// Unwrap exposes the underlying parser or renderer error, when present.
func (e *Error) Unwrap() error { return e.cause }

func diagramError(err error, kind, mermaidType string) *Error {
	diagnostic := &Error{Code: syntax.CodeSemantic, Type: kind, MermaidType: mermaidType, Message: err.Error(), cause: err}
	var parse *syntax.Error
	if errors.As(err, &parse) {
		diagnostic.Code, diagnostic.Message = parse.Code, parse.Message
		diagnostic.Line, diagnostic.Column, diagnostic.Snippet = parse.Line, parse.Column, parse.Snippet
		if parse.Type != "" {
			diagnostic.Type = parse.Type
		}
		if parse.MermaidType != "" {
			diagnostic.MermaidType = parse.MermaidType
		}
	}
	return diagnostic
}
