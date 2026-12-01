package main

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)

func TestGalleryEditing(t *testing.T) {
	tt := mygo.NewTester(newGallery().view, windowWidth, windowHeight)
	access(t, tt, mygo.RoleImage, "Shelter adoptions")
	if source := access(t, tt, mygo.RoleTextField, "Mermaid source"); !source.Multiline || !strings.HasPrefix(source.Value, "pie showData") {
		t.Fatalf("initial source field = %+v", source)
	}

	replaceSource(t, tt, "pie title Weekly arrivals\n  \"Dogs\": wrong")
	alert := access(t, tt, mygo.RoleAlert, "Line 2, column 11")
	if !tt.HasText("Line 2, column 11") || !tt.HasText("Expected a decimal slice value.") || alert.Description != "Expected a decimal slice value." {
		t.Fatalf("diagnostic is missing its position or message: %+v", alert)
	}
	if _, ok := tt.AccessByRole(mygo.RoleImage, ""); ok {
		t.Fatal("an invalid edit left a stale preview")
	}
	if source := access(t, tt, mygo.RoleTextField, "Mermaid source"); !source.Invalid || len(source.ErrorMessage) != 1 || source.ErrorMessage[0] != alert.Name {
		t.Fatalf("source field does not link its invalid state to the diagnostic: %+v", source)
	}

	replaceSource(t, tt, "info\naccTitle: Preview from edited source")
	access(t, tt, mygo.RoleImage, "Preview from edited source")
	access(t, tt, mygo.RoleHeading, "Pie chart")

	const draft = "pie title Weekly arrivals\n  \"Dogs\": 4\n  \"Cats\": 3"
	replaceSource(t, tt, draft)
	access(t, tt, mygo.RoleImage, "Weekly arrivals")
	if _, ok := tt.AccessByRole(mygo.RoleAlert, ""); ok || access(t, tt, mygo.RoleTextField, "Mermaid source").Invalid {
		t.Fatal("correcting the source left an error state")
	}

	click(t, tt, "Filter samples")
	tt.Type("no matching diagram at all")
	access(t, tt, mygo.RoleStatus, "No matching samples")
	tt.Key(mygo.Cmd, mygo.KeyA)
	tt.Type("ENGINE version")
	click(t, tt, "Info")
	access(t, tt, mygo.RoleImage, "Pele engine version")
	if source := access(t, tt, mygo.RoleTextField, "Mermaid source"); !strings.HasPrefix(source.Value, "info showInfo") {
		t.Fatalf("switching samples left the old source: %q", source.Value)
	}
	if _, ok := tt.AccessByRole(mygo.RoleImage, "Weekly arrivals"); ok {
		t.Fatal("switching samples left the old drawing")
	}

	openJump(t, tt)
	tt.Type("Shelter adoptions")
	tt.Key(0, mygo.KeyEnter)
	access(t, tt, mygo.RoleImage, "Weekly arrivals")
	if got := access(t, tt, mygo.RoleTextField, "Mermaid source").Value; got != draft {
		t.Fatalf("returning to pie restored %q, want the edited draft", got)
	}

	click(t, tt, "Mermaid source")
	tt.Key(mygo.Cmd, mygo.KeyA)
	tt.Key(0, mygo.KeyBackspace)
	access(t, tt, mygo.RoleStatus, "Enter Mermaid source to preview a diagram.")
	click(t, tt, "Reset source")
	access(t, tt, mygo.RoleImage, "Shelter adoptions")
	if !access(t, tt, mygo.RoleButton, "Reset source").Disabled {
		t.Fatal("reset did not restore the original example")
	}
}

func TestGalleryQuickJump(t *testing.T) {
	tt := mygo.NewTester(newGallery().view, 590, 620)
	if _, ok := tt.AccessByRole(mygo.RoleNavigation, "Diagram samples"); ok {
		t.Fatal("narrow layout does not leave the sidebar's space for the diagram")
	}
	click(t, tt, "Mermaid source")
	openJump(t, tt)
	tt.Type("where is this diagram")
	access(t, tt, mygo.RoleStatus, "No matching samples")
	tt.Key(0, mygo.KeyEnter)
	access(t, tt, mygo.RoleDialog, "Jump to sample")
	tt.Key(0, mygo.KeyEscape)
	if _, ok := tt.AccessByRole(mygo.RoleDialog, "Jump to sample"); ok || !tt.Focused("Mermaid source") {
		t.Fatal("Escape did not close quick jump and return focus to the editor")
	}

	click(t, tt, "Find sample")
	if search := access(t, tt, mygo.RoleComboBox, "Search samples"); !tt.Focused("Search samples") || search.Value != "" {
		t.Fatalf("reopening quick jump did not clear and focus the search: %+v", search)
	}
	tt.Type("engine")
	click(t, tt, "Info · Engine version")
	access(t, tt, mygo.RoleImage, "Pele engine version")
	if !tt.Focused("Find sample") {
		t.Fatal("choosing from the toolbar did not restore focus to Find sample")
	}

	openJump(t, tt)
	tt.Type("library")
	// The matching C4 and Class samples precede Journey and Sequence.
	tt.Key(0, mygo.KeyDown)
	if choice := access(t, tt, mygo.RoleOption, "Class · Library loans"); !choice.Selected || !choice.Focused {
		t.Fatalf("keyboard result was not exposed to assistive technology: %+v", choice)
	}
	tt.Key(0, mygo.KeyEnter)
	access(t, tt, mygo.RoleHeading, "Class")
	if _, ok := tt.AccessByRole(mygo.RoleDialog, "Jump to sample"); ok {
		t.Fatal("choosing with the keyboard left quick jump open")
	}
}

