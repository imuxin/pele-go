package token_test

import (
	"bytes"
	"encoding/json"
	"go/format"
	"go/parser"
	gotoken "go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)

func TestOfficialThemesRoundTrip(t *testing.T) {
	formats := []struct {
		name string
		out  token.Exporter
		in   token.Importer
	}{
		{"JSON", token.JSONExporter{}, token.JSONImporter{}},
		{"Penpot", token.JSONExporter{Penpot: true}, token.JSONImporter{}},
		{"CSS", token.CSSExporter{}, token.CSSImporter{}},
		{"Go", token.GoCodeExporter{}, token.GoCodeImporter{}},
	}
	transparent := preset.Light().Clone()
	transparent.ID = "transparent"
	transparent.Colors.Background = token.Color{}
	transparent.Colors.Series[0] = token.Color{}
	transparent.Controls.Selection = token.Color{}
	transparent.FocusRing.InvalidColor = token.Color{}

	stepTheme := preset.Light().Clone()
	stepTheme.ID = "step-header"
	stepTheme.Diagram = token.DiagramStyle{Radius: 6, EdgeStyle: token.EdgeRoundedStep, ClusterStyle: token.ClusterHeader}

	linearTheme := preset.Dark().Clone()
	linearTheme.ID = "linear-tinted"
	linearTheme.Diagram = token.DiagramStyle{Radius: 2, EdgeStyle: token.EdgeLinear, ClusterStyle: token.ClusterTinted}

	for _, want := range append(preset.All(), transparent, stepTheme, linearTheme) {
		for _, f := range formats {
			t.Run(want.ID+"/"+f.name, func(t *testing.T) {
				var wire bytes.Buffer
				if err := f.out.Export(token.ThemeToDocument(want), &wire); err != nil {
					t.Fatal(err)
				}
				if f.name == "CSS" {
					css := wire.String()
					if want == transparent {
						for _, property := range []string{"bg", "series-1", "controls-selection", "focus-ring-invalid-color"} {
							if !strings.Contains(css, "--pele-"+property+": transparent;") {
								t.Errorf("standalone transparent theme omitted --pele-%s", property)
							}
						}
					}
					if want == preset.AgyLight() {
						for _, wantLine := range []string{
							"--pele-metrics-radius: 2px;",
							"--pele-diagram-radius: 0px;",
							`--pele-edge-style: "orthogonal";`,
							`--pele-cluster-style: "header";`,
						} {
							if !strings.Contains(css, wantLine) {
								t.Errorf("Agy CSS missing %q", wantLine)
							}
						}
					}
					if want == preset.Light() {
						for _, wantLine := range []string{
							"--pele-metrics-radius: 4px;",
							"--pele-diagram-radius: 4px;",
							`--pele-edge-style: "smooth";`,
							`--pele-cluster-style: "tinted";`,
						} {
							if !strings.Contains(css, wantLine) {
								t.Errorf("Pele CSS missing %q", wantLine)
							}
						}
					}
				}
				d, err := f.in.Import(&wire)
				if err != nil {
					t.Fatal(err)
				}
				got, err := token.DocumentToTheme(d, "")
				if err != nil {
					t.Fatal(err)
				}
				assertThemeFields(t, got, want)
			})
		}
	}
}

func assertThemeFields(t *testing.T, got, want *token.Theme) {
	t.Helper()
	if got == want {
		t.Fatal("expected an independent theme")
	}
	gotValue, wantValue := reflect.ValueOf(*got), reflect.ValueOf(*want)
	for field, gotField := range gotValue.Fields() {
		wantField := wantValue.FieldByIndex(field.Index)
		if gotField.Interface() != wantField.Interface() {
			t.Errorf("%s = %+v, want %+v", field.Name, gotField, wantField)
		}
	}
}

func TestDTCGAliasCascade(t *testing.T) {
	const wire = `{
  "sets": [
    {"name":"base","tokens": {
      "lightness":{"$type":"number","$value":0.59},
      "palette":{"$type":"color", "$root":{"$value":{"colorSpace":"oklch","components":["{lightness}",0.22,259],"alpha":0.63}}},
      "ink":{"$value":"{palette.$root}"},
      "bg":{"$value":"{ink}"},
      "watch":{"$value":{"list":["{ink}","{lightness}"]}}
    }},
    {"name":"override","tokens":{"lightness":{"$value":0.71}}}
  ],
  "themes":[{"id":"overridden","sets":["base","override"]},{"id":"base","sets":["override","base"]}]
}`
	d, err := (token.JSONImporter{}).Import(strings.NewReader(wire))
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := d.Resolve("overridden")
	if err != nil {
		t.Fatal(err)
	}
	watch := resolved["watch"].Value.(map[string]any)["list"].([]any)
	if watch[1] != json.Number("0.71") || !reflect.DeepEqual(watch[0], resolved["bg"].Value) {
		t.Fatalf("nested aliases = %v", watch)
	}
	watch[0].(map[string]any)["alpha"] = json.Number("0")
	for id, lightness := range map[string]float32{"overridden": .71, "base": .59} {
		got, err := token.DocumentToTheme(d, id)
		if err != nil {
			t.Fatal(err)
		}
		if want := token.OKLCHA(lightness, .22, 259, .63); got.Colors.Background != want {
			t.Errorf("%s background = %+v, want %+v", id, got.Colors.Background, want)
		}
	}
	if d.Sets[0].Tokens["bg"].Value != "{ink}" {
		t.Fatal("resolution changed the source document")
	}
	if _, err := d.Resolve(""); err == nil {
		t.Fatal("an ambiguous theme ID was accepted")
	}
}

func TestPenpotSetOrderAndStylesheet(t *testing.T) {
	const wire = `{
  "night": {"ink":{"$value":{"colorSpace":"oklch","components":[0.7,0.23,250],"alpha":0.7}}},
  "base": {"$type":"color","ink":{"$value":"#2c5062"},"bg":{"$value":"{ink}"}},
  "$metadata":{"tokenSetOrder":["base","night"]},
  "$themes":[
    {"id":"light","name":"Light","selectedTokenSets":{"base":"enabled","night":"disabled"}},
    {"id":"dark","name":"Dark","selectedTokenSets":[{"id":"night","status":"enabled"},{"id":"base","status":"source"}]}
  ]
}`
	d, err := (token.JSONImporter{}).Import(strings.NewReader(wire))
	if err != nil {
		t.Fatal(err)
	}
	if d.Sets[0].Name != "base" || !slices.Equal(d.Themes[1].Sets, []string{"base", "night"}) || d.Themes[1].Mode != token.ModeDark {
		t.Fatalf("unexpected theme bindings: %+v", d.Themes)
	}
	var css bytes.Buffer
	if err := (token.CSSExporter{}).Export(d, &css); err != nil {
		t.Fatal(err)
	}
	for _, styled := range []string{`[data-theme="light"] {`, `--pele-bg: #2c5062;`, `[data-theme="dark"] {`, `--pele-bg: oklch(0.7 0.23 250 / 0.7);`} {
		if !strings.Contains(css.String(), styled) {
			t.Errorf("CSS missing %q", styled)
		}
	}
	reopened, err := (token.CSSImporter{}).Import(bytes.NewReader(css.Bytes()))
	if err != nil || !reflect.DeepEqual(reopened, d) {
		t.Fatalf("stylesheet changed the document: %v", err)
	}
	if _, err := (token.CSSImporter{}).Import(strings.NewReader(strings.Replace(css.String(), "#2c5062;", "#000000;", 1))); err == nil {
		t.Fatal("an altered projection was accepted")
	}
}

func TestDocumentValidation(t *testing.T) {
	for _, tc := range []struct {
		tokens, want string
	}{
		{`"bg":{"$value":"{missing}"}`, "missing token reference"},
		{`"bg":{"$value":"{a}"}, "a":{"$value":{"nested":["{bg}"]}}`, "alias cycle: a -> bg -> a"},
		{`"bg":{"$type":"color","$value":"{a}"}, "a":{"$type":"number","$value":2}`, "refers to"},
		{`"bg":{"$value":"{a}"}, "bg":{"$value":"#fff"}`, "duplicate"},
		{`"a":{"$value":1}, "a.b":{"$value":1}`, "as a group"},
		{`"bg":{"$type":"color","$value":{"colorSpace":"oklch","components":[1,0.32,50],"alpha":1.4}}`, "alpha"},
	} {
		wire := `{"sets":[{"name":"base","tokens":{` + tc.tokens + `}}],"themes":[{"id":"test","sets":["base"]}]}`
		if _, err := (token.JSONImporter{}).Import(strings.NewReader(wire)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %q for %s, got %v", tc.want, tc.tokens, err)
		}
	}
	if _, err := (token.JSONImporter{}).Import(strings.NewReader(`{"example":{"$type":"number","$value":4}} {}`)); err == nil {
		t.Fatal("a second JSON value was accepted")
	}
	d, err := (token.JSONImporter{}).Import(strings.NewReader(`{"example":{"$type":"number","$value":9007199254740993}}`))
	if err != nil || d.Sets[0].Tokens["example"].Value != json.Number("9007199254740993") {
		t.Fatalf("standalone DTCG number lost precision: %+v, %v", d, err)
	}
}

func TestGeneratedFactoriesCompile(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, "token"), os.DirFS(".")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/imuxin/pele-go\n\ngo 1.27.3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(dir, "generated")
	if err := os.Mkdir(pkg, 0o700); err != nil {
		t.Fatal(err)
	}
	var d token.Document
	for _, theme := range preset.All() {
		single := token.ThemeToDocument(theme)
		single.Sets[0].Name = theme.ID
		single.Themes[0].Sets[0] = theme.ID
		d.Sets = append(d.Sets, single.Sets...)
		d.Themes = append(d.Themes, single.Themes...)
	}

	transparent := preset.Light().Clone()
	transparent.ID = "transparent"
	transparent.Colors.Background = token.Color{}
	override := token.ThemeToDocument(transparent)
	override.Sets[0].Name = "transparent"
	d.Sets = append(d.Sets, override.Sets[0])
	binding := override.Themes[0]
	binding.Sets = []string{preset.Light().ID, "transparent"}
	d.Themes = append(d.Themes, binding)
	d.Sets = append(d.Sets, token.Set{Name: "label-only", Tokens: token.TokenSet{
		"label": {Type: "string", Value: "sparse"},
	}})
	sparse := *preset.Light()
	sparse.ID = "sparse"
	binding = d.Themes[0]
	binding.ID, binding.Sets = sparse.ID, []string{preset.Light().ID, "label-only"}
	d.Themes = append(d.Themes, binding)

	var css bytes.Buffer
	if err := (token.CSSExporter{}).Export(d, &css); err != nil {
		t.Fatal(err)
	}
	fromCSS, err := (token.CSSImporter{}).Import(bytes.NewReader(css.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	var jsonWire bytes.Buffer
	if err := (token.JSONExporter{}).Export(d, &jsonWire); err != nil {
		t.Fatal(err)
	}
	fromJSON, err := (token.JSONImporter{}).Import(&jsonWire)
	if err != nil {
		t.Fatal(err)
	}
	var penpotWire bytes.Buffer
	if err := (token.JSONExporter{Penpot: true}).Export(d, &penpotWire); err != nil {
		t.Fatal(err)
	}
	fromPenpot, err := (token.JSONImporter{}).Import(&penpotWire)
	if err != nil {
		t.Fatal(err)
	}
	for _, theme := range append(preset.All(), transparent, &sparse) {
		_, block, found := strings.Cut(css.String(), `[data-theme="`+theme.ID+`"] {`)
		block, _, _ = strings.Cut(block, "}")
		if !found || !strings.Contains(block, "--pele-bg: "+theme.CSS("bg")+";") {
			t.Errorf("CSS for %s did not retain the expected background %q", theme.ID, theme.CSS("bg"))
		}
		for _, source := range []struct {
			name string
			doc  token.Document
		}{{"document", d}, {"CSS", fromCSS}, {"JSON", fromJSON}, {"Penpot", fromPenpot}} {
			t.Run(theme.ID+"/"+source.name, func(t *testing.T) {
				got, err := token.DocumentToTheme(source.doc, theme.ID)
				if err != nil {
					t.Fatal(err)
				}
				assertThemeFields(t, got, theme)
			})
		}
	}

	const literal = "Pele `go` — 样例"
	d.Sets[1].Tokens["label"] = token.TokenEntry{Type: "string", Value: literal}
	for fn, theme := range map[string]*token.Theme{
		"Light":       preset.Light(),
		"Dark":        preset.Dark(),
		"AgyLight":    preset.AgyLight(),
		"AgyDark":     preset.AgyDark(),
		"Transparent": transparent,
	} {
		var buf bytes.Buffer
		if err := (token.GoCodeExporter{PackageName: "generated", FuncName: fn, ThemeID: theme.ID}).Export(d, &buf); err != nil {
			t.Fatal(err)
		}
		filename := strings.ToLower(fn) + ".go"
		if _, err := parser.ParseFile(gotoken.NewFileSet(), filename, buf.Bytes(), parser.AllErrors); err != nil {
			t.Fatal(err)
		}
		formatted, err := format.Source(buf.Bytes())
		if err != nil || !bytes.Equal(formatted, buf.Bytes()) {
			t.Fatalf("invalid or unformatted Go source: %v", err)
		}
		imported, err := (token.GoCodeImporter{}).Import(bytes.NewReader(buf.Bytes()))
		if err != nil || imported.Sets[1].Tokens["label"].Value != literal {
			t.Fatalf("Go import changed the raw document: %v", err)
		}
		got, err := token.DocumentToTheme(imported, theme.ID)
		if err != nil {
			t.Fatal(err)
		}
		assertThemeFields(t, got, theme)
		if err := os.WriteFile(filepath.Join(pkg, filename), buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const witness = `package generated
import (
	"testing"

	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)
func TestFactories(t *testing.T) {
	transparent := preset.Light().Clone()
	transparent.ID = "transparent"
	transparent.Colors.Background = token.Color{}
	for _, test := range []struct {
		build func() *token.Theme
		want *token.Theme
	}{
		{Light, preset.Light()},
		{Dark, preset.Dark()},
		{AgyLight, preset.AgyLight()},
		{AgyDark, preset.AgyDark()},
		{Transparent, transparent},
	} {
		a, b := test.build(), test.build()
		if a == b { t.Fatalf("%s: factories shared a pointer", test.want.ID) }
		if *a != *test.want || *b != *test.want { t.Fatalf("%s: generated factories differ from their theme", test.want.ID) }
	}
}
`
	if err := os.WriteFile(filepath.Join(pkg, "factory_test.go"), []byte(witness), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), filepath.Join(runtime.GOROOT(), "bin", "go"), "test", "-mod=readonly", "-count=1", "./generated")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local", "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile and run generated factories: %v\n%s", err, out)
	}
}

func TestDiagramTokensBackwardCompatAndValidation(t *testing.T) {
	formats := []struct {
		name string
		out  token.Exporter
		in   token.Importer
	}{
		{"JSON", token.JSONExporter{}, token.JSONImporter{}},
		{"Penpot", token.JSONExporter{Penpot: true}, token.JSONImporter{}},
		{"CSS", token.CSSExporter{}, token.CSSImporter{}},
		{"Go", token.GoCodeExporter{}, token.GoCodeImporter{}},
	}

	// Legacy documents without diagram.* fall back safely across all exchange formats.
	for _, tc := range []struct {
		name   string
		tokens token.TokenSet
		want   token.DiagramStyle
	}{
		{
			name: "with-metrics-radius",
			tokens: token.TokenSet{
				"bg":             {Type: "color", Value: "#ffffff"},
				"metrics.radius": {Type: "dimension", Value: map[string]any{"value": 6, "unit": "px"}},
			},
			want: token.DiagramStyle{Radius: 6, EdgeStyle: token.EdgeSmooth, ClusterStyle: token.ClusterTinted},
		},
		{
			name: "without-metrics-radius",
			tokens: token.TokenSet{
				"bg": {Type: "color", Value: "#ffffff"},
			},
			want: token.DiagramStyle{Radius: 4, EdgeStyle: token.EdgeSmooth, ClusterStyle: token.ClusterTinted},
		},
	} {
		legacy := token.Document{
			Sets:   []token.Set{{Name: "base", Tokens: tc.tokens}},
			Themes: []token.ThemeBinding{{ID: tc.name, Name: tc.name, Mode: token.ModeLight, Sets: []string{"base"}}},
		}
		for _, f := range formats {
			t.Run(tc.name+"/"+f.name, func(t *testing.T) {
				var wire bytes.Buffer
				if err := f.out.Export(legacy, &wire); err != nil {
					t.Fatal(err)
				}
				d, err := f.in.Import(&wire)
				if err != nil {
					t.Fatal(err)
				}
				got, err := token.DocumentToTheme(d, tc.name)
				if err != nil {
					t.Fatal(err)
				}
				if got.Diagram != tc.want {
					t.Errorf("Diagram = %+v, want %+v", got.Diagram, tc.want)
				}
			})
		}
	}

	// Numeric diagram.radius, explicit 0 overriding metrics.radius, and aliases.
	const wire = `{
  "sets": [{"name": "base", "tokens": {
    "metrics": {"radius": {"$type": "dimension", "$value": {"value": 6, "unit": "px"}}},
    "shared": {
      "r": {"$type": "number", "$value": 0},
      "edge": {"$type": "string", "$value": "step"},
      "cluster": {"$type": "string", "$value": "header"}
    },
    "diagram": {
      "radius": {"$value": "{shared.r}"},
      "edgeStyle": {"$value": "{shared.edge}"},
      "clusterStyle": {"$value": "{shared.cluster}"}
    }
  }}],
  "themes": [{"id": "num", "sets": ["base"]}]
}`
	d, err := (token.JSONImporter{}).Import(strings.NewReader(wire))
	if err != nil {
		t.Fatal(err)
	}
	got, err := token.DocumentToTheme(d, "num")
	if err != nil {
		t.Fatal(err)
	}
	want := token.DiagramStyle{Radius: 0, EdgeStyle: token.EdgeRoundedStep, ClusterStyle: token.ClusterHeader}
	if got.Diagram != want || got.Metrics.Radius != 6 {
		t.Fatalf("got Diagram=%+v Metrics.Radius=%g, want Diagram=%+v Metrics.Radius=6", got.Diagram, got.Metrics.Radius, want)
	}

	// Invalid diagram tokens must fail validation.
	for _, tc := range []struct {
		tokens, want string
	}{
		{`"diagram.edgeStyle":{"$type":"string","$value":"zigzag"}`, "invalid edge style"},
		{`"diagram.clusterStyle":{"$type":"string","$value":"floating"}`, "invalid cluster style"},
		{`"diagram.radius":{"$type":"dimension","$value":{"value":-2,"unit":"px"}}`, "nonnegative"},
		{`"diagram.radius":{"$type":"number","$value":-1}`, "nonnegative"},
		{`"diagram.radius":{"$type":"color","$value":"#fff"}`, "expected dimension or number"},
		{`"diagram.edgeStyle":{"$type":"number","$value":1}`, "expected string"},
		{`"diagram.clusterStyle":{"$type":"boolean","$value":true}`, "expected string"},
	} {
		raw := `{"sets":[{"name":"base","tokens":{` + tc.tokens + `}}],"themes":[{"id":"bad","sets":["base"]}]}`
		if _, err := (token.JSONImporter{}).Import(strings.NewReader(raw)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %q for %s, got %v", tc.want, tc.tokens, err)
		}
	}

	// CSS property collision between edge-style and diagram.edgeStyle is rejected.
	collide := token.Document{
		Sets: []token.Set{{Name: "base", Tokens: token.TokenSet{
			"edge-style":        {Type: "string", Value: "custom"},
			"diagram.edgeStyle": {Type: "string", Value: "orthogonal"},
		}}},
		Themes: []token.ThemeBinding{{ID: "collide", Sets: []string{"base"}}},
	}
	var css bytes.Buffer
	if err := (token.CSSExporter{}).Export(collide, &css); err == nil || !strings.Contains(err.Error(), "--pele-edge-style") {
		t.Errorf("expected CSS collision error for --pele-edge-style, got %v", err)
	}
}
