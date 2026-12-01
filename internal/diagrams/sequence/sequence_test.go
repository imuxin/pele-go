package sequence

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestDocumentationCorpus(t *testing.T) {
	// Mermaid 12.1.0 documentation examples from Pele 1.13.0 (3a2f075).
	data, err := os.ReadFile("testdata/sequence-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus []string
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	wantMessages := []int{3, 6, 6, 2, 2, 2, 2, 2, 2, 2, 2, 2, 4, 4, 2, 6, 4, 3, 2, 2, 4, 0, 1, 1, 1, 2, 4, 4, 4, 3, 1, 4, 6, 2, 2, 5, 3, 3}
	if len(corpus) != len(wantMessages) {
		t.Fatalf("got %d documentation examples, want %d", len(corpus), len(wantMessages))
	}
	for i, source := range corpus {
		t.Run(fmt.Sprint(i+1), func(t *testing.T) {
			model := parseSource(t, source, nil)
			opts := scene.Options{Measurer: fixedMeasure}
			d, svg, root := renderModel(t, model, opts)
			if root.XMLName.Local != "svg" || root.XMLName.Space != "http://www.w3.org/2000/svg" || root.attr("viewBox") != fmt.Sprintf("0 0 %g %g", d.Width, d.Height) {
				t.Fatal("expected sequence SVG with measured bounds")
			}
			if got := len(root.withClass("pele-message")); got != wantMessages[i] {
				t.Fatalf("drew %d messages, want %d", got, wantMessages[i])
			}
			if len(root.withClass("pele-lifeline")) == 0 || strings.Contains(svg, "sequenceDiagram") {
				t.Fatal("expected participant lifelines and rendered labels")
			}
			assertBounds(t, d, opts)
			_, again, _ := renderModel(t, model, opts)
			if again != svg {
				t.Fatal("repeated SVG output changed")
			}
			opts.MaxWidth = 420
			compact, _, _ := renderModel(t, model, opts)
			assertBounds(t, compact, opts)
		})
	}
}

func TestFixedMeasurementSVG(t *testing.T) {
	source := "sequenceDiagram\naccTitle: Order status\nautonumber\nbox Aqua Customers\nactor A as Buyer\nend\n" +
		"A->>+B: Lookup<br/>order\nNote over A,B: Pending\nB-->>-A: Received\n"
	m := parseSource(t, source, nil)
	_, svg, _ := renderModel(t, m, scene.Options{Measurer: fixedMeasure, MaxWidth: 240})
	got := fmt.Sprintf("%x", sha256.Sum256([]byte(svg)))
	const want = "bbffcb950450afb9e5870eca55b057ce64970736257d05b10df32036330e368d"
	if got != want {
		t.Fatalf("fixed measurement SVG digest is %s, want %s", got, want)
	}
}

func TestLegacyCommentsAndHexBlocks(t *testing.T) {
	source := "sequenceDiagram;box #abc;participant A;end\nalt Select # comment\n" +
		"A->>B: go # comment\nelse ,<>:-#; comment\nB->>A: done\nend\n" +
		"rect #f6aa50;A->>B: inside;end"
	_, _, root := renderModel(t, parseSource(t, source, nil), scene.Options{})
	if len(root.withClass("pele-message")) != 3 || root.withClass("pele-box")[0].attr("fill") != "#abc" || root.withClass("pele-rect")[0].attr("fill") != "#f6aa50" {
		t.Fatal("expected three messages and both hex fills")
	}
	if label := root.byID("i1-label").Text; label != "go" {
		t.Fatalf("message label retained the comment: %q", label)
	}
}

func TestSequenceBackgroundInk(t *testing.T) {
	const source = `sequenceDiagram
box RGB(10 10 10) Dark region
  actor A
end
participant B
rect rgba(10, 10, 10, 0.5)
  A->>B: In shade
end
rect rgba(10, 10, 10, 0.49)
  A->>B: In faint shade
end
`
	_, _, root := renderModel(t, parseSource(t, source, nil), scene.Options{})
	boxes, boxLabels := root.withClass("pele-box"), root.withClass("pele-box-label")
	if len(boxes) != 1 || boxes[0].attr("fill") != "RGB(10 10 10)" || len(boxLabels) != 1 ||
		boxLabels[0].attr("fill") != "#fff" || root.byID("A-label").attr("fill") != "#fff" {
		t.Fatal("expected the box's source fill and white ink for its label and actor")
	}
	rects, messages, labels := root.withClass("pele-rect"), root.withClass("pele-message"), root.withClass("pele-edge-label")
	if len(rects) != 2 || len(messages) != 2 || len(labels) != 2 {
		t.Fatalf("expected two colored frames with messages, got %d frames, %d lines, %d labels", len(rects), len(messages), len(labels))
	}
	fills := []string{rects[0].attr("fill"), rects[1].attr("fill")}
	if !slices.Contains(fills, "rgba(10, 10, 10, 0.5)") || !slices.Contains(fills, "rgba(10, 10, 10, 0.49)") {
		t.Fatalf("expected both source fills to survive SVG rendering, got %q", fills)
	}
	if messages[0].attr("stroke") != "#fff" || labels[0].attr("fill") != "#fff" ||
		!strings.HasPrefix(messages[1].attr("stroke"), "var(--pele-line,") || !strings.HasPrefix(labels[1].attr("fill"), "var(--pele-fg,") {
		t.Fatal("expected contrast at half opacity and original theme colors below it")
	}
}

func TestStatementsAndAccessibleText(t *testing.T) {
	source := "---\ntitle: From front matter\n---\n" +
		"sequenceDiagram;actor Client as Customer #9829;; participant Data Store@{ type: database, alias: 'Internal store' } as Data<br />Store\n" +
		"  PARTICIPANT Alice-in-Wonderland\n  participant LINK as Channel\n" +
		"  Client ->> Data Store: Query #59; &amp; order; Data Store -->> LINK: Results\n" +
		"  LINK -->> Alice-in-Wonderland: Literal <script> & data<br>Second line\n" +
		"  AccTitle: Request #amp; reply\n  accDescr {\n    First line; still in description\n    Second line\n  }\n"
	m := parseSource(t, source, nil).(diagram)
	wantActors := []string{"Client", "Data Store", "Alice-in-Wonderland", "LINK"}
	for i, actor := range m.participants {
		if i >= len(wantActors) || actor.name != wantActors[i] {
			t.Fatalf("unexpected participant %d: %q", i, actor.name)
		}
	}
	if len(m.participants) != len(wantActors) || len(m.events) != 3 || m.events[1].from != 1 || m.events[1].to != 3 {
		t.Fatalf("participant or timeline order is wrong: %+v", m.events)
	}
	_, svg, root := renderModel(t, m, scene.Options{})
	if strings.Contains(svg, "<script>") || !strings.Contains(svg, "&lt;script&gt;") || !strings.Contains(svg, "Query ; &amp; order") {
		t.Fatalf("label content was lost or escaped incorrectly: %s", svg)
	}
	if len(root.withClass("pele-title")) != 1 || root.child("title").Text != "Request & reply" || root.child("desc").Text != "First line; still in description\nSecond line" {
		t.Fatalf("incorrect accessible name or description: %s", svg)
	}
	if root.attr("aria-labelledby") != root.child("title").attr("id") || root.attr("aria-describedby") != root.child("desc").attr("id") {
		t.Fatal("missing accessible references")
	}
	if got := root.byID("Data Store-label"); len(got.Children) != 2 || got.Children[0].Text != "Data" || got.Children[1].Text != "Store" {
		t.Fatalf("explicit multiline alias did not take precedence: %+v", got)
	}
	if root.byID("Data Store").XMLName.Local != "polyline" || len(root.withClass("pele-actor-database")) != 2 {
		t.Fatal("expected a database glyph and its lifeline")
	}
}

func TestParticipantMenus(t *testing.T) {
	source := "sequenceDiagram\n  participant Link as Channel\n" +
		"  link Link: Help @ https://example.test/?account=a@b\n" +
		"  links Link: {\"Repo\": \"https://example.test/a;b\"}; details Link: channel-data\n" +
		"  properties Link: {\"class\":\"external channel\",\"name\":\"a } b\"}\n" +
		"  Link ->> Other: query\n  Other-->>Link: reply\n"
	m := parseSource(t, source, nil).(diagram)
	a := m.participants[0]
	if a.links["Help"] != "https://example.test/?account=a@b" || a.links["Repo"] != "https://example.test/a;b" || a.details != "channel-data" {
		t.Fatalf("participant menu records missing: %+v", a)
	}
	_, svg, root := renderModel(t, m, scene.Options{})
	if strings.Contains(svg, "example.test") || root.child("a").XMLName.Local != "" || len(root.withClass("external")) != 2 {
		t.Fatal("expected inert menu metadata with the supplied class")
	}

	invalid := "sequenceDiagram\n  participant A\n" +
		"  links A: not json\n" +
		"  properties A: {\"a\": }\n" +
		"  links A: <script>alert(1)</script>\n" +
		"  properties A: {\"unterminated\n" +
		"  A->>B: hi\n"
	im := parseSource(t, invalid, nil).(diagram)
	if len(im.participants) != 2 || len(im.participants[0].links) != 0 || len(im.participants[0].properties) != 0 {
		t.Fatalf("invalid menu JSON should be ignored without affecting subsequent participants: %+v", im.participants)
	}
	_, isvg, iroot := renderModel(t, im, scene.Options{})
	if len(iroot.withClass("pele-message")) != 1 || strings.Contains(isvg, "not json") || strings.Contains(isvg, "<script") || strings.Contains(isvg, "alert(1)") || strings.Contains(isvg, "unterminated") {
		t.Fatalf("expected subsequent message to render without leaking invalid menu text: %s", isvg)
	}
}

func TestRectFallbackAndFillOpacity(t *testing.T) {
	const source = `sequenceDiagram
  box Group
    participant A
  end
  rect url(javascript:alert(1))
    A->>B: hi
  end
  rect currentColor
    B->>A: mid
  end
  rect
    A->>B: plain
  end
  rect red
    B->>A: yo
  end
`
	_, svg, root := renderModel(t, parseSource(t, source, nil), scene.Options{})
	if strings.Contains(svg, "url(") || strings.Contains(svg, "javascript:") || strings.Contains(svg, "currentColor") {
		t.Fatalf("unsafe or unsupported rect color leaked into SVG: %s", svg)
	}
	boxes := root.withClass("pele-box")
	if len(boxes) != 1 || !strings.HasPrefix(boxes[0].attr("fill"), "var(--pele-surface-alt,") || boxes[0].attr("fill-opacity") != "0.5" {
		t.Fatalf("expected uncolored box to use half-opaque surface-alt, got %+v", boxes)
	}
	rects := root.withClass("pele-rect")
	if len(rects) != 4 || len(root.withClass("pele-message")) != 4 {
		t.Fatalf("expected 4 rects and 4 messages, got %d rects and %d messages", len(rects), len(root.withClass("pele-message")))
	}
	var fallbackCount, explicitCount int
	for _, r := range rects {
		fill, opacity := r.attr("fill"), r.attr("fill-opacity")
		switch {
		case fill == "red":
			if opacity != "" {
				t.Fatalf("explicit rect color should not add fill-opacity, got %q", opacity)
			}
			explicitCount++
		case strings.HasPrefix(fill, "var(--pele-surface-alt,"):
			if opacity != "0.5" {
				t.Fatalf("fallback rect color should use fill-opacity 0.5, got %q", opacity)
			}
			fallbackCount++
		default:
			t.Fatalf("unexpected rect fill %q", fill)
		}
	}
	if fallbackCount != 3 || explicitCount != 1 {
		t.Fatalf("got %d fallback rects and %d explicit rects, want 3 and 1", fallbackCount, explicitCount)
	}
}

func TestDiagnostics(t *testing.T) {
	cases := []struct {
		body, code, message string
		line, column        int
	}{
		{"  甲->>乙", syntax.CodeSyntax, "message text", 2, 8},
		{"  A--->>B: invalid", syntax.CodeSyntax, "message arrow", 2, 3},
		{"A->>B: ok;  mystery no", syntax.CodeSyntax, "sequence statement", 2, 13},
		{"  participant", syntax.CodeSyntax, "identifier", 2, 14},
		{"  A->>B: hi\n    deactivate B", syntax.CodeSemantic, "inactive participant", 3, 16},
		{"  A->>-B: hi", syntax.CodeSemantic, "inactive participant", 2, 7},
		{"  A->>+-B: hi", syntax.CodeSyntax, "single receiver mark", 2, 8},
		{"  box One\n  Link ->>B: bad\n  end", syntax.CodeSyntax, "declaration or end", 3, 3},
		{"  create participant C\n  A->>D: bad", syntax.CodeSemantic, "created participant C", 2, 22},
		{"  create participant C", syntax.CodeSemantic, "associated creating message", 2, 22},
		{"  destroy B\n  A->>D: bad", syntax.CodeSemantic, "destroyed participant B", 2, 11},
		{"  destroy B\n  A-xB: gone\n  B->>A: too late", syntax.CodeSemantic, "already been destroyed", 4, 3},
		{"  create participant A\n  A->>A: no", syntax.CodeSemantic, "created participant A", 2, 22},
		{"  box One\n  participant A\n  end\n  box Two\n  participant A\n  end", syntax.CodeSemantic, "one box", 6, 15},
		{"  loop Forever\n    A->>B: okay", syntax.CodeSyntax, "Unclosed loop", 2, 3},
		{"  rect currentColor", syntax.CodeSyntax, "Unclosed rect", 2, 3},
		{"  alt something\n    and other\n  end", syntax.CodeSyntax, "Unexpected and", 3, 5},
		{"  end ignored", syntax.CodeSyntax, "Unexpected end", 2, 3},
		{"  participant C@{ \"type\" \"control\" }", syntax.CodeSyntax, "participant metadata", 2, 17},
		{"  autonumber 1.001", syntax.CodeSyntax, "two decimal places", 2, 14},
	}
	for _, tt := range cases {
		t.Run(tt.body, func(t *testing.T) {
			in, err := syntax.Prepare("sequenceDiagram\n"+tt.body, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			model, err := Parse(in)
			var diagnostic *syntax.Error
			if model != nil || !errors.As(err, &diagnostic) || diagnostic.Type != "sequence" || diagnostic.Code != tt.code || diagnostic.Line != tt.line || diagnostic.Column != tt.column || !strings.Contains(diagnostic.Message, tt.message) || !strings.HasSuffix(diagnostic.Snippet, "^") {
				t.Fatalf("want %s at %d:%d containing %q, got %#v", tt.code, tt.line, tt.column, tt.message, diagnostic)
			}
		})
	}
	in, err := syntax.Prepare("sequenceDiagram\nA->>B: one\nB->>A: two", 0, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse(in)
	var limit *syntax.Error
	if !errors.As(err, &limit) || limit.Code != syntax.CodeLimit || limit.Line != 3 || limit.Column != 1 {
		t.Fatalf("expected located message limit, got %#v", err)
	}
}

func TestConcurrentLayout(t *testing.T) {
	m := parseSource(t, "sequenceDiagram\nA->>+B: begin\nNote over A,B: long text to wrap above the return\nB-->>-A: done", nil)
	var work sync.WaitGroup
	for _, opts := range []scene.Options{{Measurer: fixedMeasure}, {MaxWidth: 175, FontSize: 19, Measurer: fixedMeasure}} {
		_, golden, _ := renderModel(t, m, opts)
		for range 8 {
			work.Go(func() {
				d, err := m.Layout(opts)
				if err != nil {
					t.Error(err)
					return
				}
				got, err := scene.SVG(d, scene.SVGOptions{Type: "sequence"})
				if err != nil || got != golden {
					t.Errorf("concurrent layout changed output: %v", err)
				}
			})
		}
	}
	work.Wait()
}

func parseSource(t *testing.T, source string, config map[string]any) scene.Model {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, config)
	if err != nil {
		t.Fatal(err)
	}
	model, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func renderModel(t *testing.T, model scene.Model, opts scene.Options) (scene.Drawing, string, svgElement) {
	t.Helper()
	d, err := model.Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "sequence"})
	if err != nil {
		t.Fatal(err)
	}
	var root svgElement
	if err := xml.Unmarshal([]byte(svg), &root); err != nil {
		t.Fatal(err)
	}
	return d, svg, root
}

func fixedMeasure(text string, size float64) float64 {
	return float64(utf8.RuneCountInString(text)) * size / 2
}

type svgElement struct {
	XMLName  xml.Name
	Attrs    []xml.Attr   `xml:",any,attr"`
	Text     string       `xml:",chardata"`
	Children []svgElement `xml:",any"`
}

func (e svgElement) attr(name string) string {
	for _, attr := range e.Attrs {
		if attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

func (e svgElement) child(name string) svgElement {
	for _, child := range e.Children {
		if child.XMLName.Local == name {
			return child
		}
	}
	return svgElement{}
}

func (e svgElement) byID(id string) svgElement {
	for _, child := range e.Children {
		if child.attr("data-id") == id {
			return child
		}
	}
	return svgElement{}
}

func (e svgElement) withClass(class string) []svgElement {
	var matches []svgElement
	for _, child := range e.Children {
		for _, name := range strings.Fields(child.attr("class")) {
			if name == class {
				matches = append(matches, child)
				break
			}
		}
	}
	return matches
}

func (e svgElement) number(t *testing.T, attr string) float64 {
	t.Helper()
	value, err := strconv.ParseFloat(e.attr(attr), 64)
	if err != nil || !finite(value) {
		t.Fatalf("invalid %q coordinate on %s: %q", attr, e.XMLName.Local, e.attr(attr))
	}
	return value
}

func (e svgElement) points(t *testing.T) []scene.Point {
	t.Helper()
	var points []scene.Point
	for _, point := range strings.Fields(e.attr("points")) {
		x, y, found := strings.Cut(point, ",")
		xv, xe := strconv.ParseFloat(x, 64)
		yv, ye := strconv.ParseFloat(y, 64)
		if !found || xe != nil || ye != nil || !finite(xv) || !finite(yv) {
			t.Fatalf("invalid point %q", point)
		}
		points = append(points, scene.Point{X: xv, Y: yv})
	}
	if len(points) < 2 {
		t.Fatalf("no path on %s with data-id %q", e.XMLName.Local, e.attr("data-id"))
	}
	return points
}