func TestQuickJumpKeepsEditorFocus(t *testing.T) {
	for _, layout := range []struct {
		name  string
		width int
	}{
		{"wide", windowWidth},
		{"narrow", 590},
	} {
		t.Run(layout.name, func(t *testing.T) {
			tt := mygo.NewTester(newGallery().view, layout.width, 620)
			click(t, tt, "Mermaid source")
			openJump(t, tt)
			tt.Type("engine")
			tt.Key(0, mygo.KeyEnter)
			access(t, tt, mygo.RoleImage, "Pele engine version")

			const comment = "\n%% Typed immediately after choosing Info"
			tt.Type(comment)
			source := access(t, tt, mygo.RoleTextField, "Mermaid source")
			if !source.Focused || !strings.HasPrefix(source.Value, "info showInfo") || !strings.HasSuffix(source.Value, comment) {
				t.Fatalf("quick jump lost the editor or its next keystrokes: %+v", source)
			}
			tt.Key(0, mygo.KeyTab)
			if !tt.Focused("Natural") {
				t.Fatal("Tab after editing did not advance to the diagram layout")
			}
		})
	}
}

func TestQuickJumpRestoresFocusAcrossResize(t *testing.T) {
	tt := mygo.NewTester(newGallery().view, windowWidth, 620)
	click(t, tt, "Filter samples")
	openJump(t, tt)
	tt.Type("engine")
	tt.Key(0, mygo.KeyEnter)
	access(t, tt, mygo.RoleImage, "Pele engine version")
	tt.Type("Info")
	if filter := access(t, tt, mygo.RoleTextField, "Filter samples"); !filter.Focused || filter.Value != "Info" {
		t.Fatalf("choosing did not restore the sidebar filter: %+v", filter)
	}

	click(t, tt, "Mermaid source")
	openJump(t, tt)
	tt.Type("pie")
	tt.SetSize(590, 620)
	click(t, tt, "Pie chart · Shelter adoptions")
	access(t, tt, mygo.RoleImage, "Shelter adoptions")
	if !tt.Focused("Mermaid source") {
		t.Fatal("choosing did not focus the replacement editor after resize")
	}

	openJump(t, tt)
	tt.SetSize(windowWidth, 620)
	tt.Key(0, mygo.KeyEscape)
	access(t, tt, mygo.RoleImage, "Shelter adoptions")
	if !tt.Focused("Mermaid source") {
		t.Fatal("Escape did not restore the editor after resize")
	}

	click(t, tt, "Dark mode")
	openJump(t, tt)
	tt.SetSize(590, 620)
	tt.Key(0, mygo.KeyEscape)
	if !tt.Focused("Dark mode") {
		t.Fatal("Escape did not restore the theme switch after resize")
	}
}

