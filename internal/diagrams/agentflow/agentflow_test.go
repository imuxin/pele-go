package agentflow

import (
	"errors"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestAgentflowWorkflow(t *testing.T) {
	m := mustParse(t, `---
 title: Review process
---
agentflow-beta TB
accTitle: A review
accDescr {
  Gather feedback.
  Publish the result.
}
connector repo["Repository"]@{ protocol: http }
repo@{ endpoint: "https://example.test/repo" }
flow team["Review team"]@{ execution: "parallel" }
  flow hidden["Preflight"]@{ view: collapsed }
    flow nested["Nested"]@{ view: collapsed }
      probe[["Probe"]] --> gather["Gather"]
    end
    gather --|move|--> review
  end
  check{"Ready?"}
  audit["Audit"]@{ shape: tool, connectorRef: "repo.check", params: [alpha, beta] }
  sign{{"Sign"}}
  guide["Guide"]@{ shape: refdoc }
  check approval@-- "通过" --> audit & sign
  audit & sign --x check
  audit -.- guide
end
flow mine["Intake"]
  entry["Input"]@{ shape: input }
end
global
  guide
end
entry --> probe
gather --> check
approval@{
  instruction: |
    Preserve this data.
    Don't execute ${callback}.
  flags: {keep: true},
}
audit@{ instruction: don't run this }
`)

	equal(t, "direction", m.direction, "TB")
	if !equalCount(t, "flows", len(m.flows), 4) || !equalCount(t, "raw edges", len(m.edges), 9) {
		t.FailNow()
	}
	var approved *edge
	for _, e := range m.edges {
		if e.id == "approval" {
			approved = e
			break
		}
	}
	if approved == nil {
		t.Fatal("the user-defined edge is missing")
	}
	equal(t, "conditional label and destination", [4]string{approved.from, approved.to, approved.label.text, approved.semantic}, [4]string{"check", "audit", "通过", "sequence"})
	equal(t, "edge instruction", approved.metadata["instruction"], "Preserve this data.\nDon't execute ${callback}.\n")
	equal(t, "nested edge metadata", approved.metadata["flags"], map[string]any{"keep": true})
	first := m.vertices[0]
	if first.id != "repo" || !first.connector || first.label.text != "Repository" {
		t.Fatalf("unexpected connector %#v", first)
	}
	equal(t, "connector metadata", first.metadata, map[string]any{"protocol": "http", "endpoint": "https://example.test/repo"})
	for _, v := range m.vertices {
		if v.id == "audit" {
			equal(t, "tool params", v.metadata["params"], []any{"alpha", "beta"})
			equal(t, "tool connector reference", v.metadata["connectorRef"], "repo.check")
			equal(t, "plain instruction", v.metadata["instruction"], "don't run this")
		}
	}
	gotEdges := make(map[string][3]string)
	for _, e := range m.graph.Edges {
		gotEdges[e.Style.ID] = [3]string{e.From, e.To, e.End}
	}
	equal(t, "visible flow edges", gotEdges, map[string][3]string{
		"approval":         {"check", "audit", "arrow"},
		"L_check_sign_0":   {"check", "sign", "arrow"},
		"L_audit_check_0":  {"audit", "check", "cross"},
		"L_sign_check_0":   {"sign", "check", "cross"},
		"L_audit_guide_0":  {"audit", "guide", ""},
		"L_entry_probe_0":  {"entry", "hidden", "arrow"},
		"L_gather_check_0": {"hidden", "check", "arrow"},
	})
	d := drawAndCheck(t, m)
	equal(t, "accessible title", d.Title, "A review")
	equal(t, "accessible description", d.Description, "Gather feedback.\nPublish the result.")
	var labelTexts []string
	for _, e := range d.Elements {
		if e.Kind == "text" {
			labelTexts = append(labelTexts, e.Text)
		}
		if e.Style.ID == "L_audit_guide_0" && len(e.Style.Dash) == 0 {
			t.Error("the reference edge is solid")
		}
	}
	text := strings.Join(labelTexts, "\n")
	for _, visible := range []string{"Review process", "Review team", "Preflight", "Ready?", "通过"} {
		if !strings.Contains(text, visible) {
			t.Errorf("drawing lost label %q", visible)
		}
	}
	for _, absent := range []string{"Probe", "Gather\n", "Nested", "${callback}", "repo.check", "https://example.test", "don't run this"} {
		if strings.Contains(text, absent) {
			t.Errorf("drawing exposes hidden label or metadata %q", absent)
		}
	}
	team, hidden, guide := element(t, d, "team"), element(t, d, "hidden"), element(t, d, "guide")
	if hidden.Kind != "rect" || hidden.R <= 0 || !insideFrame(hidden, team) {
		t.Fatalf("collapsed node is not inside its parent: %v in %v", hidden, team)
	}
	if guide.Kind != "polygon" || len(guide.Points) <= 4 || insideFrame(guide, team) {
		t.Fatalf("shared document is not drawn outside the team: %v", guide)
	}
	if approval := element(t, d, "approval"); approval.Kind == "path" {
		check := element(t, d, "check")
		top, bottom := elementYRange(check)
		if len(approval.Path) < 2 || approval.Path[0].Y < top-1 || approval.Path[0].Y > bottom+1 {
			t.Fatalf("titled path edge did not translate with node check: path=%v, check y=[%g,%g]", approval.Path[0], top, bottom)
		}
	}
	if again, err := m.Layout(scene.Options{}); err != nil {
		t.Fatal(err)
	} else {
		equal(t, "repeatable layout", again, d)
	}
}

func TestAgentflowDirectionAndLoopGeometry(t *testing.T) {
	const base = `agentflow-beta TB
flow pair["Pair"]
  direction LR
  left["Left"] --> right["Right"]
  right --> right
end
`
	local := drawAndCheck(t, mustParse(t, base+"pair --> outside"))
	left, right := element(t, local, "left"), element(t, local, "right")
	if left.X+left.W >= right.X || left.Y >= right.Y+right.H || right.Y >= left.Y+left.H {
		t.Fatalf("flow did not run left to right: %v to %v", left, right)
	}
	if loop := element(t, local, "L_right_right_0"); !hasSelfLoopRoute(loop, right) {
		t.Fatalf("self-loop has no route around the node: %v", loop)
	}
	crossed := drawAndCheck(t, mustParse(t, base+"right --> outside"))
	left, right = element(t, crossed, "left"), element(t, crossed, "right")
	if left.Y >= right.Y {
		t.Fatalf("crossed flow did not inherit the top-to-bottom direction: %v to %v", left, right)
	}
}

func TestAgentflowStylesAndLinks(t *testing.T) {
	m := mustParse(t, `agentflow-beta LR; a:::accented -- "one" --> b; b -.- c; d["Note"]:::internal-link; e["Both"]:::internal-link
classDef accented fill:#afa,stroke:#363
style a stroke-width:3px
linkStyle default interpolate linear stroke:#175
linkStyle 0 stroke:red
click a href "https://example.test/guide" "Docs" _blank
click b call notify("literal") "Callback"
click c href "javascript:void(0)"
click e href "https://example.test/both"
`)
	d := drawAndCheck(t, m)
	style := element(t, d, "a").Style
	equal(t, "class and inline styles", [2]string{style.Fill, style.Stroke}, [2]string{"#afa", "#363"})
	equal(t, "stroke width", style.Width, 3.0)
	equal(t, "link to docs", style.Href, "https://example.test/guide")
	equal(t, "click metadata", [2]string{style.Tooltip, style.Target}, [2]string{"Docs", "_blank"})
	callback := element(t, d, "b").Style
	equal(t, "callback target", callback.Href, "")
	equal(t, "callback tooltip", callback.Tooltip, "Callback")
	equal(t, "filtered target", element(t, d, "c").Style.Href, "")
	internal := element(t, d, "d").Style
	equal(t, "internal link target", internal.Href, "Note")
	equal(t, "internal link flag", internal.Internal, true)
	var bothNode *struct{ href, note string }
	for _, n := range m.graph.Nodes {
		if n.ID == "e" {
			bothNode = &struct{ href, note string }{n.Style.Href, n.Note}
			break
		}
	}
	if bothNode == nil {
		t.Fatal("missing node e")
	}
	equal(t, "explicit href keeps internal note", *bothNode, struct{ href, note string }{"https://example.test/both", "Both"})
	equal(t, "selected edge style", element(t, d, "L_a_b_0").Style.Stroke, "red")
	equal(t, "default edge style", element(t, d, "L_b_c_0").Style.Stroke, "#175")
}

func TestAgentflowErrorsKeepSourcePositions(t *testing.T) {
	const prefix = "---\ntitle: title\n---\nagentflow-beta TB\n%% comment\n"
	for _, test := range []struct {
		name, body, code string
		line, column     int
	}{
		{"unknown statement", "  build everything", syntax.CodeSyntax, 6, 9},
		{"unsupported operator", "  b -.-> c", syntax.CodeSyntax, 6, 8},
		{"malformed label", `  a["missing`, syntax.CodeSyntax, 6, 5},
		{"unclosed flow", "flow offer[\"Offer\"]\n  a --> b\n\n%% trailing", syntax.CodeSyntax, 7, 10},
		{"shape spelling", `  a["A"]@{ shape: Rounded }`, syntax.CodeSemantic, 6, 9},
		{"non-string shape", `  a["A"]@{ shape: 123 }`, syntax.CodeSemantic, 6, 9},
		{"metadata indentation", "  a@{\n\tshape: tool\n  }", syntax.CodeSyntax, 6, 4},
		{"metadata unclosed flow", "  b@{ shape: [bad }", syntax.CodeSyntax, 6, 4},
		{"metadata lone colon", "  a[\"A\"]@{\n:\n}", syntax.CodeSyntax, 6, 9},
		{"metadata undefined alias", "  a[\"Alpha\"]\n  a@{\n    protocol: *undefined_alias,\n  }", syntax.CodeSyntax, 7, 4},
		{"metadata flow alias", `  content_ref@{ shape: procs,* type: "BilingualContent" }`, syntax.CodeSyntax, 6, 14},
		{"metadata multiline alias", "  a[\"A\"]@{ x: *,\n    y: 1 }", syntax.CodeSyntax, 6, 9},
		{"stray end", "  end", syntax.CodeSyntax, 6, 3},
		{"dangling edge ID", "  a broken@ b", syntax.CodeSyntax, 6, 5},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := parseText(prefix+test.body, 0)
			var problem *syntax.Error
			if !errors.As(err, &problem) {
				t.Fatalf("expected a positioned error, got %v", err)
			}
			equal(t, "error code", problem.Code, test.code)
			equal(t, "original position", [2]int{problem.Line, problem.Column}, [2]int{test.line, test.column})
			if !strings.HasSuffix(problem.Snippet, "^") {
				t.Errorf("the original source snippet has no caret: %q", problem.Snippet)
			}
		})
	}
}

