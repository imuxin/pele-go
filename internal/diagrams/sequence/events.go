package sequence

import (
	"fmt"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
)

type lifecycle struct {
	name     string
	creating bool
	at       position
}

func (l lifecycle) unmatched() error {
	action, message := "destroyed", "destroying"
	if l.creating {
		action, message = "created", "creating"
	}
	return l.at.semantic(fmt.Sprintf("The %s participant %s needs an associated %s message.", action, l.name, message))
}

func (p *parser) destroy(body sourcePart) error {
	if err := identifier(body); err != nil {
		return err
	}
	if p.pending.name != "" {
		return p.pending.unmatched()
	}
	if index, exists := p.participants[body.text]; exists && p.model.participants[index].destroyedAt >= 0 {
		return body.at.semantic(fmt.Sprintf("Participant %s has already been destroyed.", body.text))
	}
	p.pending = lifecycle{name: body.text, at: body.at}
	return nil
}

func (p *parser) message(statement sourcePart) error {
	heading, label, colon := strings.Cut(statement.text, ":")
	at, size, style := messageArrow(heading)
	if size == 0 {
		return statement.at.syntax("Expected a sequence statement or a message arrow.")
	}
	if !colon {
		return statement.at.after(heading).syntax("Expected ':' before the message text.")
	}
	from := statement
	from.text = heading[:at]
	from = from.trimmed()
	to := statement.suffix(at + size)
	to.text = heading[at+size:]
	to = to.trimmed()

	e := event{kind: messageEvent, arrow: style, label: p.caption(label)}
	if id, ok := strings.CutSuffix(from.text, "()"); ok {
		from.text = strings.TrimSpace(id)
		e.marks = connectSender
	}
	mark := to.at
	if err := e.readReceiver(&to); err != nil {
		return err
	}
	if err := identifier(from); err != nil {
		return err
	}
	if err := identifier(to); err != nil {
		return err
	}
	if p.messages >= p.maxEdges {
		return statement.at.diagnostic(syntax.CodeLimit, fmt.Sprintf("Sequence diagram exceeds the limit of %d messages.", p.maxEdges))
	}
	return p.addMessage(e, from, to, mark)
}

func messageArrow(heading string) (offset, size int, style arrow) {
	for i := 0; i < len(heading); i++ {
		if candidate, length := arrowAt(heading[i:]); length != 0 {
			return i, length, candidate
		}
		if heading[i] == '-' {
			// A malformed run of dashes cannot start a shorter arrow from its middle.
			for i+1 < len(heading) && heading[i+1] == '-' {
				i++
			}
		}
	}
	return 0, 0, arrow{}
}

func (e *event) readReceiver(to *sourcePart) error {
	switch {
	case strings.HasPrefix(to.text, "()"):
		e.marks |= connectReceiver
		*to = to.suffix(2).trimmed()
	case strings.HasPrefix(to.text, "+"), strings.HasPrefix(to.text, "-"):
		if e.marks&connectSender != 0 {
			return to.at.syntax("An activation shortcut cannot follow a central sender connection.")
		}
		if to.text[0] == '+' {
			e.marks |= activateReceiver
		} else {
			e.marks |= deactivateSender
		}
		*to = to.suffix(1).trimmed()
	default:
		return nil
	}
	if strings.HasPrefix(to.text, "+") || strings.HasPrefix(to.text, "-") || strings.HasPrefix(to.text, "()") {
		return to.at.syntax("Expected a participant after a single receiver mark.")
	}
	return nil
}

func (p *parser) addMessage(e event, from, to sourcePart, mark position) error {
	pending := p.pending
	if pending.name != "" {
		switch {
		case pending.creating && (to.text != pending.name || from.text == pending.name):
			return pending.unmatched()
		case !pending.creating && from.text != pending.name && to.text != pending.name:
			return pending.unmatched()
		}
	}
	fromIndex, err := p.use(from, false)
	if err != nil {
		return err
	}
	toIndex, err := p.use(to, pending.creating)
	if err != nil {
		return err
	}
	e.from, e.to = fromIndex, toIndex
	if e.marks&deactivateSender != 0 {
		if err := p.deactivate(fromIndex, mark); err != nil {
			return err
		}
	}
	if e.marks&activateReceiver != 0 {
		p.active[toIndex]++
	}
	if pending.name != "" {
		index := p.participants[pending.name]
		if pending.creating {
			p.model.participants[index].createdAt = len(p.model.events)
		} else {
			p.model.participants[index].destroyedAt = len(p.model.events)
			p.active[index] = 0
		}
		p.pending = lifecycle{}
	}
	if e.number, err = p.numbers.message(from.at, p.model.settings.showNumbers); err != nil {
		return err
	}
	p.model.events = append(p.model.events, e)
	p.messages++
	return nil
}

func (p *parser) note(body sourcePart) error {
	word, n := keyword(body.text)
	placement := noteOver
	body = body.suffix(n).trimmed()
	switch word {
	case "over":
	case "left", "right":
		if word == "left" {
			placement = noteLeft
		} else {
			placement = noteRight
		}
		if of, length := keyword(body.text); of == "of" {
			body = body.suffix(length).trimmed()
		} else {
			return body.at.syntax("Expected 'of' after the note placement.")
		}
	default:
		return body.at.syntax("Expected 'over', 'left of', or 'right of' after note.")
	}
	who, text, colon := strings.Cut(body.text, ":")
	if !colon {
		return body.at.after(who).syntax("Expected ':' before the note text.")
	}
	first := sourcePart{who, body.at}
	second := first
	if left, right, pair := strings.Cut(who, ","); pair && placement == noteOver {
		first.text = left
		second = sourcePart{right, body.at.after(who[:len(left)+1])}
	}
	a, err := p.use(first.trimmed(), false)
	if err != nil {
		return err
	}
	b, err := p.use(second.trimmed(), false)
	if err != nil {
		return err
	}
	p.model.events = append(p.model.events, event{kind: noteEvent, from: a, to: b, label: p.caption(text), placement: placement})
	return nil
}

func (p *parser) activation(word string, body sourcePart) error {
	index, err := p.use(body, false)
	if err != nil {
		return err
	}
	kind := activateEvent
	if word == "deactivate" {
		if err := p.deactivate(index, body.at); err != nil {
			return err
		}
		kind = deactivateEvent
	} else {
		p.active[index]++
	}
	p.model.events = append(p.model.events, event{kind: kind, from: index})
	return nil
}

func (p *parser) deactivate(index int, at position) error {
	if p.active[index] == 0 {
		return at.semantic(fmt.Sprintf("Trying to deactivate an inactive participant (%s).", p.model.participants[index].name))
	}
	p.active[index]--
	return nil
}
