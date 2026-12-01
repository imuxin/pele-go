package state

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

const stateSource = `stateDiagram-v2
accTitle: Nested workflow
accDescr: A workflow with two parallel regions
 direction LR
[*] --> Worker : start: now
state "Working area" as Worker {
  direction TB
  [*] --> Decide
  state Decide <<choice>>
  Decide --> Gate : yes
  state Gate <<fork>>
  Gate --> Finish
  state Finish [[join]]
  Finish --> [*]
  --
  [*] --> Poll
  Poll --> [*]
}
state Sync <<fork>>
Worker --> Sync
Sync --> Done
Done --> [*]
note right of Sync
  notify the operator
  then send note asynchronously
end note
`

func TestParseScopesAndTransitions(t *testing.T) {
	d := parseStateTest(t, stateSource)
	var worker, choice, gate, join *state
	for _, s := range d.states {
		switch s.id {
		case "Worker":
			worker = s
		case "Decide":
			choice = s
		case "Gate":
			gate = s
		case "Finish":
			join = s
		}
	}
	if worker == nil || worker.body == nil || len(worker.labels) != 1 || worker.labels[0] != "Working area" {
		t.Fatalf("missing aliased composite: %+v", worker)
	}
	if d.root.direction != "LR" || worker.body.direction != "TB" || len(worker.body.regions) != 2 {
		t.Fatalf("unexpected scope directions or regions: %+v, %+v", d.root, worker.body)
	}
	if choice == nil || gate == nil || join == nil || choice.kind != "choice" || gate.kind != "fork" || join.kind != "join" || choice.parent.scope != worker.body {
		t.Fatal("choice, fork and join should be parsed as states inside Worker")
	}
	root, inner, parallel := d.transitions[0], d.transitions[1], d.transitions[5]
	if root.from.kind != "start" || root.from.parent == inner.from.parent || inner.from.parent == parallel.from.parent || root.label != "start: now" {
		t.Fatalf("wrong endpoint scopes or transition label: %+v / %+v / %+v", root, inner, parallel)
	}
	if len(d.notes) != 1 || d.notes[0].left || d.notes[0].target.id != "Sync" || d.notes[0].label != "notify the operator\nthen send note asynchronously" {
		t.Fatalf("wrong note: %+v", d.notes)
	}
}

func TestLayoutStateGeometry(t *testing.T) {
	d := parseStateTest(t, stateSource)
	out, err := d.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Title != "Nested workflow" || out.Description != "A workflow with two parallel regions" {
		t.Fatalf("missing accessible text: %q / %q", out.Title, out.Description)
	}
	byID := make(map[string]scene.Element)
	byClass := make(map[string][]scene.Element)
	for _, el := range out.Elements {
		if el.Style.ID != "" {
			byID[el.Style.ID] = el
		}
		byClass[el.Style.Class] = append(byClass[el.Style.Class], el)
	}
	worker, choice, gate, sync := byID["Worker"], byID["Decide"], byID["Gate"], byID["Sync"]
	rootStart, rootEnd := byID["root_start"], byID["root_end"]
	if rootStart.Kind != "ellipse" || rootStart.Style.Fill != "fg" || rootEnd.Kind != "ellipse" || rootStart.X >= worker.X || rootEnd.X <= sync.X {
		t.Fatal("root flow should run left to right with distinct initial and final shapes")
	}
	if choice.Kind != "polygon" || len(choice.Points) != 4 || gate.Kind != "rect" || gate.W <= gate.H || sync.Kind != "rect" || sync.H <= sync.W {
		t.Fatalf("wrong decision or bar geometry: %+v / %+v / %+v", choice, gate, sync)
	}
	if worker.Kind != "rect" || worker.R <= 0 || gate.Y <= worker.Y || gate.Y+gate.H >= worker.Y+worker.H || byID["Poll"].X <= gate.X {
		t.Fatal("the rounded composite should enclose the two side-by-side regions")
	}
	dividers := byClass["state-divider"]
	if len(dividers) != 1 || len(dividers[0].Style.Dash) == 0 || dividers[0].Points[0].X != dividers[0].Points[1].X {
		t.Fatalf("parallel regions need a vertical dashed divider, got %+v", dividers)
	}
	note := byID["Sync-note-1"]
	if note.Kind != "polygon" || note.Points[0].Y <= sync.Y || len(byClass["state-note-edge"]) != 1 || len(byClass["state-note-edge"][0].Style.Dash) == 0 {
		t.Fatal("a right-hand note under LR must be drawn below its state with a dashed connector")
	}
}

