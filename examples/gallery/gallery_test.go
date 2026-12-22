package main

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/internal/uitest"
	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)

func TestGalleryEditing(t *testing.T) {
	tt := uitest.New(t, newGallery().view, windowWidth, windowHeight)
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
	tt := uitest.New(t, newGallery().view, 590, 620)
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
	if choice := access(t, tt, mygo.RoleListItem, "Class · Library loans"); !choice.Selected || !choice.Focused {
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
			tt := uitest.New(t, newGallery().view, float32(layout.width), 620)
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
	tt := uitest.New(t, newGallery().view, windowWidth, 620)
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
	tt.Resize(590, 620)
	click(t, tt, "Pie chart · Shelter adoptions")
	access(t, tt, mygo.RoleImage, "Shelter adoptions")
	if !tt.Focused("Mermaid source") {
		t.Fatal("choosing did not focus the replacement editor after resize")
	}

	openJump(t, tt)
	tt.Resize(windowWidth, 620)
	tt.Key(0, mygo.KeyEscape)
	access(t, tt, mygo.RoleImage, "Shelter adoptions")
	if !tt.Focused("Mermaid source") {
		t.Fatal("Escape did not restore the editor after resize")
	}

	click(t, tt, "Dark mode")
	openJump(t, tt)
	tt.Resize(590, 620)
	tt.Key(0, mygo.KeyEscape)
	if !tt.Focused("Dark mode") {
		t.Fatal("Escape did not restore the theme switch after resize")
	}
}

func TestGalleryThemeAndLayout(t *testing.T) {
	tt := uitest.New(t, newGallery().view, windowWidth, windowHeight)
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
	tt.Resize(560, 500)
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

	tt.Resize(windowWidth, windowHeight)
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

func TestGalleryAgyThemeSwitch(t *testing.T) {
	tt := uitest.New(t, newGallery().view, windowWidth, windowHeight)
	pie := access(t, tt, mygo.RoleImage, "Shelter adoptions").Bounds
	assertTheme(t, tt, pie, preset.Light())

	access(t, tt, mygo.RoleRadioGroup, "Theme")
	if peleSeg := access(t, tt, mygo.RoleRadio, "Pele"); !peleSeg.Checked || !peleSeg.Segment {
		t.Fatalf("initial Pele segment = %+v, want checked segment", peleSeg)
	}
	if agySeg := access(t, tt, mygo.RoleRadio, "Agy"); agySeg.Checked || !agySeg.Segment {
		t.Fatalf("initial Agy segment = %+v, want unchecked segment", agySeg)
	}

	click(t, tt, "Agy")
	if !access(t, tt, mygo.RoleRadio, "Agy").Checked || access(t, tt, mygo.RoleRadio, "Pele").Checked {
		t.Fatal("Agy theme did not activate")
	}
	if !tt.Focused("Agy") {
		t.Fatal("clicking Agy did not focus the Agy segment")
	}
	assertTheme(t, tt, pie, preset.AgyLight())

	tt.Key(0, mygo.KeyTab)
	if !tt.Focused("Dark mode") {
		t.Fatal("Tab from Theme segmented control did not advance to Dark mode")
	}

	click(t, tt, "Dark mode")
	if !access(t, tt, mygo.RoleSwitch, "Dark mode").Checked {
		t.Fatal("Dark mode did not activate for Agy")
	}
	assertTheme(t, tt, pie, preset.AgyDark())

	openJump(t, tt)
	tt.Type("flowchart")
	tt.Key(0, mygo.KeyEnter)
	access(t, tt, mygo.RoleHeading, "Flowchart")
	flow := access(t, tt, mygo.RoleImage, "")
	if flow.Bounds.W <= 0 || flow.Bounds.H <= 0 {
		t.Fatalf("Flowchart did not render in Agy Dark: %+v", flow.Bounds)
	}
	assertDiagramColor(t, tt, flow.Bounds, preset.AgyDark(), preset.AgyDark().Colors.Surface)

	click(t, tt, "Dark mode")
	if access(t, tt, mygo.RoleSwitch, "Dark mode").Checked {
		t.Fatal("Dark mode did not turn off")
	}
	flow = access(t, tt, mygo.RoleImage, "")
	if flow.Bounds.W <= 0 || flow.Bounds.H <= 0 {
		t.Fatalf("Flowchart did not render in Agy Light: %+v", flow.Bounds)
	}
	assertDiagramColor(t, tt, flow.Bounds, preset.AgyLight(), preset.AgyLight().Colors.Surface)

	click(t, tt, "Pele")
	if !access(t, tt, mygo.RoleRadio, "Pele").Checked || access(t, tt, mygo.RoleRadio, "Agy").Checked {
		t.Fatal("clicking Pele did not restore the Pele theme")
	}
	if !tt.Focused("Pele") {
		t.Fatal("clicking Pele did not focus the Pele segment")
	}
	openJump(t, tt)
	tt.Type("pie")
	tt.Key(0, mygo.KeyEnter)
	assertTheme(t, tt, access(t, tt, mygo.RoleImage, "Shelter adoptions").Bounds, preset.Light())

	tt.Resize(560, 500)
	title := access(t, tt, mygo.RoleHeading, "Mermaid Gallery").Bounds
	find := access(t, tt, mygo.RoleButton, "Find sample").Bounds
	themeGroup := access(t, tt, mygo.RoleRadioGroup, "Theme").Bounds
	dark := access(t, tt, mygo.RoleSwitch, "Dark mode").Bounds
	if title.W <= 0 || find.W <= 0 || themeGroup.W <= 0 || dark.W <= 0 ||
		title.X+title.W > find.X || find.X+find.W > themeGroup.X || themeGroup.X+themeGroup.W > dark.X || dark.X+dark.W > 560 {
		t.Fatalf("narrow 560px toolbar overlapped or overflowed: title=%v find=%v theme=%v dark=%v", title, find, themeGroup, dark)
	}
	click(t, tt, "Agy")
	if !access(t, tt, mygo.RoleRadio, "Agy").Checked {
		t.Fatal("Agy could not be selected at 560px width")
	}
}

func TestGalleryEdgeStyleOverride(t *testing.T) {
	wantPeleDiagram := preset.Light().Diagram
	wantAgyDiagram := preset.AgyLight().Diagram
	t.Cleanup(func() {
		if got := preset.Light().Diagram; got != wantPeleDiagram {
			t.Errorf("preset.Light().Diagram mutated: got %+v, want %+v", got, wantPeleDiagram)
		}
		if got := preset.AgyLight().Diagram; got != wantAgyDiagram {
			t.Errorf("preset.AgyLight().Diagram mutated: got %+v, want %+v", got, wantAgyDiagram)
		}
	})

	tt := uitest.New(t, newGallery().view, windowWidth, windowHeight)
	openJump(t, tt)
	tt.Type("flowchart")
	tt.Key(0, mygo.KeyEnter)
	access(t, tt, mygo.RoleHeading, "Flowchart")

	access(t, tt, mygo.RoleRadioGroup, "Edge style")
	if autoSeg := access(t, tt, mygo.RoleRadio, "Auto"); !autoSeg.Checked || !autoSeg.Segment {
		t.Fatalf("initial Auto segment = %+v, want checked segment", autoSeg)
	}
	for _, label := range []string{"Smooth", "Ortho", "Step", "Linear"} {
		if seg := access(t, tt, mygo.RoleRadio, label); seg.Checked || !seg.Segment {
			t.Fatalf("initial %s segment = %+v, want unchecked segment", label, seg)
		}
	}

	flowBounds := func() mygo.Rect {
		t.Helper()
		b := access(t, tt, mygo.RoleImage, "").Bounds
		if b.W <= 0 || b.H <= 0 {
			t.Fatalf("Flowchart has no visible bounds: %+v", b)
		}
		return b
	}

	peleAuto := cropImage(tt.Image(), flowBounds())

	click(t, tt, "Agy")
	if !access(t, tt, mygo.RoleRadio, "Agy").Checked || !access(t, tt, mygo.RoleRadio, "Auto").Checked {
		t.Fatal("switching to Agy did not keep Edge style on Auto")
	}
	agyBounds := flowBounds()
	assertDiagramColor(t, tt, agyBounds, preset.AgyLight(), preset.AgyLight().Colors.Surface)
	agyAuto := cropImage(tt.Image(), agyBounds)
	if !imagesDiffer(peleAuto, agyAuto) {
		t.Fatal("switching Pele -> Agy did not change Flowchart pixels")
	}

	click(t, tt, "Smooth")
	if !access(t, tt, mygo.RoleRadio, "Smooth").Checked || access(t, tt, mygo.RoleRadio, "Auto").Checked {
		t.Fatal("clicking Smooth did not activate the Smooth override")
	}
	if !tt.Focused("Smooth") {
		t.Fatal("clicking Smooth did not focus the Smooth segment")
	}
	agySmoothBounds := flowBounds()
	assertDiagramColor(t, tt, agySmoothBounds, preset.AgyLight(), preset.AgyLight().Colors.Surface)
	agySmooth := cropImage(tt.Image(), agySmoothBounds)
	if !imagesDiffer(agyAuto, agySmooth) {
		t.Fatal("overriding Agy edge style to Smooth did not change Flowchart pixels")
	}

	click(t, tt, "Ortho")
	if !access(t, tt, mygo.RoleRadio, "Ortho").Checked {
		t.Fatal("clicking Ortho did not activate the Ortho override")
	}
	agyOrtho := cropImage(tt.Image(), flowBounds())
	if !imagesDiffer(agySmooth, agyOrtho) {
		t.Fatal("switching Smooth -> Ortho did not change Flowchart pixels")
	}
	if imagesDiffer(agyAuto, agyOrtho) {
		t.Fatal("Agy Ortho override differed from Agy default (Auto)")
	}

	click(t, tt, "Step")
	if !access(t, tt, mygo.RoleRadio, "Step").Checked {
		t.Fatal("clicking Step did not activate the Step override")
	}
	agyStep := cropImage(tt.Image(), flowBounds())
	if !imagesDiffer(agySmooth, agyStep) {
		t.Fatal("switching to Step did not differ from Smooth")
	}

	click(t, tt, "Linear")
	if !access(t, tt, mygo.RoleRadio, "Linear").Checked {
		t.Fatal("clicking Linear did not activate the Linear override")
	}
	agyLinear := cropImage(tt.Image(), flowBounds())
	if !imagesDiffer(agySmooth, agyLinear) {
		t.Fatal("switching to Linear did not differ from Smooth")
	}

	click(t, tt, "Auto")
	if !access(t, tt, mygo.RoleRadio, "Auto").Checked {
		t.Fatal("clicking Auto did not restore theme default edge style")
	}
	agyRestored := cropImage(tt.Image(), flowBounds())
	if imagesDiffer(agyAuto, agyRestored) {
		t.Fatal("returning to Auto did not restore original Agy Flowchart pixels")
	}

	click(t, tt, "Pele")
	if !access(t, tt, mygo.RoleRadio, "Pele").Checked || !access(t, tt, mygo.RoleRadio, "Auto").Checked {
		t.Fatal("returning to Pele did not preserve Auto")
	}
	peleRestored := cropImage(tt.Image(), flowBounds())
	if imagesDiffer(peleAuto, peleRestored) {
		t.Fatal("returning to Pele Auto did not restore original Pele Flowchart pixels")
	}

	click(t, tt, "Ortho")
	peleOrtho := cropImage(tt.Image(), flowBounds())
	if !imagesDiffer(peleAuto, peleOrtho) {
		t.Fatal("overriding Pele edge style to Ortho did not change Flowchart pixels")
	}
	click(t, tt, "Auto")

	for _, size := range []struct {
		width, height int
	}{
		{windowWidth, windowHeight},
		{1196, windowHeight},
		{960, windowHeight},
		{800, 560},
		{680, windowHeight},
		{560, 500},
	} {
		tt.Resize(float32(size.width), float32(size.height))
		assertPreviewHeaderLayout(t, tt, size.width, size.height)
	}

	tt.Resize(680, windowHeight)
	click(t, tt, "Smooth")
	if !access(t, tt, mygo.RoleRadio, "Smooth").Checked {
		t.Fatal("Smooth could not be clicked at 680px window width")
	}
	tt.Resize(windowWidth, windowHeight)
	if !tt.Focused("Smooth") {
		t.Fatal("resizing replaced the focused routing control")
	}
	click(t, tt, "Auto")
	if !access(t, tt, mygo.RoleRadio, "Auto").Checked {
		t.Fatal("Auto could not be clicked at 1260px window width")
	}
}

func TestGalleryCatalog(t *testing.T) {
	if len(samples) != 33 {
		t.Fatalf("catalog has %d Mermaid types, want 33", len(samples))
	}
	tt := uitest.New(t, newGallery().view, 800, 560)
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

func TestGallerySnapshotTargets(t *testing.T) {
	cases := []struct {
		env      string
		wantDirs []string
		wantErr  bool
	}{
		{"", []string{"light", "dark"}, false},
		{"pele", []string{"light", "dark"}, false},
		{"agy", []string{"agy-light", "agy-dark"}, false},
		{" ALL ", []string{"light", "dark", "agy-light", "agy-dark"}, false},
		{"unknown", nil, true},
	}
	for _, tc := range cases {
		got, err := snapshotTargets(tc.env)
		if tc.wantErr {
			if err == nil {
				t.Errorf("snapshotTargets(%q) succeeded (%v), want error", tc.env, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("snapshotTargets(%q) returned unexpected error: %v", tc.env, err)
		}
		if len(got) != len(tc.wantDirs) {
			t.Fatalf("snapshotTargets(%q) = %v, want %v", tc.env, got, tc.wantDirs)
		}
		for i, want := range tc.wantDirs {
			if got[i].dir != want {
				t.Errorf("snapshotTargets(%q)[%d].dir = %q, want %q", tc.env, i, got[i].dir, want)
			}
		}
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

func access(t *testing.T, tt *mygo.Tester, role mygo.AccessRole, name string) mygo.AccessInfo {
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
	assertDiagramColor(t, tt, bounds, tokens, tokens.Colors.Series[0])
}

func assertDiagramColor(t *testing.T, tt *mygo.Tester, bounds mygo.Rect, tokens *token.Theme, role token.Color) {
	t.Helper()
	img := tt.Image()
	rgba := func(c token.Color) color.RGBA {
		r, g, b, a := c.ToSRGB()
		return color.RGBA{R: r, G: g, B: b, A: a}
	}
	if got, want := img.RGBAAt(4, 4), rgba(tokens.Colors.Background); got != want {
		t.Errorf("toolbar pixel = %v, want %v", got, want)
	}
	want := rgba(role)
	for y := int(bounds.Y); y < int(bounds.Y+bounds.H); y++ {
		for x := int(bounds.X); x < int(bounds.X+bounds.W); x++ {
			if img.RGBAAt(x, y) == want {
				return
			}
		}
	}
	t.Errorf("the diagram did not paint any pixels in expected color %v", want)
}

func cropImage(src *image.RGBA, bounds mygo.Rect) *image.RGBA {
	rect := image.Rect(int(bounds.X), int(bounds.Y), int(bounds.X+bounds.W), int(bounds.Y+bounds.H)).Intersect(src.Bounds())
	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(dst, dst.Bounds(), src, rect.Min, draw.Src)
	return dst
}

func imagesDiffer(a, b *image.RGBA) bool {
	if a.Bounds().Size() != b.Bounds().Size() {
		return true
	}
	return string(a.Pix) != string(b.Pix)
}

func assertPreviewHeaderLayout(t *testing.T, tt *mygo.Tester, width, height int) {
	t.Helper()
	region := access(t, tt, mygo.RoleRegion, "Preview").Bounds
	canvas := access(t, tt, mygo.RoleScroll, "Diagram canvas").Bounds
	heading := access(t, tt, mygo.RoleHeading, "Preview").Bounds
	layoutGrp := access(t, tt, mygo.RoleRadioGroup, "Diagram layout").Bounds
	edgeGrp := access(t, tt, mygo.RoleRadioGroup, "Edge style").Bounds
	scaleGrp := access(t, tt, mygo.RoleRadioGroup, "Preview scale").Bounds
	if heading.W < 60 {
		t.Fatalf("%dx%d: Preview heading squeezed to %.1fpx (region %.1fpx)", width, height, heading.W, region.W)
	}

	controls := []struct {
		name   string
		bounds mygo.Rect
	}{
		{"Preview", heading},
		{"Diagram layout", layoutGrp},
		{"Edge style", edgeGrp},
		{"Preview scale", scaleGrp},
	}
	for _, ctrl := range controls {
		b := ctrl.bounds
		if b.W <= 0 || b.H <= 0 {
			t.Fatalf("%dx%d: %s has empty bounds %+v", width, height, ctrl.name, b)
		}
		if b.X < region.X-0.5 || b.X+b.W > region.X+region.W+0.5 {
			t.Fatalf("%dx%d: %s (%+v) overflows preview region (%+v)", width, height, ctrl.name, b, region)
		}
		if b.Y < region.Y-0.5 || b.Y+b.H > canvas.Y+0.5 {
			t.Fatalf("%dx%d: %s (%+v) overlaps canvas (%+v)", width, height, ctrl.name, b, canvas)
		}
	}
	for i := range controls {
		for j := i + 1; j < len(controls); j++ {
			if rectsOverlap(controls[i].bounds, controls[j].bounds) {
				t.Fatalf("%dx%d: %s (%+v) overlaps %s (%+v)", width, height, controls[i].name, controls[i].bounds, controls[j].name, controls[j].bounds)
			}
		}
	}
	for _, group := range []struct {
		bounds mygo.Rect
		labels []string
	}{
		{layoutGrp, []string{"Natural", "Compact"}},
		{edgeGrp, []string{"Auto", "Smooth", "Ortho", "Step", "Linear"}},
		{scaleGrp, []string{"Fit", "100%"}},
	} {
		var prev mygo.Rect
		for i, label := range group.labels {
			seg := access(t, tt, mygo.RoleRadio, label).Bounds
			if seg.W <= 0 || seg.H <= 0 {
				t.Fatalf("%dx%d: segment %q has empty bounds %+v", width, height, label, seg)
			}
			if seg.X < group.bounds.X-0.5 || seg.X+seg.W > group.bounds.X+group.bounds.W+0.5 {
				t.Fatalf("%dx%d: segment %q (%+v) overflows group (%+v)", width, height, label, seg, group.bounds)
			}
			if i > 0 && prev.X+prev.W > seg.X+0.5 {
				t.Fatalf("%dx%d: segment %q (%+v) overlaps previous segment (%+v)", width, height, label, seg, prev)
			}
			prev = seg
		}
	}
}

func rectsOverlap(a, b mygo.Rect) bool {
	return a.X < b.X+b.W-0.5 && a.X+a.W > b.X+0.5 && a.Y < b.Y+b.H-0.5 && a.Y+a.H > b.Y+0.5
}

func TestGalleryRetainedControls(t *testing.T) {
	g := newGallery()
	tt := uitest.New(t, g.view, windowWidth, windowHeight)
	tt.Frame()
	before := tt.Stats()
	parsed := g.parsed.Peek().diagram
	click(t, tt, "Dark mode")
	click(t, tt, "Compact")
	click(t, tt, "100%")
	click(t, tt, "Ortho")
	if parsed != g.parsed.Peek().diagram {
		t.Fatal("changing the presentation reparsed the source")
	}
	if after := tt.Stats(); after.Made != before.Made || after.Shaped != before.Shaped {
		t.Fatalf("changing the presentation remounted controls: %+v -> %+v", before, after)
	}
}
