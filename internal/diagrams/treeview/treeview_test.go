package treeview

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestTreeTopologyAndDecorations(t *testing.T) {
	const metadata = `---
title: Project tree
config:
  treeView:
    rowIndent: 40
    lineThickness: 3
    showIcons: true
    defaultIconPack: material
    filenameIcons:
      Dockerfile: docker
    extensionIcons:
      ts: typescript
      txt: none
  themeVariables:
    treeView:
      labelFontSize: 20px
      labelColor: '#FF0000'
      lineColor: '#00FF00'
---
treeView-beta
accTitle: Project files
accDescr {
  A nested project
  with sources
}
`
	const boxes = `project/
┣━━ src/
┃   ┣━━ App.tsx :::highlight icon(logos:react) ## main component
┃   ┗━━ index.ts ## entry point
┣━━ Dockerfile
┗━━ notes.txt`
	const spaces = `project/
  src/
    App.tsx :::highlight icon(logos:react) ## main component
    index.ts ## entry point
  Dockerfile
  notes.txt`
	m := parseTest(t, metadata+boxes)
	wantParents := []int{-1, 0, 1, 1, 0, 0}
	if len(m.entries) != len(wantParents) {
		t.Fatalf("wrong number of files and folders: %+v", m.entries)
	}
	for i, n := range m.entries {
		if n.parent != wantParents[i] || n.directory != (i < 2) {
			t.Errorf("wrong parent or file type at %d: %+v", i, n)
		}
	}
	d := drawTest(t, m, 0)
	indent := drawTest(t, parseTest(t, metadata+spaces), 0)
	if !reflect.DeepEqual(d, indent) {
		t.Fatal("heavy box drawing and indentation must produce the same layout")
	}
	if d.Title != "Project files" || d.Description != "A nested project\nwith sources" {
		t.Fatalf("accessibility metadata was not applied: %q, %q", d.Title, d.Description)
	}
	labels := make(map[string]scene.Element)
	icons := make(map[string]scene.Element)
	var guides []scene.Element
	var highlight scene.Element
	for _, e := range d.Elements {
		switch {
		case e.Kind == "text":
			labels[e.Text] = e
		case e.Style.Class == "pele-icon":
			icons[e.Style.ID] = e
		case e.Style.Class == "pele-tree-guides":
			guides = append(guides, e)
		case e.Style.Class == "pele-tree-highlight":
			highlight = e
		}
	}
	parent, child, sibling := labels["src/"], labels["App.tsx"], labels["Dockerfile"]
	if parent.Style.Fill != "#FF0000" || child.Size != 20 || !(parent.X < child.X && child.X > sibling.X && parent.Y < child.Y && child.Y < sibling.Y) {
		t.Fatalf("wrong tree indentation or theme: %+v, %+v, %+v", parent, child, sibling)
	}
	if highlight.Kind != "rect" || highlight.Y >= child.Y || highlight.Y+highlight.H < child.Y || !strings.Contains(child.Style.Class, "highlight") {
		t.Fatal("highlight is not behind its entry")
	}
	if len(icons) != 4 || icons["logos:react"].Kind != "polygon" || icons["material:docker"].Kind != "polygon" || icons["material:typescript"].Kind != "polygon" || icons[builtinPack+":folder"].Kind != "polygon" {
		t.Fatalf("unexpected icon inventory: %+v", icons)
	}
	if len(guides) != 5 || guides[0].Style.Width != 3 || guides[0].Style.Stroke != "#00FF00" {
		t.Fatalf("wrong tree connector inventory or theme: %+v", guides)
	}
	// The two files under src share its guide. Their parent's guide is a level farther left.
	if guides[2].Points[0].X <= guides[4].Points[0].X || guides[1].Points[0].X != guides[2].Points[0].X || len(guides[2].Points) != 3 || len(guides[4].Points) != 3 {
		t.Fatalf("nested directory does not have its own connected guide: %+v", guides)
	}
	if main, entry := labels["main component"], labels["entry point"]; main.Kind != "text" || main.X != entry.X || main.Y != child.Y {
		t.Fatalf("descriptions should align in a separate column: %+v, %+v", main, entry)
	}
}

func TestQuotedMultilineName(t *testing.T) {
	m := parseTest(t, "treeView-beta\n  src/\n    \"line one\n line two.ts\" ## x <br> y\n    next.ts")
	d := drawTest(t, m, 0)
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "treeView"})
	if err != nil || !strings.Contains(svg, ">line one</tspan>") || !strings.Contains(svg, "> line two.ts</tspan>") || !strings.Contains(svg, ">x &lt;br&gt; y<") || m.entries[2].parent != 0 {
		t.Fatalf("quoted multiline name or literal description failed: %v\n%s", err, svg)
	}
}

func TestDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		body        string
		row, column int
	}{
		{"│\n├── src/\n│\n│   └── \"a", 8, 9},
		{"└─ \"ok\"\t\"bad", 5, 9},
		{"├── a\n   b", 6, 4},
		{"  App.tsx ::unknown", 5, 11},
		{"  :::x", 5, 3},
		{"  App.tsx icon(logos:react", 5, 11},
	} {
		source := "---\ntitle: Files\n---\ntreeView-beta\n" + tc.body
		in, err := syntax.Prepare(source, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Parse(in)
		var diag *syntax.Error
		want := strings.Split(source, "\n")[tc.row-1]
		if !errors.As(err, &diag) || diag.Line != tc.row || diag.Column != tc.column || diag.Code != syntax.CodeSyntax || !strings.HasPrefix(diag.Snippet, want+"\n") {
			t.Errorf("expected syntax error on %d:%d (%q), got %+v", tc.row, tc.column, want, err)
		}
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/treeview-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []string
	if err := json.Unmarshal(data, &examples); err != nil || len(examples) != 13 {
		t.Fatalf("read tree view corpus: %d examples, %v", len(examples), err)
	}
	labels := []string{"src/", "App.tsx", "renderer.ts", "index.js", "runtime configuration", "index.js", "notes.txt", "App.tsx", "index.js", "my-project/", "mermaid", "🚀 rocket-app/", "packages"}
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
				svg, err := scene.SVG(d, scene.SVGOptions{Type: "treeView"})
				if err != nil {
					t.Fatal(err)
				}
				var doc struct {
					XMLName xml.Name `xml:"svg"`
					Guide   []string `xml:"polyline"`
				}
				if err := xml.Unmarshal([]byte(svg), &doc); err != nil || doc.XMLName.Space != "http://www.w3.org/2000/svg" {
					t.Fatalf("invalid SVG: %v", err)
				}
				if len(doc.Guide) == 0 || !strings.Contains(svg, ">"+labels[i]+"<") {
					t.Errorf("missing guide or visible label %q at width %g", labels[i], width)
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

func parseTest(t *testing.T, source string) *tree {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(*tree)
}

func drawTest(t *testing.T, m scene.Model, width float64) scene.Drawing {
	t.Helper()
	d, err := m.Layout(scene.Options{MaxWidth: width})
	if err != nil {
		t.Fatal(err)
	}
	return d
}
