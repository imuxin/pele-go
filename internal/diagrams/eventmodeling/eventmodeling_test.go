package eventmodeling

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestEventModelFramesLanesAndRelations(t *testing.T) {
	m := parseEventModel(t, `eventmodeling title Checkout
  tf 08 ui CartUI accTitle: Store checkout
  tf 02 cmd Cart.Update { id: 1 }
  timeframe 09 command Cart.Remove // source is in a different lane
  resetframe 06 event Cart.Changed ->> 09 ->> 02 ->> 09 ->> 98
  rf 07 evt External.Changed
  tf 03 rmo View
  tf 04 processor Worker accDescr: Trace of a purchase
  tf 05 evt a.b.c
  tf 10 event More ->> 05
`)
	wantLanes := []lane{
		{label: "UI/Automation", group: triggers},
		{label: "Command/Read Model", group: state, order: 100},
		{label: "C/RM: Cart", namespace: "Cart", group: state, order: 101},
		{label: "Events", group: stream, order: 200},
		{label: "Stream: Cart", namespace: "Cart", group: stream, order: 201},
		{label: "Stream: External", namespace: "External", group: stream, order: 202},
	}
	if !slices.Equal(m.lanes, wantLanes) || m.title != "Checkout" || m.accTitle != "Store checkout" || m.description != "Trace of a purchase" {
		t.Fatalf("lanes or metadata = %+v", m)
	}
	wantFrames := []struct {
		id, name string
		kind     entityKind
		lane     int
		reset    bool
		paint    string
	}{
		{"08", "CartUI", ui, 0, false, "border"},
		{"02", "Update", command, 2, false, "series-1"},
		{"09", "Remove", command, 2, false, "series-1"},
		{"06", "Changed", event, 4, true, "series-2"},
		{"07", "Changed", event, 5, true, "series-2"},
		{"03", "View", readModel, 1, false, "series-3"},
		{"04", "Worker", processor, 0, false, "series-7"},
		{"05", "a.b.c", event, 3, false, "series-2"},
		{"10", "More", event, 3, false, "series-2"},
	}
	wantRelations := []string{"08-02", "08-09", "02-06", "09-06", "07-03", "03-04", "04-05", "05-10"}
	if len(m.frames) != len(wantFrames) || !slices.Equal(relationIDs(m), wantRelations) {
		t.Fatalf("frames = %#v, relations = %v", m.frames, relationIDs(m))
	}
	d := drawEventModel(t, m, scene.Options{})
	bands, boxes, arrows := elements(d, "pele-em-lane"), elements(d, "pele-node"), elements(d, "pele-marker")
	if len(bands) != len(wantLanes) || len(boxes) != len(wantFrames) || len(arrows) != len(wantRelations) {
		t.Fatalf("shape counts = %d lanes, %d frames, %d arrows", len(bands), len(boxes), len(arrows))
	}
	for i, f := range m.frames {
		want := wantFrames[i]
		b, lane := boxes[i], bands[f.lane]
		if f.id != want.id || f.name != want.name || f.kind != want.kind || f.lane != want.lane || f.reset != want.reset || b.Style.Stroke != want.paint {
			t.Fatalf("frame %+v or style %+v differs from %+v", f, b.Style, want)
		}
		if b.Y <= lane.Y || b.Y+b.H >= lane.Y+lane.H || b.X <= lane.X || b.X+b.W >= lane.X+lane.W || i > 0 && b.X <= boxes[i-1].X {
			t.Errorf("box %q outside its lane or time order: %+v", f.id, b)
		}
		if f.reset != strings.Contains(b.Style.Class, "pele-em-reset") {
			t.Errorf("reset class mismatch for %s", f.id)
		}
	}
	if boxes[2].X <= boxes[1].X+boxes[1].W || boxes[8].X <= boxes[7].X+boxes[7].W {
		t.Fatal("frames overlap in one lane")
	}
	paths := elements(d, "pele-edge")
	for i, r := range m.relations {
		src, dst := boxes[r.source], boxes[r.target]
		if paths[i].Style.ID != wantRelations[i] || !onBoundary(src, paths[i].Points[0]) || !onBoundary(dst, arrows[i].Points[0]) {
			t.Errorf("relation %s does not start and end on its frames: %+v", wantRelations[i], paths[i].Points)
		}
	}
	if len(paths[0].Points) != 2 || paths[0].Points[0].X != paths[0].Points[1].X || arrows[7].Points[0].X != boxes[8].X {
		t.Fatal("expected a straight cross-lane route and a same-lane side attachment")
	}
	if d.Title != m.accTitle || d.Description != m.description {
		t.Fatal("missing accessible title or description")
	}
}

