package main

import (
	"context"
	"log"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
)

const (
	panelWidth  = 860
	panelHeight = 570
	panelRadius = 20
)

func (d *Desktop) ready() {
	var err error
	d.n, err = openNative()
	if err != nil {
		log.Fatal("无法初始化系统剪贴板：", err)
	}
	d.clipboardAccess = d.n.ClipboardAccess()
	d.sequence = d.newSequence()
	size := d.effectivePanelSize()
	d.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "Clipnest · 剪贴板历史", URL: "/",
		Width: size.Width, Height: size.Height,
		MinWidth: panelMinWidth, MinHeight: panelMinHeight,
		Panel: true, Hidden: true, Frameless: true,
		Transparent: true, BackgroundColor: "#00000000", CornerRadius: panelRadius,
	})
	d.win.SetMenu(mygo.NewMenu(nil))
	d.win.OnHide(d.hidden)
	d.win.OnResize(d.panelResized)
	d.win.OnBlur(func() {
		if hideOnBlur(d.busy, d.permissionActive(), d.pinned) {
			d.hide()
		}
	})
	d.win.OnClose(func(e *mygo.CloseEvent) {
		if !d.quitting {
			e.PreventDefault()
			d.hide()
		}
	})
	d.registerShortcuts()
	d.registerWinV()
	d.startPhraseShortcuts()
	d.createTray()
	// Started at login, Clipnest waits in the tray for the shortcut.
	if !mygo.App.WasOpenedAtLogin() && !d.n.launchedAtLogin() {
		d.win.OnReadyToShow(d.openPanel)
	}
	go d.monitor()
	go d.runImageText()
}

// Cancel pending opens and reads before releasing a hidden panel's snapshot.
func (d *Desktop) closeView() {
	if d.cancelView != nil {
		d.cancelView()
		d.cancelView = nil
	}
	if d.view != nil {
		v := d.view
		d.view = nil
		go v.Close()
	}
}

// Both app-initiated and framework-initiated hiding end the session and the
// pinning, except the brief hide of handOff. Native callbacks can reenter
// Hide; invalidation must happen once.
func (d *Desktop) hidden() {
	if d.handingOff {
		return
	}
	d.pinned = false
	wasFullscreen := d.fullscreen
	d.fullscreen = false
	d.restoreBounds = mygo.Rectangle{}
	if wasFullscreen && d.win != nil && !d.win.IsDestroyed() {
		d.win.SetResizable(true)
		if d.n != nil {
			d.n.setCornerRadius(d.win.NativeHandle(), panelRadius)
		}
	}
	d.cancelPermission()
	if d.cancelView == nil && d.view == nil && !d.loading {
		return
	}
	d.closeView()
	d.session++
	d.entries, d.total, d.loading = []Entry{}, 0, false
}

func (d *Desktop) hide() {
	d.hidden()
	d.win.Hide()
}

// Native window work stays on main; flushing and opening the read transaction
// run in a worker. The generation prevents a slow old open replacing a newer
// panel, target app or selection.
func (d *Desktop) reload() PanelState {
	d.closeView()
	d.session++
	session := d.session
	d.entries, d.total, d.loading = []Entry{}, 0, true
	ctx, cancel := context.WithCancel(context.Background())
	d.cancelView = cancel
	go func() {
		v, err := d.h.openView(ctx)
		var page HistoryPage
		if err == nil {
			page, err = v.Page("", "", 0, historyPageSize)
		}
		mygo.RunOnMain(func() {
			if d.quitting || session != d.session || !d.win.IsVisible() {
				cancel()
				if v != nil {
					go v.Close()
				}
				return
			}
			d.loading = false
			if err != nil {
				cancel()
				if v != nil {
					go v.Close()
				}
				d.notice = "历史无法读取：" + err.Error()
			} else {
				d.view, d.entries, d.total = v, page.Entries, page.Total
				if strings.HasPrefix(d.notice, "历史无法读取：") {
					d.notice = ""
				}
			}
			_ = panelChanged.Broadcast(d.snapshot())
		})
	}()
	return d.snapshot()
}

func panelBounds(area mygo.Rectangle) mygo.Rectangle {
	return panelBoundsFor(area, defaultPanelSize())
}

// Reopening the app or a second instance presents the existing panel. Only
// the shortcut and tray button toggle it, preserving the selected target.
func (d *Desktop) openPanel() {
	d.openPanelWithView(resolveStartView(d.startView, d.lastView))
}

func (d *Desktop) openPanelWithView(view string) {
	if d.busy || d.quitting || d.win == nil || d.win.IsDestroyed() {
		return
	}
	if d.permissionActive() {
		d.permission.win.Focus()
		return
	}
	if d.win.IsVisible() {
		d.win.Focus()
		return
	}
	d.currentView = normalizePanelView(view)
	if d.lastView != d.currentView {
		d.lastView = d.currentView
		d.schedulePanelViewSave()
	}
	d.target = d.n.Target()
	d.capture()
	area := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
	bounds := panelBoundsFor(area, d.effectivePanelSize())
	// Keep the frame rebuild before Show: moving a hidden WKWebView between
	// displays previously left stale compositing tiles.
	d.placingPanel = true
	d.win.SetResizable(true)
	d.n.setCornerRadius(d.win.NativeHandle(), panelRadius)
	d.win.SetSize(bounds.Width, bounds.Height)
	d.win.SetPosition(bounds.X, bounds.Y)
	d.placingPanel = false
	// Windows denies SetForegroundWindow for a while after auto-paste handed
	// the foreground to another app. Sharing that thread's input queue makes
	// Show/Focus take the foreground instead of leaving the panel hidden.
	releaseForeground := d.n.acquireForeground()
	d.win.Show()
	d.win.Focus()
	releaseForeground()
	_ = panelChanged.Broadcast(d.reload())
}

