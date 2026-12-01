package syntax

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var entityPattern = regexp.MustCompile(`(&?#|&)[A-Za-z0-9_]+;`)

// DecodeEntities decodes Mermaid decimal and named entities (such as #35; and
// #quot;) and semicolon-terminated HTML entities. Invalid codes stay as written.
// Pass parsed label text so punctuation in an entity stays inside the label.
func DecodeEntities(text string) string {
	if !strings.ContainsAny(text, "#&") {
		return text
	}
	return entityPattern.ReplaceAllStringFunc(text, decodeEntity)
}

func decodeEntity(entity string) string {
	name := entity[1 : len(entity)-1]
	base := 10
	numeric := false
	switch {
	case entity[0] == '#' && name[0] >= '0' && name[0] <= '9':
		numeric = true
	case entity[0] == '&' && name[0] == '#':
		numeric = true
		name = name[1:]
		if name[0] == 'x' || name[0] == 'X' {
			name = name[1:]
			base = 16
		}
	}
	if numeric {
		value, err := strconv.ParseUint(name, base, 32)
		if err == nil && value > 0 && utf8.ValidRune(rune(value)) {
			return string(rune(value))
		}
		return entity
	}

	unescaped := html.UnescapeString("&" + name + ";")
	// UnescapeString also accepts certain prefixes of unknown named entities.
	if unescaped == ";" || !strings.HasSuffix(unescaped, ";") {
		return unescaped
	}
	return entity
}
