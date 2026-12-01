package token

import "strings"

// EdgeStyle controls the default edge routing geometry for graph-based diagrams
// when the Mermaid source does not specify a curve override.
type EdgeStyle string

const (
	EdgeSmooth      EdgeStyle = "smooth"     // Smooth cubic Bézier S-curves & wide rounded turns (Pele default)
	EdgeOrthogonal  EdgeStyle = "orthogonal" // Crisp 90-degree right-angle tracks across rank gaps (Agy default)
	EdgeRoundedStep EdgeStyle = "step"       // Right-angle tracks with subtle rounded corners
	EdgeLinear      EdgeStyle = "linear"     // Direct straight polylines
)

// ClusterStyle controls how compound subgraphs/clusters are rendered.
type ClusterStyle string

const (
	ClusterTinted ClusterStyle = "tinted" // Translucent surface-alt full container (Pele default)
	ClusterHeader ClusterStyle = "header" // Clean background interior with surface-alt top header bar & divider (Agy default)
)

// DiagramStyle holds theme-level diagram geometry defaults orthogonal to colors.
type DiagramStyle struct {
	Radius       float32      // Default corner radius for standard rect nodes & clusters
	EdgeStyle    EdgeStyle    // Default edge routing geometry
	ClusterStyle ClusterStyle // Default subgraph container appearance
}

// ParseEdgeStyle parses a canonical edge style ("smooth", "orthogonal", "step",
// "linear"). Surrounding whitespace is trimmed and matching is case-insensitive.
func ParseEdgeStyle(s string) (EdgeStyle, bool) {
	switch EdgeStyle(strings.ToLower(strings.TrimSpace(s))) {
	case EdgeSmooth:
		return EdgeSmooth, true
	case EdgeOrthogonal:
		return EdgeOrthogonal, true
	case EdgeRoundedStep:
		return EdgeRoundedStep, true
	case EdgeLinear:
		return EdgeLinear, true
	default:
		return "", false
	}
}

// ParseClusterStyle parses a canonical cluster style ("tinted", "header").
// Surrounding whitespace is trimmed and matching is case-insensitive.
func ParseClusterStyle(s string) (ClusterStyle, bool) {
	switch ClusterStyle(strings.ToLower(strings.TrimSpace(s))) {
	case ClusterTinted:
		return ClusterTinted, true
	case ClusterHeader:
		return ClusterHeader, true
	default:
		return "", false
	}
}

// Normalized returns a copy of d with canonical defaults applied: empty or
// unrecognized EdgeStyle falls back to EdgeSmooth, empty or unrecognized
// ClusterStyle falls back to ClusterTinted, and negative or non-finite Radius
// becomes 0.
func (d DiagramStyle) Normalized() DiagramStyle {
	if !finite(d.Radius) || d.Radius <= 0 {
		d.Radius = 0
	}
	if style, ok := ParseEdgeStyle(string(d.EdgeStyle)); ok {
		d.EdgeStyle = style
	} else {
		d.EdgeStyle = EdgeSmooth
	}
	if style, ok := ParseClusterStyle(string(d.ClusterStyle)); ok {
		d.ClusterStyle = style
	} else {
		d.ClusterStyle = ClusterTinted
	}
	return d
}
