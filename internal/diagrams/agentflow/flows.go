package agentflow

import (
	"fmt"
	"strings"
)

func (m *model) declareFlow(id string, title label, direction string, members []string) string {
	if id == "" {
		id = fmt.Sprintf("subGraph%d", m.flowCount)
	}
	m.flowCount++
	if direction == "" && m.inheritDir {
		direction = m.direction
	}
	title.text = strings.TrimSpace(title.text)
	f := m.flowByID[id]
	if f == nil {
		f = &flow{id: id, title: title, direction: direction}
		m.flowByID[id] = f
		m.flows = append(m.flows, f)
	} else {
		if title.text != "" {
			f.title.text = title.text
		}
		if direction != "" {
			f.direction = direction
		}
	}
	for _, member := range members {
		if member != id && !m.global[member] && m.memberOf[member] == "" {
			m.memberOf[member] = id
			f.members = append(f.members, member)
		}
	}
	return id
}

func (m *model) declareGlobal(members []string) {
	for _, id := range members {
		m.global[id] = true
		delete(m.memberOf, id)
	}
}

func (m *model) releaseGlobals() {
	if len(m.global) == 0 {
		return
	}
	for _, f := range m.flows {
		keep := f.members[:0]
		for _, id := range f.members {
			if !m.global[id] {
				keep = append(keep, id)
			}
		}
		f.members = keep
	}
}
