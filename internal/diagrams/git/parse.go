// Package git parses and lays out Mermaid gitGraph diagrams.
package git

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

// Parse reads a gitGraph diagram and builds its commit history in source order.
func Parse(in syntax.Input) (scene.Model, error) {
	lines := append([]syntax.Line{{Number: in.HeaderLine, Text: in.Header}}, in.Lines...)
	p := lineReader{line: lines[0]}
	p.space()
	if p.word() != "gitGraph" {
		return nil, syntax.At(lines[0], 1, "Expected a gitGraph header.")
	}
	config, _ := in.Config["gitGraph"].(map[string]any)
	b := newBuilder(config, in.MaxEdges)
	showBranches, hasBranchFlag := config["showBranches"].(bool)
	showLabels, hasLabelFlag := config["showCommitLabel"].(bool)
	parallel, _ := config["parallelCommits"].(bool)
	view := presentation{
		title: in.Title, showBranches: showBranches || !hasBranchFlag,
		showLabels: showLabels || !hasLabelFlag, parallel: parallel,
	}
	if !p.take(':') {
		dir := p
		switch name := dir.word(); name {
		case "LR", "TB", "BT":
			if !dir.take(':') {
				return nil, dir.error("Expected ':' after the gitGraph direction.")
			}
			p, view.direction = dir, name
		}
	}

	for i := 0; i < len(lines); i++ {
		if i > 0 {
			p = lineReader{line: lines[i]}
		}
		if p.end() {
			continue
		}
		at := p
		switch command := p.word(); command {
		case "title":
			if title := p.text(); title != "" {
				view.title = title
			}
		case "accTitle":
			if !p.take(':') {
				return nil, p.error("Expected ':' after accTitle.")
			}
			view.accTitle = p.text()
		case "accDescr":
			if p.take(':') {
				view.description = p.text()
				continue
			}
			if !p.take('{') {
				return nil, p.error("Expected ':' or '{' after accDescr.")
			}
			var err error
			i, view.description, err = readDescription(lines, i, p)
			if err != nil {
				return nil, err
			}
		case "commit", "branch", "checkout", "switch", "merge", "cherry-pick":
			if err := p.statement(&b, command, at); err != nil {
				return nil, err
			}
		default:
			return nil, at.error("Expected a gitGraph statement.")
		}
	}
	return b.complete(view), nil
}

func (p *lineReader) statement(b *builder, command string, at lineReader) error {
	var name string
	switch command {
	case "branch", "checkout", "switch", "merge":
		var err error
		name, err = p.branchName()
		if err != nil {
			return err
		}
	}
	switch command {
	case "branch":
		order, err := p.branchOrder()
		if err != nil {
			return err
		}
		return at.locate(b.createBranch(name, order))
	case "checkout", "switch":
		if !p.end() {
			return p.error("Expected the end of the branch selection.")
		}
		return at.locate(b.checkout(name))
	}

	props, err := p.properties(command)
	if err != nil {
		return err
	}
	switch command {
	case "merge":
		return at.locate(b.merge(name, props))
	case "cherry-pick":
		return at.locate(b.cherryPick(props))
	default:
		return at.locate(b.commit(props))
	}
}

type properties struct {
	id, message, parent string
	shape               commitKind
	tags                []string
}

func (p *lineReader) properties(command string) (properties, error) {
	var props properties
	for !p.end() {
		if command == "commit" && p.quoted() {
			message, err := p.stringValue()
			if err != nil {
				return properties{}, err
			}
			props.message = message
			continue
		}
		at := *p
		name := p.word()
		if !p.take(':') {
			return properties{}, at.error("Expected a gitGraph property followed by ':'.")
		}
		if name == "type" && command != "cherry-pick" {
			p.space()
			typeAt := *p
			switch p.word() {
			case "NORMAL":
				props.shape = normal
			case "REVERSE":
				props.shape = reverse
			case "HIGHLIGHT":
				props.shape = highlight
			default:
				return properties{}, typeAt.error("Expected NORMAL, REVERSE, or HIGHLIGHT.")
			}
			continue
		}
		switch {
		case name == "id", name == "tag", name == "msg" && command == "commit", name == "parent" && command == "cherry-pick":
		default:
			return properties{}, at.error(fmt.Sprintf("Unknown %s property %q.", command, name))
		}
		value, err := p.stringValue()
		if err != nil {
			return properties{}, err
		}
		switch name {
		case "id":
			props.id = value
		case "msg":
			props.message = value
		case "parent":
			props.parent = value
		case "tag":
			props.tags = append(props.tags, value)
		}
	}
	return props, nil
}

