package flowchart

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/internal/syntax"
)

const (
	solid     = "solid"
	thick     = "thick"
	dotted    = "dotted"
	invisible = "invisible"
)

type arrowToken struct {
	stroke     string
	start, end string
	length     int
	until      int
	labelOpen  bool
}

type link struct {
	arrowToken
	id, label string
	at        int
}

func (p *parser) readEdge() (link, error) {
	at := skipSpace(p.text, p.pos, true)
	token := scanArrow(p.text, at)
	var id string
	if token.stroke == "" {
		end := p.idEnd(at, false)
		if end == at || end == len(p.text) || p.text[end] != '@' || strings.HasPrefix(p.text[end:], "@{") {
			return link{}, nil
		}
		id = p.text[at:end]
		token = scanArrow(p.text, end+1)
		if token.stroke == "" {
			return link{}, p.fail(end+1, "Expected an edge operator after '@'.")
		}
	}
	p.pos = token.until
	out := link{arrowToken: token, id: id, at: at}
	if token.labelOpen {
		text, closing, err := p.inlineEdgeLabel(token, at)
		if err != nil {
			return link{}, err
		}
		out.end, out.length = closing.end, closing.length
		out.label = displayLabel(text, false)
	} else {
		if out.start != out.end {
			out.start = ""
		}
		p.afterOperator()
		if p.take("|") {
			text, _, err := p.label(p.pos-1, "|")
			if err != nil {
				return link{}, err
			}
			out.label = displayLabel(text, false)
		}
	}
	p.afterOperator()
	return out, nil
}

func (p *parser) afterOperator() {
	next := skipSpace(p.text, p.pos, true)
	if next == len(p.text) {
		// A missing target belongs to the operator's line, even if the
		// source ends with blank lines or removed comments.
		p.horizontal()
		return
	}
	p.pos = next
}

func (p *parser) inlineEdgeLabel(open arrowToken, at int) (string, arrowToken, error) {
	p.afterOperator()
	var quoted string
	if strings.HasPrefix(p.rest(), `"`) {
		var err error
		quoted, err = p.quote()
		if err != nil {
			return "", arrowToken{}, err
		}
	}
	start := p.pos
	for p.pos < len(p.text) {
		if p.text[p.pos] == '"' {
			return "", arrowToken{}, p.fail(p.pos, "Quote the entire edge label to include a quoted string.")
		}
		if strings.ContainsRune("-=.<xo", rune(p.text[p.pos])) {
			token := scanArrow(p.text, p.pos)
			if token.stroke == open.stroke && !token.labelOpen {
				text := quoted + p.text[start:p.pos]
				if strings.TrimSpace(text) == "" {
					return "", arrowToken{}, p.fail(start, "Expected an edge label.")
				}
				if open.start != "" && open.start != token.end {
					return "", arrowToken{}, p.fail(p.pos, "Edge labels between two markers require matching marker types.")
				}
				p.pos = token.until
				return text, token, nil
			}
			if token.until > p.pos {
				p.pos = token.until
				continue
			}
			// A run of dots without an ending dash is ordinary label text.
			if p.text[p.pos] == '.' {
				p.pos = runEnd(p.text, p.pos, '.')
				continue
			}
		}
		p.pos++
	}
	return "", arrowToken{}, p.fail(at, "Unterminated edge label. Expected a closing edge operator.")
}

func scanArrow(text string, at int) arrowToken {
	var token arrowToken
	if at == len(text) {
		return token
	}
	if marker := startMarker(text[at]); marker != "" && at+1 < len(text) && strings.ContainsRune("-=.", rune(text[at+1])) {
		token.start = marker
		at++
	}
	start := at
	line := text[at]
	switch {
	case line == '.' || line == '-' && at+1 < len(text) && text[at+1] == '.':
		dots := at
		if line == '-' {
			dots++
		}
		at = runEnd(text, dots, '.')
		token.stroke, token.length = dotted, at-dots
		if at < len(text) && text[at] == '-' {
			at++
			token.end, token.until = takeEndMarker(text, at)
			return token
		}
		if line == '-' && token.length == 1 {
			token.labelOpen, token.until = true, at
			return token
		}
	case line == '-' || line == '=':
		at = runEnd(text, at, line)
		if count := at - start; count >= 2 {
			token.stroke = solid
			if line == '=' {
				token.stroke = thick
			}
			token.end, token.until = takeEndMarker(text, at)
			token.length = count - 1
			if token.end == "" {
				token.length--
				token.labelOpen = count == 2
			}
			return token
		}
	case line == '~' && token.start == "":
		at = runEnd(text, at, line)
		if at-start >= 3 {
			return arrowToken{stroke: invisible, length: at - start - 2, until: at}
		}
	}
	return arrowToken{}
}

func runEnd(text string, at int, byteValue byte) int {
	for at < len(text) && text[at] == byteValue {
		at++
	}
	return at
}

func startMarker(c byte) string {
	switch c {
	case '<':
		return "arrow"
	case 'o':
		return "arrow-circle"
	case 'x':
		return "cross"
	}
	return ""
}

func takeEndMarker(text string, at int) (string, int) {
	if at < len(text) {
		switch text[at] {
		case '>':
			return "arrow", at + 1
		case 'o':
			return "arrow-circle", at + 1
		case 'x':
			return "cross", at + 1
		}
	}
	return "", at
}

func (p *parser) addEdges(from, to []string, link link) error {
	// Check the entire Cartesian product before allocating or indexing any
	// resulting edges. Division avoids overflowing when the lists are large.
	if len(to) > (p.maxEdges-len(p.edges))/len(from) {
		err := p.fail(link.at, fmt.Sprintf("Edge limit exceeded. The limit is %d.", p.maxEdges))
		err.Code = syntax.CodeLimit
		return err
	}
	for i, start := range from {
		for j, end := range to {
			id := ""
			if i == len(from)-1 && j == 0 && p.edgeByID[link.id] == nil {
				id = link.id
			}
			pair := [2]string{start, end}
			count := p.edgeCounts[pair]
			p.edgeCounts[pair] = count + 1
			if id == "" {
				suffix := "0"
				if count > 0 {
					suffix = strconv.Itoa(count + 1)
				}
				id = "L_" + start + "_" + end + "_" + suffix
			}
			e := &edge{Edge: graph.Edge{
				From: start, To: end, Label: link.label, Start: link.start, End: link.end,
				MinLen: min(10, max(1, link.length)),
			}, stroke: link.stroke, curve: p.edgeCurve}
			e.Style.ID = id
			p.edges = append(p.edges, e)
			if p.edgeByID[id] == nil {
				p.edgeByID[id] = e
			}
		}
	}
	return nil
}
