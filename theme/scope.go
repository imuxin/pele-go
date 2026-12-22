package theme

import (
	"runtime"
	"sync"
	"weak"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go/token"
)

// A scope needs its own native pointer even when it happens to show the
// window's colors. MyGo keeps that pointer through delayed mounts and layers.
// Keep the reader with the native theme, never strongly in the lookup table:
// a reader can itself capture elements belonging to this scope.
type scope struct {
	native mygo.Theme
	tokens *token.Theme
	read   func() *token.Theme
}

var scopes sync.Map // weak.Pointer[mygo.Theme] -> weak.Pointer[scope]

func scopedProjection(t *token.Theme, read func() *token.Theme) *mygo.Theme {
	sc := &scope{native: *Project(t), tokens: t, read: read}
	key := weak.Make(&sc.native)
	scopes.Store(key, weak.Make(sc))
	runtime.AddCleanup(sc, func(k weak.Pointer[mygo.Theme]) { scopes.Delete(k) }, key)
	return &sc.native
}

func scopeOf(t *mygo.Theme) *scope {
	ref, ok := scopes.Load(weak.Make(t))
	if !ok {
		return nil
	}
	sc := ref.(weak.Pointer[scope]).Value()
	runtime.KeepAlive(t)
	return sc
}

// Scoped creates a static subtree. Nil inherits the enclosing theme.
func Scoped(t *token.Theme) mygo.Element {
	if t == nil {
		return mygo.Themed((*mygo.Theme)(nil))
	}
	return mygo.Themed(scopedProjection(t, nil))
}

// ScopedFunc follows read without remounting its children. A nil result
// inherits the enclosing scope, including later changes to that scope.
func ScopedFunc(read func() *token.Theme, children func()) mygo.Element {
	if read == nil {
		el := Scoped(nil)
		if children != nil {
			el.Children(children)
		}
		return el
	}
	parent := Bound()
	tokens := mygo.NewMemo(func() *token.Theme {
		if t := read(); t != nil {
			return t
		}
		return parent()
	})
	el := mygo.Themed(func() *mygo.Theme { return scopedProjection(tokens.Get(), tokens.Get) })
	if children != nil {
		el.Children(children)
	}
	return el
}

// WithScope supplies a captured lookup during a delayed mount without
// inserting a layout element. MyGo mounts views serially on its UI thread.
func WithScope(read func() *token.Theme, children func()) {
	if children == nil {
		return
	}
	if read == nil {
		children()
		return
	}
	c := mygo.Current()
	native := mygo.Untrack(c.Theme)
	parent := Bound()
	previous := mount
	mount = &mountScope{c, native, func() *token.Theme {
		if t := read(); t != nil {
			return t
		}
		return parent()
	}}
	defer func() { mount = previous }()
	children()
}

type mountScope struct {
	context *mygo.Context
	native  *mygo.Theme
	read    func() *token.Theme
}

var mount *mountScope

// Bound captures the current subtree while MyGo's parent stack is available.
// The returned lookup can be used in a style, memo or watcher.
func Bound() func() *token.Theme {
	c := mygo.Current()
	native := mygo.Untrack(c.Theme)
	if m := mount; m != nil && m.context == c && m.native == native {
		return m.read
	}
	if sc := scopeOf(native); sc != nil {
		if sc.read != nil {
			return sc.read
		}
		return func() *token.Theme { return sc.tokens }
	}
	return func() *token.Theme { return fromNative(c.Theme()) }
}
