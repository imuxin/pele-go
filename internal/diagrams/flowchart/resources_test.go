package flowchart

import (
	"encoding/xml"
	"slices"
	"strings"
	"testing"

	"github.com/imuxin/pele-go/scene"
)

func TestFlowchartResourcePolicy(t *testing.T) {
	const source = `---
config:
  flowchart:
    linkSchemes: [obsidian]
    imageSchemes: [assets]
---
flowchart LR
  I@{img: "https://example.test/view.png?one=1&amp;two=2", w: 100, h: 52, constraint: on, label: "Preview", pos: t}
  I leads@--> N["Folder/Note#Heading"]:::internal-link
  B@{img: "assets:avatars/main", w: 36, h: 28} --> E["Open &amp; edit"]:::internal-link
  C@{img: "data:image/png;base64,AA==", label: "Unsafe resource"}
  D["javascript:blocked"]:::internal-link
  click I href "#preview" "View &lt;preview&gt;" _blank
  click E "obsidian://open?vault=A%26B" "Open &quot;Vault&quot;" _top
`
	m := parseForTest(t, source)
	original := renderForTest(t, m, scene.Options{})
	image := findElement(t, original, "I")
	if image.Kind != "image" || image.Source != "https://example.test/view.png?one=1&two=2" || image.ImageFit != "meet" || image.W != 100 || image.H != 52 {
		t.Fatalf("wrong layout for the web picture: %+v", image)
	}
	if image.Style.Href != "#preview" || image.Style.Internal || image.Style.Target != "_blank" || image.Style.Tooltip != "View &lt;preview&gt;" {
		t.Fatalf("wrong metadata for a fragment click: %+v", image.Style)
	}
	if s := findElement(t, original, "N").Style; !s.Internal || s.Href != "Folder/Note#Heading" || s.Note != s.Href {
		t.Fatalf("wrong internal note: %+v", s)
	}
	if s := findElement(t, original, "D").Style; !s.Internal || s.Href != "" || s.Note != "javascript:blocked" {
		t.Fatalf("unsafe note must be inert: %+v", s)
	}
	if b, e := findElement(t, original, "B"), findElement(t, original, "E"); b.Kind != "rect" || e.Style.Href != "" {
		t.Fatalf("source config widened default permissions: image %+v, click %+v", b, e.Style)
	}

	policy := scene.ResourcePolicy{LinkSchemes: []string{"obsidian"}, ImageSchemes: []string{"assets", "data"}}
	custom := renderForTest(t, m, scene.Options{Resources: policy})
	if b, c := findElement(t, custom, "B"), findElement(t, custom, "C"); b.Kind != "image" || b.Source != "assets:avatars/main" || b.ImageFit != "fill" || c.Kind != "rect" {
		t.Fatalf("wrong handling of custom and blocked picture sources: %+v %+v", b, c)
	}
	if s := findElement(t, custom, "E").Style; s.Href != "obsidian://open?vault=A%26B" || s.Internal || s.Target != "_top" {
		t.Fatalf("wrong custom link: %+v", s)
	}
	if !slices.ContainsFunc(custom.Elements, func(e scene.Element) bool {
		return e.Kind == "text" && e.Style.ID == "E" && e.Style.Internal && e.Style.Note == "Open & edit"
	}) {
		t.Fatal("the same node should also retain its note link")
	}

	disabledPolicy := scene.ResourcePolicy{DisableLinks: true, DisableImages: true}
	disabled := renderForTest(t, m, scene.Options{Resources: disabledPolicy})
	if original.Width != disabled.Width || original.Height != disabled.Height || original.Width != custom.Width || original.Height != custom.Height ||
		!slices.Equal(findElement(t, original, "leads").Points, findElement(t, disabled, "leads").Points) {
		t.Fatal("resource choices changed drawing geometry")
	}
	fallback := findElement(t, disabled, "I")
	if fallback.Kind != "rect" || fallback.X != image.X || fallback.Y != image.Y || fallback.W != image.W || fallback.H != image.H ||
		slices.ContainsFunc(disabled.Elements, func(e scene.Element) bool { return e.Kind == "image" || e.Style.Href != "" || e.Style.Note != "" }) {
		t.Fatalf("disabled layout retained a resource or moved the placeholder: %+v", fallback)
	}

	svg, err := scene.SVG(original, scene.SVGOptions{Type: "flowchart", Resources: scene.ResourcePolicy{DisableLinks: true}})
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Picture struct {
			URL   string `xml:"href,attr"`
			Fit   string `xml:"preserveAspectRatio,attr"`
			Title string `xml:"title"`
		} `xml:"image"`
	}
	if err := xml.Unmarshal([]byte(svg), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Picture.URL != image.Source || parsed.Picture.Fit != "xMidYMid meet" || parsed.Picture.Title != "View <preview>" || strings.Contains(svg, "<a ") {
		t.Fatalf("expected only an image resource and a readable tooltip, got %+v", parsed)
	}
}
