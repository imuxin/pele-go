package ui

import (
	"errors"
	"slices"
	"strings"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
	"github.com/imuxin/pele-go/token"
)

// A layout depends only on the geometry inputs. Presentation and image
// callbacks can change without running the layout engine again.
func preparedLayout(input *mygo.Memo[*diagramInput], getTheme func() *token.Theme) *mygo.Memo[*diagramState] {
	c := mygo.Current()
	// Snapshot policy slices so even an in-place change announced by the
	// host cannot cause us to reuse a layout made with different permissions.
	request := mygo.NewMemoFunc(func() layoutRequest {
		in := input.Get()
		if in.parsed == nil {
			return layoutRequest{}
		}
		t := getTheme()
		key := diagramLayoutKey{drawing: in.Drawing, font: t.Metrics.Font, locale: c.Locale()}
		var resources scene.ResourcePolicy
		if key.drawing == nil {
			key.parsed = in.parsed
			key.diagram = t.Diagram.Normalized()
			if positiveSize(in.LayoutWidth) > 0 {
				key.maxWidth = in.LayoutWidth
			}
			resources = in.Resources
			resources.ImageSchemes = slices.Clone(resources.ImageSchemes)
			resources.LinkSchemes = slices.Clone(resources.LinkSchemes)
			resources.LinkRel = nil
		}
		return layoutRequest{key, resources}
	}, func(a, b layoutRequest) bool { return a.key == b.key && sameLayoutResources(a.resources, b.resources) })
	return mygo.NewMemo(func() *diagramState {
		req := request.Get()
		if req.key.parsed == nil && req.key.drawing == nil {
			return nil
		}
		return layoutDiagram(req.key, req.resources)
	})
}

type diagramLayoutKey struct {
	parsed       *pele.Diagram
	drawing      *scene.Drawing
	maxWidth     float64
	font, locale string
	diagram      token.DiagramStyle
}

type layoutRequest struct {
	key       diagramLayoutKey
	resources scene.ResourcePolicy
}

type diagramState struct {
	drawing diagramDrawing
	err     error
}

func sameLayoutResources(a, b scene.ResourcePolicy) bool {
	return a.DisableLinks == b.DisableLinks && a.DisableImages == b.DisableImages &&
		(a.LinkSchemes == nil) == (b.LinkSchemes == nil) && slices.Equal(a.LinkSchemes, b.LinkSchemes) &&
		(a.ImageSchemes == nil) == (b.ImageSchemes == nil) && slices.Equal(a.ImageSchemes, b.ImageSchemes)
}

func layoutDiagram(key diagramLayoutKey, resources scene.ResourcePolicy) *diagramState {
	state := new(diagramState)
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