func TestGalleryThemeAndLayout(t *testing.T) {
	tt := mygo.NewTester(newGallery().view, windowWidth, windowHeight)
	natural := access(t, tt, mygo.RoleImage, "Shelter adoptions").Bounds
	assertTheme(t, tt, natural, preset.Light())
	click(t, tt, "Dark mode")
	if !access(t, tt, mygo.RoleSwitch, "Dark mode").Checked {
		t.Fatal("dark theme did not activate")
	}
	assertTheme(t, tt, natural, preset.Dark())
	tt.Key(0, mygo.KeySpace)
	if access(t, tt, mygo.RoleSwitch, "Dark mode").Checked {
		t.Fatal("Space did not return to light mode")
	}
	assertTheme(t, tt, natural, preset.Light())

	click(t, tt, "Compact")
	compact := access(t, tt, mygo.RoleImage, "Shelter adoptions").Bounds
	if compact.W >= natural.W || compact.H <= natural.H {
		t.Fatalf("compact layout did not move the legend below the pie: natural %v, compact %v", natural, compact)
	}
	click(t, tt, "Natural")
	tt.SetSize(560, 500)
	fit := access(t, tt, mygo.RoleImage, "Shelter adoptions").Bounds
	if fit.H >= natural.H {
		t.Fatalf("fit did not adapt to the short preview: %v, natural %v", fit, natural)
	}
	click(t, tt, "100%")
	full := access(t, tt, mygo.RoleImage, "Shelter adoptions").Bounds
	if full.H <= fit.H || full.W != natural.W || !access(t, tt, mygo.RoleRadio, "100%").Checked {
		t.Fatalf("100%% did not retain the larger drawing: fit %v, full %v", fit, full)
	}
	tt.Key(0, mygo.KeyTab)
	if !tt.Focused("Diagram canvas") {
		t.Fatal("the full-size canvas is unreachable from the keyboard")
	}
	tt.Key(0, mygo.KeyDown)
	if panned := access(t, tt, mygo.RoleImage, "Shelter adoptions").Bounds; panned.Y >= full.Y {
		t.Fatalf("Down did not scroll the full-size diagram: before %v, after %v", full, panned)
	}

	tt.SetSize(windowWidth, windowHeight)
	source := access(t, tt, mygo.RoleTextField, "Mermaid source").Bounds
	tt.Key(mygo.Cmd, mygo.KeyEqual)
	if zoomed := access(t, tt, mygo.RoleTextField, "Mermaid source").Bounds; zoomed == source {
		t.Fatalf("application zoom did not update the source pane: %v", zoomed)
	}
	tt.Key(mygo.Cmd, mygo.Key0)
	if reset := access(t, tt, mygo.RoleTextField, "Mermaid source").Bounds; reset != source {
		t.Fatalf("resetting application zoom returned bounds %v, want %v", reset, source)
	}
	tt.SetScale(2)
	if raster := tt.Image().Bounds().Size(); raster != image.Pt(2*windowWidth, 2*windowHeight) {
		t.Fatalf("2× device scale rendered %v", raster)
	}
	if scaled := access(t, tt, mygo.RoleTextField, "Mermaid source").Bounds; scaled != source {
		t.Fatalf("device scale changed layout DIPs from %v to %v", source, scaled)
	}
}

func TestGalleryCatalog(t *testing.T) {
	if len(samples) != 33 {
		t.Fatalf("catalog has %d Mermaid types, want 33", len(samples))
	}
	tt := mygo.NewTester(newGallery().view, 800, 560)
	seen := make(map[string]bool)
	for _, s := range samples {
		if actual := pele.DetectType(s.source); actual != s.kind || seen[s.kind] {
			t.Fatalf("incorrect or repeated catalog type %q, detected %q", s.kind, actual)
		}
		seen[s.kind] = true
		t.Run(s.kind, func(t *testing.T) {
			if err := jumpToSample(tt, s); err != nil {
				t.Fatal(err)
			}
			if src := access(t, tt, mygo.RoleTextField, "Mermaid source"); src.Value != s.source {
				t.Fatalf("gallery source = %q, want %q", src.Value, s.source)
			}
			drawing := access(t, tt, mygo.RoleImage, "")
			if drawing.Bounds.W <= 0 || drawing.Bounds.H <= 0 {
				t.Fatalf("the %s preview has no visible area: %+v", s.name, drawing.Bounds)
			}
		})
	}
}

func TestGallerySnapshotTextPreflight(t *testing.T) {
	blank := image.NewRGBA(image.Rect(0, 0, 240, 80))
	draw.Draw(blank, blank.Bounds(), image.White, image.Point{}, draw.Src)
	if err := requireTextPixels(blank); err == nil || !strings.Contains(err.Error(), "no text pixels in the Info preview") {
		t.Fatalf("blank Info frame should report the missing text, got %v", err)
	}
	if err := checkSnapshotText(); err != nil {
		t.Fatal(err)
	}
}

func replaceSource(t *testing.T, tt *mygo.Tester, source string) {
	t.Helper()
	click(t, tt, "Mermaid source")
	tt.Key(mygo.Cmd, mygo.KeyA)
	tt.Type(source)
}

func openJump(t *testing.T, tt *mygo.Tester) {
	t.Helper()
	tt.Key(mygo.Cmd, mygo.KeyK)
	access(t, tt, mygo.RoleDialog, "Jump to sample")
	if !tt.Focused("Search samples") {
		t.Fatal("quick jump did not focus the search field")
	}
}

func access(t *testing.T, tt *mygo.Tester, role mygo.Role, name string) mygo.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing role %v with name %q, visible text: %q", role, name, tt.Texts())
	}
	return info
}

func click(t *testing.T, tt *mygo.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

func assertTheme(t *testing.T, tt *mygo.Tester, bounds mygo.Rect, tokens *token.Theme) {
	t.Helper()
	img := tt.Image()
	rgba := func(c token.Color) color.RGBA {
		r, g, b, a := c.ToSRGB()
		return color.RGBA{R: r, G: g, B: b, A: a}
	}
	if got, want := img.RGBAAt(4, 4), rgba(tokens.Colors.Background); got != want {
		t.Errorf("toolbar pixel = %v, want %v", got, want)
	}
	want := rgba(tokens.Colors.Series[0])
	for y := int(bounds.Y); y < int(bounds.Y+bounds.H); y++ {
		for x := int(bounds.X); x < int(bounds.X+bounds.W); x++ {
			if img.RGBAAt(x, y) == want {
				return
			}
		}
	}
	t.Errorf("the chart did not paint any pixels in the active series color %v", want)
}
