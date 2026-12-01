package compat_test

import (
	"encoding/xml"
	"io"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
)

func checkDrawing(t *testing.T, drawing scene.Drawing) {
	t.Helper()
	if !positive(drawing.Width) || !positive(drawing.Height) {
		t.Fatalf("layout dimensions %g × %g must be positive and finite", drawing.Width, drawing.Height)
	}
	for i, e := range drawing.Elements {
		for _, n := range []float64{e.X, e.Y, e.W, e.H, e.R, e.Size, e.Style.Width} {
			if !finite(n) {
				t.Fatalf("element %d (%s) has non-finite geometry: %+v", i+1, e.Kind, e)
			}
		}
		for _, p := range e.Points {
			if !finite(p.X) || !finite(p.Y) {
				t.Fatalf("element %d (%s) has a non-finite point: %+v", i+1, e.Kind, p)
			}
		}
		for _, d := range e.Style.Dash {
			if !finite(d) || d < 0 {
				t.Fatalf("element %d (%s) has an invalid dash length: %g", i+1, e.Kind, d)
			}
		}
		if e.Style.Width < 0 {
			t.Fatalf("element %d (%s) has a negative stroke width: %g", i+1, e.Kind, e.Style.Width)
		}
		switch e.Kind {
		case "image":
			if e.W <= 0 || e.H <= 0 || strings.TrimSpace(e.Source) == "" {
				t.Fatalf("element %d has invalid image dimensions or source: %g × %g, %q", i+1, e.W, e.H, e.Source)
			}
		case "rect", "ellipse":
			if e.W < 0 || e.H < 0 || e.R < 0 {
				t.Fatalf("element %d (%s) has a negative size or radius: %+v", i+1, e.Kind, e)
			}
		case "polyline", "polygon":
			minimum := 2
			if e.Kind == "polygon" {
				minimum = 3
			}
			if len(e.Points) < minimum {
				t.Fatalf("element %d (%s) has too few points: %d", i+1, e.Kind, len(e.Points))
			}
		case "text":
			if e.Size <= 0 || !slices.Contains([]string{"start", "middle", "end"}, e.Anchor) {
				t.Fatalf("element %d has invalid text geometry: size %g, anchor %q", i+1, e.Size, e.Anchor)
			}
		default:
			t.Fatalf("element %d has unknown kind %q", i+1, e.Kind)
		}
	}
}

const svgNamespace = "http://www.w3.org/2000/svg"

type svgContent struct {
	shapes, routes          int
	labels                  []svgLabel
	images                  []svgImage
	metadata                []svgMetadata
	labelledBy, describedBy string
}

type svgImage struct {
	href, aspectRatio string
	width, height     float64
}

type svgMetadata struct {
	kind, id, text string
	atRoot         bool
}

type svgLabel struct {
	text string
	x, y float64
}

