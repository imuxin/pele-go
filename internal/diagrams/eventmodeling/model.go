package eventmodeling

import (
	"fmt"
	"slices"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
)

type entityKind string

const (
	ui        entityKind = "ui"
	processor entityKind = "processor"
	command   entityKind = "command"
	readModel entityKind = "readmodel"
	event     entityKind = "event"
)

type laneGroup int

const (
	triggers laneGroup = iota
	state
	stream
)

type frame struct {
	id, name, entity, namespace string
	data, dataType              string
	kind                        entityKind
	lane                        int
	reset                       bool
}

type lane struct {
	label, namespace string
	group            laneGroup
	order            int
}

type relation struct{ source, target int }

type note struct{ frame, dataType, text string }

type specification struct {
	frame             string
	given, when, then []string
}

type annotations struct {
	title, accTitle, description string
	notes                        []note
	specifications               []specification
	entities                     []string
}

type model struct {
	annotations
	frames    []frame
	lanes     []lane
	relations []relation
}

func kindOf(word string) entityKind {
	switch word {
	case "ui":
		return ui
	case "pcr", "processor":
		return processor
	case "cmd", "command":
		return command
	case "rmo", "readmodel":
		return readModel
	case "evt", "event":
		return event
	}
	return ""
}

func (k entityKind) group() laneGroup {
	switch k {
	case ui, processor:
		return triggers
	case event:
		return stream
	default:
		return state
	}
}

func (g laneGroup) label(namespace string) string {
	switch g {
	case triggers:
		if namespace == "" {
			return "UI/Automation"
		}
		return "UI/A: " + namespace
	case state:
		if namespace == "" {
			return "Command/Read Model"
		}
		return "C/RM: " + namespace
	default:
		if namespace == "" {
			return "Events"
		}
		return "Stream: " + namespace
	}
}

func buildModel(src source, doc document, maxEdges int) (model, error) {
	m := model{annotations: doc.annotations}
	if err := m.resolve(src, doc.frames, doc.payloads, maxEdges); err != nil {
		return model{}, err
	}
	return m, nil
}

func (m *model) resolve(src source, definitions []frameDefinition, payloads map[string]string, maxEdges int) error {
	if maxEdges <= 0 {
		maxEdges = syntax.DefaultMaxEdges
	}
	byID := make(map[string]int, len(definitions))
	type laneKey struct {
		group     laneGroup
		namespace string
	}
	lanes := make(map[laneKey]int)
	nextNamespace := [3]int{1, 1, 1}
	m.frames = make([]frame, 0, len(definitions))
	lastDifferent := -1
	for i, def := range definitions {
		f := def.frame
		if _, exists := byID[f.id]; exists {
			err := src.diagnostic(def.offset, "")
			err.Code = syntax.CodeSemantic
			err.Message = fmt.Sprintf("Duplicate event modeling frame ID %q on line %d", f.id, err.Line)
			return err
		}
		byID[f.id] = i
		if prefix, name, ok := strings.Cut(f.entity, "."); ok && !strings.ContainsRune(name, '.') {
			f.namespace, f.name = prefix, name
		} else {
			f.name = f.entity
		}
		if text, found := payloads[def.dataRef]; found {
			f.data = text
		}
		group := f.kind.group()
		key := laneKey{group: group, namespace: f.namespace}
		laneIndex, found := lanes[key]
		if !found {
			laneIndex = len(m.lanes)
			lanes[key] = laneIndex
			order := int(group) * 100
			if f.namespace != "" {
				order += nextNamespace[group]
				nextNamespace[group]++
			}
			m.lanes = append(m.lanes, lane{label: group.label(f.namespace), group: group, namespace: f.namespace, order: order})
		}
		f.lane = laneIndex
		if i > 0 && m.frames[i-1].lane != f.lane {
			lastDifferent = i - 1
		}
		m.frames = append(m.frames, f)

		var sources []int
		if len(def.sources) > 0 {
			// Explicit sources are used in frame order, including when a reset
			// frame declares them. Missing and later frames do not connect.
			for _, id := range def.sources {
				if from, ok := byID[id]; ok {
					sources = append(sources, from)
				}
			}
			slices.Sort(sources)
			sources = slices.Compact(sources)
		} else if !f.reset && lastDifferent >= 0 {
			sources = []int{lastDifferent}
		}
		if len(sources) > maxEdges-len(m.relations) {
			err := src.diagnostic(def.offset, fmt.Sprintf("Event modeling diagram exceeds the limit of %d edges.", maxEdges))
			err.Code = syntax.CodeLimit
			return err
		}
		for _, from := range sources {
			m.relations = append(m.relations, relation{source: from, target: i})
		}
	}
	m.orderLanes()
	return nil
}

func (m *model) orderLanes() {
	order := make([]int, len(m.lanes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return m.lanes[a].order - m.lanes[b].order })
	sorted := make([]lane, len(order))
	positions := make([]int, len(order))
	for i, old := range order {
		sorted[i] = m.lanes[old]
		positions[old] = i
	}
	for i := range m.frames {
		m.frames[i].lane = positions[m.frames[i].lane]
	}
	m.lanes = sorted
}
