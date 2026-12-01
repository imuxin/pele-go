package packet

import (
	"errors"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestPacketWidthFollowsBitsAcrossRows(t *testing.T) {
	const source = `---
config:
  packet:
    bitsPerRow: 8
    bitWidth: 20
    paddingX: 0
    bitOrder: descending
  themeVariables:
    packet:
      startByteColor: red
---
packet-beta
accTitle: Packet name
title Frame
+3: 'Head'
3-12: "Body"
+2: "Tail"
15: "Flag"
`
	d := drawModel(t, parseSource(t, source), scene.Options{})
	boxes := make(map[string]scene.Element)
	var title, start, end scene.Element
	bodyLabels := 0
	for _, e := range d.Elements {
		if e.Kind == "rect" {
			boxes[e.Style.ID] = e
		}
		switch e.Text {
		case "Body":
			bodyLabels++
		case "Frame":
			title = e
		case "0":
			start = e
		case "2":
			end = e
		}
	}
	first, head, next, tail, flag := boxes["3-7"], boxes["0-2"], boxes["8-12"], boxes["13-14"], boxes["15-15"]
	if len(boxes) != 5 || first.W != 100 || next.W != 100 || head.W != 60 || tail.W != 40 || flag.W != 20 {
		t.Fatalf("wrong widths for inclusive bit spans: %+v", boxes)
	}
	if first.Y != head.Y || next.Y <= first.Y+first.H || flag.Y != next.Y || !(flag.X < tail.X && tail.X < next.X) || head.X <= first.X {
		t.Errorf("fields do not form two descending rows: %+v", boxes)
	}
	if start.X <= end.X || start.Style.Fill != "red" || start.Anchor != "end" || start.Y >= head.Y {
		t.Errorf("bit labels are not mirrored above the field: start %+v, end %+v", start, end)
	}
	if bodyLabels != 2 || d.Title != "Packet name" || title.Y <= next.Y+next.H {
		t.Errorf("missing repeated body label, accessible name or bottom title: %d, %q, %+v", bodyLabels, d.Title, title)
	}
}

func TestHiddenBitsUseLessHeight(t *testing.T) {
	const source = "packet\n0-31: \"Data\"\n"
	shown := drawModel(t, parseSource(t, source), scene.Options{})
	hidden := drawModel(t, parseSource(t, "---\nconfig:\n  packet:\n    showBits: false\n---\n"+source), scene.Options{})
	if shown.Width != hidden.Width || hidden.Height >= shown.Height {
		t.Errorf("hiding bit labels should only reduce height: %g × %g / %g × %g", shown.Width, shown.Height, hidden.Width, hidden.Height)
	}
	for _, e := range hidden.Elements {
		if e.Style.Class == "pele-packet-bit" {
			t.Errorf("hidden diagram contains bit label %q", e.Text)
		}
	}
}

func TestPacketDiagnosticsKeepOriginalLocation(t *testing.T) {
	for _, tc := range []struct {
		row, code string
		column    int
	}{
		{`  18-20: "gap"`, syntax.CodeSemantic, 3},
		{`  16-12: "reversed"`, syntax.CodeSemantic, 3},
		{`  +0: "empty"`, syntax.CodeSemantic, 3},
		{`  +320001: "oversized"`, syntax.CodeLimit, 3},
		{`  16: unquoted`, syntax.CodeSyntax, 7},
	} {
		t.Run(tc.row, func(t *testing.T) {
			in, err := syntax.Prepare("---\ntitle: Packet\n---\npacket\n+16: 'first'\n%% comment\n"+tc.row, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(in)
			var diagnostic *syntax.Error
			if !errors.As(err, &diagnostic) || diagnostic.Code != tc.code || diagnostic.Line != 7 || diagnostic.Column != tc.column {
				t.Fatalf("got %v, want %s error at 7:%d", err, tc.code, tc.column)
			}
		})
	}
}
