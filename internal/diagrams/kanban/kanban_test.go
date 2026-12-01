package kanban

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

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestBoardGroupingAndMetadata(t *testing.T) {
	const source = `---
config:
  kanban:
    ticketBaseUrl: https://example.test/tickets/#TICKET#
---
kanban
  todo[Todo]
    work[Old title]@{
      label: "Updated title
        second line"
      priority: 'VERY High'
      assigned: "Alex"
      assignee: fallback
      ticket: PROJ-25
    }
      follow[Follow up]@{ priority: "very low" }
  done[Done]
    other[Shipped]@{ assignee: Sam, priority: Medium }
  later[Later]`
	m := parseTest(t, source)
	if len(m.columns) != 3 || len(m.columns[0].tasks) != 2 || len(m.columns[1].tasks) != 1 || len(m.columns[2].tasks) != 0 {
		t.Fatalf("wrong task ownership: %+v", m.columns)
	}
	item := m.columns[0].tasks[0]
	if item.label != "Updated title\nsecond line" || item.assigned != "Alex" || item.priority != "very high" || item.ticket != "PROJ-25" || m.columns[1].tasks[0].assigned != "Sam" {
		t.Fatalf("metadata did not apply to the right tasks: %+v", item)
	}
	d := drawTest(t, m, 0)
	boxes := make(map[string]scene.Element)
	labels := make(map[string]scene.Element)
	var marks []scene.Element
	for _, e := range d.Elements {
		switch {
		case e.Kind == "rect":
			boxes[e.Style.ID] = e
		case e.Kind == "text":
			labels[e.Text] = e
		case e.Style.Class == "pele-priority":
			marks = append(marks, e)
		}
	}
	todo, done, later := boxes["todo"], boxes["done"], boxes["later"]
	if todo.Kind == "" || todo.W != done.W || done.W != later.W || todo.H != done.H || done.H != later.H || todo.Y != done.Y || todo.X+todo.W >= done.X {
		t.Fatal("columns must form an evenly sized row")
	}
	for task, col := range map[string]string{"work": "todo", "follow": "todo", "other": "done"} {
		card, panel := boxes[task], boxes[col]
		if !(card.Kind == "rect" && panel.X < card.X && card.X+card.W < panel.X+panel.W && panel.Y < card.Y && card.Y+card.H < panel.Y+panel.H) {
			t.Fatalf("task %q is outside its column %q", task, col)
		}
	}
	work := boxes["work"]
	if labels[item.label].Y <= work.Y || labels["PROJ-25"].Y <= labels[item.label].Y || labels["Alex"].Anchor != "end" || labels["PROJ-25"].Style.Href != "https://example.test/tickets/PROJ-25" {
		t.Fatalf("missing label or misplaced ticket/assignee: %+v", labels)
	}
	if labels["PROJ-25"].Style.Target != "_blank" {
		t.Fatal("ticket links must use the upstream target")
	}
	disabled, err := m.Layout(scene.Options{Resources: scene.ResourcePolicy{DisableLinks: true}})
	if err != nil {
		t.Fatal(err)
	}
	if disabled.Width != d.Width || disabled.Height != d.Height {
		t.Fatal("disabling links changed board dimensions")
	}
	i := slices.IndexFunc(disabled.Elements, func(e scene.Element) bool { return e.Text == "PROJ-25" })
	if i < 0 || disabled.Elements[i].Style.Href != "" || disabled.Elements[i].Y != labels["PROJ-25"].Y {
		t.Fatal("disabling links moved the ticket or kept it clickable")
	}
	if len(marks) != 2 || marks[0].Style.Stroke != "critical" || marks[1].Style.Stroke != "muted" || marks[0].Points[0].Y <= work.Y || marks[0].Points[1].Y >= work.Y+work.H {
		t.Fatalf("priority marks must belong to their cards: %+v", marks)
	}
	phone := drawTest(t, m, 320)
	if phone.Width > 320 || phone.Height <= d.Height {
		t.Fatalf("board did not fold at phone width: %gx%g → %gx%g", d.Width, d.Height, phone.Width, phone.Height)
	}
}

func TestDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		body        string
		row, column int
		code        string
		contains    string
	}{
		{"    Column\n  outside\n    Next", 7, 5, syntax.CodeSemantic, `Items without section detected, found section ("outside")`},
		{"  Column\n%% skipped\n    ::unknown", 7, 5, syntax.CodeSyntax, ""},
		{"  Column\n    Task ::unknown", 6, 10, syntax.CodeSyntax, ""},
		{"  Column\n    task@{\n      unknown: value\n    }", 7, 7, syntax.CodeSyntax, ""},
		{"  Column\n    task@{\n      priority: \"high\\q\"\n    }", 7, 22, syntax.CodeSyntax, ""},
		{"  Column\n    item@{ ticket: A", 6, 9, syntax.CodeSyntax, ""},
		{"  Column\n    item@{ a: [ }", 6, 17, syntax.CodeSyntax, ""},
	} {
		source := "---\ntitle: Board\n---\nkanban\n" + tc.body
		in, err := syntax.Prepare(source, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Parse(in)
		var diag *syntax.Error
		want := strings.Split(source, "\n")[tc.row-1]
		if !errors.As(err, &diag) || diag.Line != tc.row || diag.Column != tc.column || diag.Code != tc.code || !strings.HasPrefix(diag.Snippet, want+"\n") || (tc.contains != "" && !strings.Contains(diag.Message, tc.contains)) {
			t.Errorf("expected %s on %d:%d (%q), got %+v", tc.code, tc.row, tc.column, want, err)
		}
	}
}

