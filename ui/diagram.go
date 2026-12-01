// Package ui renders Pele diagrams as native MyGo elements.
package ui

import (
	"errors"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token"
)

// DiagramProps configures the optional presentation and layout of a Diagram.
type DiagramProps struct {
	// Width and Height are the viewport size in DIPs. Unset dimensions follow
	// the drawing's intrinsic size or derive from the other dimension's ratio.
	// The drawing fits the viewport uniformly and is centered within it.
	Width, Height float32
	// Label and Description override the drawing's accessible metadata.
	Label, Description string
	// LayoutWidth passes a width hint to pele.Options.MaxWidth, in scene units.
	// It applies only when Diagram computes the layout.
	LayoutWidth float64
	// Drawing reuses a layout, for example one also passed to scene.SVG.
	// Treat it as read-only and supply a new pointer when the layout changes.
	Drawing *scene.Drawing
	// Resources uses the same link and image rules as SVG. A supplied Drawing
	// can already have fewer resources if its layout used a stricter policy.
	Resources scene.ResourcePolicy
	// ResolveImage receives a permitted source and returns a prepared bitmap
	// or SVG. It runs during build, which may repeat. A nil callback or an
	// unavailable image shows a placeholder.
	ResolveImage func(string) mygo.ImageSource
	// OnLink handles activation of a permitted hyperlink. Nil displays static
	// geometry. Internal in the payload identifies a Mermaid note link.
	OnLink func(pele.LinkInfo)
}

// Diagram draws a parsed diagram using the first optional DiagramProps and
// the active subtree's theme. A nil parsed diagram shows an empty status.
// A layout error shows an alert with the diagnostic. The element retains
// its layout between builds. To key it, pass c.Key(key) as the context.
func Diagram(c *mygo.Context, parsed *pele.Diagram, props ...DiagramProps) mygo.Element {
	if !c.Valid() {
		return mygo.Element{}
	}
	var options DiagramProps
	if len(props) > 0 {
		options = props[0]
	}
	options.Width = positiveSize(float64(options.Width))
	options.Height = positiveSize(float64(options.Height))
	tokens := theme.From(c)
	element := mygo.Box(c)
	state := mygo.Local(element, diagramStateKey{}, func() diagramState { return diagramState{} })
	if parsed == nil {
		*state = diagramState{}
		return diagramMessage(c, element, options, tokens, nil)
	}

	key := diagramLayoutKey{
		drawing: options.Drawing,
		font:    mygo.Font{Family: tokens.Metrics.Font, Lang: c.Locale()},
	}
	if key.drawing == nil {
		key.parsed = parsed
		key.diagram = tokens.Diagram.Normalized()
		if positiveSize(options.LayoutWidth) > 0 {
			key.maxWidth = options.LayoutWidth
		}
	}
	state.update(key, options.Resources)
	if state.err != nil {
		return diagramMessage(c, element, options, tokens, state.err)
	}

	drawing := state.drawing
	width, height := drawing.viewportSize(options.Width, options.Height)
	if width == 0 || height == 0 {
		return diagramMessage(c, element, options, tokens, errors.New("diagram viewport does not have usable dimensions"))
	}
	tokens = drawing.resolveTheme(tokens)
	label := preferText(options.Label, preferText(drawing.title, defaultDiagramLabel(parsed.Type())))
	description := preferText(options.Description, preferText(drawing.description, drawing.summary))
	element = element.Size(width, height).Label(label).Description(description)
	images := drawing.resolveImages(options.Resources, options.ResolveImage)
	if options.OnLink != nil {
		links := drawing.resolveLinks(options.Resources, images, tokens)
		if len(links) != 0 {
			return drawing.interactiveView(c, element, tokens, images, links, options.OnLink)
		}
	}
	return element.Role(mygo.RoleImage).Draw(func(p *mygo.Painter, bounds mygo.Rect) {
		drawing.paint(p, drawing.viewport(bounds), tokens, images)
	})
}

type diagramStateKey struct{}

type diagramLayoutKey struct {
	parsed   *pele.Diagram
	drawing  *scene.Drawing
	maxWidth float64
	font     mygo.Font
	diagram  token.DiagramStyle
}

type diagramState struct {
	key       diagramLayoutKey
	resources scene.ResourcePolicy
	drawing   diagramDrawing
	err       error
}

