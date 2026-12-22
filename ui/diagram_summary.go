package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/scene"
)

func preferText(text, fallback string) string {
	if text = strings.TrimSpace(text); text != "" {
		return text
	}
	return strings.TrimSpace(fallback)
}

const (
	maxDiagramSummaryItems = 12
	maxDiagramSummaryRunes = 240
)

func diagramSummary(title string, labels *labelShaper, elements []scene.Element) string {
	titleKey := strings.ToLower(normalizeSpace(title))
	seen := make(map[string]struct{})
	var b strings.Builder
	var items, totalRunes int
	var truncated bool
	for _, element := range elements {
		if element.Kind != "text" {
			continue
		}
		phrase := labels.plain(element)
		if !hasReadableContent(phrase) {
			continue
		}
		key := strings.ToLower(phrase)
		if key == titleKey {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if items >= maxDiagramSummaryItems {
			truncated = true
			break
		}
		sep := ""
		if items > 0 {
			sep = "; "
		}
		phraseRunes := utf8.RuneCountInString(phrase)
		if totalRunes+len(sep)+phraseRunes > maxDiagramSummaryRunes {
			if items == 0 {
				b.WriteString(truncateRunes(phrase, maxDiagramSummaryRunes-1))
				b.WriteRune('…')
				return b.String()
			}
			truncated = true
			break
		}
		b.WriteString(sep)
		b.WriteString(phrase)
		totalRunes += len(sep) + phraseRunes
		items++
	}
	if truncated && items > 0 {
		if totalRunes < maxDiagramSummaryRunes {
			b.WriteRune('…')
		} else {
			return truncateRunes(b.String(), maxDiagramSummaryRunes-1) + "…"
		}
	}
	return b.String()
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	var count int
	for i := range s {
		if count == maxRunes {
			return strings.TrimRightFunc(s[:i], unicode.IsSpace)
		}
		count++
	}
	return s
}

func defaultDiagramLabel(kind string) string {
	switch strings.TrimSpace(kind) {
	case "":
		return "Diagram"
	case "agentflow":
		return "Agent flow diagram"
	case "architecture":
		return "Architecture diagram"
	case "block":
		return "Block diagram"
	case "c4":
		return "C4 diagram"
	case "class":
		return "Class diagram"
	case "cynefin":
		return "Cynefin diagram"
	case "er":
		return "Entity relationship diagram"
	case "eventmodeling":
		return "Event modeling diagram"
	case "flowchart":
		return "Flowchart diagram"
	case "gantt":
		return "Gantt chart"
	case "gitGraph":
		return "Git graph"
	case "info":
		return "Info diagram"
	case "ishikawa":
		return "Ishikawa diagram"
	case "journey":
		return "User journey diagram"
	case "kanban":
		return "Kanban diagram"
	case "mindmap":
		return "Mind map"
	case "packet":
		return "Packet diagram"
	case "pie":
		return "Pie chart"
	case "quadrantChart":
		return "Quadrant chart"
	case "radar":
		return "Radar chart"
	case "railroad":
		return "Railroad diagram"
	case "requirement":
		return "Requirement diagram"
	case "sankey":
		return "Sankey diagram"
	case "sequence":
		return "Sequence diagram"
	case "state":
		return "State diagram"
	case "swimlane":
		return "Swimlane diagram"
	case "timeline":
		return "Timeline diagram"
	case "treemap":
		return "Treemap diagram"
	case "treeView":
		return "Tree view diagram"
	case "usecase":
		return "Use case diagram"
	case "venn":
		return "Venn diagram"
	case "wardley":
		return "Wardley map"
	case "xychart":
		return "XY chart"
	default:
		return formatDiagramKind(kind)
	}
}

func formatDiagramKind(kind string) string {
	var words []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			words = append(words, strings.ToLower(string(word)))
			word = word[:0]
		}
	}
	var prev rune
	for _, r := range kind {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			prev = 0
			continue
		}
		if len(word) > 0 && unicode.IsLower(prev) && unicode.IsUpper(r) {
			flush()
		}
		word = append(word, r)
		prev = r
	}
	flush()
	if len(words) == 0 {
		return "Diagram"
	}
	runes := []rune(words[0])
	runes[0] = unicode.ToUpper(runes[0])
	words[0] = string(runes)
	switch words[len(words)-1] {
	case "diagram", "chart", "map", "graph":
	default:
		words = append(words, "diagram")
	}
	return strings.Join(words, " ")
}
