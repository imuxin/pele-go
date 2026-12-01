package flowchart

import (
	"encoding/xml"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestAccessibilityLineEntities(t *testing.T) {
	const source = `flowchart LR; A[Start]; accTitle: 中文 #amp; &#x2605; &lt; &semi; ; Ghost --> Other %% inline
  %% This comment is outside the metadata.
  B[Middle]; C[End]
  accDescr: 路线 #9829; &#9829; #amp;lt; #35; &quot; ; detail`
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	drawing, err := parsed.Layout(scene.Options{})
	if err != nil {
		t.Fatal(err)
	}
	svg, err := scene.SVG(drawing, scene.SVGOptions{Type: in.Type})
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		XMLName     xml.Name `xml:"svg"`
		Title       string   `xml:"title"`
		Description string   `xml:"desc"`
		Labels      []string `xml:"text"`
	}
	if err := xml.Unmarshal([]byte(svg), &document); err != nil {
		t.Fatal(err)
	}
	if want := "中文 & ★ < ; ; Ghost --> Other %% inline"; document.Title != want {
		t.Errorf("title = %q, want %q", document.Title, want)
	}
	if want := `路线 ♥ ♥ &lt; # " ; detail`; document.Description != want {
		t.Errorf("description = %q, want %q", document.Description, want)
	}
	slices.Sort(document.Labels)
	if want := []string{"End", "Middle", "Start"}; !slices.Equal(document.Labels, want) {
		t.Errorf("visible labels = %q, want %q", document.Labels, want)
	}
}

func TestAccessibilityLinePreservesOriginalErrorPosition(t *testing.T) {
	const line = "  甲 --> 乙; 乙 --> --> 丙"
	source := "---\r\ntitle: Front matter\r\n---\r\nflowchart LR\r\n" +
		"  accDescr: 中文 #amp; &lt; ; 文字\r\n  %% comment\r\n" + line
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse(in)
	var diagnostic *syntax.Error
	if !errors.As(err, &diagnostic) || diagnostic.Code != syntax.CodeSyntax || diagnostic.Line != 7 || diagnostic.Column != 18 ||
		diagnostic.Snippet != line+"\n"+strings.Repeat("-", 17)+"^" {
		t.Fatalf("expected a syntax error on line 7, column 18 of the original source, got %#v (%v)", diagnostic, err)
	}
}
