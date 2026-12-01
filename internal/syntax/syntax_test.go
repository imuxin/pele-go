package syntax

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDetectAliases(t *testing.T) {
	cases := []struct {
		kind, mermaidType string
		headers           []string
	}{
		{"flowchart", "flowchart-elk", []string{"flowchart-elk LR"}},
		{"flowchart", "flowchart-v2", []string{"graph LR;A-->B", "flowchart TB"}},
		{"mindmap", "mindmap", []string{"mindmap"}},
		{"architecture", "architecture", []string{"architecture", "architecture-beta"}},
		{"agentflow", "agentflow", []string{"agentflow-beta LR"}},
		{"c4", "c4", []string{"C4Context", "C4Container", "C4Component", "C4Dynamic", "C4Deployment"}},
		{"kanban", "kanban", []string{"kanban"}},
		{"class", "classDiagram", []string{"classDiagram", "classDiagram-v2"}},
		{"er", "er", []string{"erDiagram"}},
		{"gantt", "gantt", []string{"gantt"}},
		{"info", "info", []string{"info", "info showInfo"}},
		{"pie", "pie", []string{"pie showData title Pets"}},
		{"requirement", "requirement", []string{"requirement", "requirementDiagram"}},
		{"sequence", "sequence", []string{"sequenceDiagram"}},
		{"swimlane", "swimlane", []string{"swimlane-beta TB"}},
		{"timeline", "timeline", []string{"timeline TD"}},
		{"gitGraph", "gitGraph", []string{"gitGraph", "gitGraph:", "gitGraph BT:"}},
		{"state", "stateDiagram", []string{"stateDiagram", "stateDiagram-v2"}},
		{"journey", "journey", []string{"journey"}},
		{"quadrantChart", "quadrantChart", []string{"quadrantChart"}},
		{"sankey", "sankey", []string{"sankey", "sankey-beta"}},
		{"packet", "packet", []string{"packet", "packet-beta"}},
		{"xychart", "xychart", []string{"xychart", "xychart-beta"}},
		{"block", "block", []string{"block", "block-beta"}},
		{"eventmodeling", "eventmodeling", []string{"eventmodeling"}},
		{"treeView", "treeView", []string{"treeView-beta"}},
		{"radar", "radar", []string{"radar-beta"}},
		{"ishikawa", "ishikawa", []string{"ishikawa", "ISHIKAWA-BETA"}},
		{"treemap", "treemap", []string{"treemap", "treemap-beta"}},
		{"railroad", "railroad", []string{"RAILROAD-BETA"}},
		{"railroad", "railroadEbnf", []string{"RAILROAD-EBNF-BETA"}},
		{"railroad", "railroadAbnf", []string{"RAILROAD-ABNF-BETA"}},
		{"railroad", "railroadPeg", []string{"RAILROAD-PEG-BETA"}},
		{"venn", "venn", []string{"venn-beta"}},
		{"wardley", "wardley", []string{"WARDLEY-BETA"}},
		{"cynefin", "cynefin", []string{"cynefin-beta", "cynefin-beta:"}},
		{"usecase", "usecase", []string{"usecase-beta", "usecase-beta\u00a0tail"}},
	}
	kinds := make(map[string]bool)
	for _, tc := range cases {
		for _, header := range tc.headers {
			t.Run(header, func(t *testing.T) {
				kind, mermaidType := Detect("\ufeff\r\n  %% graph LR\r\n   " + header + "\r\n  body")
				if kind != tc.kind || mermaidType != tc.mermaidType {
					t.Fatalf("Detect = (%q, %q), want (%q, %q)", kind, mermaidType, tc.kind, tc.mermaidType)
				}
				kinds[kind] = true
			})
		}
	}
	if len(kinds) != 33 {
		t.Fatalf("covered %d diagram kinds, want 33", len(kinds))
	}

	for _, header := range []string{"Flowchart LR", "agentflow-betata", "swimlane-betas", "ishikawaX", "cynefin-betaX", "usecase-beta:", "unknown\nflowchart TD"} {
		if kind, mermaidType := Detect(header); kind != "" || mermaidType != "" {
			t.Errorf("Detect(%q) = (%q, %q), want no match", header, kind, mermaidType)
		}
	}
}

