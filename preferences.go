package main

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var appearanceChanged = mygo.NewEvent[mygo.ThemeSource]("clipnest:appearance")

type PreferencesState struct {
	Appearance            mygo.ThemeSource `json:"appearance"`
	Paused                bool             `json:"paused"`
	Accessible            bool             `json:"accessible"`
	ClipboardAccess       ClipboardAccess  `json:"clipboardAccess"`
	Shortcut              string           `json:"shortcut"`
	ShortcutNotice        string           `json:"shortcutNotice"`
	PhrasesShortcut       string           `json:"phrasesShortcut"`
	PhrasesShortcutNotice string           `json:"phrasesShortcutNotice"`
	StartView             string           `json:"startView"`
	Storage               StorageStatus    `json:"storage"`
	Platform              string           `json:"platform"`
	Version               string           `json:"version"`
	ExcludedApps          []ExcludedApp    `json:"excludedApps"`
	Privacy               PrivacySettings  `json:"privacy"`
	// OpenAtLogin is the system's state, which the user can also change in
	// System Settings or Task Manager.
	OpenAtLogin bool `json:"openAtLogin"`
	// ImageTextNote says which languages the system cannot recognize yet.
	ImageTextNote string `json:"imageTextNote,omitempty"`
	// WinV is whether Win+V opens Clipnest (Windows only), and WinVNotice
	// why it does not although it should.
	WinV       winVState `json:"winV"`
	WinVNotice string    `json:"winVNotice,omitempty"`
	// DataDir is the data directory in use. DataDirFixed means --data-dir
	// chose it, and DataDirNotice says what became of a move.
	DataDir        string `json:"dataDir"`
	DataDirDefault bool   `json:"dataDirDefault"`
	DataDirFixed   bool   `json:"dataDirFixed"`
	DataDirNotice  string `json:"dataDirNotice,omitempty"`
}

type preferencesWindow struct {
	desktop *Desktop
	win     *mygo.Window
	view    *preferencesView
}

func validAppearance(source mygo.ThemeSource) bool {
	return source == mygo.ThemeSystem || source == mygo.ThemeLight || source == mygo.ThemeDark
}

// The existing webview preference is restored once. A native choice made
// before the webview finishes loading must take precedence over that restore.
func (d *Desktop) RestoreAppearance(source mygo.ThemeSource) (current mygo.ThemeSource, err error) {
	if !validAppearance(source) {
		return "", errors.New("无效的外观设置")
	}
	mygo.RunOnMain(func() {
		if !d.appearanceInitialized {
			d.setAppearance(source)
		}
		current = mygo.Theme.Source()
	})
	return
}

func (d *Desktop) SetAppearance(source mygo.ThemeSource) error {
	if !validAppearance(source) {
		return errors.New("无效的外观设置")
	}
	mygo.RunOnMain(func() { d.setAppearance(source) })
	return nil
}

// Called by the native preferences worker: keep registration and Desktop
// fields on main, and the atomic settings write off the UI thread.
func (d *Desktop) setShortcut(accelerator string) error {
	if _, err := parseShortcutBinding(runtime.GOOS, accelerator); err != nil {
		return err
	}
	started := false
	mygo.RunOnMain(func() {
		if !d.busy && !d.quitting {
			d.busy, started = true, true
		}
	})
	if !started {
		return errors.New("正在处理其他操作，请稍后再试")
	}
	defer mygo.RunOnMain(func() { d.busy = false })
	return d.applyShortcut(accelerator)
}