func TestEventModelPayloadsNotesAndSpecifications(t *testing.T) {
	const prefix = `---
title: From front matter
---
eventmodeling
/* a comment
   outside the diagram */
tf 01 cmd Create { id: 1 }
tf 02 evt Created [[Payload]] ` + "`json`" + `{ ignored: true }
tf 03 evt Example "{ "a": 1 }"
tf 04 evt Missing [[Never]]
tf 05 evt titles "<br>\n<b>text</b>"
tf 06 evt Wrapped {`
	const suffix = `}
entity Cart.Created
entity title_x
data Payload ` + "`jsobj`" + ` {
  %% kept
  item: 'sample'
    nested: true
}
data Payload {
  second declaration ignored
}
note 02 ` + "`md`" + ` {
  First line
  // a literal line of the note
}
gwt 01
 given evt Created evt Other
 when cmd Create
 then rmo CartView
gwt 02 given evt A then evt B
`
	m := parseEventModel(t, prefix+strings.Repeat("a", 47)+"😀Z"+suffix)
	if m.title != "From front matter" || !slices.Equal(m.entities, []string{"Cart.Created", "title_x"}) || len(m.notes) != 1 || len(m.specifications) != 2 {
		t.Fatalf("metadata or extra statements lost: %+v", m)
	}
	if m.frames[1].data != "%% kept\nitem: 'sample'\n  nested: true" || m.frames[1].dataType != "json" || m.frames[2].data != `"a": 1` ||
		m.frames[3].data != "" || m.frames[4].name != "titles" || m.notes[0] != (note{frame: "02", dataType: "md", text: "First line\n// a literal line of the note"}) {
		t.Fatalf("wrong frame or note data: %+v %+v", m.frames, m.notes)
	}
	if !reflect.DeepEqual(m.specifications[0], specification{frame: "01", given: []string{"Created", "Other"}, when: []string{"Create"}, then: []string{"CartView"}}) || len(m.specifications[1].when) != 0 {
		t.Fatalf("wrong Given/When/Then: %+v", m.specifications)
	}
	d := drawEventModel(t, m, scene.Options{})
	data, notes, specs := elements(d, "pele-em-data"), elements(d, "pele-em-note"), elements(d, "pele-em-specification")
	lanes := elements(d, "pele-em-lane")
	if len(data) != 5 || len(notes) != 1 || len(specs) != 2 || notes[0].Y <= lanes[len(lanes)-1].Y+lanes[len(lanes)-1].H || specs[0].Y <= notes[0].Y+notes[0].H ||
		data[4].Text != strings.Repeat("a", 47)+"😀\nZ" {
		t.Fatalf("missing, misplaced or incorrectly wrapped data: %+v", data)
	}
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "eventmodeling"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Note · 02 Created", "%% kept", "  nested: true", "Given  Created, Other", "When  Create", "Then  CartView", `&lt;br&gt;\n&lt;b&gt;text&lt;/b&gt;`} {
		if !strings.Contains(svg, s) {
			t.Errorf("SVG missing %q", s)
		}
	}
	if strings.Contains(svg, "declaration ignored") || strings.Contains(svg, "ignored: true") || strings.Contains(svg, "outside the diagram") {
		t.Fatal("SVG included a shadowed payload or a source comment")
	}
}

func TestEventModelCompactRelationRails(t *testing.T) {
	m := parseEventModel(t, `eventmodeling
  tf 01 ui CartUI
  tf 02 cmd CustomerAccountManagement.AddItem
  tf 03 evt ItemAdded ->> 01
  tf 04 rmo CartView ->> 02
  tf 05 evt CartCleared ->> 03 ->> 02
`)
	d := drawEventModel(t, m, scene.Options{MaxWidth: 320})
	frames, headings, arrows := elements(d, "pele-node"), elements(d, "pele-em-lane"), elements(d, "pele-marker")
	paths := elements(d, "pele-edge")
	if d.Width > 320 || len(frames) != 5 || len(headings) != 5 || len(paths) != 5 || len(elements(d, "pele-em-frame")) != 5 {
		t.Fatalf("compact layout lost a lane, frame or relation: %+v", d)
	}
	for i, f := range frames {
		if f.X != frames[0].X || headings[i].Y >= f.Y || i > 0 && f.Y <= frames[i-1].Y+frames[i-1].H {
			t.Fatalf("frame and lane heading out of order: %+v", f)
		}
	}
	rails := make(map[string]float64)
	for i, r := range m.relations {
		p, s, dst := paths[i], frames[r.source], frames[r.target]
		if !onBoundary(s, p.Points[0]) || !onBoundary(dst, arrows[i].Points[0]) {
			t.Fatalf("arrow %s detached from a frame", p.Style.ID)
		}
		if r.target-r.source > 1 {
			if len(p.Points) != 4 || p.Points[1].X != p.Points[2].X || p.Points[1].X <= dst.X+dst.W {
				t.Fatalf("relation %s has no outside rail: %+v", p.Style.ID, p.Points)
			}
			rails[p.Style.ID] = p.Points[1].X
		}
	}
	if rails["02-05"] != rails["03-05"] || rails["01-03"] == rails["02-04"] || rails["02-05"] == rails["01-03"] || rails["02-05"] == rails["02-04"] {
		t.Errorf("overlapping routes do not have separate rails by target: %v", rails)
	}
	measure := scene.Options{FontSize: headings[1].Size}
	if paths[0].Points[0].X <= headings[1].X+measure.Measure(headings[1].Text) || d.Height != math.Ceil(frames[4].Y+frames[4].H+8) {
		t.Error("arrow crosses its lane heading, or drawing extends past the last frame")
	}
}

