package token

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type penpotMetadata struct {
	SetOrder []string `json:"tokenSetOrder"`
}

type penpotTheme struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Group    string          `json:"group,omitempty"`
	Mode     *Mode           `json:"mode,omitempty"`
	Selected json.RawMessage `json:"selectedTokenSets"`
}

func readPenpot(root map[string]json.RawMessage, keys []string) (Document, error) {
	var metadata penpotMetadata
	if raw := root["$metadata"]; raw != nil {
		if err := json.Unmarshal(raw, &metadata); err != nil {
			return Document{}, fmt.Errorf("Penpot metadata: %w", err)
		}
	}
	var d Document
	seen := make(map[string]bool)
	for _, name := range slices.Concat(metadata.SetOrder, keys) {
		if seen[name] || strings.HasPrefix(name, "$") || root[name] == nil {
			continue
		}
		seen[name] = true
		var set TokenSet
		if err := json.Unmarshal(root[name], &set); err != nil {
			return Document{}, fmt.Errorf("Penpot set %q: %w", name, err)
		}
		d.Sets = append(d.Sets, Set{Name: name, Tokens: set})
	}
	var themes []penpotTheme
	if raw := root["$themes"]; raw != nil {
		if err := json.Unmarshal(raw, &themes); err != nil {
			return Document{}, fmt.Errorf("Penpot themes: %w", err)
		}
	}
	for _, theme := range themes {
		binding, err := theme.binding(d.Sets)
		if err != nil {
			return Document{}, err
		}
		d.Themes = append(d.Themes, binding)
	}
	return d, nil
}

func (p penpotTheme) binding(sets []Set) (ThemeBinding, error) {
	b := ThemeBinding{ID: p.ID, Name: p.Name, Group: p.Group}
	if b.ID == "" {
		b.ID = p.Name
		if p.Group != "" {
			b.ID = p.Group + "/" + p.Name
		}
	}
	if p.Mode != nil {
		b.Mode = *p.Mode
	} else if mode := Mode(strings.ToLower(p.Name)); mode == ModeLight || mode == ModeDark {
		b.Mode = mode
	}
	statuses, err := penpotStatuses(p.Selected)
	if err != nil {
		return ThemeBinding{}, fmt.Errorf("Penpot theme %q: %w", b.ID, err)
	}
	for _, set := range sets {
		switch statuses[set.Name] {
		case "enabled", "source":
			b.Sets = append(b.Sets, set.Name)
		}
		delete(statuses, set.Name)
	}
	for _, name := range slices.Sorted(maps.Keys(statuses)) {
		if statuses[name] != "disabled" {
			return ThemeBinding{}, fmt.Errorf("Penpot theme %q refers to missing set %q", b.ID, name)
		}
	}
	return b, nil
}

func penpotStatuses(raw json.RawMessage) (map[string]string, error) {
	selected := make(map[string]string)
	if len(bytes.TrimSpace(raw)) == 0 {
		return selected, nil
	}
	if bytes.TrimSpace(raw)[0] == '[' {
		var entries []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if _, exists := selected[entry.ID]; exists {
				return nil, fmt.Errorf("set %q is selected twice", entry.ID)
			}
			selected[entry.ID] = entry.Status
		}
	} else if err := json.Unmarshal(raw, &selected); err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(selected)) {
		switch status := selected[name]; status {
		case "enabled", "source", "disabled":
		default:
			return nil, fmt.Errorf("invalid status %q for set %q", status, name)
		}
	}
	return selected, nil
}

func penpotFile(d Document) (map[string]any, error) {
	root := make(map[string]any, len(d.Sets)+2)
	metadata := penpotMetadata{SetOrder: make([]string, 0, len(d.Sets))}
	order := make(map[string]int, len(d.Sets))
	for i, set := range d.Sets {
		if strings.HasPrefix(set.Name, "$") {
			return nil, fmt.Errorf("set name %q is reserved by Penpot", set.Name)
		}
		order[set.Name] = i
		metadata.SetOrder = append(metadata.SetOrder, set.Name)
		root[set.Name] = set.Tokens
	}
	bindings := make([]penpotTheme, 0, len(d.Themes))
	for _, b := range d.Themes {
		selected := make(map[string]string, len(b.Sets))
		last := -1
		for _, name := range b.Sets {
			pos := order[name]
			if pos <= last {
				return nil, fmt.Errorf("theme %q has a set order Penpot cannot represent", b.ID)
			}
			last = pos
			selected[name] = "enabled"
		}
		raw, err := json.Marshal(selected)
		if err != nil {
			return nil, err
		}
		bindings = append(bindings, penpotTheme{ID: b.ID, Name: b.Name, Group: b.Group, Mode: &b.Mode, Selected: raw})
	}
	root["$themes"], root["$metadata"] = bindings, metadata
	return root, nil
}
