// Package ui renders Pele diagrams as native MyGo elements.
package ui

import (
	"errors"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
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
	// or SVG. It can read signals to follow a changing image. A nil callback or an
	// unavailable image shows a placeholder.
	ResolveImage func(string) mygo.ImageSource
	// OnLink handles activation of a permitted hyperlink. Nil displays static
	// geometry. Internal in the payload identifies a Mermaid note link.
	OnLink func(pele.LinkInfo)
}

// Diagram mounts a parsed diagram. A nil diagram renders an empty status.
// Use DiagramFunc for live source, resources or layout hints.
func Diagram(parsed *pele.Diagram, props ...DiagramProps) mygo.Element {
	var options DiagramProps
	if len(props) > 0 {
		options = props[0]
	}
	return DiagramFunc(func() (*pele.Diagram, DiagramProps) { return parsed, options })
}

// DiagramFunc reads the diagram and options in a tracked memo. Resizing,
// recoloring and replacing callbacks preserve the prepared scene. Pass new
// immutable diagram and Drawing pointers when their contents change.
func DiagramFunc(read func() (*pele.Diagram, DiagramProps)) mygo.Element {
	return mountDiagram(read).element
}

type diagramView struct {
	element mygo.Element
	frame   *mygo.Memo[*diagramFrame]
}

type diagramInput struct {
	parsed *pele.Diagram
	DiagramProps
}

type diagramFrame struct {
	drawing                     *diagramDrawing
	tokens                      *token.Theme
	images                      map[int]mygo.ImageSource
	links                       []diagramLink
	onLink                      func(pele.LinkInfo)
	width, height               float32
	label, description, message string
	role                        mygo.AccessRole
}

func mountDiagram(read func() (*pele.Diagram, DiagramProps)) *diagramView {
	getTheme := theme.Bound()
	input := mygo.NewMemo(func() *diagramInput {
		var in diagramInput
		if read != nil {
			in.parsed, in.DiagramProps = read()
		}
		in.Width = positiveSize(float64(in.Width))
		in.Height = positiveSize(float64(in.Height))
		return &in
	})
	layout := preparedLayout(input, getTheme)
	images := mygo.NewMemoFunc(func() map[int]mygo.ImageSource {
		state := layout.Get()
		if state == nil || state.err != nil {
			return nil
		}
		in := input.Get()
		return state.drawing.resolveImages(in.Resources, in.ResolveImage)
	}, nil)
	frame := mygo.NewMemo(func() *diagramFrame {
		return prepareFrame(input.Get(), layout.Get(), getTheme(), images.Get())
	})
	el := mygo.Box().BaseStyle(style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip))
	v := &diagramView{element: el, frame: frame}
	el.Style(style.Width(func() style.Length { return dimension(frame.Get().width) }),
		style.Height(func() style.Length { return dimension(frame.Get().height) })).
		Label(func() string { return frame.Get().label }).
		Description(func() string { return frame.Get().description })
	mygo.Watch(frame.Get, func(f, _ *diagramFrame) {
		el.Role(f.role)
		if f.role == mygo.RoleGroup {
			el.RoleDescription("diagram")
		} else {
			el.RoleDescription("")
		}
		el.Repaint()
	})
	el.Draw(func(p *mygo.Painter, box mygo.Rect) {
		f := frame.Peek()
		if d := f.drawing; d != nil {
			d.paint(p, d.viewport(box), f.tokens, f.images)
		}
	}).Children(func() {
		mygo.Show(func() bool { return frame.Get().message != "" }, func() {
			mygo.Text(func() string { return frame.Get().message }).AccessHidden(true).Style(style.TextColor(func() style.Color {
				f := frame.Get()
				if f.role == mygo.RoleAlert {
					return theme.Color(f.tokens.Colors.Critical)
				}
				return theme.Color(f.tokens.Colors.Muted)
			}))
		})
		mygo.Show(func() bool { return len(frame.Get().links) > 0 }, v.mountLinks)
	})
	return v
}

func dimension(x float32) style.Length {
	if x <= 0 {
		return style.Auto
	}
	return style.Px(x)
}

func prepareFrame(in *diagramInput, state *diagramState, t *token.Theme, images map[int]mygo.ImageSource) *diagramFrame {
	f := &diagramFrame{tokens: t, width: in.Width, height: in.Height}
	if state == nil {
		return f.status(in, nil)
	}
	if state.err != nil {
		return f.status(in, state.err)
	}
	d := &state.drawing
	f.width, f.height = d.viewportSize(in.Width, in.Height)
	if f.width == 0 || f.height == 0 {
		return f.status(in, errors.New("diagram viewport does not have usable dimensions"))
	}
	f.drawing, f.images, f.onLink = d, images, in.OnLink
	f.tokens = d.resolveTheme(t)
	f.label = preferText(in.Label, preferText(d.title, defaultDiagramLabel(in.parsed.Type())))
	f.description = preferText(in.Description, preferText(d.description, d.summary))
	f.role = mygo.RoleImage
	if in.OnLink != nil {
		f.links = d.resolveLinks(in.Resources, images, f.tokens)
		if len(f.links) > 0 {
			f.role = mygo.RoleGroup
		}
	}
	return f
}

func (f *diagramFrame) status(in *diagramInput, err error) *diagramFrame {
	f.role, f.label, f.message = mygo.RoleStatus, "No diagram", "No diagram"
	if err != nil {
		f.role, f.label, f.message = mygo.RoleAlert, "Diagram unavailable", err.Error()
	}
	f.label = preferText(in.Label, f.label)
	f.description = strings.TrimSpace(in.Description)
	if f.description == "" && f.message != f.label {
		f.description = f.message
	}
	f.width, f.height = in.Width, in.Height
	return f
}

// positiveSize also checks that a scene size can be used by MyGo's float32 API.
func positiveSize(value float64) float32 {
	if value > 0 && value <= math.MaxFloat32 {
		return float32(value)
	}
	return 0
}
