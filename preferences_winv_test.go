package main

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
)

func winVSettingsView() *preferencesView {
	v := settingsView()
	v.updateState(func(s *PreferencesState) {
		s.Platform, s.Shortcut = "windows", "Ctrl Alt V"
	})
	v.tab.Set(shortcutsTab)
	return v
}

func TestPreferencesWinVSwitchIsOnlyOnWindows(t *testing.T) {
	v := settingsView()
	v.tab.Set(shortcutsTab)
	if tt := ui.NewTester(v.draw, 620, 580); tt.HasText("用 Win+V 打开 Clipnest") {
		t.Fatal("Win+V switch shown on macOS")
	}
	v = winVSettingsView()
	if tt := ui.NewTester(v.draw, 620, 580); !tt.HasText("用 Win+V 打开 Clipnest") {
		t.Fatal("Win+V switch missing on Windows", tt.Texts())
	}
}

func TestPreferencesWinVSwitchAsksBeforeRestartingExplorer(t *testing.T) {
	v := winVSettingsView()
	changes := []bool{}
	closed := 0
	v.actions.winV = func(on bool) { changes = append(changes, on) }
	v.actions.close = func() { closed++ }
	tt := ui.NewTester(v.draw, 620, 580)
	if err := tt.Click("用 Win+V 打开 Clipnest"); err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 || !tt.HasText("重启资源管理器并开启") {
		t.Fatal("switch changed without asking", changes, tt.Texts())
	}
	// Escape cancels the dialog, not the window.
	tt.Key(0, ui.KeyEscape)
	if len(changes) != 0 || closed != 0 || v.confirmWinV.Peek() {
		t.Fatal("Escape did not cancel", changes, closed)
	}
	tt.Click("用 Win+V 打开 Clipnest")
	if err := tt.Click("重启资源管理器并开启"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(changes, []bool{true}) {
		t.Fatal(changes)
	}
}

func TestPreferencesWinVSwitchTurnsOffWhatItTurnedOn(t *testing.T) {
	v := winVSettingsView()
	v.updateState(func(s *PreferencesState) { s.WinV = winVAdded })
	changes := []bool{}
	v.actions.winV = func(on bool) { changes = append(changes, on) }
	tt := ui.NewTester(v.draw, 620, 580)
	tt.Click("用 Win+V 打开 Clipnest")
	if !tt.HasText("重启资源管理器并关闭") {
		t.Fatal("off dialog missing", tt.Texts())
	}
	tt.Click("取消")
	if len(changes) != 0 {
		t.Fatal("cancel changed the setting", changes)
	}
	tt.Click("用 Win+V 打开 Clipnest")
	tt.Click("重启资源管理器并关闭")
	if !reflect.DeepEqual(changes, []bool{false}) {
		t.Fatal(changes)
	}
	// Turning off a V the user had disabled restarts nothing.
	v.updateState(func(s *PreferencesState) { s.WinV = winVKept })
	tt.Frame()
	tt.Click("用 Win+V 打开 Clipnest")
	if tt.HasText("重启资源管理器并关闭") || !tt.HasText("仍保持停用") {
		t.Fatal("kept V offered a restart", tt.Texts())
	}
}

// The panel's shortcuts make the tab longer than the window, so what turning
// the switch on or recording a shortcut reports shows under the summon
// group rather than at the end of the list.
func TestPreferencesShortcutsNoticeShowsAboveThePanelShortcuts(t *testing.T) {
	v := winVSettingsView()
	v.setNotice("资源管理器仍占用 Win+V，请注销后重新登录再试", true)
	tt := ui.NewTester(v.draw, 620, 580)
	notice, ok := tt.Find(v.notice.Peek())
	if !ok {
		t.Fatal("notice missing", tt.Texts())
	}
	panel, ok := tt.Find("面板")
	if !ok || notice.Y > panel.Y || notice.Y+notice.H > 580 {
		t.Fatal("notice out of sight", notice, panel)
	}
}

func TestPreferencesWinVNoticeShowsWhyWinVDoesNotWork(t *testing.T) {
	v := winVSettingsView()
	v.updateState(func(s *PreferencesState) {
		s.WinV, s.WinVNotice = winVAdded, "资源管理器仍占用 Win+V"
	})
	if tt := ui.NewTester(v.draw, 620, 580); !tt.HasText("资源管理器仍占用 Win+V") {
		t.Fatal("notice missing", tt.Texts())
	}
}
