package journey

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

func TestJourneyStagesActorsAndScores(t *testing.T) {
	m := parseJourney(t, `---
title: From front matter
---
journey
  accDescr {
    Work steps
    and their moods
  }title A day at work
  accTitle: Team journey
  Open: 5: Zoe
  section Prepare<br/>work
    Read: 1: Zoe, Alice
  section Prepare<br/>work
    Plan<br>today: 3: Alice
  section Empty
  section Deliver
    Review: 4: , Zoe,
    Done: 2:
`)
	if m.title != "A day at work" || m.accTitle != "Team journey" || m.description != "Work steps\nand their moods" ||
		!slices.Equal(m.sections, []string{"Prepare<br/>work", "Prepare<br/>work", "Empty", "Deliver"}) {
		t.Fatalf("metadata or declared sections = %+v", m)
	}
	want := []task{
		{text: "Open", score: 5, people: []string{"Zoe"}},
		{text: "Read", section: "Prepare<br/>work", score: 1, people: []string{"Zoe", "Alice"}},
		{text: "Plan<br>today", section: "Prepare<br/>work", score: 3, people: []string{"Alice"}},
		{text: "Review", section: "Deliver", score: 4, people: []string{"", "Zoe", ""}},
		{text: "Done", section: "Deliver", score: 2, people: []string{""}},
	}
	if !reflect.DeepEqual(m.tasks, want) {
		t.Fatalf("tasks = %#v, want %#v", m.tasks, want)
	}
	d := drawJourney(t, m, scene.Options{})
	bands, cards, faces := elements(d, "pele-section"), elements(d, "pele-task"), elements(d, "pele-face")
	if len(bands) != 2 || len(cards) != 5 || len(faces) != 5 || len(elements(d, "pele-grid")) != 5 {
		t.Fatalf("shape counts = %d stages, %d cards, %d faces", len(bands), len(cards), len(faces))
	}
	if bands[0].Style.ID != "Prepare<br/>work" || bands[0].X != cards[1].X || bands[0].X+bands[0].W != cards[2].X+cards[2].W ||
		bands[1].X != cards[3].X || bands[1].Y+bands[1].H >= cards[3].Y {
		t.Fatalf("stages do not span their task runs: %+v %+v", bands, cards)
	}
	trend := elements(d, "pele-edge")[0]
	moods := []string{"happy", "sad", "neutral", "happy", "sad"}
	for i, face := range faces {
		if face.X != cards[i].X+cards[i].W/2 || face.Y != faces[0].Y+(5-want[i].score)*levelHeight ||
			face.Kind != "ellipse" || face.Style.Class != "pele-face pele-face-"+moods[i] || trend.Points[i] != (scene.Point{X: face.X, Y: face.Y}) {
			t.Fatalf("task %d score geometry: %+v", i, face)
		}
	}
	marks, legend, legendText := elements(d, "pele-actor"), elements(d, "pele-legend-item"), elements(d, "pele-legend-label")
	if len(marks) != 5 || len(legend) != 2 || legendText[0].Text != "Alice" || legendText[1].Text != "Zoe" ||
		legend[0].Style.Fill != "series-1" || legend[1].Style.Fill != "series-2" || marks[1].Style.Fill != legend[1].Style.Fill ||
		marks[2].Style.Fill != legend[0].Style.Fill || marks[2].X <= cards[1].X || marks[2].X >= cards[1].X+cards[1].W {
		t.Fatalf("participant geometry or colors: marks %+v, legend %+v", marks, legend)
	}
	if elements(d, "pele-task-label")[2].Text != "Plan\ntoday" || d.Title != "Team journey" || d.Description != m.description {
		t.Fatalf("multiline task or metadata missing: %+v", d)
	}
}