func checkSVG(t *testing.T, result pele.Result, drawing scene.Drawing, kind diagramType) svgContent {
	t.Helper()
	if result.Type != kind.canonical || result.MermaidType != kind.mermaid {
		t.Errorf("result type = %q / %q, want %q / %q", result.Type, result.MermaidType, kind.canonical, kind.mermaid)
	}
	if !positive(result.Width) || !positive(result.Height) || result.Width != drawing.Width || result.Height != drawing.Height {
		t.Fatalf("result dimensions %g × %g differ from layout %g × %g", result.Width, result.Height, drawing.Width, drawing.Height)
	}
	decoder := xml.NewDecoder(strings.NewReader(result.SVG))
	var content svgContent
	var depth, roots, index, labelDepth, metadataDepth int
	var label, metadataText strings.Builder
	var labelPoint scene.Point
	var metadata svgMetadata
	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("invalid SVG XML at byte %d: %v", decoder.InputOffset(), err)
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			depth++
			if tok.Name.Space != svgNamespace {
				t.Fatalf("SVG element %q has namespace %q", tok.Name.Local, tok.Name.Space)
			}
			if depth == 1 {
				roots++
				if roots != 1 || tok.Name.Local != "svg" {
					t.Fatalf("expected one svg root, found %q (root %d)", tok.Name.Local, roots)
				}
				checkSVGRoot(t, tok, result)
				content.labelledBy = attr(tok, "aria-labelledby")
				content.describedBy = attr(tok, "aria-describedby")
				continue
			}
			if metadataDepth != 0 {
				t.Fatalf("SVG %s contains nested element %q", metadata.kind, tok.Name.Local)
			}
			switch tok.Name.Local {
			case "svg":
				t.Fatal("unexpected nested svg root")
			case "rect", "ellipse", "polyline", "polygon", "text", "image":
				if index >= len(drawing.Elements) {
					t.Fatalf("SVG has an extra %s at primitive %d", tok.Name.Local, index+1)
				}
				e := drawing.Elements[index]
				index++
				var imageHref string
				if e.Kind == "image" {
					imageHref = (scene.ResourcePolicy{}).Image(e.Source)
					if imageHref == "" {
						// A filtered resource retains the frame used by layout.
						e.Kind = "rect"
					}
				}
				if tok.Name.Local != e.Kind {
					t.Fatalf("SVG primitive %d (%s) differs from layout primitive %s", index, tok.Name.Local, e.Kind)
				}
				checkSVGElement(t, tok, e)
				if e.Kind == "image" {
					content.images = append(content.images, checkSVGImage(t, tok, e, imageHref))
					continue
				}
				if attr(tok, "fill") != "none" || attr(tok, "stroke") != "none" {
					switch e.Kind {
					case "text":
						labelDepth = depth
						labelPoint = scene.Point{X: e.X, Y: e.Y}
					case "rect", "ellipse":
						if e.W > 0 && e.H > 0 {
							content.shapes++
						}
					case "polygon":
						if hasArea(e.Points) {
							content.shapes++
						}
					case "polyline":
						if slices.ContainsFunc(e.Points[1:], func(p scene.Point) bool { return p != e.Points[0] }) {
							content.routes++
						}
					}
				}
			case "tspan":
				if labelDepth != 0 {
					label.WriteByte(' ')
				}
				for _, name := range []string{"x", "y"} {
					if value := attr(tok, name); value != "" {
						svgNumber(t, value)
					}
				}
			case "title", "desc":
				metadataDepth = depth
				metadata = svgMetadata{kind: tok.Name.Local, id: attr(tok, "id"), atRoot: depth == 2}
			case "a", "g":
			default:
				t.Fatalf("unexpected SVG element %q", tok.Name.Local)
			}
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(tok)) != "" {
				t.Fatal("unexpected character data outside the SVG root")
			}
			if metadataDepth != 0 {
				metadataText.Write(tok)
			} else if labelDepth != 0 {
				label.Write(tok)
			}
		case xml.EndElement:
			if metadataDepth == depth {
				metadata.text = metadataText.String()
				content.metadata = append(content.metadata, metadata)
				metadataText.Reset()
				metadataDepth = 0
			}
			if labelDepth == depth {
				if text := strings.Join(strings.Fields(label.String()), " "); text != "" {
					content.labels = append(content.labels, svgLabel{text, labelPoint.X, labelPoint.Y})
				}
				label.Reset()
				labelDepth = 0
			}
			depth--
		}
	}
	if roots != 1 || depth != 0 || index != len(drawing.Elements) {
		t.Fatalf("SVG roots = %d, remaining depth = %d, serialized %d of %d layout elements", roots, depth, index, len(drawing.Elements))
	}
	return content
}

func checkSVGRoot(t *testing.T, root xml.StartElement, result pele.Result) {
	t.Helper()
	checkSVGNumbers(t, root, "width height", result.Width, result.Height)
	viewBox := svgNumbers(t, attr(root, "viewBox"))
	if !slices.Equal(viewBox, []float64{0, 0, result.Width, result.Height}) {
		t.Errorf("SVG viewBox = %v, want [0 0 %g %g]", viewBox, result.Width, result.Height)
	}
	classes := strings.Fields(attr(root, "class"))
	if !slices.Contains(classes, "pele") || !slices.Contains(classes, "pele-"+result.Type) || attr(root, "aria-roledescription") != result.Type {
		t.Errorf("SVG root classes or aria-roledescription do not identify %q", result.Type)
	}
}

