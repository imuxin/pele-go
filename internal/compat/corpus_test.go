package compat_test

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
)

//go:embed testdata/corpus/*-docs.json
var corpus embed.FS

var frozenNow = time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC)

// This documentation example configures ticks without scheduling any tasks.
const ganttOptionsOnly = "gantt\n  tickInterval 1week\n  weekday monday\n"

type diagramType struct{ canonical, mermaid string }

type corpusFamily struct {
	file  string
	count int
	kind  diagramType
}

var families = []corpusFamily{
	{"agentflow", 12, diagramType{"agentflow", "agentflow"}},
	{"architecture", 6, diagramType{"architecture", "architecture"}},
	{"block", 30, diagramType{"block", "block"}},
	{"c4", 6, diagramType{"c4", "c4"}},
	{"class", 38, diagramType{"class", "classDiagram"}},
	{"cynefin", 3, diagramType{"cynefin", "cynefin"}},
	{"er", 25, diagramType{"er", "er"}},
	{"eventmodeling", 12, diagramType{"eventmodeling", "eventmodeling"}},
	{"flowchart", 114, diagramType{"flowchart", "flowchart-v2"}},
	{"gantt", 11, diagramType{"gantt", "gantt"}},
	{"git", 35, diagramType{"gitGraph", "gitGraph"}},
	{"info", 2, diagramType{"info", "info"}},
	{"ishikawa", 1, diagramType{"ishikawa", "ishikawa"}},
	{"journey", 1, diagramType{"journey", "journey"}},
	{"kanban", 3, diagramType{"kanban", "kanban"}},
	{"mindmap", 13, diagramType{"mindmap", "mindmap"}},
	{"packet", 4, diagramType{"packet", "packet"}},
	{"pie", 2, diagramType{"pie", "pie"}},
	{"quadrant", 3, diagramType{"quadrantChart", "quadrantChart"}},
	{"radar", 3, diagramType{"radar", "radar"}},
	{"railroad", 14, diagramType{"railroad", "railroad"}},
	{"requirement", 9, diagramType{"requirement", "requirement"}},
	{"sankey", 8, diagramType{"sankey", "sankey"}},
	{"sequence", 38, diagramType{"sequence", "sequence"}},
	{"state", 22, diagramType{"state", "stateDiagram"}},
	{"swimlane", 13, diagramType{"swimlane", "swimlane"}},
	{"timeline", 14, diagramType{"timeline", "timeline"}},
	{"treemap", 8, diagramType{"treemap", "treemap"}},
	{"treeview", 13, diagramType{"treeView", "treeView"}},
	{"usecase", 24, diagramType{"usecase", "usecase"}},
	{"venn", 8, diagramType{"venn", "venn"}},
	{"wardley", 19, diagramType{"wardley", "wardley"}},
	{"xychart", 8, diagramType{"xychart", "xychart"}},
}

func TestDocumentationInventory(t *testing.T) {
	paths, err := fs.Glob(corpus, "testdata/corpus/*-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 33 || len(families) != 33 {
		t.Errorf("got %d corpus files and %d diagram families, want 33 of each", len(paths), len(families))
	}
	var total int
	seen := make(map[string]bool)
	for _, family := range families {
		if seen[family.file] {
			t.Errorf("duplicate family %s", family.file)
		}
		seen[family.file] = true
		total += len(readExamples(t, family))
		if _, ok := semantics[family.file]; !ok {
			t.Errorf("%s lacks a semantic test case", family.file)
		}
	}
	if total != 522 {
		t.Errorf("got %d documentation examples, want 522", total)
	}
}

func TestDocumentationCorpus(t *testing.T) {
	for _, family := range families {
		t.Run(family.file, func(t *testing.T) {
			for index, source := range readExamples(t, family) {
				t.Run(fmt.Sprintf("example-%03d", index+1), func(t *testing.T) {
					kind := expectedType(t, family, source)
					inspectExample(t, source, kind)
				})
			}
		})
	}
}