func TestJourneyScoreCoercionAndVerticalCards(t *testing.T) {
	m := parseJourney(t, `journey
  section Work
  Wide: 100: Zoe
  Lower: -7
  Unknown: abc: Alice
  Blank: 
  Half: 3.5: Alice, Zoe
  Infinite: Infinity
  Hex: 0x4
  Rounded: 3.14159
  Ends here: 2: Zoe: ignored
`)
	wantRaw := []float64{100, -7, math.NaN(), 0, 3.5, math.Inf(1), 4, 3.14159, 2}
	for i, v := range wantRaw {
		if got := m.tasks[i].score; got != v && !(math.IsNaN(got) && math.IsNaN(v)) {
			t.Errorf("score %d = %g, want %g", i, got, v)
		}
	}
	if !slices.Equal(m.tasks[8].people, []string{"Zoe"}) {
		t.Fatalf("actor field = %v", m.tasks[8].people)
	}
	wide := drawJourney(t, m, scene.Options{})
	faces := elements(wide, "pele-face")
	if faces[0].Y != faces[5].Y || faces[1].Y != faces[3].Y || faces[2].Y != faces[0].Y+2*levelHeight || faces[4].Y != faces[0].Y+1.5*levelHeight {
		t.Fatalf("nonstandard scores are misplaced: %+v", faces)
	}
	d := drawJourney(t, m, scene.Options{MaxWidth: 320})
	steps, scores, people := elements(d, "pele-journey-step"), elements(d, "pele-journey-score"), elements(d, "pele-journey-actor")
	wantScore := []string{"5", "1", "3", "1", "3.5", "5", "4", "3.14", "2"}
	if d.Width > 320 || len(steps) != len(wantScore) || len(scores) != len(wantScore) || len(people) != 5 {
		t.Fatalf("vertical layout lost tasks, scores or people: width %g, %d steps, %d scores, %d people", d.Width, len(steps), len(scores), len(people))
	}
	for i, step := range steps {
		if step.Style.ID != fmt.Sprint(i) || scores[i].Text != wantScore[i] || scores[i].X <= step.X+step.W/2 ||
			scores[i].Y <= step.Y || scores[i].Y >= step.Y+step.H || i > 0 && step.Y <= steps[i-1].Y+steps[i-1].H {
			t.Fatalf("vertical task %d misplaced: %+v %+v", i, step, scores[i])
		}
	}
	if people[2].Text != "Alice" || people[3].Text != "Zoe" || people[3].Y <= people[2].Y {
		t.Fatalf("actors in the same compact card lost their order: %+v", people)
	}
}

func TestJourneySyntaxAndText(t *testing.T) {
	for _, tc := range []struct {
		statement string
		column    int
	}{
		{"  何时 task", 10},
		{"  A task:", 9},
		{"  A; B: 3", 4},
		{"  : 5", 3},
		{"  accDescr {\n  never closed", 3},
		{"  Task: 5: Me;%% comment", 14},
	} {
		t.Run(tc.statement, func(t *testing.T) {
			in, err := syntax.Prepare("---\ntitle: front\n---\njourney\n%% comment\n"+tc.statement, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(in)
			var at *syntax.Error
			if !errors.As(err, &at) || at.Code != syntax.CodeSyntax || at.Line != 6 || at.Column != tc.column || !strings.HasSuffix(at.Snippet, "^") {
				t.Fatalf("diagnostic = %v, want syntax at 6:%d", err, tc.column)
			}
		})
	}
	m := parseJourney(t, "journey\n  title\n  title\u00a0Kept\n  section\n  Work\n  A%% label: 5: Me #35;1, Cat<br/>two\n  <b>Tag</b>: 3\n")
	if m.title != "Kept" || m.tasks[0].text != "A%% label" || m.tasks[0].section != "  Work" || !slices.Equal(m.tasks[0].people, []string{"Me #35;1", "Cat<br/>two"}) {
		t.Fatalf("keyword and literal parsing mismatch: %+v", m)
	}
	d := drawJourney(t, m, scene.Options{})
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "journey"})
	if err != nil || !strings.Contains(svg, "&lt;b&gt;Tag&lt;/b&gt;") || !strings.Contains(svg, "Me #1") || strings.Contains(svg, "<b>") {
		t.Fatalf("journey text missing or active markup: %v", err)
	}
	for _, source := range []string{"journey", "journey title Only", "journey\nsection Empty"} {
		d := drawJourney(t, parseJourney(t, source), scene.Options{})
		if len(elements(d, "pele-grid")) > 0 {
			t.Errorf("task-free journey %q drew a chart", source)
		}
	}
}

