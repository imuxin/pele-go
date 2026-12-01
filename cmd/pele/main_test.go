package main

import (
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)

func TestRunStandardStreams(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-"}, strings.NewReader("flowchart-elk LR\n  A --> B"), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	checkSVG(t, stdout.Bytes(), "flowchart")
}

func TestRunFiles(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "chart.mmd"), filepath.Join(dir, "chart.svg")
	const old = "previous output"
	if err := os.WriteFile(output, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"-o", output, input}
	var stderr bytes.Buffer
	const invalid = "---\r\ntitle: Example\r\n---\r\n%% comment\r\npie\r\n  \"猫\" : -1"
	if err := os.WriteFile(input, []byte(invalid), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := run(args, nil, nil, &stderr); code != 1 || !strings.Contains(stderr.String(), "line 6, column 9") ||
		!strings.Contains(stderr.String(), "  \"猫\" : -1\n--------^") {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	got, err := os.ReadFile(output)
	if err != nil || string(got) != old {
		t.Fatalf("output after failure = %q, %v", got, err)
	}
	if err := os.WriteFile(input, []byte("pie\n  \"A\": 1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := run(args, nil, nil, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	got, err = os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	checkSVG(t, got, "pie")
}

func TestRunTheme(t *testing.T) {
	const source = "flowchart LR\n  A -->|go| B"

	renderWith := func(t *testing.T, args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := run(append(args, "-"), strings.NewReader(source), &stdout, &stderr); code != 0 {
			t.Fatalf("run(%v) exit %d, stderr %q", args, code, stderr.String())
		}
		checkSVG(t, stdout.Bytes(), "flowchart")
		return stdout.String()
	}

	defaultSVG := renderWith(t)
	for _, color := range []string{"#1f1f1f", "#f3f3f3", "#8a8a8a"} {
		if !strings.Contains(defaultSVG, color) {
			t.Errorf("default SVG missing Pele Light color %s", color)
		}
	}

	if got := renderWith(t, "-theme", "   "); got != defaultSVG {
		t.Error("whitespace -theme did not match default Pele Light output")
	}
	if got := renderWith(t, "-theme", "pele"); got != defaultSVG {
		t.Error("-theme pele did not match default Pele Light output")
	}

	agyLightSVG := renderWith(t, "-theme", "agy-light")
	for _, color := range []string{"#1e293b", "#f8fafc", "#64748b"} {
		if !strings.Contains(agyLightSVG, color) {
			t.Errorf("-theme agy-light SVG missing %s", color)
		}
	}

	if got := renderWith(t, "-theme", "agy"); got != agyLightSVG {
		t.Error("-theme agy shorthand did not match -theme agy-light output")
	}

	agyDarkSVG := renderWith(t, "-theme", "agy-dark")
	for _, color := range []string{"#0f172a", "#1e293b", "#f1f5f9"} {
		if !strings.Contains(agyDarkSVG, color) {
			t.Errorf("-theme agy-dark SVG missing %s", color)
		}
	}

	t.Run("unknown", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"-theme", "unknown", "-"}, strings.NewReader(source), &stdout, &stderr)
		if code != 2 {
			t.Fatalf("exit %d, want 2 (stderr %q)", code, stderr.String())
		}
		if stdout.Len() != 0 {
			t.Errorf("unexpected stdout on invalid theme: %q", stdout.String())
		}
		errText := stderr.String()
		for _, want := range []string{"unknown", "pele-light", "pele-dark", "agy-light", "agy-dark"} {
			if !strings.Contains(errText, want) {
				t.Errorf("stderr %q missing %q", errText, want)
			}
		}
	})
}