func TestTypeAliases(t *testing.T) {
	for _, tc := range []struct {
		header, body string
		kind         diagramType
	}{
		{"graph LR", "A --> B", diagramType{"flowchart", "flowchart-v2"}},
		{"flowchart-elk LR", "A --> B", diagramType{"flowchart", "flowchart-elk"}},
		{"classDiagram-v2", "class Example", diagramType{"class", "classDiagram"}},
	} {
		t.Run(tc.header, func(t *testing.T) {
			inspectExample(t, tc.header+"\n  "+tc.body, tc.kind)
		})
	}
}

func readExamples(t *testing.T, family corpusFamily) []string {
	t.Helper()
	path := "testdata/corpus/" + family.file + "-docs.json"
	data, err := corpus.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var examples []string
	if err := json.Unmarshal(data, &examples); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if len(examples) != family.count {
		t.Errorf("%s has %d examples, want %d", path, len(examples), family.count)
	}
	return examples
}

func expectedType(t *testing.T, family corpusFamily, source string) diagramType {
	t.Helper()
	kind := family.kind
	if kind.canonical != "railroad" {
		return kind
	}
	header, _, _ := strings.Cut(strings.TrimSpace(source), "\n")
	switch header {
	case "railroad-beta":
	case "railroad-ebnf-beta":
		kind.mermaid = "railroadEbnf"
	case "railroad-abnf-beta":
		kind.mermaid = "railroadAbnf"
	case "railroad-peg-beta":
		kind.mermaid = "railroadPeg"
	default:
		t.Fatalf("unknown railroad fixture header %q", header)
	}
	return kind
}

func inspectExample(t *testing.T, source string, kind diagramType) {
	t.Helper()
	if got := pele.DetectType(source); got != kind.canonical {
		t.Errorf("DetectType = %q, want %q", got, kind.canonical)
	}
	model := parseExample(t, source, kind)
	var natural pele.Result
	for _, width := range []struct {
		name     string
		maxWidth float64
	}{
		{"natural", 0}, {"phone", 320}, {"tablet", 500}, {"natural-again", 0},
	} {
		opts := pele.Options{Now: frozenNow, MaxWidth: width.maxWidth}
		fromSource, err := pele.Render(source, opts)
		if err != nil {
			t.Fatalf("Render at %s width: %v", width.name, err)
		}
		fromModel := renderModel(t, model, opts)
		if !reflect.DeepEqual(fromSource, fromModel) {
			t.Errorf("Render and model.Render differ at %s width", width.name)
		}
		drawing := layoutExample(t, model, opts)
		checkDrawing(t, drawing)
		content := checkSVG(t, fromModel, drawing, kind, opts.Theme)
		visible := content.shapes + content.routes + len(content.labels) + len(content.images)
		if source == ganttOptionsOnly {
			if visible != 0 {
				t.Errorf("Gantt tick options without tasks should draw an empty canvas at %s width, found %d visible primitives", width.name, visible)
			}
		} else if visible == 0 {
			t.Errorf("SVG has no visible primitives at %s width", width.name)
		}
		switch width.name {
		case "natural":
			natural = fromModel
		case "natural-again":
			if !reflect.DeepEqual(fromModel, natural) {
				t.Error("natural rendering changed after rendering the parsed model at other widths")
			}
		default:
			if fromModel.Width > natural.Width {
				t.Errorf("MaxWidth %g grew the drawing from %g to %g", width.maxWidth, natural.Width, fromModel.Width)
			}
		}
	}
}

func parseExample(t *testing.T, source string, kind diagramType) *pele.Diagram {
	t.Helper()
	model, err := pele.Parse(source, pele.Options{Now: frozenNow})
	if err != nil {
		t.Fatalf("Parse (%s / %s): %v", kind.canonical, kind.mermaid, err)
	}
	if !pele.Supports(source) {
		t.Errorf("Supports = false after successful Parse of %s", kind.canonical)
	}
	return model
}

func layoutExample(t *testing.T, model *pele.Diagram, opts pele.Options) scene.Drawing {
	t.Helper()
	drawing, err := model.Layout(opts)
	if err != nil {
		t.Fatalf("Layout at MaxWidth %g and Now %s: %v", opts.MaxWidth, opts.Now, err)
	}
	return drawing
}