func TestHorizontalForkFitsDrawing(t *testing.T) {
	d := parseStateTest(t, "stateDiagram-v2\ndirection LR\nstate F <<fork>>")
	out, err := d.Layout(scene.Options{Padding: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range out.Elements {
		if e.Style.ID == "F" {
			if e.Kind != "rect" || e.Y < 0 || e.Y+e.H > out.Height {
				t.Fatalf("vertical fork lies outside the drawing: %+v in height %g", e, out.Height)
			}
			return
		}
	}
	t.Fatal("missing fork")
}

func TestStateClickResources(t *testing.T) {
	const source = `stateDiagram-v2
A --> B
click A href "notes://local/Inbox" "Open &lt;Inbox&gt;"`
	m := parseStateTest(t, source)
	for _, permitted := range []bool{false, true} {
		var policy scene.ResourcePolicy
		want := ""
		if permitted {
			policy.LinkSchemes = []string{"notes"}
			want = "notes://local/Inbox"
		}
		d, err := m.Layout(scene.Options{Resources: policy})
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(d.Elements, func(e scene.Element) bool { return e.Style.ID == "A" })
		if i < 0 || d.Elements[i].Style.Href != want || d.Elements[i].Style.Target != "_blank" || d.Elements[i].Style.Tooltip != "Open &lt;Inbox&gt;" {
			t.Fatalf("unexpected click metadata with allowed=%v", permitted)
		}
		svg, err := scene.SVG(d, scene.SVGOptions{Type: "state", Resources: policy})
		if err != nil || (strings.Contains(svg, "<a href=") != permitted) || !strings.Contains(svg, "<title>Open &lt;Inbox&gt;</title>") {
			t.Fatalf("unexpected state SVG with allowed=%v: %v", permitted, err)
		}
	}
}

func TestStateDiagnostics(t *testing.T) {
	source := "---\ntitle: Test\n---\nstateDiagram\n  %% ignored\n  中文 --> Next --> Last\n"
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse(in)
	var diagnostic *syntax.Error
	if !errors.As(err, &diagnostic) || diagnostic.Line != 6 || diagnostic.Column != 15 || !strings.HasPrefix(diagnostic.Snippet, "  中文 --> Next --> Last\n") {
		t.Fatalf("expected original chained-arrow position, got %+v", err)
	}
	in, err = syntax.Prepare("stateDiagram-v2\nA-->B\nB-->C", 0, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse(in)
	if !errors.As(err, &diagnostic) || diagnostic.Code != syntax.CodeLimit || diagnostic.Line != 3 {
		t.Fatalf("expected a located transition limit error, got %+v", err)
	}
}

func TestReopenCompositeState(t *testing.T) {
	const source = `stateDiagram-v2
  state Active {
    [*] --> Editing
    state Inner {
      [*] --> Draft
    }
  }
  state Active {
    Editing --> Saved
    state "Inner work" as Inner {
      Draft --> Ready
    }
  }
`
	d := parseStateTest(t, source)
	var active, inner, editing, saved, draft, ready *state
	activeCount := 0
	for _, s := range d.states {
		switch s.id {
		case "Active":
			active = s
			activeCount++
		case "Inner":
			inner = s
		case "Editing":
			editing = s
		case "Saved":
			saved = s
		case "Draft":
			draft = s
		case "Ready":
			ready = s
		}
	}
	if activeCount != 1 || active == nil || active.body == nil || inner == nil || inner.body == nil {
		t.Fatalf("expected single reused composite scopes: active=%+v (count %d) inner=%+v", active, activeCount, inner)
	}
	if !slices.Equal(inner.labels, []string{"Inner work"}) {
		t.Fatalf("reopened composite should accept a single label when unlabeled, got %v", inner.labels)
	}
	if editing.parent.scope != active.body || saved.parent.scope != active.body || draft.parent.scope != inner.body || ready.parent.scope != inner.body {
		t.Fatal("children from reopened composite blocks must share the existing composite scope")
	}
	out, err := d.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]scene.Element)
	composites := 0
	for _, el := range out.Elements {
		if el.Style.ID != "" {
			byID[el.Style.ID] = el
		}
		if el.Kind == "rect" && el.Style.ID == "Active" {
			composites++
		}
	}
	frame, edEl, svEl := byID["Active"], byID["Editing"], byID["Saved"]
	if composites != 1 || edEl.Y <= frame.Y || svEl.Y+svEl.H >= frame.Y+frame.H {
		t.Fatalf("Active should render as one composite enclosing Editing and Saved: count=%d frame=%+v ed=%+v sv=%+v", composites, frame, edEl, svEl)
	}

	// Reopening a labeled composite without a new label keeps its original label.
	labeled := parseStateTest(t, "stateDiagram-v2\n  state \"Work\" as Active {\n    [*] --> A\n  }\n  state Active {\n    A --> B\n  }\n")
	if i := slices.IndexFunc(labeled.states, func(s *state) bool { return s.id == "Active" }); i < 0 || !slices.Equal(labeled.states[i].labels, []string{"Work"}) {
		t.Fatalf("reopening without label should preserve existing label: %+v", labeled.states)
	}

	for _, tc := range []struct {
		name   string
		source string
		line   int
		col    int
		want   string
	}{
		{
			name:   "second label on reopen",
			source: "stateDiagram-v2\n  state \"One\" as Active {\n    A\n  }\n  state \"Two\" as Active {\n    B\n  }\n",
			line:   5,
			col:    18,
			want:   "only have one label",
		},
		{
			name:   "self nested reopen",
			source: "stateDiagram-v2\n  state Active {\n    state Active {\n      A\n    }\n  }\n",
			line:   3,
			col:    11,
			want:   "another scope",
		},
		{
			name:   "cross scope reopen",
			source: "stateDiagram-v2\n  state Active {\n    A\n  }\n  state Other {\n    state Active {\n      B\n    }\n  }\n",
			line:   6,
			col:    11,
			want:   "another scope",
		},
		{
			name:   "stereotype then composite",
			source: "stateDiagram-v2\n  state Gate <<choice>>\n  state Gate {\n    A\n  }\n",
			line:   3,
			col:    9,
			want:   "cannot be a choice",
		},
		{
			name:   "composite then stereotype",
			source: "stateDiagram-v2\n  state Active {\n    A\n  }\n  state Active <<choice>>\n",
			line:   5,
			col:    9,
			want:   "cannot be a choice",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := parseStateErr(t, tc.source)
			if err.Code != syntax.CodeSyntax || err.Line != tc.line || err.Column != tc.col || !strings.Contains(err.Message, tc.want) {
				t.Fatalf("got %+v, want line %d col %d containing %q", err, tc.line, tc.col, tc.want)
			}
		})
	}
}