func TestPrepareKeepsHeaderAndPhysicalBody(t *testing.T) {
	source := strings.Join([]string{
		"\ufeff", "  %% leading comment", "  ---", "  title: 'Plan #1'", "  config:", "    pie:", "      showData: true", "  ---",
		" %%{init: {'pie': {'radius': 7}}}%%", "\tpie showData title Pets  ", " \t\"Dogs\": 2  ", "   %% body comment", "", "  \"Other %% values\": 1", "",
	}, "\r\n")
	in, err := Prepare(source, 0, 27, nil)
	if err != nil {
		t.Fatal(err)
	}
	if in.Type != "pie" || in.MermaidType != "pie" || in.HeaderLine != 10 || in.Header != "\tpie showData title Pets  " || in.Title != "Plan #1" || in.MaxEdges != 27 {
		t.Fatalf("unexpected input: %#v", in)
	}
	wantLines := []Line{{11, " \t\"Dogs\": 2  "}, {13, ""}, {14, "  \"Other %% values\": 1"}}
	if !reflect.DeepEqual(in.Lines, wantLines) {
		t.Errorf("body = %#v, want %#v", in.Lines, wantLines)
	}
	wantConfig := map[string]any{"pie": map[string]any{"showData": true, "radius": float64(7)}}
	if !reflect.DeepEqual(in.Config, wantConfig) {
		t.Errorf("config = %#v, want %#v", in.Config, wantConfig)
	}
	if kind, mermaidType := Detect(source); kind != in.Type || mermaidType != in.MermaidType {
		t.Errorf("Detect = (%q, %q), Prepare = (%q, %q)", kind, mermaidType, in.Type, in.MermaidType)
	}
}

