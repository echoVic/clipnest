package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestPanelLayoutLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, panelLayoutFile)

	// Missing file returns default size without error.
	got, err := loadPanelSize(path)
	if err != nil {
		t.Fatalf("missing file returned error: %v", err)
	}
	if got != defaultPanelSize() {
		t.Fatalf("missing file size = %+v, want %+v", got, defaultPanelSize())
	}

	// Round-trip save and load, including clamping below minimum.
	if err := savePanelSize(path, mygo.Size{Width: 300, Height: 620}); err != nil {
		t.Fatalf("savePanelSize: %v", err)
	}
	got, err = loadPanelSize(path)
	if err != nil {
		t.Fatalf("loadPanelSize: %v", err)
	}
	want := mygo.Size{Width: panelMinWidth, Height: 620}
	if got != want {
		t.Fatalf("loaded size = %+v, want %+v", got, want)
	}

	// Corrupt / invalid payloads fall back to default size with an error.
	for _, raw := range []string{
		`not json`,
		`{"version":99,"width":600,"height":500}`,
		`{"version":1,"width":100,"height":500}`,
		`{"version":1,"width":600,"height":20000}`,
	} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		got, err = loadPanelSize(path)
		if err == nil {
			t.Fatalf("expected error for %s", raw)
		}
		if got != defaultPanelSize() {
			t.Fatalf("fallback size = %+v, want %+v", got, defaultPanelSize())
		}
	}
}

func TestNormalizePanelSize(t *testing.T) {
	for _, c := range []struct {
		in, want mygo.Size
	}{
		{mygo.Size{}, defaultPanelSize()},
		{mygo.Size{Width: -10, Height: 500}, defaultPanelSize()},
		{mygo.Size{Width: 300, Height: 200}, mygo.Size{Width: panelMinWidth, Height: panelMinHeight}},
		{mygo.Size{Width: 720, Height: 520}, mygo.Size{Width: 720, Height: 520}},
		{mygo.Size{Width: 30000, Height: 30000}, mygo.Size{Width: panelMaxDimension, Height: panelMaxDimension}},
	} {
		if got := normalizePanelSize(c.in); got != c.want {
			t.Errorf("normalizePanelSize(%+v) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

func TestPanelBoundsForPreferredSize(t *testing.T) {
	area := mygo.Rectangle{X: 100, Y: 50, Width: 1440, Height: 900}
	got := panelBoundsFor(area, mygo.Size{Width: 520, Height: 440})
	if got.Width != 520 || got.Height != 440 {
		t.Fatalf("preferred size not used: %+v", got)
	}
	if got.X != 100+(1440-520)/2 || got.Y != 50+(900-440)/3 {
		t.Fatalf("unexpected placement: %+v", got)
	}

	// Clamps to smaller display work area (including negative coordinates).
	small := mygo.Rectangle{X: -1280, Y: -200, Width: 600, Height: 400}
	got = panelBoundsFor(small, mygo.Size{Width: 1100, Height: 750})
	if got.Width != 600 || got.Height != 400 || got.X != -1280 || got.Y != -200 {
		t.Fatalf("did not clamp to small display: %+v", got)
	}
}

func TestClampBoundsToArea(t *testing.T) {
	area := mygo.Rectangle{X: 0, Y: 25, Width: 1440, Height: 875}
	orig := mygo.Rectangle{X: 200, Y: 140, Width: 640, Height: 480}
	if got := clampBoundsToArea(orig, area, defaultPanelSize()); got != orig {
		t.Fatalf("in-bounds rect changed: %+v, want %+v", got, orig)
	}

	// Offscreen / oversized bounds clamp inside the target display.
	off := mygo.Rectangle{X: 1300, Y: 700, Width: 800, Height: 600}
	got := clampBoundsToArea(off, area, defaultPanelSize())
	if got.X < area.X || got.Y < area.Y || got.X+got.Width > area.X+area.Width || got.Y+got.Height > area.Y+area.Height {
		t.Fatalf("clamped rect outside area: %+v", got)
	}

	// Empty restore bounds fall back to centered preferred size.
	fallback := clampBoundsToArea(mygo.Rectangle{}, area, mygo.Size{Width: 600, Height: 460})
	want := panelBoundsFor(area, mygo.Size{Width: 600, Height: 460})
	if fallback != want {
		t.Fatalf("empty restore = %+v, want %+v", fallback, want)
	}
}

func TestHiddenResetsFullscreenSafely(t *testing.T) {
	d := Desktop{
		session:       4,
		fullscreen:    true,
		restoreBounds: mygo.Rectangle{X: 10, Y: 20, Width: 700, Height: 500},
	}
	d.hidden()
	if d.fullscreen || d.restoreBounds != (mygo.Rectangle{}) {
		t.Fatalf("hidden did not clear fullscreen state: fullscreen=%v restore=%+v", d.fullscreen, d.restoreBounds)
	}
}
