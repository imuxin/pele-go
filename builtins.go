package pele

import (
	"github.com/imuxin/pele-go/internal/diagrams/agentflow"
	"github.com/imuxin/pele-go/internal/diagrams/architecture"
	"github.com/imuxin/pele-go/internal/diagrams/block"
	"github.com/imuxin/pele-go/internal/diagrams/c4"
	"github.com/imuxin/pele-go/internal/diagrams/class"
	"github.com/imuxin/pele-go/internal/diagrams/cynefin"
	"github.com/imuxin/pele-go/internal/diagrams/er"
	"github.com/imuxin/pele-go/internal/diagrams/eventmodeling"
	"github.com/imuxin/pele-go/internal/diagrams/flowchart"
	"github.com/imuxin/pele-go/internal/diagrams/gantt"
	"github.com/imuxin/pele-go/internal/diagrams/git"
	"github.com/imuxin/pele-go/internal/diagrams/info"
	"github.com/imuxin/pele-go/internal/diagrams/ishikawa"
	"github.com/imuxin/pele-go/internal/diagrams/journey"
	"github.com/imuxin/pele-go/internal/diagrams/kanban"
	"github.com/imuxin/pele-go/internal/diagrams/mindmap"
	"github.com/imuxin/pele-go/internal/diagrams/packet"
	"github.com/imuxin/pele-go/internal/diagrams/pie"
	"github.com/imuxin/pele-go/internal/diagrams/quadrant"
	"github.com/imuxin/pele-go/internal/diagrams/radar"
	"github.com/imuxin/pele-go/internal/diagrams/railroad"
	"github.com/imuxin/pele-go/internal/diagrams/requirement"
	"github.com/imuxin/pele-go/internal/diagrams/sankey"
	"github.com/imuxin/pele-go/internal/diagrams/sequence"
	"github.com/imuxin/pele-go/internal/diagrams/state"
	"github.com/imuxin/pele-go/internal/diagrams/timeline"
	"github.com/imuxin/pele-go/internal/diagrams/treemap"
	"github.com/imuxin/pele-go/internal/diagrams/treeview"
	"github.com/imuxin/pele-go/internal/diagrams/usecase"
	"github.com/imuxin/pele-go/internal/diagrams/venn"
	"github.com/imuxin/pele-go/internal/diagrams/wardley"
	"github.com/imuxin/pele-go/internal/diagrams/xychart"
	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func builtIn(kind string) func(syntax.Input) (scene.Model, error) {
	switch kind {
	case "agentflow":
		return agentflow.Parse
	case "architecture":
		return architecture.Parse
	case "block":
		return block.Parse
	case "c4":
		return c4.Parse
	case "class":
		return class.Parse
	case "cynefin":
		return cynefin.Parse
	case "er":
		return er.Parse
	case "eventmodeling":
		return eventmodeling.Parse
	case "flowchart", "swimlane":
		return flowchart.Parse
	case "gantt":
		return gantt.Parse
	case "gitGraph":
		return git.Parse
	case "info":
		return info.Parse
	case "ishikawa":
		return ishikawa.Parse
	case "journey":
		return journey.Parse
	case "kanban":
		return kanban.Parse
	case "mindmap":
		return mindmap.Parse
	case "packet":
		return packet.Parse
	case "pie":
		return pie.Parse
	case "quadrantChart":
		return quadrant.Parse
	case "radar":
		return radar.Parse
	case "railroad":
		return railroad.Parse
	case "requirement":
		return requirement.Parse
	case "sankey":
		return sankey.Parse
	case "sequence":
		return sequence.Parse
	case "state":
		return state.Parse
	case "timeline":
		return timeline.Parse
	case "treemap":
		return treemap.Parse
	case "treeView":
		return treeview.Parse
	case "usecase":
		return usecase.Parse
	case "venn":
		return venn.Parse
	case "wardley":
		return wardley.Parse
	case "xychart":
		return xychart.Parse
	default:
		return nil
	}
}

// These diagram types set math: true in upstream Pele.
func supportsMathLabels(kind string) bool {
	switch kind {
	case "block", "class", "er", "flowchart", "kanban", "mindmap",
		"requirement", "sequence", "state", "swimlane", "usecase":
		return true
	default:
		return false
	}
}

func configSection(kind string) string {
	switch kind {
	case "wardley":
		return "wardley-beta"
	case "xychart":
		return "xyChart"
	default:
		return kind
	}
}