func TestUpstreamCompatibilityCases(t *testing.T) {
	t.Run("terminal shallow line becomes a task in the first column", func(t *testing.T) {
		b := parseTest(t, "kanban\n    a\n  shallow")
		if len(b.columns) != 1 || len(b.columns[0].tasks) != 1 || b.columns[0].tasks[0].id != "shallow" {
			t.Fatalf("unexpected columns: %+v", b.columns)
		}
	})

	t.Run("non-mapping and empty metadata are ignored", func(t *testing.T) {
		for _, src := range []string{
			"kanban\n  todo\n    a@{\n - x\n}",
			"kanban\n  todo\n    a@{\n}",
			"kanban\n  todo\n    a@{}",
		} {
			b := parseTest(t, src)
			if len(b.columns) != 1 || len(b.columns[0].tasks) != 1 || b.columns[0].tasks[0].label != "a" {
				t.Fatalf("unexpected board for %q: %+v", src, b.columns)
			}
		}
	})

	t.Run("decorations before the first column are ignored", func(t *testing.T) {
		b := parseTest(t, "kanban\n::icon(star)\n:::big\ntodo")
		if len(b.columns) != 1 || b.columns[0].id != "todo" || b.columns[0].icon != "" || b.columns[0].classes != "" {
			t.Fatalf("unexpected columns: %+v", b.columns)
		}
	})

	t.Run("hostile labels ids and classes are escaped in SVG", func(t *testing.T) {
		b := parseTest(t, "kanban\n  a<b>\"&[<i onload=x>\"&]\n  :::a\"b <c> d=e\n    c@{ assigned: 'x < y \"&' }")
		svg, err := scene.SVG(drawTest(t, b, 0), scene.SVGOptions{Type: "kanban"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(svg, `data-id="a&lt;b&gt;&quot;&amp;"`) || !strings.Contains(svg, `class="pele-cluster pele-column a b c d e"`) || !strings.Contains(svg, `>x &lt; y &quot;&amp;</text>`) || strings.Contains(svg, "<i") {
			t.Fatalf("unexpected SVG escaping: %s", svg)
		}
	})
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/kanban-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []string
	if err := json.Unmarshal(data, &examples); err != nil || len(examples) != 3 {
		t.Fatalf("read kanban corpus: %d examples, %v", len(examples), err)
	}
	labels := []string{"Task Description", "MC-2037", "Create Documentation"}
	for i, source := range examples {
		t.Run(fmt.Sprintf("example-%03d", i+1), func(t *testing.T) {
			m := parseTest(t, source)
			var natural scene.Drawing
			var original string
			for pass, width := range []float64{0, 320, 500, 0} {
				d := drawTest(t, m, width)
				if d.Width <= 0 || d.Height <= 0 || math.IsNaN(d.Width+d.Height) || math.IsInf(d.Width+d.Height, 0) {
					t.Fatalf("invalid drawing dimensions: %g × %g", d.Width, d.Height)
				}
				svg, err := scene.SVG(d, scene.SVGOptions{Type: "kanban"})
				if err != nil {
					t.Fatal(err)
				}
				var doc struct {
					XMLName xml.Name `xml:"svg"`
					Rects   []struct {
						Class string `xml:"class,attr"`
					} `xml:"rect"`
				}
				if err := xml.Unmarshal([]byte(svg), &doc); err != nil || doc.XMLName.Space != "http://www.w3.org/2000/svg" {
					t.Fatalf("invalid SVG: %v", err)
				}
				if len(doc.Rects) < 2 || !strings.Contains(svg, ">"+labels[i]+"<") {
					t.Errorf("missing column, card or visible label %q at width %g", labels[i], width)
				}
				switch pass {
				case 0:
					natural, original = d, svg
				case 3:
					if !reflect.DeepEqual(natural, d) || original != svg {
						t.Fatal("layout or SVG changed after width-constrained renders")
					}
				default:
					if d.Width > natural.Width {
						t.Errorf("MaxWidth %g grew drawing width from %g to %g", width, natural.Width, d.Width)
					}
				}
			}
		})
	}
}

func parseTest(t *testing.T, source string) *board {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(*board)
}

func drawTest(t *testing.T, m scene.Model, width float64) scene.Drawing {
	t.Helper()
	d, err := m.Layout(scene.Options{MaxWidth: width})
	if err != nil {
		t.Fatal(err)
	}
	return d
}
