package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPanelViewLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, panelViewFile)

	got, err := loadPanelViewConfig(path)
	if err != nil {
		t.Fatalf("missing file returned error: %v", err)
	}
	if got != defaultPanelViewConfig() {
		t.Fatalf("missing file config = %+v, want %+v", got, defaultPanelViewConfig())
	}

	want := panelViewConfig{Version: panelViewVersion, StartView: startViewLast, LastView: startViewPhrases}
	if err := savePanelViewConfig(path, want); err != nil {
		t.Fatalf("savePanelViewConfig: %v", err)
	}
	got, err = loadPanelViewConfig(path)
	if err != nil {
		t.Fatalf("loadPanelViewConfig: %v", err)
	}
	if got != want {
		t.Fatalf("loaded config = %+v, want %+v", got, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("panel-view permissions = %v, want 0600", info.Mode().Perm())
	}

	// Empty lastView defaults to history.
	if err := os.WriteFile(path, []byte(`{"version":1,"startView":"phrases"}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = loadPanelViewConfig(path)
	if err != nil {
		t.Fatalf("omitted lastView failed: %v", err)
	}
	if got != (panelViewConfig{Version: 1, StartView: startViewPhrases, LastView: startViewHistory}) {
		t.Fatalf("omitted lastView = %+v", got)
	}

	for _, raw := range []string{
		`not json`,
		`{"version":2,"startView":"history","lastView":"history"}`,
		`{"version":1,"startView":"other","lastView":"history"}`,
		`{"version":1,"startView":"last","lastView":"other"}`,
	} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		got, err = loadPanelViewConfig(path)
		if err == nil {
			t.Fatalf("expected error for %s", raw)
		}
		if got != defaultPanelViewConfig() {
			t.Fatalf("fallback config = %+v, want %+v", got, defaultPanelViewConfig())
		}
	}

	for _, bad := range []panelViewConfig{
		{Version: 1, StartView: "invalid", LastView: "history"},
		{Version: 1, StartView: "history", LastView: "last"},
	} {
		if err := savePanelViewConfig(path, bad); err == nil {
			t.Fatalf("savePanelViewConfig accepted invalid %+v", bad)
		}
	}
}

func TestResolveStartView(t *testing.T) {
	for _, c := range []struct {
		startView, lastView, want string
	}{
		{"", "", startViewHistory},
		{"unknown", "phrases", startViewHistory},
		{startViewHistory, startViewPhrases, startViewHistory},
		{startViewPhrases, startViewHistory, startViewPhrases},
		{startViewLast, "", startViewHistory},
		{startViewLast, "invalid", startViewHistory},
		{startViewLast, startViewHistory, startViewHistory},
		{startViewLast, startViewPhrases, startViewPhrases},
	} {
		if got := resolveStartView(c.startView, c.lastView); got != c.want {
			t.Errorf("resolveStartView(%q, %q) = %q, want %q", c.startView, c.lastView, got, c.want)
		}
	}
}
