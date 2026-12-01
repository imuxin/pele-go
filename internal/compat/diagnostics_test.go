package compat_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/imuxin/pele-go"
)

// These cases exercise a grammar or semantic rejection for every family.
// A nonzero line is used when the offending source line is unambiguous.
var invalidExamples = map[string]struct {
	source string
	line   int
}{
	"agentflow":     {"agentflow-beta TB\n  a ==> b", 2},
	"architecture":  {"architecture-beta\n  service a\n  service a", 3},
	"block":         {"block\n  columns 0\n  a b", 2},
	"c4":            {"C4Context\n  System(a, \"A\")\n  Rel(a, missing, \"Calls\")", 0},
	"class":         {"classDiagram\n  note link", 2},
	"cynefin":       {"cynefin-beta\n  complexity", 2},
	"er":            {"erDiagram\n  A { int }", 2},
	"eventmodeling": {"eventmodeling\n  tf 01 ui UI\n  %% comment\n  rf 01 evt Event", 4},
	"flowchart":     {"graph TD\n  A --> B\n  B --> [oops]", 3},
	"gantt":         {"gantt\n  dateFormat YYYYMMDD\n  A :id1, 202304, 1d", 3},
	"git":           {"gitGraph\n  commit\n  checkout nope", 3},
	"info":          {"info\n  title A\n  showInfo", 3},
	"ishikawa":      {"ishikawa-beta", 0},
	"journey":       {"journey\n  A task", 2},
	"kanban":        {"kanban\n    a\n  shallow\n    b", 0},
	"mindmap":       {"mindmap\n  root\n  other", 3},
	"packet":        {"packet\n  0-16: \"A\"\n  18-20: \"B\"", 3},
	"pie":           {"pie\n  \"Dogs\": -1", 2},
	"quadrant":      {"quadrantChart\n  A: [0.1, 0.1] radius: big", 2},
	"radar":         {"radar-beta\n  axis A[\"Alpha\"], B\n  curve c{ B: 2 }", 0},
	"railroad":      {"railroad-beta\nrule = terminal(\"a\")", 0},
	"requirement":   {"requirementDiagram\n  requirement a {\n    id: REQ-1\n  }", 0},
	"sankey":        {"sankey\n  Source,Target,1,2", 2},
	"sequence":      {"sequenceDiagram\n  A->>B: go\n  deactivate B", 3},
	"state":         {"stateDiagram-v2\n  a --> b --> c", 2},
	"swimlane":      {"swimlane-beta LR\n  a --> ", 2},
	"timeline":      {"timeline\n  : orphan event", 2},
	"treemap":       {"treemap-beta\n  \"A\": invalid", 2},
	"treeview":      {"treeView-beta\n  :::x", 2},
	"usecase":       {"usecase-beta\n  actor A actor B", 2},
	"venn":          {"venn-beta\n  set A\n  union A,B", 0},
	"wardley":       {"wardley-beta\n  component A [150.5, 0.5]", 2},
	"xychart":       {"xychart\n  line [1, 2", 2},
}

func TestDiagramDiagnostics(t *testing.T) {
	for _, family := range families {
		t.Run(family.file, func(t *testing.T) {
			tc, ok := invalidExamples[family.file]
			if !ok {
				t.Fatalf("no diagnostic case for %s", family.file)
			}
			kind := expectedType(t, family, tc.source)
			result, err := pele.Render(tc.source, pele.Options{Now: frozenNow})
			var diagnostic *pele.Error
			if !errors.As(err, &diagnostic) || result.SVG != "" {
				t.Fatalf("want a diagram error and no partial SVG, got %v", err)
			}
			if diagnostic.Code != "syntax" && diagnostic.Code != "semantic" {
				t.Fatalf("want a syntax or semantic error, got %q: %v", diagnostic.Code, err)
			}
			if diagnostic.Type != kind.canonical || diagnostic.MermaidType != kind.mermaid || strings.TrimSpace(diagnostic.Message) == "" {
				t.Errorf("wrong diagnostic metadata for %s / %s: %+v", kind.canonical, kind.mermaid, diagnostic)
			}
			if tc.line != 0 && (diagnostic.Line != tc.line || diagnostic.Column < 1) {
				t.Errorf("want location on source line %d, got %d:%d", tc.line, diagnostic.Line, diagnostic.Column)
			}
		})
	}
}
