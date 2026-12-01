// Package pele parses Mermaid diagrams and renders them as Go drawings or SVG.
package pele

import (
	"errors"
	"fmt"
	"time"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/token"
)

// DefaultLimit is the default source size limit in UTF-16 code units.
const DefaultLimit = syntax.DefaultSourceLimit

const defaultOutputLimit = 4_000_000

// Options supplies host settings for one operation. The zero value uses defaults.
// Limit, MaxEdges, and Config apply when parsing. Responsive overrides the source
// configuration when set. Resources controls links and images for each layout or render.
type Options struct {
	FontSize, MaxWidth, Padding float64
	Now                         time.Time
	Measurer                    func(string, float64) float64
	// Icons resolves icon names to scene geometry for one layout.
	Icons scene.IconResolver
	// Math resolves TeX labels to scene geometry in diagram types that support math.
	Math                         scene.MathResolver
	Responsive                   *bool
	IDPrefix                     string
	FontFamily, FontFamilyMono   string
	Limit, MaxEdges, OutputLimit int
	Theme                        *token.Theme
	Resources                    scene.ResourcePolicy
	Config                       map[string]any
}

// LinkInfo identifies a link or note reference emitted in the SVG.
type LinkInfo struct {
	// ID is the source element ID.
	ID string
	// Href is the filtered URL for an ordinary link and the note identifier for
	// an internal link. Treat the note identifier as metadata even when the SVG
	// also has a navigable href.
	Href string
	// Internal reports a Mermaid note reference.
	Internal bool
}

// Result contains a rendered SVG, its dimensions, and its diagram and link metadata.
type Result struct {
	SVG               string
	Type, MermaidType string
	Width, Height     float64
	Links             []LinkInfo
}

// Diagram is a parsed diagram that can be laid out or rendered concurrently.
type Diagram struct {
	model             scene.Model
	kind, mermaidType string
	title             string
	responsive        bool
}

// Parse preprocesses and parses Mermaid source. The first optional Options sets
// the host limits and initial diagram configuration.
func Parse(source string, options ...Options) (*Diagram, error) {
	opts := firstOptions(options)
	in, err := syntax.Prepare(source, opts.Limit, opts.MaxEdges, opts.Config)
	if err != nil {
		return nil, diagramError(err, in.Type, in.MermaidType)
	}
	parse := builtIn(in.Type)
	if parse == nil {
		return nil, &Error{
			Code: syntax.CodeUnsupportedDiagram, Type: in.Type, MermaidType: in.MermaidType,
			Message: fmt.Sprintf("Diagram type %q is not supported yet.", in.Type),
		}
	}
	model, err := parse(in)
	if err != nil {
		return nil, diagramError(err, in.Type, in.MermaidType)
	}
	section, _ := in.Config[configSection(in.Type)].(map[string]any)
	useMaxWidth, specified := section["useMaxWidth"].(bool)
	return &Diagram{
		model: model, kind: in.Type, mermaidType: in.MermaidType,
		title: in.Title, responsive: !specified || useMaxWidth,
	}, nil
}

// Type returns the diagram's canonical type, such as "flowchart".
func (d *Diagram) Type() string { return d.kind }

// MermaidType returns the detected Mermaid type, such as "flowchart-elk".
func (d *Diagram) MermaidType() string { return d.mermaidType }

// DetectType returns the canonical diagram type. Unrecognized input yields an empty string.
func DetectType(source string) string {
	kind, _ := syntax.Detect(source)
	return kind
}

// Supports reports whether the source names an available diagram type.
func Supports(source string) bool {
	return builtIn(DetectType(source)) != nil
}

// Render parses and renders Mermaid source using the first optional Options.
func Render(source string, options ...Options) (Result, error) {
	diagram, err := Parse(source, options...)
	if err != nil {
		return Result{}, err
	}
	return diagram.Render(options...)
}