func (d *Desktop) show() {
	if d.busy || d.quitting || d.win == nil {
		return
	}
	switch panelToggle(d.win.IsVisible(), d.pinned, d.win.IsFocused()) {
	case toggleFocus:
		d.trackTarget()
		releaseForeground := d.n.acquireForeground()
		d.win.Focus()
		releaseForeground()
	case toggleClose:
		d.hide()
		d.n.Activate(d.target)
	default:
		d.openPanel()
	}
}

func (d *Desktop) showPhrases() {
	if d.busy || d.quitting || d.win == nil || d.win.IsDestroyed() {
		return
	}
	if d.permissionActive() {
		d.permission.win.Focus()
		return
	}
	switch phrasesPanelToggle(d.win.IsVisible(), d.pinned, d.win.IsFocused(), d.currentView) {
	case toggleSwitchView:
		d.trackTarget()
		d.currentView = startViewPhrases
		if d.lastView != startViewPhrases {
			d.lastView = startViewPhrases
			d.schedulePanelViewSave()
		}
		d.viewRequest++
		releaseForeground := d.n.acquireForeground()
		d.win.Focus()
		releaseForeground()
		_ = panelChanged.Broadcast(d.snapshot())
	case toggleFocus:
		d.trackTarget()
		releaseForeground := d.n.acquireForeground()
		d.win.Focus()
		releaseForeground()
	case toggleClose:
		d.hide()
		d.n.Activate(d.target)
	default:
		d.openPanelWithView(startViewPhrases)
	}
}

type shortcutChoice struct {
	accelerator string
	label       string
}

// shortcutChoices returns the global hotkeys to try, in order. On Windows
// with an IME installed (e.g. Chinese systems), Ctrl+Shift and Alt+Shift are
// claimed by the keyboard-layout switch: RegisterHotKey still succeeds but
// WM_HOTKEY never arrives and the chord leaks to the focused window.
func shortcutChoicesFor(goos string) []shortcutChoice {
	switch goos {
	case "darwin":
		return []shortcutChoice{
			{"CmdOrCtrl+Shift+V", "⌘ ⇧ V"},
			{"Alt+Shift+V", "⌥ ⇧ V"},
		}
	case "windows":
		return []shortcutChoice{
			{"CmdOrCtrl+Alt+V", "Ctrl Alt V"},
			{"CmdOrCtrl+Shift+V", "Ctrl Shift V"},
		}
	default:
		return []shortcutChoice{
			{"CmdOrCtrl+Shift+V", "Ctrl Shift V"},
			{"Alt+Shift+V", "Alt Shift V"},
		}
	}
}

func (d *Desktop) registerShortcuts() {
	defer d.registerPhrasesShortcut()
	choices := shortcutChoicesFor(runtime.GOOS)
	if d.shortcutAccelerator != "" {
		if saved, err := parseShortcutBinding(runtime.GOOS, d.shortcutAccelerator); err == nil {
			choices = append([]shortcutChoice{{saved.Accelerator, saved.Label}}, choices...)
		}
	}
	d.shortcutAccelerator = ""
	seen := make(map[string]bool)
	for _, choice := range choices {
		binding, err := parseShortcutBinding(runtime.GOOS, choice.accelerator)
		if err != nil || seen[binding.Accelerator] {
			continue
		}
		seen[binding.Accelerator] = true
		if err := mygo.GlobalShortcut.Register(binding.Accelerator, d.shortcutPressed); err != nil {
			continue
		}
		d.shortcut, d.shortcutAccelerator = binding.Label, binding.Accelerator
		if len(seen) > 1 {
			d.shortcutNotice = "首选快捷键被占用或系统不支持，已改用 " + binding.Label + "；可在「偏好设置 → 快捷键」中修改"
		}
		d.notice = d.shortcutNotice
		return
	}
	d.shortcut = "菜单栏打开"
	d.shortcutNotice = "快捷键无法注册，请从菜单栏打开，并在「偏好设置 → 快捷键」中换一个组合"
	d.notice = d.shortcutNotice
}

func (d *Desktop) registerPhrasesShortcut() {
	saved := d.phrasesShortcutAccelerator
	d.phrasesShortcut, d.phrasesShortcutAccelerator = "", ""
	if saved == "" {
		return
	}
	binding, err := parseShortcutBinding(runtime.GOOS, saved)
	if err != nil {
		d.phrasesShortcutNotice = phrasesShortcutConfigNotice(err)
		return
	}
	if binding.Accelerator == d.shortcutAccelerator {
		d.phrasesShortcutNotice = "已保存的常用语快捷键与唤起面板快捷键冲突，已停用；可在「偏好设置 → 快捷键」中重新设置"
		return
	}
	if err := mygo.GlobalShortcut.Register(binding.Accelerator, d.phrasesShortcutPressed); err != nil {
		d.phrasesShortcutNotice = "常用语快捷键 " + binding.Label + " 被占用或系统不支持，已停用；可在「偏好设置 → 快捷键」中重新设置"
		return
	}
	d.phrasesShortcut, d.phrasesShortcutAccelerator = binding.Label, binding.Accelerator
	d.phrasesShortcutNotice = ""
}

func (d *Desktop) shortcutPressed() {
	if d.preferences != nil && d.preferences.view.isRecordingShortcut() && d.preferences.win.IsVisible() {
		d.preferences.view.submitShortcut(d.shortcutAccelerator)
		return
	}
	d.show()
}

func (d *Desktop) phrasesShortcutPressed() {
	if d.preferences != nil && d.preferences.view.isRecordingShortcut() && d.preferences.win.IsVisible() {
		d.preferences.view.submitShortcut(d.phrasesShortcutAccelerator)
		return
	}
	d.showPhrases()
}