var branchReference = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9_./-]*[A-Za-z0-9_-])?$`)

func (p *lineReader) branchName() (string, error) {
	p.space()
	at := *p
	if p.quoted() {
		name, err := p.stringValue()
		if err == nil && name == "" {
			return "", at.error("Expected a nonempty branch name.")
		}
		return name, err
	}
	if name := p.word(); branchReference.MatchString(name) {
		return name, nil
	}
	return "", at.error("Expected a branch name.")
}

func (p *lineReader) branchOrder() (float64, error) {
	if p.end() {
		return 0, nil
	}
	if p.word() != "order" || !p.take(':') {
		return 0, p.error("Expected 'order:' or the end of the branch statement.")
	}
	p.space()
	at := *p
	order, err := strconv.ParseUint(p.word(), 10, 53)
	if err != nil {
		return 0, at.error("Expected a nonnegative branch order.")
	}
	if !p.end() {
		return 0, p.error("Expected the end of the branch statement.")
	}
	return float64(order), nil
}

type lineReader struct {
	line syntax.Line
	at   int
}

func (p lineReader) rest() string { return p.line.Text[p.at:] }

func (p *lineReader) space() {
	text := p.rest()
	p.at += len(text) - len(strings.TrimLeftFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || r == '\ufeff'
	}))
}

func (p *lineReader) word() string {
	p.space()
	text := p.rest()
	n := strings.IndexFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(`:'"{}%`, r)
	})
	if n == -1 {
		n = len(text)
	}
	p.at += n
	return text[:n]
}

func (p *lineReader) take(c byte) bool {
	p.space()
	if text := p.rest(); text != "" && text[0] == c {
		p.at++
		return true
	}
	return false
}

func (p *lineReader) end() bool {
	p.space()
	return p.rest() == "" || strings.HasPrefix(p.rest(), "%%")
}

func (p lineReader) quoted() bool {
	text := p.rest()
	return text != "" && (text[0] == '"' || text[0] == '\'')
}

func (p *lineReader) stringValue() (string, error) {
	p.space()
	at := *p
	if !p.quoted() {
		return "", at.error("Expected a quoted string.")
	}
	text := p.rest()
	var value strings.Builder
	for i := 1; i < len(text); i++ {
		c := text[i]
		if c == text[0] {
			p.at += i + 1
			return value.String(), nil
		}
		if c == '\\' {
			i++
			if i == len(text) {
				break
			}
			c = text[i]
			if j := strings.IndexByte("bfnrtv0", c); j >= 0 {
				c = "\b\f\n\r\t\v\x00"[j]
			}
		}
		value.WriteByte(c)
	}
	return "", at.error("Unterminated quoted string.")
}

func (p lineReader) text() string {
	value, _, _ := strings.Cut(p.rest(), "%%")
	return strings.TrimSpace(value)
}

func (p lineReader) error(message string) error {
	return syntax.At(p.line, utf8.RuneCountInString(p.line.Text[:p.at])+1, message)
}

func (p lineReader) locate(failure *syntax.Error) error {
	if failure == nil {
		return nil
	}
	err := p.error(failure.Message).(*syntax.Error)
	err.Code = failure.Code
	return err
}

func readDescription(lines []syntax.Line, i int, p lineReader) (int, string, error) {
	opening := p
	var parts []string
	for ; i < len(lines); i++ {
		value, rest, found := strings.Cut(p.rest(), "}")
		if text := strings.TrimSpace(value); text != "" {
			parts = append(parts, text)
		}
		if found {
			p.at = len(p.line.Text) - len(rest)
			if !p.end() {
				return i, "", p.error("Expected the end of the accessibility description.")
			}
			return i, strings.Join(parts, "\n"), nil
		}
		if i+1 < len(lines) {
			p = lineReader{line: lines[i+1]}
		}
	}
	return i, "", opening.error("Unterminated accessibility description.")
}