func (s *diagramState) update(key diagramLayoutKey, resources scene.ResourcePolicy) {
	// A precomputed drawing only needs resource filtering at presentation.
	// LinkRel is an SVG attribute and has no effect on native layout.
	if key.drawing != nil {
		resources = scene.ResourcePolicy{}
	}
	resources.LinkRel = nil
	if s.key == key && sameLayoutResources(s.resources, resources) {
		return
	}
	resources.LinkSchemes = slices.Clone(resources.LinkSchemes)
	resources.ImageSchemes = slices.Clone(resources.ImageSchemes)
	*s = layoutDiagram(key, resources)
}

func sameLayoutResources(a, b scene.ResourcePolicy) bool {
	return a.DisableLinks == b.DisableLinks && a.DisableImages == b.DisableImages &&
		(a.LinkSchemes == nil) == (b.LinkSchemes == nil) && slices.Equal(a.LinkSchemes, b.LinkSchemes) &&
		(a.ImageSchemes == nil) == (b.ImageSchemes == nil) && slices.Equal(a.ImageSchemes, b.ImageSchemes)
}

func layoutDiagram(key diagramLayoutKey, resources scene.ResourcePolicy) diagramState {
	state := diagramState{key: key, resources: resources}
	labels := newLabelShaper(key.font)
	var drawing scene.Drawing
	if key.drawing != nil {
		drawing = *key.drawing
	} else {
		drawing, state.err = key.parsed.Layout(pele.Options{
			MaxWidth:  key.maxWidth,
			Measurer:  labels.measure,
			Resources: resources,
			Theme:     &token.Theme{Diagram: key.diagram},
		})
		if state.err != nil {
			return state
		}
	}
	if positiveSize(drawing.Width) == 0 || positiveSize(drawing.Height) == 0 {
		state.err = errors.New("diagram drawing does not have usable dimensions")
		return state
	}
	title := labels.decode(drawing.Title)
	description := labels.decode(drawing.Description)
	var summary string
	if strings.TrimSpace(description) == "" {
		summary = diagramSummary(title, labels, drawing.Elements)
	}
	state.drawing = diagramDrawing{
		width:       drawing.Width,
		height:      drawing.Height,
		title:       title,
		description: description,
		summary:     summary,
		series:      drawing.Series,
		elements:    make([]diagramElement, 0, len(drawing.Elements)),
	}
	for i, element := range drawing.Elements {
		item := diagramElement{Element: element}
		if element.Kind == "text" {
			item.lines = labels.lines(element)
		}
		if element.Kind == "image" && element.Source != "" {
			state.drawing.images = append(state.drawing.images, i)
		}
		if element.Style.Href != "" {
			label := labels.decode(preferText(element.Style.Tooltip, element.Text))
			state.drawing.links = append(state.drawing.links, diagramLinkSource{index: i, label: label})
		}
		state.drawing.elements = append(state.drawing.elements, item)
	}
	return state
}

func diagramMessage(c *mygo.Context, element mygo.Element, options DiagramProps, tokens *token.Theme, err error) mygo.Element {
	label, message := "No diagram", "No diagram"
	role, color := mygo.RoleStatus, tokens.Colors.Muted
	if err != nil {
		label, message = "Diagram unavailable", err.Error()
		role, color = mygo.RoleAlert, tokens.Colors.Critical
	}
	label = preferText(options.Label, label)
	description := strings.TrimSpace(options.Description)
	if description == "" && message != label {
		description = message
	}
	element.Role(role).Label(label).Description(description)
	if options.Width > 0 {
		element.Width(options.Width)
	}
	if options.Height > 0 {
		element.Height(options.Height)
	}
	return element.AlignItems(mygo.Center).Justify(mygo.Center).Clip().Children(func() {
		mygo.Text(c, message).TextColor(theme.Color(color)).AccessHidden(true)
	})
}

func preferText(text, fallback string) string {
	if text = strings.TrimSpace(text); text != "" {
		return text
	}
	return strings.TrimSpace(fallback)
}

// positiveSize also checks that a scene size can be used by MyGo's float32 API.
func positiveSize(value float64) float32 {
	if value > 0 && value <= math.MaxFloat32 {
		return float32(value)
	}
	return 0
}

