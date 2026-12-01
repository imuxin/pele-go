package flowchart

import (
	"regexp"
	"strings"
)

// Leave formatting and escaped line breaks available to the scene parser.
// In particular, a TeX command can start with the same bytes as a line break.
func displayLabel(value string, markdown bool) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "`") && strings.HasSuffix(value, "`") {
		return value
	}
	if markdown {
		return "`" + value + "`"
	}
	if strings.ContainsAny(value, "<$") || strings.Contains(value, ":fa-") {
		return value
	}
	return tidyLines(explicitBreaks.ReplaceAllString(value, "\n"))
}

func tidyLines(text string) string {
	text = strings.TrimSpace(text)
	if !strings.ContainsRune(text, '\n') {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	return strings.Join(lines, "\n")
}

var explicitBreaks = regexp.MustCompile(`(?i)<br[\s\p{Zs}]*/?>|\\n|\r\n?`)
