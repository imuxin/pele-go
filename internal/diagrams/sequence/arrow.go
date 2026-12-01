package sequence

import "strings"

type arrowHead uint8

const (
	noHead arrowHead = iota
	filledHead
	crossHead
	openHead
	halfHead
	stickHead
)

type arrow struct {
	head    arrowHead
	dashed  bool
	atStart bool
	atEnd   bool
	bottom  bool
}

func arrowAt(text string) (arrow, int) {
	switch {
	case strings.HasPrefix(text, "<<-->>"):
		return arrow{head: filledHead, dashed: true, atStart: true, atEnd: true}, 6
	case strings.HasPrefix(text, "<<->>"):
		return arrow{head: filledHead, atStart: true, atEnd: true}, 5
	case strings.HasPrefix(text, "-"):
		return forwardArrow(text)
	case len(text) >= 3 && text[2] == '-' && (text[0] == '/' || text[0] == '\\'):
		return reverseHalfArrow(text)
	}
	return arrow{}, 0
}

func forwardArrow(text string) (arrow, int) {
	n := 1
	if strings.HasPrefix(text, "--") {
		n++
	}
	style := arrow{dashed: n == 2, atEnd: true}
	tail := text[n:]
	switch {
	case strings.HasPrefix(tail, ">>"):
		style.head = filledHead
	case strings.HasPrefix(tail, ">"):
		style.atEnd = false
		return style, n + 1
	case strings.HasPrefix(tail, "x"), strings.HasPrefix(tail, "X"):
		style.head = crossHead
		return style, n + 1
	case strings.HasPrefix(tail, ")"):
		style.head = openHead
		return style, n + 1
	case strings.HasPrefix(tail, "|\\"):
		style.head = halfHead
	case strings.HasPrefix(tail, "|/"):
		style.head, style.bottom = halfHead, true
	case strings.HasPrefix(tail, "\\\\"):
		style.head = stickHead
	case strings.HasPrefix(tail, "//"):
		style.head, style.bottom = stickHead, true
	default:
		return arrow{}, 0
	}
	return style, n + 2
}

func reverseHalfArrow(text string) (arrow, int) {
	style := arrow{head: halfHead, atStart: true, bottom: text[0] == '\\'}
	switch text[1] {
	case '|':
	case text[0]:
		style.head = stickHead
	default:
		return arrow{}, 0
	}
	if len(text) > 3 && text[3] == '-' {
		style.dashed = true
		return style, 4
	}
	return style, 3
}