// applyShortcut registers accelerator as the summon shortcut and saves it.
// The caller holds d.busy.
func (d *Desktop) applyShortcut(accelerator string) error {
	binding, err := parseShortcutBinding(runtime.GOOS, accelerator)
	if err != nil {
		return err
	}
	var previous, phrasesAcc string
	var phraseConflict bool
	mygo.RunOnMain(func() {
		previous = d.shortcutAccelerator
		phrasesAcc = d.phrasesShortcutAccelerator
		phraseConflict = d.isPhraseSlotShortcutLocked(binding.Accelerator)
	})
	if phrasesAcc != "" && binding.Accelerator == phrasesAcc {
		return errors.New("该快捷键已用于直接打开常用语，请换一个组合")
	}
	if phraseConflict {
		return errors.New("该快捷键已绑定到某条常用语，请换一个组合")
	}
	committed, err := replaceShortcut(previous, binding.Accelerator, d.shortcutPath, d.shortcutPressed, shortcutOps{
		register: func(acc string, show func()) (err error) {
			mygo.RunOnMain(func() { err = mygo.GlobalShortcut.Register(acc, show) })
			return
		},
		unregister: func(acc string) { mygo.RunOnMain(func() { mygo.GlobalShortcut.Unregister(acc) }) },
		save:       func(path, acc string) error { return saveShortcutSettings(path, acc, phrasesAcc) },
	})
	if !committed {
		return err
	}
	mygo.RunOnMain(func() {
		if d.notice == d.shortcutNotice {
			d.notice = ""
		}
		d.shortcut, d.shortcutAccelerator = binding.Label, binding.Accelerator
		d.shortcutNotice = ""
		if err != nil {
			d.shortcutNotice = err.Error()
		}
		// Win+V was the summon shortcut; the switch keeps it.
		if previous == winVAccelerator {
			d.registerWinV()
		}
		if d.win != nil && d.win.IsVisible() {
			_ = panelChanged.Broadcast(d.snapshot())
		}
	})
	return err
}

func (d *Desktop) setPhrasesShortcut(accelerator string) error {
	if accelerator != "" {
		if _, err := parseShortcutBinding(runtime.GOOS, accelerator); err != nil {
			return err
		}
	}
	started := false
	mygo.RunOnMain(func() {
		if !d.busy && !d.quitting {
			d.busy, started = true, true
		}
	})
	if !started {
		return errors.New("正在处理其他操作，请稍后再试")
	}
	defer mygo.RunOnMain(func() { d.busy = false })
	return d.applyPhrasesShortcut(accelerator)
}

func (d *Desktop) applyPhrasesShortcut(accelerator string) error {
	var nextAcc, nextLabel string
	if accelerator != "" {
		binding, err := parseShortcutBinding(runtime.GOOS, accelerator)
		if err != nil {
			return err
		}
		nextAcc, nextLabel = binding.Accelerator, binding.Label
	}
	var previous, mainAcc string
	var winVConflict, phraseConflict bool
	mygo.RunOnMain(func() {
		previous = d.phrasesShortcutAccelerator
		mainAcc = d.shortcutAccelerator
		winVConflict = d.winVRegistered && nextAcc == winVAccelerator
		phraseConflict = nextAcc != "" && d.isPhraseSlotShortcutLocked(nextAcc)
	})
	if nextAcc != "" && nextAcc == mainAcc {
		return errors.New("该快捷键已用于唤起面板，请换一个组合")
	}
	if phraseConflict {
		return errors.New("该快捷键已绑定到某条常用语，请换一个组合")
	}
	if winVConflict {
		return errors.New("Win+V 已用于打开 Clipnest，请换一个组合")
	}
	committed, err := replaceOptionalShortcut(previous, nextAcc, d.shortcutPath, d.phrasesShortcutPressed, shortcutOps{
		register: func(acc string, show func()) (err error) {
			mygo.RunOnMain(func() { err = mygo.GlobalShortcut.Register(acc, show) })
			return
		},
		unregister: func(acc string) { mygo.RunOnMain(func() { mygo.GlobalShortcut.Unregister(acc) }) },
		save:       func(path, acc string) error { return saveShortcutSettings(path, mainAcc, acc) },
	})
	if !committed {
		return err
	}
	mygo.RunOnMain(func() {
		d.phrasesShortcut, d.phrasesShortcutAccelerator = nextLabel, nextAcc
		d.phrasesShortcutNotice = ""
		if err != nil {
			d.phrasesShortcutNotice = err.Error()
		}
		if previous == winVAccelerator && nextAcc != winVAccelerator {
			d.registerWinV()
		}
		if d.win != nil && d.win.IsVisible() {
			_ = panelChanged.Broadcast(d.snapshot())
		}
	})
	return err
}

func (d *Desktop) setStartView(mode string) error {
	if !validStartView(mode) {
		return errors.New("无效的默认显示设置")
	}
	started := false
	mygo.RunOnMain(func() {
		if !d.busy && !d.quitting {
			d.busy, started = true, true
		}
	})
	if !started {
		return errors.New("正在处理其他操作，请稍后再试")
	}
	defer mygo.RunOnMain(func() { d.busy = false })
	return d.applyStartView(mode)
}