func TestAgentflowMaxEdgesCountsParallelAndCollapsedEdges(t *testing.T) {
	const text = `agentflow-beta
flow batch@{ view: collapsed }
  a & b --> c & d
end
`
	_, err := parseText(text, 3)
	var problem *syntax.Error
	if !errors.As(err, &problem) || problem.Code != syntax.CodeLimit || problem.Line != 3 {
		t.Fatalf("parallel expansion failed to report its edge limit on line 3: %v", err)
	}
	m, err := parseText(text, 4)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "budgeted edges", len(m.edges), 4)
	equal(t, "visible edges", len(m.graph.Edges), 0)
}

func element(t *testing.T, d scene.Drawing, id string) scene.Element {
	t.Helper()
	for _, e := range d.Elements {
		if e.Style.ID == id {
			return e
		}
	}
	t.Fatalf("missing element %q", id)
	return scene.Element{}
}

func insideFrame(child, parent scene.Element) bool {
	if len(child.Points) != 0 {
		for _, point := range child.Points {
			if point.X <= parent.X || point.X >= parent.X+parent.W || point.Y <= parent.Y || point.Y >= parent.Y+parent.H {
				return false
			}
		}
		return true
	}
	return child.X > parent.X && child.Y > parent.Y && child.X+child.W < parent.X+parent.W && child.Y+child.H < parent.Y+parent.H
}

