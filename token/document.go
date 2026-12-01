package token

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Document is the exchange model for design tokens. Sets and themes retain
// their declaration order. A theme applies its sets from first to last.
type Document struct {
	Sets   []Set          `json:"sets"`
	Themes []ThemeBinding `json:"themes"`
}

// Set names a collection of design tokens.
type Set struct {
	Name   string   `json:"name"`
	Tokens TokenSet `json:"tokens"`
}

// TokenSet indexes tokens by dotted path, for example "focus-ring.color".
type TokenSet map[string]TokenEntry

// TokenEntry contains a DTCG type and a JSON-compatible value. Whole strings
// of the form "{path.to.token}" reference other values, including in composites.
type TokenEntry struct {
	Type  string `json:"$type,omitempty"`
	Value any    `json:"$value"`
}

// ThemeBinding identifies a theme and its set names in ascending precedence.
type ThemeBinding struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Group string   `json:"group"`
	Mode  Mode     `json:"mode"`
	Sets  []string `json:"sets"`
}

// Resolve applies the selected theme's overrides before resolving references.
// An empty id selects the sole binding. The result is detached from d.
func (d Document) Resolve(id string) (TokenSet, error) {
	_, entries, err := d.selectTheme(id)
	return entries, err
}

// Validate checks each binding and validates unbound sets independently.
func (d Document) Validate() error {
	sets, err := d.index()
	if err != nil {
		return err
	}
	used := make(map[string]bool)
	for _, binding := range d.Themes {
		entries, err := resolveBinding(sets, binding)
		if err != nil {
			return err
		}
		if _, err := themeFromEntries(binding, entries); err != nil {
			return err
		}
		for _, name := range binding.Sets {
			used[name] = true
		}
	}
	for _, set := range d.Sets {
		if !used[set.Name] {
			if _, err := resolveEntries(set.Tokens); err != nil {
				return fmt.Errorf("set %q: %w", set.Name, err)
			}
		}
	}
	return nil
}

func (d Document) selectTheme(id string) (ThemeBinding, TokenSet, error) {
	sets, err := d.index()
	if err != nil {
		return ThemeBinding{}, nil, err
	}
	for _, binding := range d.Themes {
		if binding.ID == id || (id == "" && len(d.Themes) == 1) {
			entries, err := resolveBinding(sets, binding)
			return binding, entries, err
		}
	}
	return ThemeBinding{}, nil, fmt.Errorf("unknown theme %q", id)
}

func (d Document) index() (map[string]TokenSet, error) {
	if len(d.Sets) == 0 {
		return nil, fmt.Errorf("document has no token sets")
	}
	sets := make(map[string]TokenSet, len(d.Sets))
	for _, set := range d.Sets {
		if _, exists := sets[set.Name]; strings.TrimSpace(set.Name) == "" || exists {
			return nil, fmt.Errorf("empty or duplicate set name %q", set.Name)
		}
		if err := set.Tokens.checkPaths(); err != nil {
			return nil, fmt.Errorf("set %q: %w", set.Name, err)
		}
		sets[set.Name] = set.Tokens
	}
	ids := make(map[string]bool, len(d.Themes))
	for _, binding := range d.Themes {
		if strings.TrimSpace(binding.ID) == "" || ids[binding.ID] {
			return nil, fmt.Errorf("empty or duplicate theme ID %q", binding.ID)
		}
		if !binding.Mode.valid() {
			return nil, fmt.Errorf("theme %q has invalid mode %q", binding.ID, binding.Mode)
		}
		ids[binding.ID] = true
	}
	return sets, nil
}

