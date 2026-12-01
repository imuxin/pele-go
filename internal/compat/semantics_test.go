package compat_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
)

type semanticSample struct {
	example, shapes, routes int
	labels                  []string
}

// The example numbers are one-based and refer to the vendored JSON arrays.
// Counts describe diagram features, without requiring a particular layout or color.
var semantics = map[string]semanticSample{
	"agentflow":     {1, 4, 3, []string{"Review Agent", "Gather changes", "Analyse diff", "run_linter", "Clean?"}},
	"architecture":  {1, 4, 3, []string{"API", "Database", "Storage", "Server"}},
	"block":         {2, 3, 0, []string{"a", "b", "c"}},
	"c4":            {1, 3, 1, []string{"BankBoundary0", "Banking Customer A", "Internet Banking System"}},
	"class":         {2, 4, 3, []string{"Customer", "LineItem", "Payment", "authorise()", "places", "contains"}},
	"cynefin":       {2, 4, 1, []string{"Market research", "Crisis management", "Pattern identified"}},
	"er":            {1, 4, 3, []string{"CUSTOMER", "LINE-ITEM", "DELIVERY-ADDRESS", "places", "contains", "uses"}},
	"eventmodeling": {1, 3, 0, []string{"CartUI", "AddItem", "ItemAdded"}},
	"flowchart":     {7, 6, 6, []string{"Client", "Storage", "Web app", "Orders DB", "token"}},
	"gantt":         {1, 4, 0, []string{"A Gantt Diagram", "A task", "Another task", "Task in Another"}},
	"git":           {9, 9, 2, []string{"main", "nice_feature", "very_nice_feature", "customID", "customTag"}},
	"info":          {2, 0, 0, []string{"Pele v1.13.0"}},
	"ishikawa":      {1, 0, 5, []string{"Blurry Photo", "Equipment", "Shaky hands", "Too dark"}},
	"journey":       {1, 5, 0, []string{"Go to work", "Go home", "Make tea", "Sit down", "Cat"}},
	"kanban":        {2, 2, 0, []string{"Todo", "Update Database Function", "MC-2037", "knsv"}},
	"mindmap":       {2, 4, 3, []string{"Root", "A", "B", "C"}},
	"packet":        {2, 4, 0, []string{"UDP Packet", "Source Port", "Destination Port", "Checksum"}},
	"pie":           {1, 3, 0, []string{"Pets adopted by volunteers", "Dogs", "Cats", "Rats", "79%", "17%", "3%"}},
	"quadrant":      {1, 10, 0, []string{"Low Reach", "High Reach", "We should expand", "Campaign A", "Campaign F"}},
	"radar":         {1, 1, 3, []string{"Math", "Geography", "Art", "Alice", "Bob"}},
	"railroad":      {2, 4, 3, []string{"letter", "identifier", "a", "b", "c"}},
	"requirement":   {1, 2, 1, []string{"test_req", "test_entity", "the test text.", "high", "satisfies"}},
	"sankey":        {3, 4, 0, []string{"Bio-conversion", "Losses", "Solid", "Gas"}},
	"sequence":      {2, 4, 6, []string{"Web app", "API gateway", "Place order", "Approved", "Order confirmed"}},
	"state":         {1, 4, 6, []string{"Still", "Moving", "Crash"}},
	"swimlane":      {1, 5, 4, []string{"Customer", "Warehouse", "Finance", "Browse catalogue", "Raise invoice"}},
	"timeline":      {1, 4, 0, []string{"2002", "2004", "LinkedIn", "Facebook", "Google", "Twitter"}},
	"treemap":       {1, 4, 0, []string{"Category A", "Category B", "Item A1", "Item B2"}},
	"treeview":      {1, 0, 1, []string{"src/", "index.ts", "utils.ts", "package.json", "README.md"}},
	"usecase":       {1, 2, 1, []string{"Customer", "Order system", "Place order"}},
	"venn":          {1, 3, 0, []string{"Desirable", "Feasible", "Viable", "Buildable", "Ship it"}},
	"wardley":       {1, 6, 5, []string{"Business", "Cup of Tea", "Hot Water", "Kettle", "Power"}},
	"xychart":       {1, 12, 1, []string{"Sales Revenue", "Revenue (in $)", "jan", "dec"}},
}

func TestDiagramSemantics(t *testing.T) {
	for _, family := range families {
		t.Run(family.file, func(t *testing.T) {
			sample, ok := semantics[family.file]
			examples := readExamples(t, family)
			if !ok || sample.example < 1 || sample.example > len(examples) {
				t.Fatalf("no valid semantic example for %s", family.file)
			}
			source := examples[sample.example-1]
			kind := expectedType(t, family, source)
			model := parseExample(t, source, kind)
			opts := pele.Options{Now: frozenNow}
			drawing := layoutExample(t, model, opts)
			checkDrawing(t, drawing)
			result := renderModel(t, model, opts)
			content := checkSVG(t, result, drawing, kind, opts.Theme)
			if content.shapes < sample.shapes || content.routes < sample.routes {
				t.Errorf("example-%03d has %d shapes and %d lines, want at least %d shapes and %d lines", sample.example, content.shapes, content.routes, sample.shapes, sample.routes)
			}
			for _, want := range sample.labels {
				if !slices.ContainsFunc(content.labels, func(label svgLabel) bool {
					if len(want) == 1 {
						return label.text == want
					}
					return strings.Contains(label.text, want)
				}) {
					t.Errorf("example-%03d lacks visible SVG label %q", sample.example, want)
				}
			}
			if family.file == "treeview" {
				checkTreeIndentation(t, content)
			}
		})
	}
}

