package pele_test

import (
	"encoding/xml"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
)

func TestParsedDiagramTypes(t *testing.T) {
	const source = "---\r\ntitle: Release\r\n---\r\n%% comment\r\nflowchart-elk LR\r\n  a[猫] --> b"
	diagram, err := pele.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	if diagram.Type() != "flowchart" || diagram.MermaidType() != "flowchart-elk" {
		t.Fatalf("parsed diagram = %q / %q", diagram.Type(), diagram.MermaidType())
	}
	result, err := diagram.Render()
	if err != nil || result.Type != diagram.Type() || result.MermaidType != diagram.MermaidType() {
		t.Fatalf("rendered types = %q / %q, err = %v", result.Type, result.MermaidType, err)
	}

	_, err = pele.Parse(source + "\r\n  b --> [oops]")
	var diagnostic *pele.Error
	if !errors.As(err, &diagnostic) || diagnostic.Type != "flowchart" || diagnostic.MermaidType != "flowchart-elk" ||
		diagnostic.Line != 7 || diagnostic.Column != 9 || !strings.HasPrefix(diagnostic.Snippet, "  b --> [oops]\n") {
		t.Fatalf("unexpected original source diagnostic: %#v, %v", diagnostic, err)
	}
}

func TestResponsiveSectionAliases(t *testing.T) {
	for _, tc := range []struct{ section, kind, source string }{
		{"xyChart", "xychart", "xychart-beta\n  bar [1, 2]"},
		{"wardley-beta", "wardley", "wardley-beta\n  component Example [0.25, 0.2]"},
	} {
		t.Run(tc.section, func(t *testing.T) {
			opts := pele.Options{Config: map[string]any{
				tc.section: map[string]any{"useMaxWidth": false},
				tc.kind:    map[string]any{"useMaxWidth": true},
			}}
			result, err := pele.Render(tc.source, opts)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(result.SVG, "max-width:100%") {
				t.Fatalf("%s.useMaxWidth did not apply", tc.section)
			}
		})
	}
}

func TestFlowchartImagesFollowLayoutAndRenderPolicy(t *testing.T) {
	const source = `flowchart LR
  picture@{ img: "https://example.test/picture.png", label: "Visible image", w: 36, h: 24 }
  unsafe@{ img: "data:image/png;base64,AA==", label: "Blocked image", w: 36, h: 24 }
  picture --> unsafe
  click picture "#image-details"
`
	diagram, err := pele.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	const image = "https://example.test/picture.png"
	wantLinks := []pele.LinkInfo{{ID: "picture", Href: "#image-details"}}
	for _, tc := range []struct {
		name   string
		policy scene.ResourcePolicy
		images []string
	}{
		{"default", scene.ResourcePolicy{}, []string{image}},
		{"disabled", scene.ResourcePolicy{DisableImages: true}, nil},
		{"only relative", scene.ResourcePolicy{ImageSchemes: []string{}}, nil},
		{"default again", scene.ResourcePolicy{}, []string{image}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := pele.Options{Resources: tc.policy}
			drawing, err := diagram.Layout(opts)
			if err != nil {
				t.Fatal(err)
			}
			var sources []string
			for _, el := range drawing.Elements {
				if el.Kind == "image" {
					sources = append(sources, el.Source)
				}
			}
			if !slices.Equal(sources, tc.images) {
				t.Errorf("layout images = %v, want %v", sources, tc.images)
			}
			result, err := diagram.Render(opts)
			if err != nil {
				t.Fatal(err)
			}
			var document struct {
				Images []struct {
					Href string `xml:"href,attr"`
				} `xml:"image"`
				Links []struct {
					Href   string `xml:"href,attr"`
					Images []struct {
						Href string `xml:"href,attr"`
					} `xml:"image"`
				} `xml:"a"`
			}
			if err := xml.Unmarshal([]byte(result.SVG), &document); err != nil {
				t.Fatal(err)
			}
			sources = nil
			for _, img := range document.Images {
				sources = append(sources, img.Href)
			}
			for _, link := range document.Links {
				for _, img := range link.Images {
					sources = append(sources, img.Href)
				}
			}
			if !slices.Equal(sources, tc.images) || !slices.Equal(result.Links, wantLinks) ||
				len(document.Links) != 1 || document.Links[0].Href != wantLinks[0].Href {
				t.Errorf("SVG images = %v, reported links = %v, SVG anchors = %v", sources, result.Links, document.Links)
			}
		})
	}
}

