package pele

import (
	"encoding/xml"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/token"
)

func TestRenderMetadataAndPresentation(t *testing.T) {
	const source = `---
title: Front matter title
config:
  info:
    useMaxWidth: false
---
info showInfo title Own title
  accTitle: Name &amp; version
  accDescr {
    First line
    Second line
  }
`
	diagram, err := Parse(source, Options{Config: map[string]any{"info": map[string]any{"useMaxWidth": true}}})
	if err != nil {
		t.Fatal(err)
	}
	fixed, err := diagram.Render()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fixed.SVG, "max-width:100%") {
		t.Fatal("the source config should set a fixed width")
	}
	responsive := true
	theme := token.Default().Clone()
	theme.Colors.Muted = token.MustHex("#4a1234")
	r, err := diagram.Render(Options{
		Responsive: &responsive, IDPrefix: "report", Theme: theme,
		FontSize: 18, Padding: 12, FontFamily: "Inter", FontFamilyMono: "IBM Plex Mono",
		Measurer: func(text string, size float64) float64 { return float64(len(text)) * size },
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.Type != "info" || r.MermaidType != "info" || !(r.Width > fixed.Width && r.Height > fixed.Height) {
		t.Fatalf("unexpected render metadata or dimensions: %s %s %g×%g", r.Type, r.MermaidType, r.Width, r.Height)
	}
	var document struct {
		XMLName xml.Name
		TitleID string   `xml:"aria-labelledby,attr"`
		DescID  string   `xml:"aria-describedby,attr"`
		Title   string   `xml:"title"`
		Desc    string   `xml:"desc"`
		Text    []string `xml:"text"`
	}
	if err := xml.Unmarshal([]byte(r.SVG), &document); err != nil {
		t.Fatal(err)
	}
	if document.XMLName.Local != "svg" || document.TitleID != "report-title" || document.DescID != "report-desc" ||
		document.Title != "Name & version" || document.Desc != "First line\nSecond line" ||
		!reflect.DeepEqual(document.Text, []string{"Own title", "Pele v1.13.0"}) {
		t.Fatalf("unexpected SVG content: %+v", document)
	}
	for _, value := range []string{"max-width:100%", "Inter", "IBM Plex Mono", "#4a1234"} {
		if !strings.Contains(r.SVG, value) {
			t.Errorf("SVG missing %q", value)
		}
	}
}

func TestDetectAndDiagnostics(t *testing.T) {
	if DetectType("---\ntitle: A\n---\n%% heading\ngraph LR\nA --> B") != "flowchart" ||
		DetectType("unsupported") != "" || !Supports("pie") || Supports("unsupported") {
		t.Fatal("unexpected diagram detection")
	}
	_, err := Parse("---\r\ntitle: A\r\n---\r\n%% heading\r\npie\r\n  \"猫\" : -2")
	var diagnostic *Error
	if !errors.As(err, &diagnostic) || diagnostic.Code != "semantic" || diagnostic.Type != "pie" ||
		diagnostic.MermaidType != "pie" || diagnostic.Line != 6 || diagnostic.Column != 9 || !strings.Contains(diagnostic.Snippet, `"猫" : -2`) {
		t.Fatalf("unexpected diagnostic: %#v", err)
	}
	if _, err := Parse("info", Options{Limit: 3}); !errors.As(err, &diagnostic) || diagnostic.Code != "limit" {
		t.Fatalf("source limit: %v", err)
	}
	if r, err := Render("info", Options{OutputLimit: 20}); !errors.Is(err, scene.ErrOutputLimit) ||
		!errors.As(err, &diagnostic) || diagnostic.Code != "limit" || r.SVG != "" {
		t.Fatalf("output limit: %q, %v", r.SVG, err)
	}
}

func TestReusableLayout(t *testing.T) {
	diagram, err := Parse("pie title Pets\n  \"Dogs\" : 386\n  \"Cats\" : 85\n  \"Rats\" : 15")
	if err != nil {
		t.Fatal(err)
	}
	defaultLayout, err := diagram.Layout()
	if err != nil {
		t.Fatal(err)
	}
	t.Run("narrow", func(t *testing.T) {
		t.Parallel()
		r, err := diagram.Render(Options{MaxWidth: 210})
		if err != nil || !(r.Width < defaultLayout.Width && r.Height > defaultLayout.Height) || r.Width > 210 {
			t.Fatalf("unexpected narrow layout: %g×%g, %v", r.Width, r.Height, err)
		}
	})
	t.Run("repeat", func(t *testing.T) {
		t.Parallel()
		drawing, err := diagram.Layout()
		if err != nil || !reflect.DeepEqual(defaultLayout, drawing) || math.IsNaN(drawing.Height) {
			t.Fatalf("repeated layout changed: %v", err)
		}
	})
}

func TestSceneClockTitleAndLinks(t *testing.T) {
	now := time.Date(2025, time.June, 4, 12, 0, 0, 0, time.UTC)
	diagram := &Diagram{kind: "pie", mermaidType: "pie", title: "Report", model: modelFunc(func(opts scene.Options) (scene.Drawing, error) {
		if opts.Now != now {
			t.Errorf("model received Now = %v, want %v", opts.Now, now)
		}
		d := scene.Drawing{Width: 48, Height: 48}
		d.Rect(1, 1, 12, 10, 0, scene.Style{ID: "safe", Href: " https://example.com/?a=1&amp;b=2 "})
		d.Ellipse(7, 6, 5, 4, scene.Style{ID: "safe", Href: "https://example.com/?a=1&b=2"})
		d.Rect(13, 1, 12, 10, 0, scene.Style{ID: "in-page", Href: "#notes"})
		d.Rect(25, 1, 12, 10, 0, scene.Style{ID: "unsafe", Href: "java&#115;cript:alert(1)"})
		d.Rect(1, 13, 12, 10, 0, scene.Style{ID: "note", Href: "Notes page", Internal: true})
		return d, nil
	})}
	result, err := diagram.Render(Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.SVG, ">Report</text>") || result.Height <= 48 {
		t.Fatalf("expected room for a title, got %g × %g", result.Width, result.Height)
	}
	var document struct {
		Links []struct {
			Href string `xml:"href,attr"`
		} `xml:"a"`
	}
	if err := xml.Unmarshal([]byte(result.SVG), &document); err != nil {
		t.Fatal(err)
	}
	want := []LinkInfo{
		{ID: "safe", Href: "https://example.com/?a=1&b=2"},
		{ID: "in-page", Href: "#notes"},
		{ID: "note", Href: "Notes page", Internal: true},
	}
	if !reflect.DeepEqual(result.Links, want) {
		t.Errorf("links = %+v, want %+v", result.Links, want)
	}
	var hrefs []string
	for _, link := range document.Links {
		if !slices.Contains(hrefs, link.Href) {
			hrefs = append(hrefs, link.Href)
		}
	}
	wantHrefs := []string{want[0].Href, want[1].Href, want[2].Href}
	if !reflect.DeepEqual(hrefs, wantHrefs) {
		t.Errorf("SVG hrefs = %q, want %q", hrefs, wantHrefs)
	}
}

type modelFunc func(scene.Options) (scene.Drawing, error)

func (f modelFunc) Layout(opts scene.Options) (scene.Drawing, error) { return f(opts) }
