package main

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token/preset"
	"github.com/imuxin/pele-go/ui"
)

type snapshotTarget struct {
	dir  string
	agy  bool
	dark bool
}

func snapshotTargets(themeEnv string) ([]snapshotTarget, error) {
	pele := []snapshotTarget{
		{dir: "light"},
		{dir: "dark", dark: true},
	}
	agy := []snapshotTarget{
		{dir: "agy-light", agy: true},
		{dir: "agy-dark", agy: true, dark: true},
	}
	switch strings.ToLower(strings.TrimSpace(themeEnv)) {
	case "", "pele":
		return pele, nil
	case "agy":
		return agy, nil
	case "all":
		return append(pele, agy...), nil
	default:
		return nil, fmt.Errorf("unsupported GALLERY_THEME %q (want pele, agy, or all)", themeEnv)
	}
}

func exportGallery(dir string) error {
	targets, err := snapshotTargets(os.Getenv("GALLERY_THEME"))
	if err != nil {
		return err
	}
	if err := checkSnapshotText(); err != nil {
		return err
	}

	written := 0
	var problems []error
	for _, target := range targets {
		out := filepath.Join(dir, target.dir)
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		n, err := exportTheme(out, target)
		written += n
		if err != nil {
			problems = append(problems, err)
		}
	}
	log.Printf("Wrote %d gallery PNGs to %s", written, dir)
	return errors.Join(problems...)
}

func exportTheme(out string, target snapshotTarget) (int, error) {
	var problems []error
	written := 0
	tt := mygo.NewTester(newGallery().view, windowWidth, windowHeight)
	defer tt.Close()
	if target.agy {
		if err := tt.Click("Agy"); err != nil {
			return 0, err
		}
		if seg, ok := tt.AccessByRole(mygo.RoleRadio, "Agy"); !ok || !seg.Checked {
			return 0, errors.New("agy theme did not activate")
		}
	}
	if target.dark {
		if err := tt.Click("Dark mode"); err != nil {
			return 0, err
		}
		if mode, ok := tt.AccessByRole(mygo.RoleSwitch, "Dark mode"); !ok || !mode.Checked {
			return 0, errors.New("dark mode did not activate")
		}
	}
	for _, s := range samples {
		if err := captureSample(tt, out, s); err != nil {
			problems = append(problems, err)
			continue
		}
		written++
	}
	return written, errors.Join(problems...)
}

// Info draws only its version text. An accessibility node or a nonempty
// layout can still exist when MyGo's text backend cannot paint any glyphs.
func checkSnapshotText() error {
	info, err := pele.Parse("info")
	if err != nil {
		return fmt.Errorf("parse Info for snapshot preflight: %w", err)
	}
	tt := mygo.NewTester(func() {
		theme.Apply(preset.Light())
		ui.Diagram(info)
	}, 240, 80)
	defer tt.Close()
	return requireTextPixels(tt.Image())
}

func requireTextPixels(img *image.RGBA) error {
	bounds := img.Bounds()
	background := img.RGBAAt(bounds.Max.X-1, bounds.Max.Y-1)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if img.RGBAAt(x, y) != background {
				return nil
			}
		}
	}

	const message = "Gallery snapshot preflight found no text pixels in the Info preview."
	if runtime.GOOS == "linux" {
		return errors.New(message + " Install the Pango and Cairo runtimes and system fonts, then retry. On Ubuntu or Debian, run `sudo apt-get update && sudo apt-get install -y libpango-1.0-0 libpangocairo-1.0-0 fonts-noto-cjk`.")
	}
	return errors.New(message + " Check that system fonts are installed and available to MyGo, then retry.")
}

func captureSample(tt *mygo.Tester, dir string, s sample) error {
	if err := jumpToSample(tt, s); err != nil {
		return err
	}
	if drawing, ok := tt.AccessByRole(mygo.RoleImage, ""); !ok || drawing.Bounds.W == 0 || drawing.Bounds.H == 0 {
		if alert, found := tt.AccessByRole(mygo.RoleAlert, ""); found {
			return fmt.Errorf("preview %s: %s. %s", s.kind, alert.Name, alert.Description)
		}
		return fmt.Errorf("preview %s has no visible drawing", s.kind)
	}
	tt.MoveTo(mygo.Point{X: -1, Y: -1})
	path := filepath.Join(dir, s.kind+".png")
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := errors.Join(png.Encode(file, tt.Image()), file.Close()); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// jumpToSample navigates the live gallery, including the same keyboard focus
// and input handling as a desktop session.
func jumpToSample(tt *mygo.Tester, s sample) error {
	if _, ok := tt.AccessByRole(mygo.RoleHeading, s.name); ok {
		return nil
	}
	tt.Key(mygo.Cmd, mygo.KeyK)
	if _, ok := tt.AccessByRole(mygo.RoleDialog, "Jump to sample"); !ok {
		return fmt.Errorf("quick jump did not open for %s", s.kind)
	}
	tt.Type(s.kind)
	tt.Key(0, mygo.KeyEnter)
	if _, ok := tt.AccessByRole(mygo.RoleDialog, "Jump to sample"); ok {
		return fmt.Errorf("quick jump did not close for %s", s.kind)
	}
	if _, ok := tt.AccessByRole(mygo.RoleHeading, s.name); !ok {
		return fmt.Errorf("quick jump did not select %s", s.kind)
	}
	return nil
}