// Layout computes a new drawing using the first optional Options. Resolved
// labels are included as ordinary scene elements.
func (d *Diagram) Layout(options ...Options) (scene.Drawing, error) {
	if d == nil || d.model == nil {
		return scene.Drawing{}, &Error{Code: syntax.CodeSemantic, Message: "Diagram has not been parsed."}
	}
	opts := firstOptions(options)
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	theme := opts.Theme
	if theme == nil {
		theme = token.Default()
	}
	layout := scene.Options{
		FontSize: opts.FontSize, MaxWidth: opts.MaxWidth, Padding: opts.Padding,
		Now: now, Measurer: opts.Measurer, Resources: opts.Resources,
		Diagram: theme.Diagram.Normalized(),
	}
	math := opts.Math
	if !supportsMathLabels(d.kind) {
		math = nil
	}
	rich := layout.WithResolvers(opts.Icons, math)
	drawing, err := d.model.Layout(rich)
	if err != nil {
		return scene.Drawing{}, diagramError(err, d.kind, d.mermaidType)
	}
	return rich.ExpandLabels(completeTitle(drawing, d.title, layout)), nil
}

// Render computes a new drawing and serializes it as SVG using the first optional Options.
func (d *Diagram) Render(options ...Options) (Result, error) {
	drawing, err := d.Layout(options...)
	if err != nil {
		return Result{}, err
	}
	opts := firstOptions(options)
	responsive := d.responsive
	if opts.Responsive != nil {
		responsive = *opts.Responsive
	}
	outputLimit := opts.OutputLimit
	if outputLimit <= 0 {
		outputLimit = defaultOutputLimit
	}
	svg, err := scene.SVG(drawing, scene.SVGOptions{
		Type: d.kind, IDPrefix: opts.IDPrefix, FontFamily: opts.FontFamily,
		FontFamilyMono: opts.FontFamilyMono, Theme: opts.Theme, Responsive: responsive,
		OutputLimit: outputLimit, Resources: opts.Resources,
	})
	if errors.Is(err, scene.ErrOutputLimit) {
		return Result{}, &Error{
			Code: syntax.CodeLimit, Type: d.kind, MermaidType: d.mermaidType,
			Message: fmt.Sprintf("Diagram output is longer than the limit of %d bytes.", outputLimit), cause: err,
		}
	}
	if err != nil {
		return Result{}, diagramError(err, d.kind, d.mermaidType)
	}
	return Result{
		SVG: svg, Type: d.kind, MermaidType: d.mermaidType,
		Width: drawing.Width, Height: drawing.Height, Links: drawingLinks(drawing, opts.Resources),
	}, nil
}

func firstOptions(options []Options) Options {
	if len(options) != 0 {
		return options[0]
	}
	return Options{}
}

func drawingLinks(drawing scene.Drawing, resources scene.ResourcePolicy) []LinkInfo {
	if resources.DisableLinks {
		return nil
	}
	var links []LinkInfo
	seen := make(map[LinkInfo]struct{})
	for _, el := range drawing.Elements {
		if el.Style.Href == "" && el.Style.Note == "" {
			continue
		}
		switch el.Kind {
		case "rect", "ellipse", "polyline", "polygon", "text", "image":
		case "path":
			if !hasPathOp(el.Path) {
				continue
			}
		default:
			continue
		}
		style := resources.ResolveLink(el.Style)
		href := style.Href
		if style.Internal && style.Note != "" {
			href = style.Note
		}
		if href == "" {
			continue
		}
		link := LinkInfo{ID: style.ID, Href: href, Internal: style.Internal}
		if _, ok := seen[link]; !ok {
			links = append(links, link)
			seen[link] = struct{}{}
		}
	}
	return links
}

func hasPathOp(cmds []scene.PathCmd) bool {
	for _, cmd := range cmds {
		switch cmd.Op {
		case scene.PathMove, scene.PathLine, scene.PathQuad, scene.PathCube:
			return true
		}
	}
	return false
}
