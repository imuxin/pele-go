package er

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type attribute struct {
	typeName, name, comment string
	keys                    []string
}

func (p *parser) attributeBlock() ([]attribute, error) {
	start := p.source
	var attributes []attribute
	for {
		p.skipLines()
		if !p.more() {
			return nil, start.error("Unterminated attribute block. Expected '}'.")
		}
		if p.take("}") {
			return attributes, nil
		}
		attr, err := p.readAttribute(start)
		if err != nil {
			return nil, err
		}
		attributes = append(attributes, attr)
	}
}

func (p *parser) readAttribute(start source) (attribute, error) {
	typeName, err := p.attributeWord()
	if err != nil {
		return attribute{}, err
	}
	p.skipLines()
	if !p.more() {
		return attribute{}, start.error("Unterminated attribute block. Expected an attribute name and '}'.")
	}
	if p.take("?") {
		typeName += "?"
		p.skipLines()
		if !p.more() {
			return attribute{}, start.error("Unterminated attribute block. Expected an attribute name and '}'.")
		}
	}
	name, err := p.attributeWord()
	if err != nil {
		return attribute{}, err
	}
	attr := attribute{typeName: typeName, name: name}
	p.skipLines()
	if !p.more() {
		return attr, nil
	}
	if key := p.key(); key != "" {
		attr.keys = append(attr.keys, key)
		p.skipLines()
		for p.more() && p.take(",") {
			p.skipLines()
			if !p.more() {
				return attribute{}, start.error("Unterminated attribute block. Expected a key after ','.")
			}
			key := p.key()
			if key == "" {
				return attribute{}, p.error("Expected PK, FK, or UK after ','.")
			}
			attr.keys = append(attr.keys, key)
			p.skipLines()
		}
	}
	if p.more() && strings.HasPrefix(p.rest(), "\"") {
		attr.comment, err = p.quoted('"', true)
	}
	return attr, err
}

func (s *source) attributeWord() (string, error) {
	s.space()
	start := *s
	text := s.rest()
	if strings.HasPrefix(text, "`") {
		word, err := s.quoted('`', true)
		if err == nil && strings.TrimSpace(word) == "" {
			err = start.error("Expected a nonempty attribute type or name.")
		}
		return word, err
	}
	if s.key() != "" {
		return "", start.error("Expected an attribute type or name before a key.")
	}
	r, _ := utf8.DecodeRuneInString(text)
	if !attributeStart(r) {
		return "", start.error("Expected an attribute type or name.")
	}
	end := 0
	for at, r := range text {
		if !attributeStart(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-.[](),", r) {
			break
		}
		end = at + utf8.RuneLen(r)
	}
	value := text[:end]
	if strings.Count(value, "~")%2 != 0 {
		return "", start.error("Unterminated generic attribute type or name.")
	}
	s.at += end
	return value, nil
}

func attributeStart(r rune) bool {
	return r == '_' || r == '*' || r == '~' || unicode.IsLetter(r) ||
		r >= 0xc0 && r != utf8.RuneError && !unicode.IsSpace(r) && !unicode.IsControl(r)
}

func (s *source) key() string {
	s.space()
	text := s.rest()
	if len(text) < 2 || (text[1] != 'K' && text[1] != 'k') {
		return ""
	}
	switch text[0] {
	case 'P', 'p', 'F', 'f', 'U', 'u':
	default:
		return ""
	}
	following, _ := utf8.DecodeRuneInString(text[2:])
	if following == '_' || unicode.IsLetter(following) || unicode.IsDigit(following) {
		return ""
	}
	s.at += 2
	return text[:2]
}