const (
	maxDiagramSummaryItems = 12
	maxDiagramSummaryRunes = 240
)

func diagramSummary(title string, labels *labelShaper, elements []scene.Element) string {
	titleKey := strings.ToLower(normalizeSpace(title))
	seen := make(map[string]struct{})
	var b strings.Builder
	var items, totalRunes int
	var truncated bool
	for _, element := range elements {
		if element.Kind != "text" {
			continue
		}
		phrase := labels.plain(element)
		if !hasReadableContent(phrase) {
			continue
		}
		key := strings.ToLower(phrase)
		if key == titleKey {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if items >= maxDiagramSummaryItems {
			truncated = true
			break
		}
		sep := ""
		if items > 0 {
			sep = "; "
		}
		phraseRunes := utf8.RuneCountInString(phrase)
		if totalRunes+len(sep)+phraseRunes > maxDiagramSummaryRunes {
			if items == 0 {
				b.WriteString(truncateRunes(phrase, maxDiagramSummaryRunes-1))
				b.WriteRune('…')
				return b.String()
			}
			truncated = true
			break
		}
		b.WriteString(sep)
		b.WriteString(phrase)
		totalRunes += len(sep) + phraseRunes
		items++
	}
	if truncated && items > 0 {
		if totalRunes < maxDiagramSummaryRunes {
			b.WriteRune('…')
		} else {
			return truncateRunes(b.String(), maxDiagramSummaryRunes-1) + "…"
		}
	}
	return b.String()
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	var count int
	for i := range s {
		if count == maxRunes {
			return strings.TrimRightFunc(s[:i], unicode.IsSpace)
		}
		count++
	}
	return s
}

func defaultDiagramLabel(kind string) string {
	switch strings.TrimSpace(kind) {
	case "":
		return "Diagram"
	case "agentflow":
		return "Agent flow diagram"
	case "architecture":
		return "Architecture diagram"
	case "block":
		return "Block diagram"
	case "c4":
		return "C4 diagram"
	case "class":
		return "Class diagram"
	case "cynefin":
		return "Cynefin diagram"
	case "er":
		return "Entity relationship diagram"
	case "eventmodeling":
		return "Event modeling diagram"
	case "flowchart":
		return "Flowchart diagram"
	case "gantt":
		return "Gantt chart"
	case "gitGraph":
		return "Git graph"
	case "info":
		return "Info diagram"
	case "ishikawa":
		return "Ishikawa diagram"
	case "journey":
		return "User journey diagram"
	case "kanban":
		return "Kanban diagram"
	case "mindmap":
		return "Mind map"
	case "packet":
		return "Packet diagram"
	case "pie":
		return "Pie chart"
	case "quadrantChart":
		return "Quadrant chart"
	case "radar":
		return "Radar chart"
	case "railroad":
		return "Railroad diagram"
	case "requirement":
		return "Requirement diagram"
	case "sankey":
		return "Sankey diagram"
	case "sequence":
		return "Sequence diagram"
	case "state":
		return "State diagram"
	case "swimlane":
		return "Swimlane diagram"
	case "timeline":
		return "Timeline diagram"
	case "treemap":
		return "Treemap diagram"
	case "treeView":
		return "Tree view diagram"
	case "usecase":
		return "Use case diagram"
	case "venn":
		return "Venn diagram"
	case "wardley":
		return "Wardley map"
	case "xychart":
		return "XY chart"
	default:
		return formatDiagramKind(kind)
	}
}

func formatDiagramKind(kind string) string {
	var words []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			words = append(words, strings.ToLower(string(word)))
			word = word[:0]
		}
	}
	var prev rune
	for _, r := range kind {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			prev = 0
			continue
		}
		if len(word) > 0 && unicode.IsLower(prev) && unicode.IsUpper(r) {
			flush()
		}
		word = append(word, r)
		prev = r
	}
	flush()
	if len(words) == 0 {
		return "Diagram"
	}
	runes := []rune(words[0])
	runes[0] = unicode.ToUpper(runes[0])
	words[0] = string(runes)
	switch words[len(words)-1] {
	case "diagram", "chart", "map", "graph":
	default:
		words = append(words, "diagram")
	}
	return strings.Join(words, " ")
}
