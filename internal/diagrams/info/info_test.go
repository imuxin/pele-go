package info

import (
	"errors"
	"reflect"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestDocumentedInfoExamples(t *testing.T) {
	// These forms are in pele/tests/corpus/info-docs.json and the Mermaid info spec.
	var plain scene.Drawing
	for i, source := range []string{"info\n", "info showInfo\n", "info\nshowInfo\n"} {
		in, err := syntax.Prepare(source, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		model, err := Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		d, err := model.Layout(scene.Options{})
		if err != nil || len(d.Elements) != 1 || d.Elements[0].Text != "Pele v1.13.0" || d.Width >= 200 || d.Height >= 60 {
			t.Fatalf("version card for %q: %+v, %v", source, d, err)
		}
		if i == 0 {
			plain = d
		} else if !reflect.DeepEqual(d, plain) {
			t.Errorf("%q drew a different version card", source)
		}
	}
}

func TestInfoShowInfoMustPrecedeMetadata(t *testing.T) {
	in, err := syntax.Prepare("info\ntitle A\n  showInfo", 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse(in)
	var diagnostic *syntax.Error
	if !errors.As(err, &diagnostic) || diagnostic.Line != 3 || diagnostic.Column != 3 {
		t.Fatalf("expected syntax error at line 3, column 3, got %v", err)
	}
}