func TestRunDiagramStyleOverrides(t *testing.T) {
	const source = `flowchart TB
  subgraph core [Pipeline]
    a[Parser] --> b[Layout]
    a --> c[Tokens]
    b --> d[Scene]
    c --> d
  end
  d --> e[Export]`

	wantDefaultDiagram := token.Default().Diagram
	wantAgyDiagram := preset.AgyLight().Diagram
	t.Cleanup(func() {
		if got := token.Default().Diagram; got != wantDefaultDiagram {
			t.Errorf("token.Default().Diagram mutated: got %+v, want %+v", got, wantDefaultDiagram)
		}
		if got := preset.AgyLight().Diagram; got != wantAgyDiagram {
			t.Errorf("preset.AgyLight().Diagram mutated: got %+v, want %+v", got, wantAgyDiagram)
		}
	})

	renderWith := func(t *testing.T, args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := run(append(args, "-"), strings.NewReader(source), &stdout, &stderr); code != 0 {
			t.Fatalf("run(%v) exit %d, stderr %q", args, code, stderr.String())
		}
		checkSVG(t, stdout.Bytes(), "flowchart")
		return stdout.String()
	}

	t.Run("agy default orthogonal and header", func(t *testing.T) {
		svg := renderWith(t, "-theme", "agy-light")
		for _, color := range []string{"#1e293b", "#f8fafc", "#64748b"} {
			if !strings.Contains(svg, color) {
				t.Errorf("agy-light SVG missing %s", color)
			}
		}
		stats := inspectFlowchartSVG(t, svg)
		if stats.cubicPaths != 0 {
			t.Errorf("agy-light default emitted %d cubic curve path(s), want 0", stats.cubicPaths)
		}
		if stats.polylines == 0 {
			t.Error("agy-light default emitted no orthogonal polyline edges")
		}
		if stats.clusterHeaders == 0 {
			t.Error("agy-light default missing pele-cluster-header bar")
		}
		if stats.roundedRects != 0 {
			t.Errorf("agy-light default emitted %d rounded rect(s), want 0", stats.roundedRects)
		}
	})

	t.Run("agy with smooth edge override", func(t *testing.T) {
		svg := renderWith(t, "-theme", "agy-light", "-edge", "smooth")
		for _, color := range []string{"#1e293b", "#f8fafc", "#64748b"} {
			if !strings.Contains(svg, color) {
				t.Errorf("agy-light -edge smooth SVG missing Agy color %s", color)
			}
		}
		stats := inspectFlowchartSVG(t, svg)
		if stats.cubicPaths == 0 {
			t.Error("agy-light -edge smooth emitted no cubic Bézier <path d=\"...C ...\"> curve")
		}
		if stats.clusterHeaders == 0 {
			t.Error("agy-light -edge smooth lost Agy pele-cluster-header bar")
		}
		if stats.roundedRects != 0 {
			t.Errorf("agy-light -edge smooth lost Agy square nodes: %d rounded rect(s)", stats.roundedRects)
		}
	})

	t.Run("pele with orthogonal and header override", func(t *testing.T) {
		peleDefault := inspectFlowchartSVG(t, renderWith(t, "-theme", "pele-light"))
		if peleDefault.cubicPaths == 0 || peleDefault.clusterHeaders != 0 || peleDefault.roundedRects == 0 {
			t.Fatalf("unexpected pele-light baseline: %+v", peleDefault)
		}

		svg := renderWith(t, "-theme", "pele-light", "-edge", "orthogonal", "-cluster", "header")
		for _, color := range []string{"#1f1f1f", "#f3f3f3", "#8a8a8a"} {
			if !strings.Contains(svg, color) {
				t.Errorf("pele-light override SVG missing Pele color %s", color)
			}
		}
		stats := inspectFlowchartSVG(t, svg)
		if stats.cubicPaths != 0 {
			t.Errorf("pele-light -edge orthogonal emitted %d cubic curve path(s), want 0", stats.cubicPaths)
		}
		if stats.polylines == 0 {
			t.Error("pele-light -edge orthogonal emitted no polyline edges")
		}
		if stats.clusterHeaders == 0 {
			t.Error("pele-light -cluster header missing pele-cluster-header bar")
		}
		if stats.roundedRects == 0 {
			t.Error("pele-light override lost Pele rounded rects")
		}
	})

	t.Run("step linear tinted and default theme overrides", func(t *testing.T) {
		stepStats := inspectFlowchartSVG(t, renderWith(t, "-edge", "STEP"))
		if stepStats.quadPaths == 0 || stepStats.cubicPaths != 0 {
			t.Errorf("-edge STEP stats = %+v, want quad paths without cubic paths", stepStats)
		}
		linearStats := inspectFlowchartSVG(t, renderWith(t, "-edge", "linear"))
		if linearStats.cubicPaths != 0 || linearStats.quadPaths != 0 || linearStats.polylines == 0 {
			t.Errorf("-edge linear stats = %+v, want polyline edges without curves", linearStats)
		}
		tintedStats := inspectFlowchartSVG(t, renderWith(t, "-theme", "agy-light", "-cluster", "tinted"))
		if tintedStats.clusterHeaders != 0 {
			t.Errorf("-theme agy-light -cluster tinted still emitted %d cluster header(s)", tintedStats.clusterHeaders)
		}
		if got, want := renderWith(t, "-theme", "agy-light", "-edge", "  ", "-cluster", "  "), renderWith(t, "-theme", "agy-light"); got != want {
			t.Error("whitespace -edge/-cluster did not match theme default")
		}
	})

	t.Run("invalid edge style", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"-edge", "wavy", "-"}, strings.NewReader(source), &stdout, &stderr)
		if code != 2 {
			t.Fatalf("exit %d, want 2 (stderr %q)", code, stderr.String())
		}
		if stdout.Len() != 0 {
			t.Errorf("unexpected stdout on invalid -edge: %q", stdout.String())
		}
		for _, want := range []string{"wavy", "smooth", "orthogonal", "step", "linear"} {
			if !strings.Contains(stderr.String(), want) {
				t.Errorf("stderr %q missing %q", stderr.String(), want)
			}
		}
	})

	t.Run("invalid cluster style", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"-cluster", "boxed", "-"}, strings.NewReader(source), &stdout, &stderr)
		if code != 2 {
			t.Fatalf("exit %d, want 2 (stderr %q)", code, stderr.String())
		}
		if stdout.Len() != 0 {
			t.Errorf("unexpected stdout on invalid -cluster: %q", stdout.String())
		}
		for _, want := range []string{"boxed", "tinted", "header"} {
			if !strings.Contains(stderr.String(), want) {
				t.Errorf("stderr %q missing %q", stderr.String(), want)
			}
		}
	})
}

