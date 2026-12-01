package main

import (
	"bytes"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
