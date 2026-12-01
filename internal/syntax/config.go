package syntax

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

func frontMatter(lines []Line, config map[string]any) ([]Line, string, error) {
	opening := firstContent(lines)
	if opening == len(lines) || strings.TrimSpace(lines[opening].Text) != "---" {
		return lines, "", nil
	}
	line := lines[opening]
	margin := line.Text[:strings.Index(line.Text, "---")]
	fence := margin + "---"
	for i := opening + 1; i < len(lines); i++ {
		after, ok := strings.CutPrefix(lines[i].Text, fence)
		if !ok || strings.TrimSpace(after) != "" {
			continue
		}
		value, err := readYAML(lines[opening+1:i], margin)
		if err != nil {
			return nil, "", err
		}
		metadata, _ := value.(map[string]any)
		settings, _ := metadata["config"].(map[string]any)
		mergeConfig(config, settings)
		if mode := metadataText(metadata["displayMode"]); mode != "" {
			mergeConfig(config, map[string]any{"gantt": map[string]any{"displayMode": mode}})
		}
		return lines[i+1:], metadataText(metadata["title"]), nil
	}
	return nil, "", errorAt(CodeSyntax, line, utf8.RuneCountInString(margin)+1, "Unterminated YAML front matter.")
}

func metadataText(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case bool:
		if value {
			return "true"
		}
	case float64:
		if value != 0 && !math.IsNaN(value) {
			return fmt.Sprint(value)
		}
	}
	return ""
}

func mergeConfig(target, source map[string]any) {
	for key, value := range source {
		switch key {
		case "__proto__", "constructor", "prototype":
			continue
		}
		object, ok := value.(map[string]any)
		if !ok || object == nil {
			target[key] = cloneConfigValue(value)
			continue
		}
		current, _ := target[key].(map[string]any)
		if current == nil {
			current = make(map[string]any, len(object))
			target[key] = current
		}
		mergeConfig(current, object)
	}
}

func cloneConfigValue(value any) any {
	switch value := value.(type) {
	case map[string]any:
		if value != nil {
			cloned := make(map[string]any, len(value))
			mergeConfig(cloned, value)
			return cloned
		}
	case []any:
		if value != nil {
			cloned := make([]any, len(value))
			for i, item := range value {
				cloned[i] = cloneConfigValue(item)
			}
			return cloned
		}
	}
	return value
}
