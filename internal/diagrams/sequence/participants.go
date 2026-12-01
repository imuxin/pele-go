package sequence

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"unicode"
)

var aliasKeyword = regexp.MustCompile(`(?i)[\s\p{Zs}]+as(?:[\s\p{Zs}]+|$)`)

func (p *parser) declare(kind string, create bool) error {
	p.skipSpace()
	id, metaKind, alias, err := p.declaration()
	if err != nil {
		return err
	}
	if metaKind != "" {
		kind = participantKind(metaKind)
	}
	if create {
		if p.pending.name != "" {
			return p.pending.unmatched()
		}
		if _, exists := p.participants[id.text]; exists {
			return id.at.semantic(fmt.Sprintf("Cannot create a participant with the same id (%s).", id.text))
		}
		p.pending = lifecycle{name: id.text, creating: true, at: id.at}
	}
	index := p.participant(id.text)
	actor := &p.model.participants[index]
	if p.inBox() {
		box := p.blocks[len(p.blocks)-1].index
		if actor.box >= 0 && actor.box != box {
			return id.at.semantic(fmt.Sprintf("Participant %s can only belong to one box.", id.text))
		}
		actor.box = box
	}
	actor.kind = kind
	if alias != "" {
		actor.label = p.caption(alias)
	}
	return nil
}

func participantKind(kind string) string {
	switch kind = strings.ToLower(kind); kind {
	case "actor", "boundary", "control", "entity", "database", "collections", "queue":
		return kind
	default:
		return "participant"
	}
}

func (p *parser) declaration() (id sourcePart, kind, alias string, err error) {
	rest := p.rest()
	heading := rest[:statementEnd(rest, false)]
	metadata := strings.Index(heading, "@{")
	as := aliasKeyword.FindStringIndex(heading)
	if metadata >= 0 && (as == nil || metadata < as[0]) {
		id = sourcePart{heading[:metadata], p.point()}.trimmed()
		p.index += metadata + 1
		kind, alias, err = p.participantMetadata()
		if err != nil {
			return id, "", "", err
		}
		if tail := p.take(); tail.text != "" {
			explicit, err := declarationAlias(tail)
			if err != nil {
				return id, "", "", err
			}
			alias = explicit
		}
	} else {
		id = p.take()
		if parts := aliasKeyword.FindStringIndex(id.text); parts != nil {
			alias = strings.TrimSpace(id.text[parts[1]:])
			if alias == "" {
				return id, "", "", id.at.after(id.text).syntax("Expected a participant alias after as.")
			}
			id.text = id.text[:parts[0]]
		}
	}
	return id, kind, alias, identifier(id)
}

func declarationAlias(tail sourcePart) (string, error) {
	word, n := keyword(tail.text)
	if word != "as" {
		return "", tail.at.syntax("Expected as or a statement separator after participant metadata.")
	}
	alias := strings.TrimSpace(tail.text[n:])
	if alias == "" {
		return "", tail.at.after(tail.text).syntax("Expected a participant alias after as.")
	}
	return alias, nil
}

func (p *parser) participantMetadata() (kind, alias string, err error) {
	at := p.point()
	body, err := p.braced(true)
	if err != nil {
		return "", "", err
	}
	var fields map[string]any
	if json.Unmarshal([]byte("{"+body+"}"), &fields) == nil {
		kind, _ = fields["type"].(string)
		alias, _ = fields["alias"].(string)
		return kind, alias, nil
	}
	// Mermaid also allows plain YAML keys and scalar values in this mapping.
	for rest := strings.TrimSpace(body); rest != ""; {
		key, tail, found := strings.Cut(rest, ":")
		key = strings.TrimSpace(key)
		if !found || !validMetadataKey(key) {
			return "", "", at.syntax("Expected a name and value in the participant metadata.")
		}
		var value string
		value, rest, err = metadataScalar(tail)
		if err != nil {
			return "", "", at.syntax(err.Error())
		}
		switch strings.Trim(key, "\"'") {
		case "type":
			kind = value
		case "alias":
			alias = value
		}
	}
	return kind, alias, nil
}

func validMetadataKey(key string) bool {
	if key == "" {
		return false
	}
	if key[0] == '"' || key[0] == '\'' {
		return quotedLength(key) == len(key)
	}
	return !strings.ContainsAny(key, "\"',{}[]") && !strings.ContainsFunc(key, unicode.IsSpace)
}

