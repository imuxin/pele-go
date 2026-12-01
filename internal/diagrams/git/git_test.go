package git

import (
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func readHistory(t *testing.T, text string) history {
	t.Helper()
	in, err := syntax.Prepare(text, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(history)
}

func TestHistoryTopology(t *testing.T) {
	m := readHistory(t, `gitGraph:
 commit id:"root"
 branch feature order:3
 commit id:"f" type:REVERSE
 switch main
 commit id:"m" type:HIGHLIGHT
 merge feature id:"join" type:REVERSE
 branch release order:1
 commit id:"r"
 cherry-pick id:"join" parent:"f"
 checkout feature
 commit id:"f"
 commit id:"follow"
`)
	want := [][]int{nil, {0}, {0}, {2, 1}, {3}, {4}, {1}, {6}}
	if len(m.commits) != len(want) {
		t.Fatalf("got %d commits, want %d", len(m.commits), len(want))
	}
	for i, parents := range want {
		if !reflect.DeepEqual(m.commits[i].parents, parents) {
			t.Errorf("parents of commit %d = %v, want %v", i, m.commits[i].parents, parents)
		}
	}
	if join := m.commits[3]; join.kind != merged || join.shape != reverse {
		t.Fatalf("merge lost its topology or overridden symbol: %+v", join)
	}
	if picked := m.commits[5]; picked.kind != cherryPick || picked.picked != 3 || !reflect.DeepEqual(picked.tags, []string{"cherry-pick:join|parent:f"}) {
		t.Fatalf("unexpected cherry-pick: %+v", picked)
	}
	if m.commits[1].id != "f" || m.commits[6].id != "f" || m.branches[0].head != 3 || m.branches[1].head != 7 || m.branches[2].head != 5 {
		t.Fatalf("history or branch head lost when reusing an ID: commits %+v, branches %+v", m.commits, m.branches)
	}
}

func TestGitDrawingDirections(t *testing.T) {
	const body = `
 commit id:"root"
 branch feature order:1
 commit id:"feature" type:REVERSE
 commit id:"highlight" type:HIGHLIGHT tag:"v1" tag:"stable"
 checkout main
 commit id:"main commit"
 merge feature id:"joined"
 branch release order:3
 cherry-pick id:"feature" tag:"fix"
`
	for _, direction := range []string{"LR", "TB", "BT"} {
		t.Run(direction, func(t *testing.T) {
			m := readHistory(t, "---\nconfig:\n  gitGraph:\n    mainBranchOrder: 2\n---\ngitGraph "+direction+":"+body)
			d, err := m.Layout(scene.Options{MaxWidth: 200})
			if err != nil {
				t.Fatal(err)
			}
			root, feature, high := commitByID(t, d, "root"), commitByID(t, d, "feature"), commitByID(t, d, "highlight")
			main, join := commitByID(t, d, "main commit"), commitByID(t, d, "joined")
			if feature.Kind != "ellipse" || !strings.Contains(feature.Style.Class, "pele-commit-reverse") || high.Kind != "rect" ||
				join.Kind != "ellipse" || !strings.Contains(join.Style.Class, "pele-commit-merge") {
				t.Fatal("commit styles do not match their types")
			}
			r, f, h, a, b := center(root), center(feature), center(high), center(main), center(join)
			switch direction {
			case "LR":
				if !(a.X > r.X && a.Y == r.Y && f.Y < r.Y && h.X > f.X) {
					t.Fatalf("incorrect LR commit centers: %v %v %v %v", r, f, h, a)
				}
			case "TB":
				if !(a.Y > r.Y && a.X == r.X && f.X < r.X && h.Y > f.Y) {
					t.Fatalf("incorrect TB commit centers: %v %v %v %v", r, f, h, a)
				}
			case "BT":
				if !(a.Y < r.Y && a.X == r.X && f.X < r.X && h.Y < f.Y) {
					t.Fatalf("incorrect BT commit centers: %v %v %v %v", r, f, h, a)
				}
			}
			var laneNames []string
			var edges, tags int
			var mergeEdge, pickEdge []scene.Point
			for _, e := range d.Elements {
				switch e.Style.Class {
				case "pele-branch":
					laneNames = append(laneNames, e.Style.ID)
				case "pele-tag":
					tags++
				case "pele-edge":
					edges++
				case "pele-edge pele-edge-merge":
					mergeEdge = e.Points
				case "pele-edge pele-edge-cherry-pick":
					if len(e.Style.Dash) == 0 {
						t.Fatal("cherry-pick association needs a dashed line")
					}
					pickEdge = e.Points
				}
			}
			if !reflect.DeepEqual(laneNames, []string{"feature", "main", "release"}) || edges != 5 || tags != 3 {
				t.Fatalf("lanes %v, %d first-parent edges, %d tags", laneNames, edges, tags)
			}
			if len(mergeEdge) < 3 || mergeEdge[0] != h || mergeEdge[len(mergeEdge)-1] != b || len(pickEdge) < 3 || pickEdge[0] != f {
				t.Fatalf("merge and cherry-pick edges miss their commits: %v %v", mergeEdge, pickEdge)
			}
		})
	}
}

func TestParallelColumnsAndDisplayOptions(t *testing.T) {
	const input = `---
title: Parallel history
config:
  gitGraph:
    mainBranchName: trunk
    parallelCommits: true
    showBranches: false
    showCommitLabel: false
---
gitGraph LR: commit id:"base"
 branch title/v2
 commit id:"left" tag:"v2"
 checkout trunk
 commit id:"right"
`
	m := readHistory(t, input)
	d, err := m.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	left, right := commitByID(t, d, "left"), commitByID(t, d, "right")
	if d.Title != "Parallel history" || left.X != right.X || left.Y == right.Y {
		t.Fatalf("parallel commits did not share a column: %+v %+v", left, right)
	}
	for _, e := range d.Elements {
		switch e.Style.Class {
		case "pele-lane", "pele-branch", "pele-branch-label", "pele-commit-label":
			t.Fatalf("hidden label or lane emitted: %+v", e)
		}
	}
	if svg, err := scene.SVG(d, scene.SVGOptions{Type: "gitGraph"}); err != nil || !strings.Contains(svg, ">v2<") {
		t.Fatalf("visible tag is missing or SVG failed: %v", err)
	}
}

func TestGitTextAndDeterministicIDs(t *testing.T) {
	const input = `gitGraph:
 accTitle: History
 accDescr { One
   Two }
 commit "Message with \"quotes\""
 branch 'feature/main'
 commit id:"fix <Button> #35;1 %% rest" tag:"<b>v1</b>"
`
	m := readHistory(t, input)
	if id := m.commits[0].id; !regexp.MustCompile(`^0-[0-9a-f]{7}$`).MatchString(id) || id != readHistory(t, input).commits[0].id {
		t.Fatalf("unstable or invalid generated ID: %s", id)
	}
	if m.commits[0].message != `Message with "quotes"` {
		t.Fatalf("message = %q", m.commits[0].message)
	}
	d, err := m.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "History" || d.Description != "One\nTwo" {
		t.Fatalf("missing accessibility metadata: %q %q", d.Title, d.Description)
	}
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "gitGraph"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(svg, ">fix &lt;Button&gt; #1 %% rest<") || !strings.Contains(svg, ">&lt;b&gt;v1&lt;/b&gt;<") {
		t.Fatal("commit ID or tag was not emitted as text")
	}
}

func TestGitInvalidInput(t *testing.T) {
	for _, test := range []struct {
		input, code string
		line        int
	}{
		{"gitGraph RL:", syntax.CodeSyntax, 1},
		{"gitGraph TB", syntax.CodeSyntax, 1},
		{"gitGraph\n  reset main", syntax.CodeSyntax, 2},
		{"gitGraph\n  commit type:other", syntax.CodeSyntax, 2},
		{"gitGraph\n  commit id:noquotes", syntax.CodeSyntax, 2},
		{"gitGraph\n  commit elsewhere:\"a\"", syntax.CodeSyntax, 2},
		{"gitGraph\n  branch test order:-1", syntax.CodeSyntax, 2},
		{"gitGraph\n  branch main", syntax.CodeSemantic, 2},
		{"gitGraph\n  checkout no-branch", syntax.CodeSemantic, 2},
		{"gitGraph\n  commit\n  merge main", syntax.CodeSemantic, 3},
		{"gitGraph\n  commit\n  branch b\n  merge main", syntax.CodeSemantic, 4},
		{"gitGraph\n  commit\n  cherry-pick id:\"missing\"", syntax.CodeSemantic, 3},
		{"gitGraph\n  commit id:\"a\"\n  branch b\n  commit id:\"b\"\n  switch main\n  merge b id:\"m\"\n  switch b\n  cherry-pick id:\"m\"", syntax.CodeSemantic, 8},
		{"gitGraph\n  commit\n  commit\n  commit", syntax.CodeLimit, 4},
	} {
		t.Run(test.input, func(t *testing.T) {
			in, err := syntax.Prepare(test.input, 0, 1, nil)
			if err != nil {
				t.Fatal(err)
			}
			if test.code != syntax.CodeLimit {
				in.MaxEdges = syntax.DefaultMaxEdges
			}
			_, err = Parse(in)
			var diagnostic *syntax.Error
			if !errors.As(err, &diagnostic) || diagnostic.Code != test.code || diagnostic.Line != test.line || diagnostic.Column < 1 {
				t.Fatalf("error = %+v, want %s on line %d", err, test.code, test.line)
			}
		})
	}
}

func commitByID(t *testing.T, d scene.Drawing, id string) scene.Element {
	t.Helper()
	for _, e := range d.Elements {
		if e.Style.ID == id && strings.HasPrefix(e.Style.Class, "pele-commit ") {
			return e
		}
	}
	t.Fatalf("no commit with ID %q", id)
	return scene.Element{}
}

func center(e scene.Element) scene.Point {
	if e.Kind == "rect" {
		return scene.Point{X: e.X + e.W/2, Y: e.Y + e.H/2}
	}
	return scene.Point{X: e.X, Y: e.Y}
}
