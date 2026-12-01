package class

import (
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
)

type member struct {
	text       string
	classifier byte
}

func addMember(box *classBox, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if strings.HasPrefix(text, "<<") && strings.HasSuffix(text, ">>") {
		box.annotations = append(box.annotations, strings.TrimSpace(text[2:len(text)-2]))
		return
	}
	close := strings.LastIndexByte(text, ')')
	if close > 0 {
		open := strings.LastIndexByte(text[:close], '(')
		if open > 0 {
			box.methods = append(box.methods, method(text, open, close))
			return
		}
	}
	text, classifier := memberSuffix(text)
	box.attributes = append(box.attributes, member{text: memberText(text), classifier: classifier})
}

func method(text string, open, close int) member {
	name, params := strings.TrimSpace(text[:open]), strings.TrimSpace(text[open+1:close])
	result := strings.TrimSpace(text[close+1:])
	var classifier byte
	if result != "" && (result[0] == '$' || result[0] == '*') && result[0] == text[close+1] {
		classifier = result[0]
		result = strings.TrimSpace(result[1:])
	} else {
		result, classifier = memberSuffix(result)
	}
	value := memberText(name) + "(" + memberText(params) + ")"
	if result != "" {
		value += " : " + memberText(result)
	}
	return member{text: value, classifier: classifier}
}

func memberSuffix(text string) (string, byte) {
	if end := len(text) - 1; end >= 0 && (text[end] == '$' || text[end] == '*') {
		return strings.TrimSpace(text[:end]), text[end]
	}
	return text, 0
}

func displayName(label, typeArgs string) string {
	label = syntax.DecodeEntities(label)
	if typeArgs != "" {
		label += "<" + memberText(typeArgs) + ">"
	}
	return label
}

func memberText(text string) string { return syntax.DecodeEntities(generics(text)) }

// Commas separate generic expressions unless they sit between two unpaired tildes.
func generics(text string) string {
	if strings.Count(text, "~") < 2 {
		return text
	}
	parts := strings.Split(text, ",")
	var result strings.Builder
	for i := 0; i < len(parts); i++ {
		if i > 0 {
			result.WriteByte(',')
		}
		part := parts[i]
		if i+1 < len(parts) && strings.Count(part, "~") == 1 && strings.Count(parts[i+1], "~") == 1 {
			i++
			part += "," + parts[i]
		}
		count := strings.Count(part, "~")
		first := 0
		if count%2 != 0 && strings.HasPrefix(part, "~") {
			result.WriteByte('~')
			count--
			first++
		}
		seen := 0
		for j := first; j < len(part); j++ {
			ch := part[j]
			if ch == '~' {
				switch {
				case seen < count/2:
					ch = '<'
				case seen >= count-count/2:
					ch = '>'
				}
				seen++
			}
			result.WriteByte(ch)
		}
	}
	return result.String()
}