func TestEventModelOverlappingRailsKeepTheirSpace(t *testing.T) {
	var text strings.Builder
	text.WriteString("eventmodeling\n")
	for i := 1; i <= 7; i++ {
		fmt.Fprintf(&text, "rf %02d evt Source%d\n", i, i)
	}
	for i := 8; i <= 14; i++ {
		fmt.Fprintf(&text, "tf %02d rmo Target%d ->> %02d\n", i, i, i-7)
	}
	m := parseEventModel(t, text.String())
	for _, width := range []float64{320, 200} {
		d := drawEventModel(t, m, scene.Options{MaxWidth: width})
		if width == 320 && d.Width > width || width == 200 && d.Width <= width {
			t.Fatalf("width %g yielded a drawing of width %g", width, d.Width)
		}
		rails := make(map[float64]bool)
		for _, e := range elements(d, "pele-edge") {
			if len(e.Points) != 4 {
				t.Fatalf("direction did not change for width %g", width)
			}
			rails[e.Points[1].X] = true
		}
		if len(rails) != 7 {
			t.Fatalf("width %g has %d rails, want seven", width, len(rails))
		}
	}
}

func TestEventModelSourceErrors(t *testing.T) {
	for _, tc := range []struct {
		body, code string
		line, col  int
	}{
		{"tf 01 cmd\n%% trailing comment\n\n", syntax.CodeSyntax, 5, 10},
		{"  tf 01 evt Event\n  %% own line\n  rf 01 evt Again", syntax.CodeSemantic, 7, 3},
		{"  arbitrary statement", syntax.CodeSyntax, 5, 3},
		{"title Only on the header", syntax.CodeSyntax, 5, 1},
		{"tf 01 evt data", syntax.CodeSyntax, 5, 11},
		{"tf 1234 evt A", syntax.CodeSyntax, 5, 7},
		{"tf 01 evt A {\n", syntax.CodeSyntax, 5, 13},
		{"data D {}", syntax.CodeSyntax, 5, 8},
		{"gwt 01 given then evt A", syntax.CodeSyntax, 5, 14},
	} {
		t.Run(tc.body, func(t *testing.T) {
			in, err := syntax.Prepare("---\ntitle: Front\n---\neventmodeling\n"+tc.body, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(in)
			var at *syntax.Error
			if !errors.As(err, &at) || at.Code != tc.code || at.Line != tc.line || at.Column != tc.col || !strings.HasSuffix(at.Snippet, "^") {
				t.Fatalf("diagnostic = %v, want %s at %d:%d", err, tc.code, tc.line, tc.col)
			}
			if tc.code == syntax.CodeSemantic && at.Message != `Duplicate event modeling frame ID "01" on line 7` {
				t.Fatalf("duplicate ID message = %q", at.Message)
			}
		})
	}
	input, err := syntax.Prepare("eventmodeling\ntf 01 ui A\ntf 02 cmd B\ntf 03 evt C", 0, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse(input)
	var at *syntax.Error
	if !errors.As(err, &at) || at.Code != syntax.CodeLimit || at.Line != 4 {
		t.Fatalf("expected positioned edge limit, got %v", err)
	}
}

func TestEventModelExplicitSourceResolution(t *testing.T) {
	m := parseEventModel(t, "eventmodeling\ntf 01 evt A ->> 02\ntf 02 cmd B\ntf 03 rmo C ->> 03\nrf 04 ui D ->> 01")
	if got := relationIDs(m); !slices.Equal(got, []string{"01-02", "03-03", "01-04"}) {
		t.Fatalf("relations = %v", got)
	}
	d := drawEventModel(t, m, scene.Options{})
	if got := elements(d, "pele-edge"); len(got) != 2 || got[1].Style.ID != "01-04" {
		t.Fatalf("unexpected drawable edges: %+v", got)
	}
	if empty := drawEventModel(t, parseEventModel(t, "eventmodeling"), scene.Options{}); len(empty.Elements) != 0 {
		t.Fatal("empty event models should have an empty drawing")
	}
}

func TestEventModelConcurrentLayouts(t *testing.T) {
	m := parseEventModel(t, "eventmodeling accDescr {\n a\n b\n}\ntf 01 ui Cart\ntf 02 cmd Command\ntf 03 evt Event ->> 01 [[P]]\ndata P {\n  simple: true\n}\n")
	for i, opts := range []scene.Options{
		{}, {FontSize: 19, MaxWidth: 320, Padding: 12, Measurer: func(s string, size float64) float64 { return float64(utf8.RuneCountInString(s)) * size }},
		{FontSize: math.Inf(1), Padding: math.MaxFloat64, Measurer: func(string, float64) float64 { return math.NaN() }},
	} {
		want := drawEventModel(t, m, opts)
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for n := 0; n < 4; n++ {
				if got := drawEventModel(t, m, opts); !reflect.DeepEqual(got, want) {
					t.Fatal("layout changed across repeated calls")
				}
			}
		})
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/eventmodeling-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	counts := [][4]int{{3, 3, 2, 0}, {3, 3, 2, 2}, {3, 3, 2, 2}, {5, 3, 4, 4}, {5, 3, 4, 4}, {7, 5, 5, 0}, {7, 5, 5, 0}, {3, 3, 2, 0}, {5, 2, 4, 0}, {3, 3, 2, 0}, {4, 4, 3, 0}, {2, 2, 0, 0}}
	if err := json.Unmarshal(data, &sources); err != nil || len(sources) != len(counts) {
		t.Fatalf("eventmodeling corpus has %d cases: %v", len(sources), err)
	}
	for i, source := range sources {
		t.Run(fmt.Sprint(i+1), func(t *testing.T) {
			m := parseEventModel(t, source)
			want := counts[i]
			if got := [3]int{len(m.frames), len(m.lanes), len(m.relations)}; got != [3]int(want[:3]) {
				t.Fatalf("model frame, lane, relation counts = %v, want %v", got, want[:3])
			}
			wide := drawEventModel(t, m, scene.Options{})
			for _, width := range []float64{0, 320, 500} {
				d := drawEventModel(t, m, scene.Options{MaxWidth: width})
				if d.Width > wide.Width || width > 0 && d.Width > width || len(elements(d, "pele-node")) != want[0] || len(elements(d, "pele-edge")) != want[2] || len(elements(d, "pele-em-data")) != want[3] {
					t.Fatalf("width %g: wrong frame, relation or payload geometry", width)
				}
				if width == 0 && len(elements(d, "pele-em-lane")) != want[1] {
					t.Fatalf("wide layout lost its lanes")
				}
				svg, err := scene.SVG(d, scene.SVGOptions{Type: "eventmodeling"})
				var root struct{ XMLName xml.Name }
				if err != nil || xml.Unmarshal([]byte(svg), &root) != nil || root.XMLName.Local != "svg" {
					t.Fatalf("width %g: invalid SVG: %v", width, err)
				}
			}
		})
	}
}

func parseEventModel(t *testing.T, source string) model {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(model)
}

func drawEventModel(t *testing.T, m model, opts scene.Options) scene.Drawing {
	t.Helper()
	d, err := m.Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !(d.Width > 0 && d.Height > 0) || math.IsInf(d.Width, 0) || math.IsInf(d.Height, 0) {
		t.Fatalf("invalid dimensions: %g x %g", d.Width, d.Height)
	}
	for _, e := range d.Elements {
		if e.Kind == "rect" && !(e.X >= 0 && e.Y >= 0 && e.X+e.W <= d.Width && e.Y+e.H <= d.Height) {
			t.Fatalf("card outside drawing: %+v", e)
		}
		for _, p := range e.Points {
			if !(p.X >= 0 && p.Y >= 0 && p.X <= d.Width && p.Y <= d.Height) {
				t.Fatalf("route outside drawing: %+v", p)
			}
		}
	}
	return d
}

func elements(d scene.Drawing, class string) []scene.Element {
	var out []scene.Element
	for _, e := range d.Elements {
		if slices.Contains(strings.Fields(e.Style.Class), class) {
			out = append(out, e)
		}
	}
	return out
}

func relationIDs(m model) []string {
	var ids []string
	for _, r := range m.relations {
		ids = append(ids, m.relationID(r))
	}
	return ids
}

func onBoundary(box scene.Element, p scene.Point) bool {
	return p.X >= box.X && p.X <= box.X+box.W && p.Y >= box.Y && p.Y <= box.Y+box.H &&
		(p.X == box.X || p.X == box.X+box.W || p.Y == box.Y || p.Y == box.Y+box.H)
}