func (d *Desktop) applyStartView(mode string) error {
	if !validStartView(mode) {
		return errors.New("无效的默认显示设置")
	}
	var path, lastView string
	mygo.RunOnMain(func() {
		if d.panelViewTimer != nil {
			d.panelViewTimer.Stop()
			d.panelViewTimer = nil
		}
		d.panelViewDirty = false
		path = d.panelViewPath
		lastView = normalizePanelView(d.lastView)
	})
	var saveErr error
	if path != "" {
		d.panelViewMu.Lock()
		saveErr = savePanelViewConfig(path, panelViewConfig{
			Version:   panelViewVersion,
			StartView: mode,
			LastView:  lastView,
		})
		d.panelViewMu.Unlock()
		if saveErr != nil && !writeReplaced(saveErr) {
			return fmt.Errorf("默认显示设置保存失败：%w", saveErr)
		}
	}
	mygo.RunOnMain(func() {
		d.startView = mode
		if d.win != nil && d.win.IsVisible() {
			_ = panelChanged.Broadcast(d.snapshot())
		}
	})
	if saveErr != nil {
		return fmt.Errorf("默认显示已生效，但保存确认失败：%w", saveErr)
	}
	return nil
}

func (d *Desktop) setAppearance(source mygo.ThemeSource) {
	d.appearanceInitialized = true
	mygo.Theme.SetSource(source)
	_ = appearanceChanged.Broadcast(source)
	if d.preferences != nil {
		d.preferences.refresh()
	}
}

func (d *Desktop) preferencesState() PreferencesState {
	d.clipboardAccess = d.n.ClipboardAccess()
	return PreferencesState{
		Appearance: mygo.Theme.Source(), Paused: d.h.IsPaused(), Accessible: d.n.Accessible(),
		ClipboardAccess: d.clipboardAccess, Shortcut: d.shortcut, Storage: d.StorageStatus(),
		ShortcutNotice:        d.shortcutNotice,
		PhrasesShortcut:       d.phrasesShortcut,
		PhrasesShortcutNotice: d.phrasesShortcutNotice,
		StartView:             normalizeStartView(d.startView),
		Platform:              runtime.GOOS, Version: applicationVersion(), ExcludedApps: d.ExcludedApps(),
		Privacy: d.Privacy(), OpenAtLogin: mygo.App.OpenAtLogin(), ImageTextNote: imageTextNote(),
		WinV: d.winVState(), WinVNotice: d.winVNotice,
		DataDir: d.data.dir, DataDirDefault: samePath(d.data.dir, d.data.defaultDir),
		DataDirFixed: d.data.fixed, DataDirNotice: d.data.notice,
	}
}

func (d *Desktop) OpenPreferences() {
	mygo.RunOnMain(func() {
		if d.busy || d.quitting {
			return
		}
		d.cancelPermission()
		if d.win != nil && d.win.IsVisible() {
			d.hide()
		}
		if d.preferences == nil {
			d.preferences = newPreferencesWindow(d)
		}
		p := d.preferences
		p.refresh()
		p.win.Show()
		p.win.Focus()
	})
}