func checkSVGElement(t *testing.T, tag xml.StartElement, e scene.Element) {
	t.Helper()
	switch e.Kind {
	case "rect":
		checkSVGNumbers(t, tag, "x y width height", e.X, e.Y, e.W, e.H)
		if e.R != 0 || attr(tag, "rx") != "" {
			checkSVGNumbers(t, tag, "rx", e.R)
		}
	case "image":
		checkSVGNumbers(t, tag, "x y width height", e.X, e.Y, e.W, e.H)
	case "ellipse":
		checkSVGNumbers(t, tag, "cx cy rx ry", e.X, e.Y, e.W, e.H)
	case "polyline", "polygon":
		coords := svgNumbers(t, attr(tag, "points"))
		if len(coords) != 2*len(e.Points) {
			t.Fatalf("SVG %s has %d coordinates, want %d", e.Kind, len(coords), 2*len(e.Points))
		}
		for i, p := range e.Points {
			if coords[2*i] != p.X || coords[2*i+1] != p.Y {
				t.Fatalf("SVG %s point %d differs from layout %+v", e.Kind, i+1, p)
			}
		}
	case "text":
		checkSVGNumbers(t, tag, "x y font-size", e.X, e.Y, e.Size)
		if anchor := attr(tag, "text-anchor"); anchor != e.Anchor {
			t.Errorf("SVG text-anchor = %q, want %q", anchor, e.Anchor)
		}
	}
	if e.Style.Width != 0 || attr(tag, "stroke-width") != "" {
		checkSVGNumbers(t, tag, "stroke-width", e.Style.Width)
	}
	if dash := attr(tag, "stroke-dasharray"); dash != "" {
		if got := svgNumbers(t, dash); !slices.Equal(got, e.Style.Dash) {
			t.Errorf("SVG %s dash = %v, want %v", e.Kind, got, e.Style.Dash)
		}
	} else if slices.ContainsFunc(e.Style.Dash, positive) {
		t.Errorf("SVG %s dropped dash %v", e.Kind, e.Style.Dash)
	}
}

func checkSVGImage(t *testing.T, tag xml.StartElement, e scene.Element, wantHref string) svgImage {
	t.Helper()
	href := attr(tag, "href")
	parsed, err := url.Parse(href)
	if err != nil || href == "" || strings.HasPrefix(href, "//") ||
		parsed.Scheme != "" && (parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Hostname() == "") {
		t.Errorf("invalid SVG image href %q", href)
	}
	if href != wantHref {
		t.Errorf("SVG image href = %q, want %q from layout source %q", href, wantHref, e.Source)
	}
	wantRatio := "xMidYMid meet"
	switch e.ImageFit {
	case "fill":
		wantRatio = "none"
	case "slice":
		wantRatio = "xMidYMid slice"
	}
	ratio := attr(tag, "preserveAspectRatio")
	if ratio != wantRatio {
		t.Errorf("SVG image preserveAspectRatio = %q, want %q for fit %q", ratio, wantRatio, e.ImageFit)
	}
	return svgImage{href: href, aspectRatio: ratio, width: e.W, height: e.H}
}

func checkSVGNumbers(t *testing.T, tag xml.StartElement, names string, want ...float64) {
	t.Helper()
	for i, name := range strings.Fields(names) {
		if got := svgNumber(t, attr(tag, name)); got != want[i] {
			t.Errorf("SVG %s %s = %g, want %g from layout", tag.Name.Local, name, got, want[i])
		}
	}
}

func attr(tag xml.StartElement, name string) string {
	for _, a := range tag.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

const decimal = `[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`

var singleNumber = regexp.MustCompile(`^` + decimal + `$`)
var numberList = regexp.MustCompile(`^\s*` + decimal + `(?:(?:\s*,\s*|\s+)` + decimal + `)*\s*$`)

func svgNumber(t *testing.T, value string) float64 {
	t.Helper()
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || !finite(n) || !singleNumber.MatchString(value) {
		t.Fatalf("invalid SVG number %q", value)
	}
	return n
}

func svgNumbers(t *testing.T, value string) []float64 {
	t.Helper()
	if !numberList.MatchString(value) {
		t.Fatalf("invalid SVG number list %q", value)
	}
	var numbers []float64
	for _, part := range strings.Fields(strings.ReplaceAll(value, ",", " ")) {
		numbers = append(numbers, svgNumber(t, part))
	}
	return numbers
}

func hasArea(points []scene.Point) bool {
	a := points[0]
	var b scene.Point
	for i := 1; i < len(points); i++ {
		if points[i] == a {
			continue
		}
		b = points[i]
		for _, c := range points[i+1:] {
			if (b.X-a.X)*(c.Y-a.Y) != (b.Y-a.Y)*(c.X-a.X) {
				return true
			}
		}
		return false
	}
	return false
}

func positive(n float64) bool { return n > 0 && finite(n) }

func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }
