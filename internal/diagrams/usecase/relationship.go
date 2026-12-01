package usecase

import (
	"fmt"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
)

type link struct {
	spec     relationSpec
	from, to declaration
	at       int
}

type operator struct {
	kind, start, end string
	minLen           int
	allowsLabel      bool
}

func (p *parser) relationship(from declaration) error {
	p.space()
	at := p.mark()
	explicitID := p.edgeIdentifier()
	var text caption
	op := p.operator()
	if op.kind == "" {
		return p.here("expected a relationship operator")
	}
	if op.kind == "dependency" {
		if !p.take(":") {
			return p.here("expected ': include' or ': extend' after '..>'")
		}
		p.space()
		kindAt := p.mark()
		op.kind = strings.ToLower(p.word())
		if op.kind != "include" && op.kind != "extend" {
			return p.at(kindAt, "expected include or extend after '..> :'")
		}
		text = caption{text: "«" + op.kind + "»"}
	} else if op.allowsLabel {
		label, close, err := p.associationLabel(op.start != "")
		if err != nil {
			return err
		}
		if close.kind != "" {
			text, op.end, op.minLen = label, close.end, close.minLen
		}
	}
	to, err := p.item("usecase")
	if err != nil {
		return err
	}
	if err := p.endLine(); err != nil {
		return err
	}
	if len(p.links) == p.maxEdges {
		err := p.at(at, fmt.Sprintf("use case diagram exceeds the limit of %d relationships", p.maxEdges))
		err.Code = syntax.CodeLimit
		return err
	}
	for _, endpoint := range []declaration{from, to} {
		if endpoint.declaresNode() {
			p.declarations = append(p.declarations, endpoint)
		}
	}
	p.links = append(p.links, link{
		from: from, to: to, at: at,
		spec: relationSpec{id: explicitID, kind: op.kind, start: op.start, end: op.end, label: text, minLen: op.minLen},
	})
	return nil
}

func (d declaration) declaresNode() bool {
	return d.kind == "actor" || d.shape != "" || d.stereotype != "" || d.hasMetadata
}

func (s *scanner) edgeIdentifier() string {
	start := s.pos
	if id := s.word(); id != "" && !reserved(id) && s.take("@") {
		return id
	}
	s.pos = start
	return ""
}

func (s *scanner) operator() operator {
	switch {
	case s.take("..>"):
		return operator{kind: "dependency", end: "arrow", minLen: 1}
	case s.take("--|>"):
		return operator{kind: "generalization", end: "extension", minLen: 1}
	case s.take("o--"):
		return operator{kind: "association", start: "arrow-circle", minLen: 1, allowsLabel: true}
	case s.take("x--"):
		return operator{kind: "association", start: "cross", minLen: 1, allowsLabel: true}
	case s.take("<--"):
		dashes := s.extraDashes()
		return operator{kind: "association", start: "arrow", minLen: 1 + dashes, allowsLabel: dashes == 0}
	case s.take("--"):
		dashes := s.extraDashes()
		op := operator{kind: "association", minLen: dashes + 1}
		switch {
		case s.adjacent(">"):
			op.end = "arrow"
		case dashes == 0 && s.adjacent("o"):
			op.end = "arrow-circle"
		case dashes == 0 && s.adjacent("x"):
			op.end = "cross"
		default:
			op.allowsLabel = dashes == 0
		}
		return op
	default:
		return operator{}
	}
}

func (s *scanner) associationLabel(backward bool) (caption, operator, error) {
	s.space()
	start := s.pos
	label, quoted, err := s.quoted()
	if err != nil {
		return caption{}, operator{}, err
	}
	if !quoted {
		label.text = s.associationPrefix()
		if label.text == "" {
			return caption{}, operator{}, nil
		}
	}
	close := s.operator()
	if close.kind != "association" || close.start != "" || backward && close.end != "" {
		s.pos = start
		return caption{}, operator{}, nil
	}
	return label, close, nil
}
