package railroad

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestNotations(t *testing.T) {
	for _, tc := range []struct {
		name, source, detail, count string
	}{
		{"native", `railroad-beta
/* constructors */
start = sequence(terminal('lead'), choice(nonterminal('target'), terminal('other')),
    optional(terminal('maybe')), zeroOrMore(terminal('again')), special('any')) ;
target = oneOrMore(terminal('last')) ;`, "? any ?", ""},
		{"ebnf", `railroad-ebnf-beta
(* ISO comment *)
start ::= 'lead', (target | "other"), [ "maybe" ], { "again" }, ? any ? ;
target = 'last'+ - "excluded" ;`, "? any ?", ""},
		{"abnf", `railroad-abnf-beta
start = "lead" (target / "other") [ "maybe" ]
    2*4"again" %x30-39 ;
target = %d65.66 ; this line continues the rule
    *1"last" ;`, "%x30-39", "2–4×"},
		{"peg", `railroad-peg-beta
start <- 'lead' (target / "other") "maybe"? "again"* # trailing comment
    &target !"excluded" . ;
target <- "last"+ ;`, "? &target ?", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			drawing := layout(t, parse(t, tc.source), 0)
			checkGeometry(t, drawing)
			var names []string
			for _, e := range drawing.Elements {
				if e.Style.Class == "pele-rule-name" {
					names = append(names, e.Text)
				}
			}
			if !reflect.DeepEqual(names, []string{"start", "target"}) {
				t.Fatalf("rule order = %q", names)
			}
			lead, main, alternate := nodeBox(t, drawing, "lead"), nodeBox(t, drawing, "target"), nodeBox(t, drawing, "other")
			if !strings.Contains(lead.Style.Class, "pele-terminal") || lead.R != lead.H/2 || main.Style.ID != "target" || main.R == main.H/2 {
				t.Errorf("wrong terminal or reference shape: %+v, %+v", lead, main)
			}
			if lead.Y != main.Y || lead.X+lead.W >= main.X || alternate.Y < main.Y+main.H || centerX(alternate) != centerX(main) {
				t.Errorf("alternative is not centered below a horizontal sequence: %+v, %+v, %+v", lead, main, alternate)
			}
			branchY := alternate.Y + alternate.H/2
			if !connected(drawing, alternate.X, branchY) || !connected(drawing, alternate.X+alternate.W, branchY) {
				t.Error("alternative must have both an entry and an exit track")
			}
			if maybe := nodeBox(t, drawing, "maybe"); !detour(drawing, maybe, true) {
				t.Error("optional node has no bypass above its box")
			}
			if again := nodeBox(t, drawing, "again"); !detour(drawing, again, false) || !hasArrow(drawing, false) {
				t.Error("repeated node has no leftward loop below its box")
			}
			detail := nodeBox(t, drawing, tc.detail)
			if tc.name != "abnf" && !reflect.DeepEqual(detail.Style.Dash, []float64{4, 3}) {
				t.Errorf("special node has no dashed border: %+v", detail)
			}
			if tc.count != "" && !containsLabel(drawing, tc.count) {
				t.Errorf("missing repeat count %q", tc.count)
			}
		})
	}
}

func TestDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, source, mermaidType, message string
		line, column                       int
	}{
		{"native rune column", "\ufeff---\r\ntitle: Front\r\n---\r\n  railroad-beta\r\n  %% ignored\r\n\tr = terminal(\"猫\") @", "railroad", "Unexpected character", 6, 20},
		{"native string", "railroad-beta\nr = terminal(\"unclosed) ;", "railroad", "Unterminated quoted string", 2, 14},
		{"native argument", "railroad-beta\nr = optional(terminal('a'), terminal('b'));", "railroad", `Expected ")"`, 2, 27},
		{"native EOF", "railroad-beta\nr = terminal(\"a\")\n\n%% comment\n", "railroad", `Expected ";"`, 2, 18},
		{"EBNF bracket", "railroad-ebnf-beta\n  r = [ \"a\" | b ) ;", "railroadEbnf", `Expected "]"`, 2, 17},
		{"EBNF empty branch", "railroad-ebnf-beta\nr ::= a | ;", "railroadEbnf", "Expected a terminal", 2, 11},
		{"ABNF value", "railroad-abnf-beta\n  r = %z41 ;", "railroadAbnf", "Unexpected character", 2, 7},
		{"ABNF comment semicolon", "railroad-abnf-beta\nr = a ; \n", "railroadAbnf", `Expected ";"`, 2, 6},
		{"PEG arrow", "railroad-peg-beta\n\tR = x ;", "railroadPeg", `Expected "<-"`, 2, 4},
		{"PEG suffix", "railroad-peg-beta\nR <- a** ;", "railroadPeg", `Expected ";"`, 2, 8},
		{"PEG predicate", "railroad-peg-beta\nR <- !&a ;", "railroadPeg", "Expected a literal", 2, 7},
		{"case sensitive parser", "  Railroad-EBNF-Beta\nr = \"a\" ;", "railroadEbnf", "railroad-ebnf-beta", 1, 3},
		{"keyword boundary", "railroad-beta-x\nr = terminal('a') ;", "railroad", "railroad-beta", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input, err := syntax.Prepare(tc.source, 0, 0, nil)
			if err != nil {
				t.Fatalf("Prepare: %v", err)
			}
			model, err := Parse(input)
			var diagnostic *syntax.Error
			if model != nil || !errors.As(err, &diagnostic) {
				t.Fatalf("Parse = %v, %v; want only a syntax error", model, err)
			}
			if diagnostic.Code != syntax.CodeSyntax || diagnostic.Type != "railroad" || diagnostic.MermaidType != tc.mermaidType || !strings.Contains(diagnostic.Message, tc.message) {
				t.Errorf("wrong diagnostic: %+v", *diagnostic)
			}
			if diagnostic.Line != tc.line || diagnostic.Column != tc.column {
				t.Errorf("got %d:%d, want %d:%d", diagnostic.Line, diagnostic.Column, tc.line, tc.column)
			}
			line := strings.Split(strings.ReplaceAll(tc.source, "\r\n", "\n"), "\n")[tc.line-1]
			if !strings.HasPrefix(diagnostic.Snippet, line+"\n") || !strings.HasSuffix(diagnostic.Snippet, "^") {
				t.Errorf("snippet does not point into the original line: %q", diagnostic.Snippet)
			}
		})
	}
}

func TestMetadataAndLiteralText(t *testing.T) {
	source := `---
title: Front matter
---
railroad-beta title "A \"quoted\" title" %% comment
accTitle: Accessible  grammar
accDescr {
    First line
    Second line
}
titles = sequence(terminal("<br>"), terminal("&lt;"), terminal("#35;"),
    terminal(" \" "), terminal(" "), terminal("\n\t\r\x"), nonterminal("title-x")) ;
title-x = terminal('it\'s') ;`
	drawing := layout(t, parse(t, source), 0)
	if drawing.Title != "Accessible grammar" || drawing.Description != "First line\nSecond line" {
		t.Errorf("incorrect accessibility metadata: %q, %q", drawing.Title, drawing.Description)
	}
	for _, label := range []string{`A "quoted" title`, "titles", "title-x", "it's"} {
		if !containsLabel(drawing, label) {
			t.Errorf("missing %q", label)
		}
	}
	svg, err := scene.SVG(drawing, scene.SVGOptions{Type: "railroad"})
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{`&lt;br&gt;`, `&amp;lt;`, `#`, ` &quot; `, `␣`, `\n\t\rx`} {
		if !strings.Contains(svg, ">"+label+"</text>") {
			t.Errorf("SVG is missing literal label %q", label)
		}
	}
	if strings.Contains(svg, "Front matter") || strings.Contains(svg, "<br>") || strings.Contains(svg, "<tspan") {
		t.Error("literal text or title precedence was lost")
	}
	abnf := layout(t, parse(t, `railroad-abnf-beta
r = "a\" b ;`), 0)
	if !containsLabel(abnf, `a\`) || !containsLabel(abnf, "b") {
		t.Error("ABNF must preserve a literal backslash before the closing quote")
	}
}

func parse(t *testing.T, source string) scene.Model {
	t.Helper()
	input, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	m, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return m
}