func TestSlashStateIDs(t *testing.T) {
	const source = `stateDiagram-v2
  classDef hot fill:#ffe,stroke:#c90,color:#320
  [*] --> Order/Review:::hot
  state Order/Review {
    [*] --> Order/Check
  }
  state Order/Review {
    Order/Check --> Order/Approve
  }
  Order/Review --> Order/Done
  class Order/Done hot
  style Order/Check fill:#eef,stroke:#369,color:#123
  note right of Order/Review : review queue
  click Order/Done href "https://example.com/done" "Open"
`
	d := parseStateTest(t, source)
	byState := make(map[string]*state, len(d.states))
	for _, s := range d.states {
		byState[s.id] = s
	}
	review, check, done := byState["Order/Review"], byState["Order/Check"], byState["Order/Done"]
	if review == nil || review.body == nil || check == nil || done == nil {
		t.Fatalf("missing slash-ID states: %+v", byState)
	}
	if !slices.Contains(review.classes, "hot") || !slices.Contains(done.classes, "hot") || check.paint.style.Fill != "#eef" || check.paint.text != "#123" {
		t.Fatalf("styles/classes not applied to slash IDs: review=%+v check=%+v done=%+v", review, check, done)
	}
	if done.link.url != "https://example.com/done" || len(d.notes) != 1 || d.notes[0].target != review {
		t.Fatalf("click/note not bound to slash IDs: link=%+v notes=%+v", done.link, d.notes)
	}
	out, err := d.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	svg, err := scene.SVG(out, scene.SVGOptions{Type: "state"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-id="Order/Review"`, `data-id="Order/Check"`, `data-id="Order/Done"`, `data-id="Order/Review-note-1"`} {
		if !strings.Contains(svg, want) {
			t.Fatalf("SVG missing %s", want)
		}
	}
}

func TestMultilineQuotedAliases(t *testing.T) {
	const source = "stateDiagram-v2\n  state \"Review\npending\" as Review\n  [*] --> Review\n"
	d := parseStateTest(t, source)
	i := slices.IndexFunc(d.states, func(s *state) bool { return s.id == "Review" })
	if i < 0 || !slices.Equal(d.states[i].labels, []string{"Review\npending"}) {
		t.Fatalf("unexpected multiline alias state: %+v", d.states)
	}
	out, err := d.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var box, first, second scene.Element
	for _, el := range out.Elements {
		switch {
		case el.Style.ID == "Review" && el.Kind == "rect":
			box = el
		case el.Kind == "text" && el.Text == "Review":
			first = el
		case el.Kind == "text" && el.Text == "pending":
			second = el
		}
	}
	if box.Kind != "rect" || first.Kind != "text" || second.Kind != "text" || !(first.Y < second.Y) || second.Y > box.Y+box.H {
		t.Fatalf("multiline alias should lay out two lines inside Review: box=%+v first=%+v second=%+v", box, first, second)
	}

	// Line numbers stay accurate after a multiline quoted alias.
	afterErr := parseStateErr(t, source+"  Review --> A --> B\n")
	if afterErr.Line != 5 || afterErr.Column != 16 {
		t.Fatalf("wrong location after multiline alias: got %+v, want line 5 col 16", afterErr)
	}

	// Errors referencing a state parsed before a multiline quote point to the state's own line.
	crossLineErr := parseStateErr(t, "stateDiagram-v2\n  state Active {\n    A\n  }\n  state Active as \"Review\npending\" <<choice>>\n")
	if crossLineErr.Line != 5 || crossLineErr.Column != 9 || !strings.Contains(crossLineErr.Message, "cannot be a choice") {
		t.Fatalf("wrong cross-line ref location: got %+v, want line 5 col 9", crossLineErr)
	}

	// Unclosed quotes report the opening quote's original line, column and snippet.
	unclosed := parseStateErr(t, "stateDiagram-v2\n  state \"Review\npending as Review\n  [*] --> Review\n")
	if unclosed.Code != syntax.CodeSyntax || unclosed.Line != 2 || unclosed.Column != 9 || !strings.HasPrefix(unclosed.Snippet, "  state \"Review\n--------^") {
		t.Fatalf("wrong unclosed quote diagnostic: got %+v", unclosed)
	}
}

func parseStateErr(t *testing.T, source string) *syntax.Error {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse(in)
	var diagnostic *syntax.Error
	if !errors.As(err, &diagnostic) {
		t.Fatalf("expected *syntax.Error, got %v", err)
	}
	return diagnostic
}

func parseStateTest(t *testing.T, source string) *diagram {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	model, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return model.(*diagram)
}
