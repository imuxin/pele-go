package scene_test

import (
	"strings"
	"testing"

	"github.com/imuxin/pele-go/scene"
)

func TestResourcePolicy(t *testing.T) {
	for _, tc := range []struct {
		raw         string
		policy      scene.ResourcePolicy
		link, image string
	}{
		{raw: "https://example.test/a?b=A%26B", link: "https://example.test/a?b=A%26B", image: "https://example.test/a?b=A%26B"},
		{raw: "mailto:a@example.test", link: "mailto:a@example.test"},
		{raw: "obsidian://open?vault=A", policy: scene.ResourcePolicy{LinkSchemes: []string{"Obsidian"}}, link: "obsidian://open?vault=A"},
		{raw: "assets:icons/portrait", policy: scene.ResourcePolicy{ImageSchemes: []string{"ASSETS"}}, image: "assets:icons/portrait"},
		{raw: "https://example.test/a", policy: scene.ResourcePolicy{LinkSchemes: []string{}, ImageSchemes: []string{}}},
		{raw: "./literal.png#view", policy: scene.ResourcePolicy{LinkSchemes: []string{}, ImageSchemes: []string{}}, link: "./literal.png#view", image: "./literal.png#view"},
		{raw: "./a.png", policy: scene.ResourcePolicy{DisableLinks: true}, image: "./a.png"},
		{raw: "./a.png", policy: scene.ResourcePolicy{DisableImages: true}, link: "./a.png"},
	} {
		if link, img := tc.policy.Link(tc.raw), tc.policy.Image(tc.raw); link != tc.link || img != tc.image {
			t.Errorf("%+v on %q gives link %q, image %q, want %q and %q", tc.policy, tc.raw, link, img, tc.link, tc.image)
		}
	}
	p := scene.ResourcePolicy{LinkSchemes: []string{"javascript", "data", "vbscript"}, ImageSchemes: []string{"javascript", "data", "vbscript"}}
	for _, raw := range []string{
		"JavaScript:blocked", "#106;avascript&colon;blocked", "%256Aavascript%3Ablocked",
		"java&NewLine;script:blocked", "DATA:image/png;base64,AA==", "vbscript:blocked", "//example.test/a", "%2f%2fexample.test/a",
	} {
		if link, img := p.Link(raw), p.Image(raw); link != "" || img != "" {
			t.Errorf("active URL %q passed as link %q, image %q", raw, link, img)
		}
	}
}

func TestSVGResourceBoundaries(t *testing.T) {
	var d scene.Drawing
	d.Width, d.Height = 240, 80
	d.Image(8, 9, 48, 32, "assets:kit/icon.png?one=1&amp;two=2", "slice", scene.Style{
		ID: "icon", Href: "#preview", Tooltip: "Read &lt;Preview&gt;", Target: "_blank",
	})
	d.Rect(70, 9, 48, 32, 0, scene.Style{ID: "note", Internal: true, Href: "javascript:tag", Target: "_top"})
	d.Rect(124, 9, 48, 32, 0, scene.Style{ID: "page", Href: "./other", Target: `bad" onload="bad`})
	d.Image(180, 9, 48, 32, "./local.png", "fill", scene.Style{})

	rel := `external nofollow"<example>`
	opts := scene.SVGOptions{Resources: scene.ResourcePolicy{ImageSchemes: []string{"assets"}, LinkRel: &rel}}
	root := parseSVG(t, render(t, d, opts))
	if len(root.Children) != 4 {
		t.Fatalf("got %d children, want four", len(root.Children))
	}
	icon, note, page, local := root.Children[0], root.Children[1], root.Children[2], root.Children[3]
	assertAttrs(t, icon, map[string]string{"href": "#preview", "target": "_blank", "rel": rel})
	picture := icon.Children[0]
	if picture.XMLName.Local != "image" || picture.Children[0].Text != "Read <Preview>" {
		t.Fatalf("unexpected picture and tooltip %+v", picture)
	}
	assertAttrs(t, picture, map[string]string{
		"x": "8", "y": "9", "width": "48", "height": "32", "href": "assets:kit/icon.png?one=1&two=2", "preserveAspectRatio": "xMidYMid slice",
	})
	assertAttrs(t, note, map[string]string{"class": "internal-link", "data-href": "javascript:tag", "href": "", "rel": "", "target": ""})
	assertAttrs(t, page, map[string]string{"href": "./other", "rel": rel, "target": ""})
	assertAttrs(t, local, map[string]string{"href": "./local.png", "preserveAspectRatio": "none"})

	empty := ""
	opts.Resources.LinkRel, opts.Resources.DisableImages = &empty, true
	root = parseSVG(t, render(t, d, opts))
	if root.Children[0].attr("href") != "#preview" || root.Children[0].attr("rel") != "" || root.Children[0].Children[0].XMLName.Local != "rect" {
		t.Fatalf("expected linked placeholder with the explicit empty rel")
	}
	opts.Resources.DisableImages, opts.Resources.DisableLinks = false, true
	svg := render(t, d, opts)
	if strings.Contains(svg, "<a ") || strings.Contains(svg, "data-href=") || !strings.Contains(svg, "<image ") {
		t.Fatalf("disabling links affected pictures or left a clickable target: %s", svg)
	}
}
