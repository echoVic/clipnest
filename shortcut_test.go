package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShortcutBindingFromEventRequiresModifierAndFormatsPerPlatform(t *testing.T) {
	if _, ok := shortcutBindingFromEvent("darwin", ui.Modifiers(0), ui.KeyK, ui.KeyUnknown); ok {
		t.Fatal("a bare key must not become a global shortcut")
	}
	binding, ok := shortcutBindingFromEvent("darwin", ui.Super|ui.Shift, ui.KeyK, ui.KeyUnknown)
	if !ok {
		t.Fatal("modified key should be accepted")
	}
	if binding.Accelerator != "Command+Shift+K" || binding.Label != "⌘ ⇧ K" {
		t.Fatalf("unexpected mac shortcut: %+v", binding)
	}
	binding, ok = shortcutBindingFromEvent("windows", ui.Ctrl|ui.Alt, ui.KeyF2, ui.KeyUnknown)
	if !ok || binding.Accelerator != "Ctrl+Alt+F2" || binding.Label != "Ctrl Alt F2" {
		t.Fatalf("unexpected windows shortcut: %+v", binding)
	}
}

func TestShortcutBindingUsesPhysicalKeyWhenLayoutHasNoNamedKey(t *testing.T) {
	binding, ok := shortcutBindingFromEvent("linux", ui.Ctrl, ui.KeyUnknown, ui.KeyCode(ui.CodeKeyS))
	if !ok || binding.Accelerator != "Ctrl+S" || binding.Label != "Ctrl S" {
		t.Fatalf("physical key was not normalized: %+v ok=%v", binding, ok)
	}
}

func TestShortcutConfigRoundTripAndMissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shortcut.json")
	if got, err := loadShortcutConfig(path); err != nil || got != "" {
		t.Fatalf("missing config should use defaults: %q %v", got, err)
	}
	if err := saveShortcutConfig(path, "Ctrl+Shift+K"); err != nil {
		t.Fatal(err)
	}
	got, err := loadShortcutConfig(path)
	if err != nil || got != "Ctrl+Shift+K" {
		t.Fatalf("shortcut config did not round trip: %q %v", got, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// Windows reports writable files as 0666; POSIX permission bits do not apply.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("shortcut config permissions = %v, want 0600", info.Mode().Perm())
	}
}

func TestShortcutConfigRejectsInvalidBindings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shortcut.json")
	for _, accelerator := range []string{"", "K", "Ctrl", "Ctrl+Banana", "Ctrl+Alt+Shift+Command+F99"} {
		if err := saveShortcutConfig(path, accelerator); err == nil {
			t.Errorf("saved invalid shortcut %q", accelerator)
		}
	}
	if err := writePrivateJSON(path, shortcutConfig{Version: 1, Accelerator: "K"}); err != nil {
		t.Fatal(err)
	}
	if _, err := loadShortcutConfig(path); err == nil {
		t.Fatal("loaded shortcut without a modifier")
	}
}

func TestShortcutAliasesNormalizeToSameBinding(t *testing.T) {
	for _, accelerator := range []string{"Command+Shift+V", "CmdOrCtrl+Shift+V", "Shift+Super+v"} {
		binding, err := parseShortcutBinding("darwin", accelerator)
		if err != nil || binding.Accelerator != "Command+Shift+V" || binding.Label != "⌘ ⇧ V" {
			t.Fatalf("binding %q: %+v %v", accelerator, binding, err)
		}
	}
}

func TestShortcutReplacePreservesOldRegistrationOnFailure(t *testing.T) {
	for _, failure := range []string{"register", "save", "afterRename", "none"} {
		t.Run(failure, func(t *testing.T) {
			registered := map[string]bool{"Ctrl+Shift+V": true}
			ops := shortcutOps{
				register: func(acc string, _ func()) error {
					if failure == "register" {
						return errors.New("occupied")
					}
					registered[acc] = true
					return nil
				},
				unregister: func(acc string) { delete(registered, acc) },
				save: func(_, _ string) error {
					if failure == "save" {
						return errors.New("disk full")
					}
					if failure == "afterRename" {
						return &replacedWriteError{errors.New("directory sync failed")}
					}
					return nil
				},
			}
			committed, err := replaceShortcut("Ctrl+Shift+V", "Ctrl+Alt+K", "shortcut.json", func() {}, ops)
			wantCommit := failure == "none" || failure == "afterRename"
			if committed != wantCommit || (err == nil) != (failure == "none") {
				t.Fatalf("committed=%v err=%v", committed, err)
			}
			if registered["Ctrl+Shift+V"] == wantCommit || registered["Ctrl+Alt+K"] != wantCommit {
				t.Fatalf("wrong live registrations: %v", registered)
			}
		})
	}
}