func elementYRange(e scene.Element) (float64, float64) {
	if len(e.Points) > 0 {
		lo, hi := e.Points[0].Y, e.Points[0].Y
		for _, p := range e.Points[1:] {
			lo, hi = min(lo, p.Y), max(hi, p.Y)
		}
		return lo, hi
	}
	return e.Y, e.Y + e.H
}

func hasSelfLoopRoute(loop, node scene.Element) bool {
	if loop.Kind == "polyline" {
		return len(loop.Points) >= 4
	}
	if loop.Kind != "path" || len(loop.Path) < 2 {
		return false
	}
	start := scene.Point{X: loop.Path[0].X, Y: loop.Path[0].Y}
	end := scene.Point{X: loop.Path[len(loop.Path)-1].X, Y: loop.Path[len(loop.Path)-1].Y}
	if start == end {
		return false
	}
	outside := func(x, y float64) bool {
		return x < node.X-1 || x > node.X+node.W+1 || y < node.Y-1 || y > node.Y+node.H+1
	}
	for _, cmd := range loop.Path[1:] {
		if outside(cmd.X, cmd.Y) {
			return true
		}
		if (cmd.Op == scene.PathQuad || cmd.Op == scene.PathCube) && outside(cmd.X1, cmd.Y1) {
			return true
		}
		if cmd.Op == scene.PathCube && outside(cmd.X2, cmd.Y2) {
			return true
		}
	}
	return false
}
