package syntax

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestYAMLScalarsAndCollections(t *testing.T) {
	source := `---
title: >-
  A folded
  title

  second paragraph
config:
  truth: TRUE
  no: false
  unset: ~
  numbers: [0x1f, 0o17, 0b101, -12, 1e3, .5, "12"]
  quoted: 'it''s # text'
  unicode: "a\x21\u03bb\U0001F680"
  date: 2024-01-01
  plain: https://example.test/#fragment # this comment is ignored
  long: a plain value
    across lines
  matrix:
  - name: A
    flags: [true, null, {color: '#f00'}]
  - - b
    - c
  - # null array entry
  flow: {
    "no-space":7,
    url: https://example.test/#fragment,
    multiline: "one
      two",
    # between fields
    empty: [[], {},],
  }
  literal: |+
    # this is content
      extra indentation

  foldIndent: >-
    before
      extra indentation
    after
  explicit: |2-
    first
      second
  special: [-.inf, .NaN]
---
graph TD`
	in, err := Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if in.Title != "A folded title\nsecond paragraph" {
		t.Errorf("title = %q", in.Title)
	}
	special := in.Config["special"].([]any)
	if !math.IsInf(special[0].(float64), -1) || !math.IsNaN(special[1].(float64)) {
		t.Errorf("special floating-point values = %#v", special)
	}
	delete(in.Config, "special")
	want := map[string]any{
		"truth":   true,
		"no":      false,
		"unset":   nil,
		"numbers": []any{float64(31), float64(15), float64(5), float64(-12), float64(1000), 0.5, "12"},
		"quoted":  "it's # text",
		"unicode": "a!λ🚀",
		"date":    "2024-01-01",
		"plain":   "https://example.test/#fragment",
		"long":    "a plain value across lines",
		"matrix": []any{
			map[string]any{"name": "A", "flags": []any{true, nil, map[string]any{"color": "#f00"}}},
			[]any{"b", "c"},
			nil,
		},
		"flow": map[string]any{
			"no-space":  float64(7),
			"url":       "https://example.test/#fragment",
			"multiline": "one two",
			"empty":     []any{[]any{}, map[string]any{}},
		},
		"literal":    "# this is content\n  extra indentation\n\n",
		"foldIndent": "before\n  extra indentation\nafter",
		"explicit":   "first\n  second",
	}
	if !reflect.DeepEqual(in.Config, want) {
		t.Errorf("config = %#v, want %#v", in.Config, want)
	}
}

func TestYAMLRootAndContinuation(t *testing.T) {
	source := `---
{ title: "Quoted title", config: {
    "key with spaces": "CSS: \
      .one { fill: #f00; }\
      .two { fill: #0f0; }",
    'a:b': 12,
  } }
---
info`
	in, err := Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	const css = "CSS: .one { fill: #f00; }.two { fill: #0f0; }"
	if in.Title != "Quoted title" || !reflect.DeepEqual(in.Config, map[string]any{"key with spaces": css, "a:b": float64(12)}) {
		t.Errorf("unexpected input: %#v", in)
	}
	for _, metadata := range []string{"", "[ignored, collection]", "arbitrary scalar", "# just a comment"} {
		in, err := Prepare("---\n"+metadata+"\n---\ngantt\n", 0, 0, nil)
		if err != nil || in.Title != "" || len(in.Config) != 0 {
			t.Errorf("metadata %q produced %#v (%v)", metadata, in, err)
		}
	}
}

func TestYAMLDiagnostics(t *testing.T) {
	cases := []struct {
		name, yaml, message string
		line, column        int
	}{
		{"false indentation", "config:\n  a: value\n    child: 3", "collection after a scalar", 4, 5},
		{"tab indentation", "config:\n\tvalue: 2", "indentation uses spaces", 3, 1},
		{"escape", "config:\n  p: \"α\\q\"", "escape sequence", 3, 8},
		{"open collection", "config: [\n  2,", "Unterminated YAML flow sequence", 3, 5},
		{"nesting limit", "config: " + strings.Repeat("[", maxYAMLDepth+2) + strings.Repeat("]", maxYAMLDepth+2), "nesting is too deep", 2, maxYAMLDepth + 9},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Prepare("---\n"+tc.yaml+"\n---\ninfo", 0, 0, nil)
			var diag *Error
			if !errors.As(err, &diag) || diag.Code != CodeSyntax || diag.Line != tc.line || diag.Column != tc.column || !strings.Contains(diag.Message, tc.message) {
				t.Fatalf("diagnostic = %#v (%v)", diag, err)
			}
		})
	}
}
