package token

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Registry indexes read-only themes. Its zero value is ready to use.
// A Registry must not be copied after its first use.
type Registry struct {
	mu      sync.RWMutex
	byID    map[string]*Theme
	byGroup map[variant]*Theme
	ordered []*Theme
}

type variant struct {
	group string
	mode  Mode
}

func variantKey(group string, mode Mode) variant {
	if mode == "" {
		mode = ModeLight
	}
	return variant{group, mode}
}

// Register adds t under its ID and, if it names a group, under its group and
// mode. Zero mode and ModeLight share a group key. A duplicate key leaves the
// registry unchanged.
func (r *Registry) Register(t *Theme) error {
	if t == nil || strings.TrimSpace(t.ID) == "" {
		return fmt.Errorf("theme ID is required")
	}
	if !t.Mode.valid() {
		return fmt.Errorf("theme %q has invalid mode %q", t.ID, t.Mode)
	}
	key := variantKey(t.Group, t.Mode)
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byID[t.ID]; exists {
		return fmt.Errorf("duplicate theme ID %q", t.ID)
	}
	if _, exists := r.byGroup[key]; exists {
		return fmt.Errorf("theme group %q already has a %q variant", key.group, key.mode)
	}
	if r.byID == nil {
		r.byID = make(map[string]*Theme)
		r.byGroup = make(map[variant]*Theme)
	}
	r.byID[t.ID] = t
	if t.Group != "" {
		r.byGroup[key] = t
	}
	r.ordered = append(r.ordered, t)
	return nil
}

// Get looks up a theme by its ID.
func (r *Registry) Get(id string) (*Theme, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.byID[id]
	return t, ok
}

// ByGroupMode looks up a variant of a named group. Zero mode selects ModeLight.
func (r *Registry) ByGroupMode(group string, mode Mode) (*Theme, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.byGroup[variantKey(group, mode)]
	return t, ok
}

// List returns a snapshot in registration order.
func (r *Registry) List() []*Theme {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Clone(r.ordered)
}