func metadataScalar(text string) (value, rest string, err error) {
	text = strings.TrimLeft(text, " \t")
	if text == "" || strings.ContainsRune(",\n\r", rune(text[0])) {
		return "", "", fmt.Errorf("expected a value in the participant metadata")
	}
	if quote := text[0]; quote == '\'' || quote == '"' {
		n := quotedLength(text)
		if n == 0 {
			return "", "", fmt.Errorf("unterminated participant metadata value")
		}
		if quote == '"' {
			if err := json.Unmarshal([]byte(text[:n]), &value); err != nil {
				return "", "", fmt.Errorf("invalid quoted participant metadata value")
			}
		} else {
			value = strings.ReplaceAll(text[1:n-1], "''", "'")
		}
		rest = strings.TrimLeft(text[n:], " \t")
		if rest != "" && !strings.ContainsRune(",\n\r", rune(rest[0])) {
			return "", "", fmt.Errorf("expected a separator after the participant metadata value")
		}
		return value, strings.TrimLeft(rest, ",\n\r \t"), nil
	}
	n := strings.IndexAny(text, ",\n\r")
	if n < 0 {
		n = len(text)
	}
	value = strings.TrimSpace(text[:n])
	if strings.ContainsAny(value, "\"{}[]") || strings.Contains(value, ": ") {
		return "", "", fmt.Errorf("invalid participant metadata value")
	}
	return value, strings.TrimLeft(text[n:], ",\n\r \t"), nil
}

func identifier(id sourcePart) error {
	if id.text == "" {
		return id.at.syntax("Expected a participant identifier.")
	}
	if at := strings.IndexAny(id.text, "<>+,:;{}"); at >= 0 {
		return id.at.after(id.text[:at]).syntax("Invalid character in a participant identifier.")
	}
	if at := strings.Index(id.text, "()"); at >= 0 {
		return id.at.after(id.text[:at]).syntax("A central connection must follow the sender or the arrow.")
	}
	return nil
}

func (p *parser) participant(id string) int {
	if index, ok := p.participants[id]; ok {
		return index
	}
	index := len(p.model.participants)
	p.participants[id] = index
	p.model.participants = append(p.model.participants, participant{
		name: id, kind: "participant", label: caption{id, p.model.settings.wrap}, box: -1, createdAt: -1, destroyedAt: -1,
	})
	p.active = append(p.active, 0)
	return index
}

func (p *parser) use(id sourcePart, isCreation bool) (int, error) {
	if err := identifier(id); err != nil {
		return 0, err
	}
	if p.pending.creating && p.pending.name == id.text && !isCreation {
		return 0, id.at.semantic(fmt.Sprintf("Participant %s has not been created yet.", id.text))
	}
	index := p.participant(id.text)
	actor := &p.model.participants[index]
	if actor.destroyedAt >= 0 {
		return 0, id.at.semantic(fmt.Sprintf("Participant %s has already been destroyed.", id.text))
	}
	actor.used = true
	return index, nil
}

func (p *parser) menu(command string) error {
	p.skipSpace()
	rest := p.rest()
	part := rest[:statementEnd(rest, false)]
	who, _, colon := strings.Cut(part, ":")
	if !colon {
		return p.point().after(who).syntax("Expected ':' before the participant menu value.")
	}
	id := sourcePart{who, p.point()}.trimmed()
	if err := identifier(id); err != nil {
		return err
	}
	p.index += len(who) + 1
	index := p.participant(id.text)
	actor := &p.model.participants[index]
	switch command {
	case "details":
		actor.details = p.take().text
	case "link":
		body := p.takeUntil(statementEnd(p.rest(), true))
		label, href, ok := strings.Cut(body.text, "@")
		label, href = strings.TrimSpace(label), strings.TrimSpace(href)
		if !ok || label == "" || href == "" {
			return body.at.syntax("Expected a link label and address separated by '@'.")
		}
		if actor.links == nil {
			actor.links = make(map[string]any)
		}
		actor.links[label] = href
	default:
		values := p.menuObject()
		if len(values) == 0 {
			return nil
		}
		if command == "links" {
			if actor.links == nil {
				actor.links = values
			} else {
				maps.Copy(actor.links, values)
			}
		} else if actor.properties == nil {
			actor.properties = values
		} else {
			maps.Copy(actor.properties, values)
		}
	}
	return nil
}

func (p *parser) menuObject() map[string]any {
	p.skipSpace()
	row, index := p.row, p.index
	if strings.HasPrefix(p.rest(), "{") {
		if body, err := p.braced(true); err == nil {
			var values map[string]any
			valid := json.Unmarshal([]byte("{"+body+"}"), &values) == nil
			if p.row == row {
				if trailing := p.take(); valid && trailing.text == "" {
					return values
				}
				return nil
			}
			if valid {
				if trailing := p.take(); trailing.text == "" {
					return values
				}
			}
		}
	}
	p.row, p.index = row, index
	p.take()
	return nil
}