func TestPrepareKeepsHeaderStatements(t *testing.T) {
	for _, header := range []string{"graph LR;A-->B", "gitGraph LR:", "gitGraph:", "info showInfo", "pie showData title Pets;More"} {
		t.Run(header, func(t *testing.T) {
			in, err := Prepare(header+"\r\tmore;with#59;punctuation %% inline", 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			if in.Header != header || in.HeaderLine != 1 || in.MaxEdges != DefaultMaxEdges || len(in.Lines) != 1 || in.Lines[0] != (Line{2, "\tmore;with#59;punctuation %% inline"}) {
				t.Errorf("unexpected input: %#v", in)
			}
		})
	}
	for _, kind := range []string{"agentflow-beta", "eventmodeling"} {
		in, err := Prepare(kind+"\n  %% content\n", 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(in.Lines, []Line{{2, "  %% content"}}) {
			t.Errorf("%s body = %#v, want comment for the grammar", kind, in.Lines)
		}
	}
}

func TestPrepareConfigPrecedenceAndOwnership(t *testing.T) {
	base := map[string]any{
		"pie": map[string]any{
			"style": map[string]any{"base": true, "color": "base"},
			"list":  []any{true, false},
		},
		"gantt": map[string]any{"displayMode": "small", "useWidth": 400},
		"array": []any{map[string]any{"original": true}},
	}
	source := `---
config:
  pie: { style: {color: yaml, fromYAML: yes}, list: [1, 2] }
  gantt: { displayMode: front }
  prototype: null
  other: null
  wrap: false
  replace: {old: true}
displayMode: compact
---
%%{init: {'pie': {'style': {'color': 'first'}, 'list': [3]}, 'replace': true}}%%
%%{wrap}%%
pie
  "one": 1
%%{initialize: {"pie": {"style": {"color": "O'Connor", "fromInit": true}, "list": [4, {"x": true}]}}}%%`
	in, err := Prepare(source, 0, 0, base)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"pie": map[string]any{
			"style": map[string]any{"base": true, "color": "O'Connor", "fromYAML": "yes", "fromInit": true},
			"list":  []any{float64(4), map[string]any{"x": true}},
		},
		"gantt":   map[string]any{"displayMode": "compact", "useWidth": 400},
		"array":   []any{map[string]any{"original": true}},
		"other":   nil,
		"wrap":    true,
		"replace": true,
	}
	if !reflect.DeepEqual(in.Config, want) {
		t.Fatalf("config = %#v, want %#v", in.Config, want)
	}
	baseStyle := base["pie"].(map[string]any)["style"].(map[string]any)
	if !reflect.DeepEqual(baseStyle, map[string]any{"base": true, "color": "base"}) {
		t.Fatalf("Prepare mutated the caller's style: %#v", baseStyle)
	}
	in.Config["pie"].(map[string]any)["style"].(map[string]any)["base"] = false
	in.Config["array"].([]any)[0].(map[string]any)["original"] = false
	if baseStyle["base"] != true || base["array"].([]any)[0].(map[string]any)["original"] != true {
		t.Fatalf("prepared config aliases the caller's containers: %#v", base)
	}
}

func TestPrepareDirectivesPreserveSurroundingText(t *testing.T) {
	source := `%% preceding comment %%{init: {"commented": true}}%%
%%{wrap}%% sequenceDiagram
  A->>B: ping %%{initialize:
    {'sequence': {'note': 'it\'s "quoted"'}}
}%%   B->>A: pong
  Note right of A: "%%{wrap}%%"
%%{unknown}%%
%%{init: {invalid: true}}%%
%%{wrap}%%%%{init: {"last": 1, "wrap": false}}%%
`
	in, err := Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if in.HeaderLine != 2 || in.Header != strings.Repeat(" ", len("%%{wrap}%% "))+"sequenceDiagram" {
		t.Errorf("header %d = %q", in.HeaderLine, in.Header)
	}
	wantLines := []Line{{3, "  A->>B: ping "}, {5, "      B->>A: pong"}, {6, `  Note right of A: "%%{wrap}%%"`}}
	if !reflect.DeepEqual(in.Lines, wantLines) {
		t.Errorf("body = %#v, want %#v", in.Lines, wantLines)
	}
	wantConfig := map[string]any{"wrap": false, "last": float64(1), "sequence": map[string]any{"note": `it's "quoted"`}}
	if !reflect.DeepEqual(in.Config, wantConfig) {
		t.Errorf("config = %#v, want %#v", in.Config, wantConfig)
	}
}

func TestPrepareSourceLimit(t *testing.T) {
	const source = "pie title 😊"
	if _, err := Prepare(source, 12, 0, nil); err != nil {
		t.Fatalf("exact UTF-16 limit: %v", err)
	}
	for _, tc := range []struct {
		source string
		limit  int
	}{
		{source, 11},
		{"\ufeff%% comment\r\n" + source, 12},
		{"graph TD\n%% " + strings.Repeat(" ", DefaultSourceLimit), 0},
	} {
		_, err := Prepare(tc.source, tc.limit, 0, nil)
		var diag *Error
		if !errors.As(err, &diag) || diag.Code != CodeLimit || diag.Line != 0 || diag.Column != 0 {
			t.Fatalf("source limit error = %#v (%v)", diag, err)
		}
	}
}

func TestPrepareErrorLocations(t *testing.T) {
	cases := []struct {
		name, source, code, snippet string
		line, column                int
	}{
		{"unknown", "\ufeff\r\n---\r\ntitle: title\r\n---\r\n\t mystery\r\npie", CodeUnsupportedDiagram, "\t mystery\n\t-^", 5, 3},
		{"empty", "\n  %% comment\n", CodeUnsupportedDiagram, "", 0, 0},
		{"missing fence", "\n  ---\n  config: {}\n", CodeSyntax, "  ---\n--^", 2, 3},
		{"flow comma", "\n  ---\n  config:\n    a: [1,, 2]\n  ---\ngraph TD", CodeSyntax, "    a: [1,, 2]\n----------^", 4, 11},
		{"directive", "graph TD\n  %%{init: {}", CodeSyntax, "  %%{init: {}\n--^", 2, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Prepare(tc.source, 0, 0, nil)
			var diag *Error
			if !errors.As(err, &diag) || diag.Code != tc.code || diag.Line != tc.line || diag.Column != tc.column || diag.Snippet != tc.snippet || diag.Message == "" {
				t.Fatalf("unexpected diagnostic: %#v (%v)", diag, err)
			}
			if kind, mermaidType := Detect(tc.source); kind != "" || mermaidType != "" {
				t.Errorf("Detect = (%q, %q), want no match", kind, mermaidType)
			}
		})
	}
}

func TestAt(t *testing.T) {
	var diag *Error
	err := At(Line{9, "\t😊x"}, 3, "Expected an edge.")
	if !errors.As(err, &diag) || diag.Code != CodeSyntax || diag.Line != 9 || diag.Column != 3 || diag.Snippet != "\t😊x\n\t-^" {
		t.Fatalf("At = %#v (%v)", diag, err)
	}
	if !strings.Contains(err.Error(), "line 9, column 3") || diag.Message != "Expected an edge." {
		t.Errorf("incorrect diagnostic text: %#v (%v)", diag, err)
	}
}

func TestDecodeEntities(t *testing.T) {
	const raw = `#35; #quot; #lbrack; #semi; &check; &cross; &amp; &#128; &#X1f680; &amp;gt; #abcdef; #0; &#xD800; #1114112; &#amp; &notARealEntity;`
	const want = "# \" [ ; ✓ ✗ & \u0080 🚀 &gt; #abcdef; #0; &#xD800; #1114112; &#amp; &notARealEntity;"
	if got := DecodeEntities(raw); got != want {
		t.Errorf("DecodeEntities = %q, want %q", got, want)
	}
}
