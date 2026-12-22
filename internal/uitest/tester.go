// Package uitest owns MyGo test windows and checks their reactive diagnostics.
package uitest

import (
	"testing"

	mygo "github.com/egoist/mygo/ui"
)

func New(t *testing.T, view func(), width, height float32) *mygo.Tester {
	t.Helper()
	tt := mygo.NewTester(view, width, height)
	t.Cleanup(func() {
		defer tt.Close()
		if issues := tt.Untracked(); len(issues) > 0 {
			t.Errorf("untracked reads: %v", issues)
		}
		if issues := tt.OwnedWrites(); len(issues) > 0 {
			t.Errorf("writes in owned scope: %v", issues)
		}
		if issues := tt.StaticEffects(); len(issues) > 0 {
			t.Errorf("effects without dependencies: %v", issues)
		}
		if issues := tt.StoreWrites(); len(issues) > 0 {
			t.Errorf("untracked store writes: %v", issues)
		}
		if issues := tt.DisposedMemos(); len(issues) > 0 {
			t.Errorf("disposed memos: %v", issues)
		}
	})
	return tt
}