func resolveBinding(sets map[string]TokenSet, binding ThemeBinding) (TokenSet, error) {
	if len(binding.Sets) == 0 {
		return nil, fmt.Errorf("theme %q has no sets", binding.ID)
	}
	merged := make(TokenSet)
	for _, name := range binding.Sets {
		set, exists := sets[name]
		if !exists {
			return nil, fmt.Errorf("theme %q refers to missing set %q", binding.ID, name)
		}
		for path, entry := range set {
			if entry.Type == "" {
				entry.Type = merged[path].Type
			}
			merged[path] = entry
		}
	}
	if err := merged.checkPaths(); err != nil {
		return nil, fmt.Errorf("theme %q: %w", binding.ID, err)
	}
	entries, err := resolveEntries(merged)
	if err != nil {
		return nil, fmt.Errorf("theme %q: %w", binding.ID, err)
	}
	return entries, nil
}

func (set TokenSet) checkPaths() error {
	for _, path := range slices.Sorted(maps.Keys(set)) {
		parts := strings.Split(path, ".")
		for i, part := range parts {
			root := i == len(parts)-1 && part == "$root"
			if part == "" || strings.ContainsAny(part, "{}") || (strings.HasPrefix(part, "$") && !root) {
				return fmt.Errorf("invalid token path %q", path)
			}
			if i > 0 {
				prefix := strings.Join(parts[:i], ".")
				if _, exists := set[prefix]; exists {
					return fmt.Errorf("token path %q uses token %q as a group", path, prefix)
				}
			}
		}
	}
	return nil
}

type resolver struct {
	entries, resolved TokenSet
	active            map[string]int
	stack             []string
}

func resolveEntries(entries TokenSet) (TokenSet, error) {
	r := resolver{entries: entries, resolved: make(TokenSet, len(entries)), active: make(map[string]int)}
	for _, path := range slices.Sorted(maps.Keys(entries)) {
		if _, err := r.resolve(path); err != nil {
			return nil, err
		}
	}
	return r.resolved, nil
}

func (r *resolver) resolve(path string) (TokenEntry, error) {
	if entry, exists := r.resolved[path]; exists {
		return entry, nil
	}
	if i, exists := r.active[path]; exists {
		return TokenEntry{}, fmt.Errorf("alias cycle: %s -> %s", strings.Join(r.stack[i:], " -> "), path)
	}
	entry, exists := r.entries[path]
	if !exists {
		return TokenEntry{}, fmt.Errorf("missing token reference %q from %s", path, strings.Join(r.stack, " -> "))
	}
	r.active[path] = len(r.stack)
	r.stack = append(r.stack, path)
	defer func() {
		delete(r.active, path)
		r.stack = r.stack[:len(r.stack)-1]
	}()

	value, err := normalizeValue(entry.Value)
	if err != nil {
		return TokenEntry{}, fmt.Errorf("token %q: %w", path, err)
	}
	if ref, ok := aliasPath(value); ok {
		target, err := r.resolve(ref)
		if err != nil {
			return TokenEntry{}, err
		}
		if entry.Type != "" && target.Type != "" && entry.Type != target.Type {
			return TokenEntry{}, fmt.Errorf("token %q of type %q refers to %q of type %q", path, entry.Type, ref, target.Type)
		}
		if entry.Type == "" {
			entry.Type = target.Type
		}
		entry.Value = target.Value
	} else {
		entry.Value, err = r.resolveValue(value)
		if err != nil {
			return TokenEntry{}, err
		}
	}
	r.resolved[path] = entry
	return entry, nil
}

func aliasPath(value any) (string, bool) {
	s, ok := value.(string)
	if !ok || len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return "", false
	}
	path := strings.TrimSpace(s[1 : len(s)-1])
	return path, !strings.ContainsAny(path, "{}")
}

// resolveValue owns the normalized tree and can replace values in place.
func (r *resolver) resolveValue(value any) (any, error) {
	if path, ok := aliasPath(value); ok {
		entry, err := r.resolve(path)
		return entry.Value, err
	}
	switch v := value.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			child, err := r.resolveValue(v[key])
			if err != nil {
				return nil, err
			}
			v[key] = child
		}
	case []any:
		for i, item := range v {
			child, err := r.resolveValue(item)
			if err != nil {
				return nil, err
			}
			v[i] = child
		}
	}
	return value, nil
}