func checkTreeIndentation(t *testing.T, content svgContent) {
	t.Helper()
	find := func(text string) svgLabel {
		for _, label := range content.labels {
			if strings.Contains(label.text, text) {
				return label
			}
		}
		t.Fatalf("tree indentation has no label for %q", text)
		return svgLabel{}
	}
	parent, child, sibling := find("src/"), find("index.ts"), find("package.json")
	if !(parent.x < child.x && sibling.x < child.x && parent.y < child.y && child.y < sibling.y) {
		t.Errorf("tree layout should indent the file within its directory: parent %+v, child %+v, sibling %+v", parent, child, sibling)
	}
}

func TestResponsiveCharts(t *testing.T) {
	for _, slug := range []string{"pie", "radar", "xychart"} {
		t.Run(slug, func(t *testing.T) {
			family := lookupFamily(t, slug)
			source := readExamples(t, family)[0]
			model := parseExample(t, source, family.kind)
			natural := renderModel(t, model, pele.Options{Now: frozenNow})
			const phone = 320
			narrow := renderModel(t, model, pele.Options{Now: frozenNow, MaxWidth: phone})
			if !(natural.Width > phone && narrow.Width <= phone && natural.Width > narrow.Width) {
				t.Errorf("MaxWidth %d must reflow chart from its natural width: got %g → %g", phone, natural.Width, narrow.Width)
			}
			if slug == "pie" && narrow.Height <= natural.Height {
				t.Errorf("pie legend should move below the chart on a phone: natural height %g, phone height %g", natural.Height, narrow.Height)
			}
		})
	}
}

func TestGanttNow(t *testing.T) {
	const source = "gantt\n  dateFormat YYYY-MM-DD\n  section Release\n  Prepare : prep, 2026-01-01, 31d"
	kind := diagramType{"gantt", "gantt"}
	model := parseExample(t, source, kind)
	unmarked := parseExample(t, source+"\n  todayMarker off", kind)
	early := pele.Options{Now: frozenNow}
	late := pele.Options{Now: frozenNow.AddDate(0, 0, 5)}

	first := renderModel(t, model, early)
	second := renderModel(t, model, late)
	if first.SVG == second.SVG {
		t.Error("changing Now within the task dates should move the today marker")
	}
	if repeat := renderModel(t, model, early); !reflect.DeepEqual(first, repeat) {
		t.Error("rendering with the same Now changed after moving the today marker")
	}
	xFirst := todayMarkerX(t, layoutExample(t, model, early), layoutExample(t, unmarked, early))
	xSecond := todayMarkerX(t, layoutExample(t, model, late), layoutExample(t, unmarked, late))
	if !(xSecond > xFirst) {
		t.Errorf("later Now should move the marker to the right: got %g → %g", xFirst, xSecond)
	}
	if !reflect.DeepEqual(renderModel(t, unmarked, early), renderModel(t, unmarked, late)) {
		t.Error("changing Now affected a fixed schedule with todayMarker off")
	}
}

func todayMarkerX(t *testing.T, marked, unmarked scene.Drawing) float64 {
	t.Helper()
	var markers []float64
	for _, e := range marked.Elements {
		if e.Kind != "polyline" || len(e.Points) < 2 {
			continue
		}
		start, end := e.Points[0], e.Points[len(e.Points)-1]
		if start.X != end.X || start.Y == end.Y {
			continue
		}
		if !slices.ContainsFunc(unmarked.Elements, func(other scene.Element) bool { return reflect.DeepEqual(other, e) }) {
			markers = append(markers, start.X)
		}
	}
	if len(markers) != 1 {
		t.Fatalf("todayMarker off should remove one vertical line, found %d at %v", len(markers), markers)
	}
	return markers[0]
}

func renderModel(t *testing.T, model *pele.Diagram, opts pele.Options) pele.Result {
	t.Helper()
	result, err := model.Render(opts)
	if err != nil {
		t.Fatalf("model.Render at MaxWidth %g and Now %s: %v", opts.MaxWidth, opts.Now, err)
	}
	return result
}

func lookupFamily(t *testing.T, slug string) corpusFamily {
	t.Helper()
	for _, family := range families {
		if family.file == slug {
			return family
		}
	}
	t.Fatalf("no corpus for %s", slug)
	return corpusFamily{}
}
