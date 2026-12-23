package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func settingsView() *preferencesView {
	v := newPreferencesView()
	v.setState(PreferencesState{
		Appearance: mygo.ThemeSystem, Platform: "darwin", ClipboardAccess: clipboardAsk,
		Shortcut: "⌘ ⇧ V", Version: "0.1.5",
		Storage: StorageStatus{Backend: "sqlite", Retention: RetentionPolicy{MaxMiB: 512}},
	})
	return v
}

func TestPreferencesPagesSeparateRelatedSettings(t *testing.T) {
	v := settingsView()
	tt := ui.NewTester(v.draw, 620, 580)
	if !tt.HasText("外观") || !tt.HasText("检查更新…") || tt.HasText("保存并清理") || tt.HasText("修改唤起快捷键") {
		t.Fatal("general page mixes unrelated settings", tt.Texts())
	}
	if err := tt.Click("隐私"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("剪贴板记录") || !tt.HasText("自动粘贴") || !tt.HasText("开始记录") || tt.HasText("外观") {
		t.Fatal("privacy settings are not grouped", tt.Texts())
	}
	if err := tt.Click("存储"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("历史保留策略") || !tt.HasText("保存并清理") || tt.HasText("开始记录") {
		t.Fatal("storage settings are not grouped", tt.Texts())
	}
	if err := tt.Click("快捷键"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("修改唤起快捷键") || !tt.HasText("存为常用语") || tt.HasText("外观") {
		t.Fatal("shortcuts are not on their own page", tt.Texts())
	}
}

func TestPreferencesSwitchingTabsRetainsUnsavedRetention(t *testing.T) {
	v := settingsView()
	v.tab.Set(2)
	tt := ui.NewTester(v.draw, 620, 580)
	if err := tt.Click("历史内容容量(MiB)"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("128")
	if v.maxMiB.Peek() != 128 || !v.retentionDirty {
		t.Fatal("retention edit lost", v.maxMiB.Peek())
	}
	tt.Click("通用")
	v.setState(PreferencesState{Appearance: mygo.ThemeDark, Storage: StorageStatus{Backend: "sqlite", Retention: RetentionPolicy{MaxMiB: 512}}})
	tt.Frame()
	tt.Click("存储")
	if v.maxMiB.Peek() != 128 || !v.retentionDirty {
		t.Fatal("refresh or tab change overwrote the draft")
	}
}

// An import can replace the retention policy while the storage page shows;
// the fields show the new policy in the next frame, not after a tab switch.
func TestPreferencesRetentionShowsAReplacedPolicyAtOnce(t *testing.T) {
	v := settingsView()
	v.tab.Set(2)
	tt := ui.NewTester(v.draw, 620, 580)
	shown := func(label string) string {
		a, ok := tt.AccessByRole(ui.RoleTextField, label)
		if !ok {
			t.Fatal("no field", label)
		}
		return a.Value
	}
	if got := shown("历史内容容量(MiB)"); got != "512" {
		t.Fatal("stored size not shown", got)
	}
	v.updateState(func(s *PreferencesState) {
		s.Storage.Retention = RetentionPolicy{MaxMiB: 256, KeepDays: 90, MaxEntries: 1000}
	})
	tt.Frame()
	for label, want := range map[string]string{"历史内容容量(MiB)": "256", "保留天数": "90", "最多保留条数": "1000"} {
		if got := shown(label); got != want {
			t.Errorf("%s shows %q, want %q", label, got, want)
		}
	}
}

// A refresh that leaves the policy alone keeps the field the user is in.
func TestPreferencesRetentionKeepsFocusThroughARefresh(t *testing.T) {
	v := settingsView()
	v.tab.Set(2)
	tt := ui.NewTester(v.draw, 620, 580)
	if err := tt.Click("历史内容容量(MiB)"); err != nil {
		t.Fatal(err)
	}
	v.updateState(func(s *PreferencesState) {
		s.Appearance = mygo.ThemeDark
	})
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("128")
	if v.maxMiB.Peek() != 128 {
		t.Fatal("the refresh took the focus from the field", v.maxMiB.Peek())
	}
}

func TestPreferencesClearRequiresConfirmationAndEnterCancels(t *testing.T) {
	v := settingsView()
	v.tab.Set(2)
	cleared := 0
	v.actions.clear = func() { cleared++ }
	tt := ui.NewTester(v.draw, 620, 580)
	// The storage page is taller than the window.
	tt.Scroll(ui.Point{X: 310, Y: 400}, 0, 400)
	if err := tt.Click("清空…"); err != nil {
		t.Fatal(err)
	}
	if cleared != 0 || !tt.HasText("清空所有复制记录？") {
		t.Fatal("clear did not ask for confirmation")
	}
	tt.Key(0, ui.KeyEnter)
	if cleared != 0 || v.confirmClear.Peek() {
		t.Fatal("Enter performed a destructive action")
	}
	tt.Click("清空…")
	tt.Click("确认清空")
	if cleared != 1 {
		t.Fatal("confirmed clear was not dispatched")
	}
}

func TestPreferencesDeniedPermissionHasNoReadAction(t *testing.T) {
	v := settingsView()
	v.tab.Set(1)
	v.updateState(func(s *PreferencesState) { s.ClipboardAccess = clipboardDenied })
	tt := ui.NewTester(v.draw, 620, 580)
	if tt.HasText("开始记录") || !tt.HasText("记录已被拒绝") {
		t.Fatal("denied permission exposed a read action", tt.Texts())
	}
}

func TestPreferencesKeyboardTabsAndClose(t *testing.T) {
	v := settingsView()
	closed := 0
	v.actions.close = func() { closed++ }
	tt := ui.NewTester(v.draw, 620, 580)
	if err := tt.Click("隐私"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	if v.tab.Peek() != 2 || !tt.HasText("历史保留策略") {
		t.Fatal("arrow key did not open storage")
	}
	tt.Key(0, ui.KeyEnd)
	if v.tab.Peek() != shortcutsTab || !tt.HasText("唤起或收起面板") {
		t.Fatal("End did not open shortcuts")
	}
	tt.Key(0, ui.KeyHome)
	if v.tab.Peek() != 0 {
		t.Fatal("Home did not open general")
	}
	tt.Key(ui.Cmd, ui.KeyW)
	if closed != 1 {
		t.Fatal("Cmd+W did not close settings")
	}
}

func TestPreferencesRetainsVersionAndUpdateAction(t *testing.T) {
	v := settingsView()
	checked := 0
	v.actions.update = func() { checked++ }
	tt := ui.NewTester(v.draw, 620, 580)
	if !tt.HasText("Clipnest 0.1.5") {
		t.Fatal("settings omitted the application version")
	}
	if err := tt.Click("检查更新…"); err != nil {
		t.Fatal(err)
	}
	if checked != 1 {
		t.Fatal("settings lost the update action")
	}
}

func TestPreferencesShortcutRecordingAndCancel(t *testing.T) {
	v := settingsView()
	v.tab.Set(shortcutsTab)
	var saved string
	closed := 0
	v.actions.shortcut = func(acc string) { saved = acc }
	v.actions.close = func() { closed++ }
	tt := ui.NewTester(v.draw, 620, 580)
	if err := tt.Click("修改唤起快捷键"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("按下快捷键…") {
		t.Fatal("recording prompt missing", tt.Texts())
	}
	tt.Key(0, ui.KeyK)
	if saved != "" || !v.recordingShortcut.Peek() {
		t.Fatal("bare key was saved")
	}
	// This view fixture models macOS even when the test runs on Windows.
	tt.Key(ui.Super|ui.Shift, ui.KeyK)
	if saved != "Command+Shift+K" || v.recordingShortcut.Peek() {
		t.Fatal("shortcut not submitted", saved)
	}
	v.updateState(func(s *PreferencesState) { s.Shortcut = "⌘ ⇧ K" })
	tt.Frame()
	if !tt.HasText("⌘ ⇧ K") {
		t.Fatal("updated shortcut missing")
	}
	tt.Click("修改唤起快捷键")
	tt.Key(0, ui.KeyEscape)
	if v.recordingShortcut.Peek() || closed != 0 {
		t.Fatal("Escape closed settings instead of canceling")
	}
	tt.Key(0, ui.KeyEscape)
	if closed != 1 {
		t.Fatal("Escape no longer closes idle settings")
	}
}

// ⌘W commonly closes a window, so recording warns before allowing it;
// cancel keeps the old shortcut, confirm submits the chord.
func TestPreferencesShortcutWarnsBeforeACommonChordAndCanConfirm(t *testing.T) {
	v := settingsView()
	v.tab.Set(shortcutsTab)
	var saved string
	closed := 0
	v.actions.shortcut = func(acc string) { saved = acc }
	v.actions.close = func() { closed++ }
	tt := ui.NewTester(v.draw, 620, 580)
	tt.Click("修改唤起快捷键")
	tt.Key(ui.Super, ui.KeyW)
	if saved != "" || closed != 0 || v.recordingShortcut.Peek() {
		t.Fatalf("saved=%q closed=%d recording=%v", saved, closed, v.recordingShortcut.Peek())
	}
	if !tt.HasText("可能影响其他应用") {
		t.Fatal("no warning given", tt.Texts())
	}
	tt.Click("取消")
	if saved != "" || v.confirmShortcut.Peek() {
		t.Fatalf("cancel changed shortcut: saved=%q confirming=%v", saved, v.confirmShortcut.Peek())
	}
	tt.Click("修改唤起快捷键")
	tt.Key(ui.Super, ui.KeyW)
	tt.Click("仍然使用")
	if saved != "Command+W" || v.recordingShortcut.Peek() || v.confirmShortcut.Peek() {
		t.Fatalf("saved=%q recording=%v confirming=%v", saved, v.recordingShortcut.Peek(), v.confirmShortcut.Peek())
	}
	tt.Click("恢复默认")
	if saved != shortcutChoicesFor("darwin")[0].accelerator {
		t.Fatal("reset did not select platform default", saved)
	}
}

func TestPreferencesShortcutRecordingEndsWhenFocusLeaves(t *testing.T) {
	v := settingsView()
	v.tab.Set(shortcutsTab)
	v.actions.shortcut = func(string) { t.Fatal("saved after recording lost focus") }
	tt := ui.NewTester(v.draw, 620, 580)
	tt.Click("修改唤起快捷键")
	tt.Click("隐私")
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Click("快捷键")
	if v.recordingShortcut.Peek() || tt.HasText("按下快捷键…") {
		t.Fatal("recording survived tab change")
	}
}

func TestPreferencesShortcutRecordingExistingHotkey(t *testing.T) {
	v := settingsView()
	v.tab.Set(shortcutsTab)
	var saved string
	v.actions.shortcut = func(acc string) { saved = acc }
	tt := ui.NewTester(v.draw, 620, 580)
	tt.Click("修改唤起快捷键")
	v.submitShortcut("Command+Shift+V")
	tt.Frame()
	if saved != "Command+Shift+V" || v.recordingShortcut.Peek() {
		t.Fatal("existing global shortcut did not finish recording", saved)
	}
}

func TestPreferencesShortcutsPageListsEveryPanelKey(t *testing.T) {
	groups := panelShortcuts()
	if len(groups) < 4 {
		t.Fatal("shortcut list did not load", groups)
	}
	for _, platform := range []string{"darwin", "windows", "linux"} {
		v := settingsView()
		v.updateState(func(s *PreferencesState) { s.Platform = platform })
		v.tab.Set(shortcutsTab)
		tt := ui.NewTester(v.draw, 620, 580)
		for _, group := range groups {
			if _, ok := tt.Find(group.Group); !ok {
				t.Fatalf("%s: group %s missing: %q", platform, group.Group, tt.Texts())
			}
			for _, item := range group.Items {
				if _, ok := tt.Find(item.Label); !ok {
					t.Fatalf("%s: %s missing", platform, item.Label)
				}
				if item.Note != "" && !tt.HasText(item.Note) {
					t.Fatalf("%s: note of %s missing", platform, item.Label)
				}
				for _, key := range item.keysFor(platform) {
					if _, ok := tt.Find(key); !ok {
						t.Fatalf("%s: key %s of %s missing", platform, key, item.Label)
					}
				}
			}
		}
	}
}

func TestPreferencesShortcutsFollowThePlatform(t *testing.T) {
	v := settingsView()
	v.tab.Set(shortcutsTab)
	tt := ui.NewTester(v.draw, 620, 580)
	for _, key := range []string{"⌘ ⇧ V", "⌘ S", "⌥ ↑", "⌘ ⌫", "1–9"} {
		if _, ok := tt.Find(key); !ok {
			t.Fatalf("macOS key %s missing", key)
		}
	}
	if _, ok := tt.Find("Delete"); ok {
		t.Fatal("macOS lists Delete, which is ⌘⌫ on Mac keyboards")
	}
	v.updateState(func(s *PreferencesState) {
		s.Platform, s.Shortcut = "windows", "Ctrl Alt V"
	})
	tt.Frame()
	for _, key := range []string{"Ctrl Alt V", "Ctrl S", "Alt ↑", "Ctrl ↩", "Delete"} {
		if _, ok := tt.Find(key); !ok {
			t.Fatalf("Windows key %s missing: %q", key, tt.Texts())
		}
	}
	for _, text := range tt.Texts() {
		if strings.ContainsAny(text, "⌘⌥⇧") {
			t.Fatalf("Windows shows a macOS glyph: %q", text)
		}
	}
}

func TestPreferencesRetentionSavesTheEntryCount(t *testing.T) {
	v := settingsView()
	v.tab.Set(2)
	v.updateState(func(s *PreferencesState) {
		s.Storage.Retention = RetentionPolicy{MaxMiB: 512, MaxEntries: 1000}
	})
	saved := []RetentionPolicy{}
	v.actions.saveRetention = func(p RetentionPolicy) { saved = append(saved, p) }
	tt := ui.NewTester(v.draw, 620, 900)
	if v.maxEntries.Peek() != 1000 {
		t.Fatal("stored count not shown", v.maxEntries.Peek())
	}
	if err := tt.Click("最多保留条数"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("200")
	if v.maxEntries.Peek() != 200 || !v.retentionDirty {
		t.Fatal("count edit lost", v.maxEntries.Peek())
	}
	if err := tt.Click("保存并清理"); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0] != (RetentionPolicy{MaxMiB: 512, MaxEntries: 200}) {
		t.Fatal("count not saved", saved)
	}
}

// A setting's description sits under its name, at the left, whatever the
// width of the name and the control at the right, and still describes the
// control.
func TestPreferencesDescriptionsSitUnderTheirNames(t *testing.T) {
	for _, c := range []struct {
		tab                     int
		name, description, role string
	}{
		{0, "登录时打开 Clipnest", "在后台运行，不弹出面板，用快捷键唤起。", "switch"},
		{1, "暂停记录", "新的复制不保存，已有历史仍可使用。", "switch"},
		{shortcutsTab, "唤起或收起面板", "点击快捷键修改。", "button"},
	} {
		v := settingsView()
		v.tab.Set(c.tab)
		v.actions.openAtLogin = func(bool) {}
		v.actions.pause = func(bool) {}
		v.actions.shortcut = func(string) {}
		tt := ui.NewTester(v.draw, 620, 580)
		name, ok := tt.Find(c.name)
		desc, found := tt.Find(c.description)
		if !ok || !found {
			t.Fatal(c.name, ok, found, tt.Texts())
		}
		if desc.X != name.X || desc.Y <= name.Y {
			t.Errorf("%s: description at %v, name at %v", c.name, desc, name)
		}
		var control ui.AccessInfo
		if c.role == "switch" {
			control, ok = tt.AccessByRole(ui.RoleSwitch, c.name)
		} else {
			control, ok = tt.AccessByRole(ui.RoleButton, "修改唤起快捷键")
		}
		if !ok || !strings.Contains(control.Description, c.description) {
			t.Errorf("%s: control %+v", c.name, control)
		}
	}
}

func TestPreferencesReactiveCleanliness(t *testing.T) {
	v := settingsView()
	tt := ui.NewTester(v.draw, 620, 580)
	for _, tab := range []string{"通用", "隐私", "存储", "快捷键"} {
		if err := tt.Click(tab); err != nil {
			t.Fatalf("click %s: %v", tab, err)
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("static effects: %v", se)
	}
}

func TestPreferencesQuitButtonAndShortcut(t *testing.T) {
	v := settingsView()
	quits := 0
	v.actions.quit = func() { quits++ }
	v.actions.shortcut = func(string) {}
	tt := ui.NewTester(v.draw, 620, 580)
	if err := tt.Click("退出 Clipnest"); err != nil {
		t.Fatal(err)
	}
	if quits != 1 {
		t.Fatalf("clicking 退出 Clipnest yielded quits=%d, want 1", quits)
	}
	tt.Key(ui.Cmd, ui.KeyQ)
	if quits != 2 {
		t.Fatalf("Cmd+Q yielded quits=%d, want 2", quits)
	}

	v.busy.Set(true)
	tt.Frame()
	_ = tt.Click("退出 Clipnest")
	tt.Key(ui.Cmd, ui.KeyQ)
	if quits != 2 {
		t.Fatalf("busy preferences still invoked quit: quits=%d", quits)
	}
	v.busy.Set(false)
	v.confirmClear.Set(true)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyQ)
	if quits != 2 {
		t.Fatalf("confirm dialog did not block Cmd+Q: quits=%d", quits)
	}
	v.confirmClear.Set(false)

	tt.Click("快捷键")
	tt.Click("修改唤起快捷键")
	tt.Key(ui.Super, ui.KeyQ)
	// Common chords are no longer refused: recording ends and the
	// confirmation appears, but the in-window Cmd+Q quit must not fire.
	if quits != 2 {
		t.Fatalf("recording Super+Q quit the app: quits=%d", quits)
	}
	if v.recordingShortcut.Peek() || !v.confirmShortcut.Peek() {
		t.Fatalf("Super+Q should ask for confirmation: recording=%v confirming=%v", v.recordingShortcut.Peek(), v.confirmShortcut.Peek())
	}
}

func TestPreferencesStartViewSelect(t *testing.T) {
	v := settingsView()
	var saved []string
	v.actions.startView = func(mode string) { saved = append(saved, mode) }
	tt := ui.NewTester(v.draw, 620, 580)
	if !tt.HasText("打开面板时显示") || !tt.HasText("历史") {
		t.Fatal("start view setting missing", tt.Texts())
	}
	if err := tt.Click("历史"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("常用语"); err != nil {
		t.Fatal(err)
	}
	v.updateState(func(s *PreferencesState) { s.StartView = startViewPhrases })
	tt.Frame()
	if err := tt.Click("常用语"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("上次关闭时的页面"); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || saved[0] != startViewPhrases || saved[1] != startViewLast {
		t.Fatalf("startView callbacks = %v", saved)
	}
}

func TestPreferencesPhrasesShortcutRecordingAndClear(t *testing.T) {
	v := settingsView()
	v.tab.Set(shortcutsTab)
	var mainSaved, phrasesSaved []string
	closed, quits := 0, 0
	v.actions.shortcut = func(acc string) { mainSaved = append(mainSaved, acc) }
	v.actions.phrasesShortcut = func(acc string) { phrasesSaved = append(phrasesSaved, acc) }
	v.actions.close = func() { closed++ }
	v.actions.quit = func() { quits++ }
	tt := ui.NewTester(v.draw, 620, 580)
	if !tt.HasText("直接打开常用语") || !tt.HasText("未设置") || tt.HasText("清除") {
		t.Fatal("unexpected initial phrases shortcut state", tt.Texts())
	}

	// Cancel with Escape without closing settings.
	if err := tt.Click("修改常用语快捷键"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("按下快捷键…") {
		t.Fatal("phrases recording prompt missing", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if v.recordingPhrasesShortcut.Peek() || closed != 0 {
		t.Fatalf("Escape closed or stayed recording: recording=%v closed=%d", v.recordingPhrasesShortcut.Peek(), closed)
	}

	// Record a non-conflicting shortcut.
	tt.Click("修改常用语快捷键")
	tt.Key(ui.Super|ui.Shift, ui.KeyP)
	if len(phrasesSaved) != 1 || phrasesSaved[0] != "Command+Shift+P" || len(mainSaved) != 0 {
		t.Fatalf("phrasesSaved=%v mainSaved=%v", phrasesSaved, mainSaved)
	}
	v.updateState(func(s *PreferencesState) {
		s.PhrasesShortcut = "⌘ ⇧ P"
		s.PhrasesShortcutNotice = "测试提示"
	})
	tt.Frame()
	if !tt.HasText("⌘ ⇧ P") || !tt.HasText("清除") || !tt.HasText("测试提示") {
		t.Fatal("updated phrases shortcut or notice missing", tt.Texts())
	}

	// Common chord warns and confirms to phrasesShortcut (not main shortcut).
	tt.Click("修改常用语快捷键")
	tt.Key(ui.Super, ui.KeyQ)
	if quits != 0 || !v.confirmShortcut.Peek() || v.recordingPhrasesShortcut.Peek() {
		t.Fatalf("quits=%d confirming=%v recording=%v", quits, v.confirmShortcut.Peek(), v.recordingPhrasesShortcut.Peek())
	}
	tt.Click("仍然使用")
	if len(phrasesSaved) != 2 || phrasesSaved[1] != "Command+Q" || len(mainSaved) != 0 {
		t.Fatalf("common chord dispatched wrong target: phrasesSaved=%v mainSaved=%v", phrasesSaved, mainSaved)
	}

	// Clear resets to unset.
	if err := tt.Click("清除"); err != nil {
		t.Fatal(err)
	}
	if len(phrasesSaved) != 3 || phrasesSaved[2] != "" {
		t.Fatalf("clear did not pass empty accelerator: %v", phrasesSaved)
	}
}