type flowchartSVGStats struct {
	cubicPaths     int
	quadPaths      int
	polylines      int
	clusterHeaders int
	roundedRects   int
}

func inspectFlowchartSVG(t *testing.T, svg string) flowchartSVGStats {
	t.Helper()
	var stats flowchartSVGStats
	dec := xml.NewDecoder(strings.NewReader(svg))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return stats
		}
		if err != nil {
			t.Fatalf("parse SVG XML: %v", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attr := func(name string) string {
			for _, a := range start.Attr {
				if a.Name.Local == name {
					return a.Value
				}
			}
			return ""
		}
		switch start.Name.Local {
		case "path":
			d := attr("d")
			if strings.Contains(d, "C ") {
				stats.cubicPaths++
			}
			if strings.Contains(d, "Q ") {
				stats.quadPaths++
			}
		case "polyline":
			stats.polylines++
		case "rect":
			if attr("class") == "pele-cluster-header" {
				stats.clusterHeaders++
			}
			if rx := attr("rx"); rx != "" && rx != "0" {
				stats.roundedRects++
			}
		}
	}
}

func checkSVG(t *testing.T, value []byte, kind string) {
	t.Helper()
	var root struct {
		XMLName xml.Name
		Type    string `xml:"aria-roledescription,attr"`
	}
	if err := xml.Unmarshal(value, &root); err != nil || root.XMLName.Local != "svg" || root.Type != kind {
		t.Fatalf("expected a %s SVG document, got %s (%s), %v", kind, root.XMLName.Local, root.Type, err)
	}
}