func TestJourneyCrowdedActorsFit(t *testing.T) {
	people := make([]string, 40)
	for i := range people {
		people[i] = fmt.Sprintf("Person number %d", i)
	}
	m := parseJourney(t, "journey\n  Busy: 3: "+strings.Join(people, ", "))
	d := drawJourney(t, m, scene.Options{})
	card := elements(d, "pele-task")[0]
	marks, legend := elements(d, "pele-actor"), elements(d, "pele-legend-item")
	if len(marks) != len(people) || len(legend) != len(people) {
		t.Fatalf("lost people: %d card marks, %d legend marks", len(marks), len(legend))
	}
	rows := make(map[float64]bool)
	for i, mark := range marks {
		if mark.X-mark.W < card.X || mark.X+mark.W > card.X+card.W || mark.Y+mark.H > card.Y+card.H {
			t.Fatalf("actor %d is outside its task card", i)
		}
		rows[legend[i].Y] = true
	}
	if len(rows) < 6 {
		t.Fatal("legend did not wrap into rows")
	}
}

func TestJourneyConcurrentLayouts(t *testing.T) {
	m := parseJourney(t, "journey\nsection Progress\nFirst: 5: Zoe, Zoe, Alex\nThen: bad: Alex\nLast: 2: Zoe")
	for i, opts := range []scene.Options{
		{}, {FontSize: 19, MaxWidth: 320, Padding: 12, Measurer: func(s string, size float64) float64 { return float64(utf8.RuneCountInString(s)) * size }},
		{FontSize: math.MaxFloat64, Padding: math.Inf(1), Measurer: func(string, float64) float64 { return math.NaN() }},
	} {
		want := drawJourney(t, m, opts)
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for n := 0; n < 4; n++ {
				if got := drawJourney(t, m, opts); !reflect.DeepEqual(got, want) {
					t.Fatal("layout changed across repeated calls")
				}
			}
		})
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/journey-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	if err := json.Unmarshal(data, &sources); err != nil || len(sources) != 1 {
		t.Fatalf("journey corpus has %d cases: %v", len(sources), err)
	}
	m := parseJourney(t, sources[0])
	if len(m.tasks) != 5 || !slices.Equal(m.sections, []string{"Go to work", "Go home"}) || !slices.Equal(m.tasks[2].people, []string{"Me", "Cat"}) {
		t.Fatalf("wrong corpus model: %+v", m)
	}
	wide := drawJourney(t, m, scene.Options{})
	for _, width := range []float64{0, 320, 500} {
		d := drawJourney(t, m, scene.Options{MaxWidth: width})
		cards := len(elements(d, "pele-task")) + len(elements(d, "pele-journey-step"))
		if d.Width > wide.Width || width > 0 && d.Width > width || cards != 5 || len(elements(d, "pele-actor")) != 6 || len(elements(d, "pele-face")) != 5 || len(elements(d, "pele-section")) != 2 {
			t.Fatalf("wrong corpus geometry at MaxWidth=%g", width)
		}
		svg, err := scene.SVG(d, scene.SVGOptions{Type: "journey"})
		var root struct{ XMLName xml.Name }
		if err != nil || xml.Unmarshal([]byte(svg), &root) != nil || root.XMLName.Local != "svg" {
			t.Fatalf("width %g: invalid SVG: %v", width, err)
		}
	}
}

func parseJourney(t *testing.T, source string) journey {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(journey)
}

func drawJourney(t *testing.T, m journey, opts scene.Options) scene.Drawing {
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
		if e.Kind == "ellipse" && !(e.X-e.W >= 0 && e.Y-e.H >= 0 && e.X+e.W <= d.Width && e.Y+e.H <= d.Height) {
			t.Fatalf("face or actor outside drawing: %+v", e)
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