func TestShortcutReplaceSameBindingDoesNotReregister(t *testing.T) {
	writes := 0
	ops := shortcutOps{
		register:   func(string, func()) error { t.Fatal("reregistered active shortcut"); return nil },
		unregister: func(string) { t.Fatal("removed active shortcut") },
		save:       func(_, _ string) error { writes++; return nil },
	}
	committed, err := replaceShortcut("Ctrl+Alt+K", "Ctrl+Alt+K", "shortcut.json", func() {}, ops)
	if !committed || err != nil || writes != 1 {
		t.Fatalf("committed=%v writes=%d err=%v", committed, writes, err)
	}
}

func TestShortcutBindingUsesPhysicalPositionForGlobalRegistration(t *testing.T) {
	// MyGo's desktop hotkeys use ANSI key positions; a French-layout A at
	// the Q position must register Q, the key the person actually pressed.
	binding, ok := shortcutBindingFromEvent("darwin", ui.Super|ui.Shift, ui.KeyA, ui.KeyQ)
	if !ok || binding.Accelerator != "Command+Shift+Q" {
		t.Fatalf("wrong physical accelerator: %+v", binding)
	}
}

// Common combinations are allowed through parsing so the system can decide
// whether another application already owns them. Clipnest's own paste key is
// still reserved because taking it would break paste and sequential paste.
func TestShortcutBindingAllowsCommonChordsButReservesPaste(t *testing.T) {
	for _, c := range []struct {
		goos   string
		paste  string
		common []string
	}{
		{"darwin", "Command+V", []string{"Command+Q", "Command+W", "Command+Tab", "Command+Space", "Ctrl+A", "Alt+Tab", "Shift+Enter"}},
		{"windows", "Ctrl+V", []string{"Ctrl+C", "Ctrl+Space", "Ctrl+Right", "Alt+Tab", "Alt+F4", "Shift+Delete"}},
		{"linux", "", []string{"Ctrl+V", "Shift+A", "Alt+Tab"}},
	} {
		for _, accelerator := range c.common {
			if _, err := parseShortcutBinding(c.goos, accelerator); err != nil {
				t.Errorf("%s: %s should be accepted for registration to check: %v", c.goos, accelerator, err)
			}
		}
		if c.paste != "" {
			_, err := parseShortcutBinding(c.goos, c.paste)
			if !errors.As(err, new(reservedShortcutError)) {
				t.Errorf("%s: %s was not reserved for Clipnest paste: %v", c.goos, c.paste, err)
			}
		}
		for _, choice := range shortcutChoicesFor(c.goos) {
			if _, err := parseShortcutBinding(c.goos, choice.accelerator); err != nil {
				t.Errorf("%s: default %s: %v", c.goos, choice.accelerator, err)
			}
		}
	}
}

func TestShortcutWarningIsAdvisoryAndCoversOnlyCommonChords(t *testing.T) {
	for _, goos := range []string{"darwin", "windows", "linux"} {
		if !shortcutMayConflict(goos, "Alt+Tab") {
			t.Errorf("%s: common app switch did not warn", goos)
		}
		if !shortcutMayConflict(goos, "Ctrl+`") {
			t.Errorf("%s: Ctrl+grave should ask before taking the IDE shortcut", goos)
		}
		if _, err := parseShortcutBinding(goos, "Alt+Tab"); err != nil {
			t.Errorf("%s: warning was treated as rejection: %v", goos, err)
		}
		if shortcutMayConflict(goos, "Ctrl+Alt+X") {
			t.Errorf("%s: uncommon chord unexpectedly needs confirmation", goos)
		}
	}
}

func TestShortcutConfigLoadsACommonChordForSystemRegistration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shortcut.json")
	if err := writePrivateJSON(path, shortcutConfig{Version: shortcutConfigVersion, Accelerator: "Alt+Tab"}); err != nil {
		t.Fatal(err)
	}
	got, err := loadShortcutConfig(path)
	if err != nil || got != "Alt+Tab" {
		t.Fatalf("loaded common shortcut %q, %v", got, err)
	}
}

// Older versions could save Clipnest's paste combination. It no longer
// registers, and the notice says why instead of calling the file unreadable.
func TestShortcutConfigReplacesASavedPasteCombination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shortcut.json")
	accelerator := pasteAccelerator()
	if accelerator == "" {
		t.Skip("current platform does not reserve a paste shortcut")
	}
	if err := saveShortcutConfig(path, accelerator); err == nil {
		t.Fatalf("saved %s", accelerator)
	}
	if err := writePrivateJSON(path, shortcutConfig{Version: 1, Accelerator: accelerator}); err != nil {
		t.Fatal(err)
	}
	got, err := loadShortcutConfig(path)
	if got != "" || err == nil {
		t.Fatalf("loaded %q %v", got, err)
	}
	label := "Ctrl V"
	if runtime.GOOS == "darwin" {
		label = "⌘ V"
	}
	if notice := shortcutConfigNotice(err); notice != "已保存的快捷键 "+label+" 与 Clipnest 的粘贴功能冲突，已改用默认快捷键；可在「偏好设置 → 快捷键」中修改" {
		t.Fatal(notice)
	}
	if notice := shortcutConfigNotice(errors.New("快捷键配置无效")); notice != "快捷键配置无法读取，已尝试默认快捷键；可在「偏好设置 → 快捷键」中重新录入" {
		t.Fatal(notice)
	}
}

func TestShortcutSettingsRoundTripAndIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shortcut.json")
	if err := saveShortcutSettings(path, "Ctrl+Shift+V", "Ctrl+Shift+P"); err != nil {
		t.Fatal(err)
	}
	mainAcc, mainErr, phrasesAcc, phrasesErr := loadShortcutSettings(path)
	if mainErr != nil || phrasesErr != nil || mainAcc != "Ctrl+Shift+V" || phrasesAcc != "Ctrl+Shift+P" {
		t.Fatalf("round-trip failed: main=%q (%v) phrases=%q (%v)", mainAcc, mainErr, phrasesAcc, phrasesErr)
	}

	// Duplicate shortcuts are rejected on save and isolated on load.
	if err := saveShortcutSettings(path, "Ctrl+Shift+V", "Ctrl+Shift+V"); err == nil {
		t.Fatal("saved duplicate main and phrases shortcuts")
	}
	if err := writePrivateJSON(path, shortcutConfig{Version: shortcutConfigVersion, Accelerator: "Ctrl+Shift+V", PhrasesAccelerator: "Ctrl+Shift+V"}); err != nil {
		t.Fatal(err)
	}
	mainAcc, mainErr, phrasesAcc, phrasesErr = loadShortcutSettings(path)
	if mainErr != nil || mainAcc != "Ctrl+Shift+V" || phrasesAcc != "" || phrasesErr == nil {
		t.Fatalf("duplicate isolation failed: main=%q (%v) phrases=%q (%v)", mainAcc, mainErr, phrasesAcc, phrasesErr)
	}

	// A bad or reserved phrases shortcut does not break a valid main shortcut.
	if paste := pasteAccelerator(); paste != "" {
		if err := writePrivateJSON(path, shortcutConfig{Version: shortcutConfigVersion, Accelerator: "Alt+V", PhrasesAccelerator: paste}); err != nil {
			t.Fatal(err)
		}
		mainAcc, mainErr, phrasesAcc, phrasesErr = loadShortcutSettings(path)
		if mainErr != nil || mainAcc != "Alt+V" || phrasesAcc != "" || !errors.As(phrasesErr, new(reservedShortcutError)) {
			t.Fatalf("reserved phrases isolation failed: main=%q (%v) phrases=%q (%v)", mainAcc, mainErr, phrasesAcc, phrasesErr)
		}
		if notice := phrasesShortcutConfigNotice(phrasesErr); notice == "" || notice == shortcutConfigNotice(phrasesErr) {
			t.Fatalf("unexpected phrases notice: %q", notice)
		}
	}

	// Clearing phrases keeps main; clearing both removes the file.
	if err := saveShortcutSettings(path, "", "Ctrl+Shift+P"); err != nil {
		t.Fatal(err)
	}
	mainAcc, mainErr, phrasesAcc, phrasesErr = loadShortcutSettings(path)
	if mainErr != nil || phrasesErr != nil || mainAcc != "" || phrasesAcc != "Ctrl+Shift+P" {
		t.Fatalf("phrases-only load failed: main=%q (%v) phrases=%q (%v)", mainAcc, mainErr, phrasesAcc, phrasesErr)
	}
	if err := saveShortcutSettings(path, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected empty shortcut settings to remove file, stat=%v", err)
	}
}

func TestReplaceOptionalShortcutClearsAndPreservesOnFailure(t *testing.T) {
	for _, failure := range []string{"none", "save", "afterRename"} {
		t.Run(failure, func(t *testing.T) {
			registered := map[string]bool{"Ctrl+Shift+P": true}
			ops := shortcutOps{
				register:   func(string, func()) error { t.Fatal("should not register when clearing"); return nil },
				unregister: func(acc string) { delete(registered, acc) },
				save: func(_, _ string) error {
					switch failure {
					case "save":
						return errors.New("disk full")
					case "afterRename":
						return &replacedWriteError{errors.New("dir sync failed")}
					default:
						return nil
					}
				},
			}
			committed, err := replaceOptionalShortcut("Ctrl+Shift+P", "", "shortcut.json", func() {}, ops)
			wantCommit := failure == "none" || failure == "afterRename"
			if committed != wantCommit || (err == nil) != (failure == "none") {
				t.Fatalf("committed=%v err=%v", committed, err)
			}
			if registered["Ctrl+Shift+P"] == wantCommit {
				t.Fatalf("wrong registration state after clear: %v", registered)
			}
		})
	}
}