func newPreferencesWindow(d *Desktop) *preferencesWindow {
	p := &preferencesWindow{desktop: d, view: newPreferencesView()}
	v := p.view
	v.actions = preferencesActions{
		shortcut: func(accelerator string) {
			p.run(func() error { return d.setShortcut(accelerator) }, "快捷键已更新", false)
		},
		phrasesShortcut: func(accelerator string) {
			success := "常用语快捷键已清除"
			if accelerator != "" {
				success = "常用语快捷键已更新"
			}
			p.run(func() error { return d.setPhrasesShortcut(accelerator) }, success, false)
		},
		startView: func(mode string) {
			p.run(func() error { return d.setStartView(mode) }, "默认显示已更新", false)
		},
		appearance: func(source mygo.ThemeSource) {
			if err := d.SetAppearance(source); err != nil {
				v.setNotice(err.Error(), true)
			}
		},
		pause: func(paused bool) {
			p.run(func() error { _, err := d.Pause(paused); return err }, "记录状态已更新", false)
		},
		request: func() {
			p.run(func() error { _, err := d.ConfirmClipboardPermission(); return err }, "读取已完成；持续记录需将系统权限设为「允许」", false)
		},
		clipboardSettings: d.OpenClipboardPermission,
		accessibility:     d.OpenPermission,
		addExcludedApp: func() {
			p.run(func() error { _, err := d.AddExcludedApp(); return err }, "", false)
		},
		removeExcludedApp: func(id string) {
			p.run(func() error { _, err := d.RemoveExcludedApp(id); return err }, "已移除，下一次复制重新判断", false)
		},
		savePrivacy: func(s PrivacySettings) {
			p.run(func() error { _, err := d.SavePrivacy(s); return err }, "已保存，之后的复制按新设置处理", false)
		},
		imageText: func(on bool) {
			success := "已关闭，识别的文字已删除"
			if on {
				success = "已开启，图片会在后台逐张识别"
			}
			p.run(func() error { _, err := d.SetImageText(on); return err }, success, false)
		},
		migrate: func() {
			p.run(func() error { _, err := d.MigrateStorage(); return err }, "本地存储已更新", false)
		},
		saveRetention: func(policy RetentionPolicy) {
			p.run(func() error { _, err := d.SaveRetention(policy); return err }, "已保存并清理历史，常用语不受影响", true)
		},
		clear: func() {
			p.run(func() error { _, err := d.Clear(); return err }, "复制历史已清空，常用语已保留", false)
		},
		openAtLogin: func(on bool) {
			success := "已关闭登录时打开"
			if on {
				success = "下次登录时，Clipnest 会在后台打开"
			}
			p.run(func() error { return d.setOpenAtLogin(on) }, success, false)
		},
		winV: func(on bool) {
			success := "已关闭，Win+V 重新打开系统的剪贴板面板"
			switch {
			case on:
				success = "已开启，按 Win+V 打开 Clipnest"
			case v.state.Peek().WinV == winVKept:
				success = "已关闭"
			}
			p.run(func() error { return d.setWinV(on) }, success, false)
		},
		openDataDir:    d.openDataDir,
		pickDataDir:    p.pickDataDir,
		restoreDataDir: func() { go p.chooseDataDir(d.data.defaultDir) },
		moveData:       p.moveData,
		exportData:     p.exportData,
		importData:     p.importData,
		update:         d.CheckForUpdates,
		quit: func() {
			if !v.busy.Peek() {
				d.Quit()
			}
		},
		close: func() {
			if !v.busy.Peek() {
				v.stopRecordingShortcut()
				p.win.Hide()
			}
		},
	}
	p.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "Clipnest · 偏好设置", Width: 620, Height: 580,
		MinWidth: 520, MinHeight: 480, Hidden: true,
		TitleBarStyle: mygo.TitleBarHidden, Content: ui.View(v.draw),
	})
	// Menu accelerators run before HandleInput. The preferences are all
	// native controls, so let the recorder receive Cmd+Q/Cmd+W as keys.
	p.win.SetMenu(mygo.NewMenu(nil))
	p.win.OnFocus(p.refresh)
	p.win.OnBlur(func() {
		v.stopRecordingShortcut()
	})
	p.win.OnHide(func() { v.stopRecordingShortcut() })
	p.win.OnClose(func(e *mygo.CloseEvent) {
		if !d.quitting {
			e.PreventDefault()
			if !v.busy.Peek() {
				p.win.Hide()
			}
		}
	})
	p.refresh()
	return p
}

// All view state changes are on main. Only persistence work runs in a worker.
func (p *preferencesWindow) run(work func() error, success string, resetRetention bool) {
	p.report("", func() (string, error) { return success, work() }, resetRetention)
}

// report runs work in a worker, showing progress meanwhile and then what
// work says it did. Work that returns "" and no error says nothing, as a
// canceled dialog.
func (p *preferencesWindow) report(progress string, work func() (string, error), resetRetention bool) {
	if p.view.busy.Peek() || p.desktop.busy || p.desktop.quitting {
		return
	}
	p.view.busy.Set(true)
	p.view.setNotice(progress, false)
	go func() {
		success, err := work()
		p.win.Update(func() {
			p.view.busy.Set(false)
			failed := err != nil && !errors.Is(err, errPermissionCanceled)
			if errors.Is(err, errPermissionCanceled) {
				p.view.setNotice("", false)
			} else if err != nil {
				p.view.setNotice(err.Error(), failed)
			} else {
				p.view.setNotice(success, false)
				if resetRetention {
					p.view.retentionDirty = false
				}
			}
			p.refresh()
		})
	}()
}

func (p *preferencesWindow) refresh() {
	p.view.setState(p.desktop.preferencesState())
}
