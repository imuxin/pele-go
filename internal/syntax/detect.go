package syntax

import "regexp"

// Detect reports the internal and Mermaid types. It returns empty strings for
// unknown diagrams or preprocessing errors. Source limits apply during Prepare.
func Detect(source string) (kind, mermaidType string) {
	input, err := prepare(source, 0, nil)
	if err != nil {
		return "", ""
	}
	return input.Type, input.MermaidType
}

// The first matching prefix wins, in the order registered by upstream Pele.
// Detectors can differ in case sensitivity and in what follows the keyword.
var detectors = [...]struct {
	kind        string
	mermaidType string
	pattern     *regexp.Regexp
}{
	{"flowchart", "flowchart-elk", regexp.MustCompile("^flowchart-elk")},
	{"mindmap", "mindmap", regexp.MustCompile("^mindmap")},
	{"architecture", "architecture", regexp.MustCompile("^architecture")},
	{"agentflow", "agentflow", regexp.MustCompile("^agentflow-beta\\b")},
	{"c4", "c4", regexp.MustCompile("^C4(Context|Container|Component|Dynamic|Deployment)")},
	{"kanban", "kanban", regexp.MustCompile("^kanban")},
	{"class", "classDiagram", regexp.MustCompile("^classDiagram")},
	{"er", "er", regexp.MustCompile("^erDiagram")},
	{"gantt", "gantt", regexp.MustCompile("^gantt")},
	{"info", "info", regexp.MustCompile("^info")},
	{"pie", "pie", regexp.MustCompile("^pie")},
	{"requirement", "requirement", regexp.MustCompile("^requirement")},
	{"sequence", "sequence", regexp.MustCompile("^sequenceDiagram")},
	{"swimlane", "swimlane", regexp.MustCompile("^swimlane-beta\\b")},
	{"flowchart", "flowchart-v2", regexp.MustCompile("^(graph|flowchart)")},
	{"timeline", "timeline", regexp.MustCompile("^timeline")},
	{"gitGraph", "gitGraph", regexp.MustCompile("^gitGraph")},
	{"state", "stateDiagram", regexp.MustCompile("^stateDiagram")},
	{"journey", "journey", regexp.MustCompile("^journey")},
	{"quadrantChart", "quadrantChart", regexp.MustCompile("^quadrantChart")},
	{"sankey", "sankey", regexp.MustCompile("^sankey")},
	{"packet", "packet", regexp.MustCompile("^packet")},
	{"xychart", "xychart", regexp.MustCompile("^xychart")},
	{"block", "block", regexp.MustCompile("^block")},
	{"eventmodeling", "eventmodeling", regexp.MustCompile("^eventmodeling")},
	{"treeView", "treeView", regexp.MustCompile("^treeView-beta")},
	{"radar", "radar", regexp.MustCompile("^radar-beta")},
	{"ishikawa", "ishikawa", regexp.MustCompile("(?i)^ishikawa(-beta)?\\b")},
	{"treemap", "treemap", regexp.MustCompile("^treemap")},
	{"railroad", "railroad", regexp.MustCompile("(?i)^railroad-beta")},
	{"railroad", "railroadEbnf", regexp.MustCompile("(?i)^railroad-ebnf-beta")},
	{"railroad", "railroadAbnf", regexp.MustCompile("(?i)^railroad-abnf-beta")},
	{"railroad", "railroadPeg", regexp.MustCompile("(?i)^railroad-peg-beta")},
	{"venn", "venn", regexp.MustCompile("^venn-beta")},
	{"wardley", "wardley", regexp.MustCompile("(?i)^wardley-beta")},
	{"cynefin", "cynefin", regexp.MustCompile("^cynefin-beta([:\\s\\v\\p{Zs}\\x{2028}\\x{2029}\\x{FEFF}]|$)")},
	{"usecase", "usecase", regexp.MustCompile("^usecase-beta([\\s\\v\\p{Zs}\\x{2028}\\x{2029}\\x{FEFF}]|$)")},
}

func detectHeader(header string) (kind, mermaidType string) {
	for _, detector := range detectors {
		if detector.pattern.MatchString(header) {
			return detector.kind, detector.mermaidType
		}
	}
	return "", ""
}