func TestInternalNoteMetadataWithoutNavigation(t *testing.T) {
	const source = `flowchart LR
  note["javascript&colon;tag"]:::internal-link --> fragment[Fragment] --> blocked[Blocked]
  click fragment "#section"
  click blocked "javascript&colon;tag"
`
	diagram, err := pele.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	type anchor struct {
		Class string  `xml:"class,attr"`
		Note  string  `xml:"data-href,attr"`
		Href  *string `xml:"href,attr"`
	}
	for _, tc := range []struct {
		name    string
		disable bool
	}{
		{"enabled", false},
		{"disabled", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := diagram.Render(pele.Options{Resources: scene.ResourcePolicy{DisableLinks: tc.disable}})
			if err != nil {
				t.Fatal(err)
			}
			var document struct {
				Anchors []anchor `xml:"a"`
			}
			if err := xml.Unmarshal([]byte(r.SVG), &document); err != nil {
				t.Fatal(err)
			}
			if tc.disable {
				if len(r.Links) != 0 || len(document.Anchors) != 0 {
					t.Fatalf("disabled links returned %v and SVG anchors %v", r.Links, document.Anchors)
				}
				return
			}
			want := []pele.LinkInfo{
				{ID: "note", Href: "javascript:tag", Internal: true},
				{ID: "fragment", Href: "#section"},
			}
			if len(r.Links) != len(want) || !slices.Contains(r.Links, want[0]) || !slices.Contains(r.Links, want[1]) {
				t.Errorf("links = %+v, want %+v", r.Links, want)
			}
			var note, fragment bool
			for _, a := range document.Anchors {
				switch {
				case a.Class == "internal-link" && a.Note == "javascript:tag" && a.Href == nil:
					note = true
				case a.Class == "" && a.Note == "" && a.Href != nil && *a.Href == "#section":
					fragment = true
				default:
					t.Errorf("unexpected SVG anchor %+v", a)
				}
			}
			if !note || !fragment {
				t.Errorf("SVG note metadata or ordinary fragment missing: %+v", document.Anchors)
			}
		})
	}
}

func TestFlowchartLinksFollowRenderPolicy(t *testing.T) {
	const source = `flowchart TB
  note["Notes &amp; guides"]:::internal-link
  "Section ID"[[Section]]
  web[Web page]
  manual[Manual]
  bad[Blocked URL]
  click "Section ID" "#members"
  click web "https://example.test/page?q=A%26B"
  click manual "notes://open?ref=guides"
  click bad "javascript&colon;alert(1)"
`
	diagram, err := pele.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	const url = "https://example.test/page?q=A%26B"
	want := []pele.LinkInfo{
		{ID: "note", Href: "Notes & guides", Internal: true},
		{ID: "Section ID", Href: "#members"},
		{ID: "web", Href: url},
		{ID: "manual", Href: "notes://open?ref=guides"},
	}
	rel := "noreferrer"
	for _, tc := range []struct {
		name   string
		policy scene.ResourcePolicy
		want   []pele.LinkInfo
		rel    string
	}{
		{"default", scene.ResourcePolicy{}, want[:3], "noopener"},
		{"only relative", scene.ResourcePolicy{LinkSchemes: []string{}, LinkRel: &rel}, want[:2], rel},
		{"custom scheme", scene.ResourcePolicy{LinkSchemes: []string{"https", "notes"}}, want, "noopener"},
		{"disabled", scene.ResourcePolicy{DisableLinks: true}, nil, ""},
		{"default again", scene.ResourcePolicy{}, want[:3], "noopener"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := diagram.Render(pele.Options{Resources: tc.policy, IDPrefix: "example"})
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Links) != len(tc.want) {
				t.Errorf("reported %v, want %v", result.Links, tc.want)
			}
			var document struct {
				Links []struct {
					Href string `xml:"href,attr"`
					Rel  string `xml:"rel,attr"`
					Note string `xml:"data-href,attr"`
				} `xml:"a"`
			}
			if err := xml.Unmarshal([]byte(result.SVG), &document); err != nil {
				t.Fatal(err)
			}
			hrefs := make(map[string]string)
			for _, anchor := range document.Links {
				if anchor.Href == "" || anchor.Rel != tc.rel {
					t.Errorf("unexpected SVG anchor %+v", anchor)
				}
				hrefs[anchor.Href] = anchor.Note
			}
			if len(hrefs) != len(tc.want) {
				t.Errorf("SVG hrefs = %v, want %v", hrefs, tc.want)
			}
			for _, link := range tc.want {
				note, drawn := hrefs[link.Href]
				if !slices.Contains(result.Links, link) || !drawn || (note != "") != link.Internal {
					t.Errorf("missing logical link %+v in %v or SVG hrefs %v", link, result.Links, hrefs)
				}
			}
		})
	}
}
