package main

import (
	"errors"
	"math"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type preferencesActions struct {
	shortcut          func(string)
	phrasesShortcut   func(string)
	startView         func(string)
	appearance        func(mygo.ThemeSource)
	pause             func(bool)
	request           func()
	clipboardSettings func() error
	accessibility     func() error
	addExcludedApp    func()
	removeExcludedApp func(string)
	savePrivacy       func(PrivacySettings)
	imageText         func(bool)
	migrate           func()
	saveRetention     func(RetentionPolicy)
	clear             func()
	openAtLogin       func(bool)
	winV              func(bool)
	openDataDir       func() error
	pickDataDir       func()
	restoreDataDir    func()
	moveData          func(moveTarget)
	exportData        func()
	importData        func()
	update            func()
	quit              func()
	close             func()
}

type preferencesView struct {
	state                    *ui.Signal[PreferencesState]
	actions                  preferencesActions
	tab                      *ui.Signal[int]
	recordingShortcut        *ui.Signal[bool]
	recordingPhrasesShortcut *ui.Signal[bool]
	busy                     *ui.Signal[bool]
	notice                   *ui.Signal[string]
	failed                   *ui.Signal[bool]
	maxMiB                   *ui.Signal[float64]
	keepDays                 *ui.Signal[float64]
	maxEntries               *ui.Signal[float64]
	retentionDirty           bool
	confirmClear             *ui.Signal[bool]
	confirmWinV              *ui.Signal[bool]
	winVTarget               bool
	confirmMove              *ui.Signal[bool]
	moveTarget               moveTarget
	confirmShortcut          *ui.Signal[bool]
	pendingShortcut          string
	pendingShortcutTarget    string
	ignoreDraft              *ui.Signal[string]
}

func newPreferencesView() *preferencesView {
	return &preferencesView{
		state:                    ui.NewSignalFunc(PreferencesState{}, nil),
		tab:                      ui.NewSignal(0),
		recordingShortcut:        ui.NewSignal(false),
		recordingPhrasesShortcut: ui.NewSignal(false),
		busy:                     ui.NewSignal(false),
		notice:                   ui.NewSignal(""),
		failed:                   ui.NewSignal(false),
		maxMiB:                   ui.NewSignal(0.0),
		keepDays:                 ui.NewSignal(0.0),
		maxEntries:               ui.NewSignal(0.0),
		confirmClear:             ui.NewSignal(false),
		confirmWinV:              ui.NewSignal(false),
		confirmMove:              ui.NewSignal(false),
		confirmShortcut:          ui.NewSignal(false),
		ignoreDraft:              ui.NewSignal(""),
	}
}

func (v *preferencesView) isRecordingShortcut() bool {
	return v.recordingShortcut.Get() || v.recordingPhrasesShortcut.Get()
}

func (v *preferencesView) stopRecordingShortcut() {
	v.recordingShortcut.Set(false)
	v.recordingPhrasesShortcut.Set(false)
}

func (v *preferencesView) setState(next PreferencesState) {
	v.state.Set(next)
	if !v.retentionDirty {
		r := next.Storage.Retention
		v.maxMiB.Set(float64(r.MaxMiB))
		v.keepDays.Set(float64(r.KeepDays))
		v.maxEntries.Set(float64(r.MaxEntries))
	}
	if rule := strings.TrimSpace(v.ignoreDraft.Peek()); rule != "" && containsString(next.Privacy.Ignore, rule) {
		v.ignoreDraft.Set("")
	}
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func (v *preferencesView) updateState(fn func(*PreferencesState)) {
	next := v.state.Peek()
	fn(&next)
	v.setState(next)
}

func (v *preferencesView) setNotice(msg string, failed bool) {
	v.notice.Set(msg)
	v.failed.Set(failed)
}

var preferenceTabs = []struct {
	label string
	icon  *ui.SVG
}{
	{"通用", ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><path d="M4 7h7m5 0h4M4 17h3m5 0h8"/><circle cx="13.5" cy="7" r="2.5"/><circle cx="9.5" cy="17" r="2.5"/></svg>`))},
	{"隐私", ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><path d="m12 3 8 3v5c0 5-8 10-8 10s-8-5-8-10V6Z"/><path d="m8 11 3 3 5-5"/></svg>`))},
	{"存储", ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 4 16 4 16 0V5M4 12c0 4 16 4 16 0"/></svg>`))},
	{"快捷键", ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><rect x="3" y="6" width="18" height="12" rx="2.5"/><path d="M6.25 10h1M9.75 10h1M13.25 10h1M16.75 10h1M8 14h8"/></svg>`))},
}

const shortcutsTab = 3

func applyPreferencesTheme(c *ui.Context) {
	light := *ui.LightTheme().WithAccent(s.Hex("#7864da"))
	light.AccentHover, light.AccentPressed = s.Hex("#8976e3"), s.Hex("#6551c6")
	dark := *ui.DarkTheme().WithAccent(s.Hex("#b0a0ef"))
	dark.AccentHover, dark.AccentPressed = s.Hex("#8976e3"), s.Hex("#6551c6")
	c.SetThemes(&light, &dark)
}

func (v *preferencesView) draw() {
	c := ui.Current()
	applyPreferencesTheme(c)
	ui.Watch(v.tab.Get, func(tab, _ int) {
		if tab != shortcutsTab {
			v.stopRecordingShortcut()
			v.confirmShortcut.Set(false)
			v.pendingShortcut = ""
			v.pendingShortcutTarget = ""
		}
	})
	closeWindow := func() {
		if !v.isRecordingShortcut() && !v.confirmClear.Get() && !v.confirmWinV.Get() && !v.confirmMove.Get() && !v.confirmShortcut.Get() && !v.busy.Get() && v.actions.close != nil {
			v.actions.close()
		}
	}
	quitApp := func() {
		if !v.isRecordingShortcut() && !v.confirmClear.Get() && !v.confirmWinV.Get() && !v.confirmMove.Get() && !v.confirmShortcut.Get() && !v.busy.Get() && v.actions.quit != nil {
			v.actions.quit()
		}
	}
	ui.Shortcut(0, ui.KeyEscape, closeWindow)
	ui.Shortcut(ui.Cmd, ui.KeyW, closeWindow)
	ui.Shortcut(ui.Cmd, ui.KeyQ, quitApp)

	tb := c.TitleBar()
	ui.Column().Style(s.Size(s.Fill)).Children(func() {
		ui.Row().Style(
			s.Height(func() float32 { return max(36, tb.Get().Height) }),
			s.Justify(s.Center), s.Align(s.Center),
		).DragWindow().Children(func() {
			ui.Text(func() string { return preferenceTabs[v.tab.Get()].label }).
				Style(s.FontSize(16), s.FontWeight(s.Bold))
		})
		ui.Row().Style(s.Height(86), s.Justify(s.Center), s.Align(s.Center)).DragWindow().Children(func() {
			tabs := ui.TabsBase(v.tab)
			tabs.List.Style(s.Gap(4)).Children(func() {
				for _, item := range preferenceTabs {
					tabs.Tab().Style(
						s.Width(84), s.Height(66), s.Radius(12), s.TextColor(s.Palette.TextMuted),
						s.Checked(s.Background(s.Palette.Surface), s.TextColor(s.Palette.Accent)),
					).Children(func() {
						ui.Column().Style(s.Size(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(5)).Children(func() {
							ui.Icon(item.icon).Style(s.Size(23, 23))
							ui.Text(item.label).Style(s.FontSize(12), s.FontWeight(500))
						})
					})
				}
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(22, 24), s.Gap(18)).Children(func() {
				ui.TabPanels(v.tab, v.general, v.privacy, v.storage, v.shortcuts)
				ui.Show(func() bool { return v.tab.Get() != shortcutsTab }, v.noticeText)
			})
		})
	})

	ui.AlertDialog(v.confirmClear, "清空所有复制记录？", "此操作无法撤销。常用语和当前系统剪贴板不会被清空。",
		ui.AlertButton{Label: "确认清空", Destructive: true, OnClick: func() {
			if v.actions.clear != nil {
				v.actions.clear()
			}
		}},
		ui.AlertButton{Label: "取消"},
	)
	ui.Show(v.confirmWinV, func() {
		title, message, confirm := winVDialog(v.winVTarget, v.state.Peek().WinV)
		ui.AlertDialog(v.confirmWinV, title, message,
			ui.AlertButton{Label: "取消"},
			ui.AlertButton{Label: confirm, OnClick: func() {
				if v.actions.winV != nil {
					v.actions.winV(v.winVTarget)
				}
			}},
		)
	})
	ui.Show(v.confirmMove, func() {
		title, message, confirm := moveDialog(v.moveTarget)
		ui.AlertDialog(v.confirmMove, title, message,
			ui.AlertButton{Label: "取消"},
			ui.AlertButton{Label: confirm, OnClick: func() {
				if v.actions.moveData != nil {
					v.actions.moveData(v.moveTarget)
				}
			}},
		)
	})
	ui.AlertDialog(v.confirmShortcut, "这个快捷键可能影响其他应用", "这个组合通常有其他用途，或者会被其他应用占用。继续后 Clipnest 会先尝试注册；注册失败会保留原快捷键。部分输入法快捷键即使系统注册成功也可能无法触发。",
		ui.AlertButton{Label: "取消", OnClick: func() {
			v.pendingShortcut = ""
			v.pendingShortcutTarget = ""
		}},
		ui.AlertButton{Label: "仍然使用", OnClick: func() {
			accelerator := v.pendingShortcut
			target := v.pendingShortcutTarget
			v.pendingShortcut = ""
			v.pendingShortcutTarget = ""
			if accelerator == "" {
				return
			}
			if target == "phrases" {
				if v.actions.phrasesShortcut != nil {
					v.actions.phrasesShortcut(accelerator)
				}
				return
			}
			if v.actions.shortcut != nil {
				v.actions.shortcut(accelerator)
			}
		}},
	)
}

// noticeText shows what the last action reported.
func (v *preferencesView) noticeText() {
	ui.Show(func() bool { return v.notice.Get() != "" }, func() {
		ui.Text(v.notice).Style(s.FontSize(12), s.TextColor(func() s.Color {
			if v.failed.Get() {
				return s.Palette.Danger
			}
			return s.Palette.TextMuted
		}))
	})
}

const explorerRestartNote = "Clipnest 会重启资源管理器：任务栏和桌面消失几秒后恢复，打开的文件夹窗口会尽量重新打开。"

// winVDialog asks before Explorer restarts. Turning off a V that was there
// before Clipnest restarts nothing.
func winVDialog(on bool, state winVState) (title, message, confirm string) {
	switch {
	case on:
		return "用 Win+V 打开 Clipnest？", explorerRestartNote + "之后 Win+V 打开 Clipnest，系统面板里的表情、GIF 和剪贴板历史改用 Win+. 打开。", "重启资源管理器并开启"
	case state == winVKept:
		return "不再用 Win+V 打开 Clipnest？", "开启前 Win+V 已在系统里停用，关闭后它仍保持停用，不会打开任何面板。", "关闭"
	default:
		return "恢复系统的 Win+V？", explorerRestartNote + "之后 Win+V 重新打开系统的剪贴板面板。", "重启资源管理器并关闭"
	}
}

func (v *preferencesView) group(name string, fn func()) {
	settingsGroup(name, v.busy, fn)
}

func settingsGroup[V ui.BoolValue](name string, disabled V, fn func()) {
	ui.Fieldset(name, fn).Style(
		s.Width(s.Fill), s.Margin(0), s.Padding(16, 18), s.Radius(14),
		s.Background(s.Palette.Surface),
	).Disabled(disabled)
}

// row lays out a setting: its name, the control at the right, and the
// description under the name. A field's own description would sit under
// the control, past the column of the name, so the row draws it and has
// it describe the control.
func (v *preferencesView) row(name, description string, control func()) {
	v.rowDynamic(name, description, control)
}

func (v *preferencesView) rowDynamic(name string, description any, control func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		var field *ui.FieldElement
		ui.Form(func() {
			field = ui.Field(name, func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(control)
			}).Style(s.Width(s.Fill))
		}).Style(s.Width(s.Fill))
		switch desc := description.(type) {
		case string:
			if desc != "" {
				field.DescribedBy(ui.Text(desc).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
			}
		case func() string:
			field.DescribedBy(ui.Text(desc).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
		}
	})
}

func controlledSwitch(get func() bool, disabled func() bool, onChange func(bool)) ui.Element {
	sig := ui.NewSignal(ui.Untrack(get))
	ui.Watch(get, func(val, _ bool) { sig.Set(val) })
	return ui.Switch(sig, "").Disabled(disabled).OnChange(func() {
		next := sig.Get()
		sig.Set(ui.Untrack(get))
		if onChange != nil {
			onChange(next)
		}
	})
}

func controlledSelect(get func() string, options []string, label string, width float32, disabled func() bool, onChange func(string)) ui.Element {
	sig := ui.NewSignal(ui.Untrack(get))
	ui.Watch(get, func(val, _ string) { sig.Set(val) })
	return ui.Select(sig, options).Label(label).Style(s.Width(width)).Disabled(disabled).OnChange(func() {
		next := sig.Get()
		sig.Set(ui.Untrack(get))
		if onChange != nil {
			onChange(next)
		}
	})
}

func (v *preferencesView) general() {
	v.group("界面与操作", func() {
		names := map[mygo.ThemeSource]string{mygo.ThemeSystem: "跟随系统", mygo.ThemeLight: "浅色", mygo.ThemeDark: "深色"}
		v.row("外观", "", func() {
			controlledSelect(
				func() string { return names[v.state.Get().Appearance] },
				[]string{"跟随系统", "浅色", "深色"},
				"外观", 180,
				func() bool { return v.actions.appearance == nil },
				func(selected string) {
					for source, name := range names {
						if name == selected {
							v.actions.appearance(source)
						}
					}
				},
			)
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		v.row("打开面板时显示", "用主快捷键或菜单栏打开时显示的页面。", func() {
			startViews := []struct{ value, label string }{
				{startViewHistory, "历史"},
				{startViewPhrases, "常用语"},
				{startViewLast, "上次关闭时的页面"},
			}
			controlledSelect(
				func() string {
					current := normalizeStartView(v.state.Get().StartView)
					for _, item := range startViews {
						if item.value == current {
							return item.label
						}
					}
					return "历史"
				},
				[]string{"历史", "常用语", "上次关闭时的页面"},
				"打开面板时显示", 180,
				func() bool { return v.actions.startView == nil },
				func(selected string) {
					for _, item := range startViews {
						if item.label == selected {
							v.actions.startView(item.value)
							return
						}
					}
				},
			)
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		// The field's label names the switch and toggles it when clicked.
		v.row("登录时打开 Clipnest", "在后台运行，不弹出面板，用快捷键唤起。", func() {
			controlledSwitch(
				func() bool { return v.state.Get().OpenAtLogin },
				func() bool { return v.actions.openAtLogin == nil },
				func(on bool) { v.actions.openAtLogin(on) },
			)
		})
	})
	v.group("版本与反馈", func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
				ui.Text(func() string { return "Clipnest " + v.state.Get().Version }).Style(s.FontWeight(500))
				ui.Text("每 4 小时自动检查更新。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.Button("检查更新…").Disabled(v.actions.update == nil).OnClick(func() { v.actions.update() })
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text("遇到问题，或想提出建议？").Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Link("发送反馈…", feedbackURL)
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
				ui.Text("退出应用").Style(s.FontWeight(500))
				ui.Text("停止后台剪贴板记录并关闭所有窗口。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.Button("退出 Clipnest").
				Disabled(func() bool { return v.actions.quit == nil || v.busy.Get() }).
				Style(s.TextColor(s.Palette.Danger)).
				OnClick(func() { v.actions.quit() })
		})
	})
}

// The summon shortcut is the one key that works outside the panel, so it is
// the one people can change; the panel keys below are listed for reference.
func (v *preferencesView) shortcuts() {
	v.group("唤起", func() {
		v.row("唤起或收起面板", "点击快捷键修改。", func() {
			ui.Column().Style(s.Align(s.End), s.Gap(6)).Children(func() {
				var button ui.Element
				button = ui.Button(func() string {
					if v.recordingShortcut.Get() {
						return "按下快捷键…"
					}
					return v.state.Get().Shortcut
				}).Key("shortcut-recorder").Label("修改唤起快捷键").
					Disabled(v.actions.shortcut == nil).
					Style(s.When(v.recordingShortcut, s.BorderWidth(1), s.BorderColor(s.Palette.Accent))).
					OnFocusLeave(func() { v.recordingShortcut.Set(false) }).
					OnKey(v.shortcutKey).
					OnKeyUp(func(ui.KeyEvent) bool { return v.recordingShortcut.Get() && !v.busy.Get() }).
					OnClick(func() {
						next := !v.recordingShortcut.Get()
						v.recordingShortcut.Set(next)
						v.recordingPhrasesShortcut.Set(false)
						v.confirmShortcut.Set(false)
						v.pendingShortcut = ""
						v.pendingShortcutTarget = ""
						v.setNotice("", false)
						if next {
							button.Focus()
						}
					})
				ui.Show(v.recordingShortcut, func() {
					ui.Text("包含修饰键，Esc 取消").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}, func() {
					ui.Button("恢复默认").Disabled(v.actions.shortcut == nil).OnClick(func() {
						v.actions.shortcut(shortcutChoicesFor(v.state.Peek().Platform)[0].accelerator)
					})
				})
			})
		})
		ui.Show(func() bool { return v.state.Get().ShortcutNotice != "" }, func() {
			ui.Text(func() string { return v.state.Get().ShortcutNotice }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		v.row("直接打开常用语", "点击快捷键修改，默认不设置。", func() {
			ui.Column().Style(s.Align(s.End), s.Gap(6)).Children(func() {
				var button ui.Element
				button = ui.Button(func() string {
					if v.recordingPhrasesShortcut.Get() {
						return "按下快捷键…"
					}
					if shortcut := v.state.Get().PhrasesShortcut; shortcut != "" {
						return shortcut
					}
					return "未设置"
				}).Key("phrases-shortcut-recorder").Label("修改常用语快捷键").
					Disabled(v.actions.phrasesShortcut == nil).
					Style(s.When(v.recordingPhrasesShortcut, s.BorderWidth(1), s.BorderColor(s.Palette.Accent))).
					OnFocusLeave(func() { v.recordingPhrasesShortcut.Set(false) }).
					OnKey(func(ev ui.KeyEvent) bool { return v.shortcutKeyFor("phrases", ev) }).
					OnKeyUp(func(ui.KeyEvent) bool { return v.recordingPhrasesShortcut.Get() && !v.busy.Get() }).
					OnClick(func() {
						next := !v.recordingPhrasesShortcut.Get()
						v.recordingPhrasesShortcut.Set(next)
						v.recordingShortcut.Set(false)
						v.confirmShortcut.Set(false)
						v.pendingShortcut = ""
						v.pendingShortcutTarget = ""
						v.setNotice("", false)
						if next {
							button.Focus()
						}
					})
				ui.Show(v.recordingPhrasesShortcut, func() {
					ui.Text("包含修饰键，Esc 取消").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}, func() {
					ui.Show(func() bool { return v.state.Get().PhrasesShortcut != "" }, func() {
						ui.Button("清除").Disabled(v.actions.phrasesShortcut == nil).OnClick(func() {
							v.actions.phrasesShortcut("")
						})
					})
				})
			})
		})
		ui.Show(func() bool { return v.state.Get().PhrasesShortcutNotice != "" }, func() {
			ui.Text(func() string { return v.state.Get().PhrasesShortcutNotice }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
		})
		ui.Show(func() bool { return v.state.Get().Platform == "windows" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			v.row("用 Win+V 打开 Clipnest", "代替系统的剪贴板面板。系统面板里的表情、GIF 和剪贴板历史改用 Win+. 打开；Clipnest 未运行时，Win+V 没有反应。", func() {
				controlledSwitch(
					func() bool { return v.state.Get().WinV != winVOff },
					func() bool { return v.actions.winV == nil },
					func(on bool) {
						v.winVTarget = on
						v.confirmWinV.Set(true)
					},
				)
			})
			ui.Show(func() bool { return v.state.Get().WinVNotice != "" }, func() {
				ui.Text(func() string { return v.state.Get().WinVNotice }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
			})
		})
		// The panel's shortcuts below run past the window.
		v.noticeText()
	})
	for _, group := range panelShortcuts() {
		v.group(group.Group, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				for _, item := range group.Items {
					v.shortcutRow(item)
				}
			})
		})
	}
}

func (v *preferencesView) shortcutRow(item shortcutItem) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(3)).Children(func() {
			ui.Text(item.Label)
			if item.Note != "" {
				ui.Text(item.Note).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
		})
		ui.Row().Style(s.Gap(5)).Children(func() {
			ui.DynamicOn(func() string { return v.state.Get().Platform }, func(platform string) {
				for _, key := range item.keysFor(platform) {
					ui.Row().Style(
						s.Padding(2, 7), s.MinWidth(24), s.Justify(s.Center),
						s.Radius(5), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
						s.Background(s.Palette.Background),
					).Children(func() {
						ui.Text(key).Style(s.FontSize(12))
					})
				}
			})
		})
	})
}

func (v *preferencesView) shortcutKey(ev ui.KeyEvent) bool {
	return v.shortcutKeyFor("main", ev)
}

func (v *preferencesView) recordingSignalFor(target string) *ui.Signal[bool] {
	if target == "phrases" {
		return v.recordingPhrasesShortcut
	}
	return v.recordingShortcut
}

func (v *preferencesView) shortcutKeyFor(target string, ev ui.KeyEvent) bool {
	recording := v.recordingSignalFor(target)
	if !recording.Get() || v.busy.Get() {
		return false
	}
	if ev.Repeat {
		return true
	}
	if ev.Key == ui.KeyEscape {
		recording.Set(false)
		v.setNotice("", false)
		return true
	}
	physical := any(ev.Physical)
	if ev.Physical == ui.KeyUnknown && ev.Code != 0 {
		physical = ev.Code
	}
	binding, ok := shortcutBindingFromEvent(v.state.Peek().Platform, ev.Mods, ev.Key, physical)
	if !ok {
		if ev.Key != ui.KeyUnknown || ev.Physical != ui.KeyUnknown || ev.Code != 0 {
			v.setNotice("请按下修饰键加另一个键，例如 Ctrl Alt K", true)
		}
		return true
	}
	if _, err := parseShortcutBinding(v.state.Peek().Platform, binding.Accelerator); err != nil {
		v.setNotice(err.Error(), true)
		return true
	}
	if shortcutMayConflict(v.state.Peek().Platform, binding.Accelerator) {
		recording.Set(false)
		v.setNotice("", false)
		v.pendingShortcut = binding.Accelerator
		v.pendingShortcutTarget = target
		v.confirmShortcut.Set(true)
		return true
	}
	v.submitShortcutFor(target, binding.Accelerator)
	return true
}

func (v *preferencesView) submitShortcut(accelerator string) {
	if v.recordingPhrasesShortcut.Get() {
		v.submitShortcutFor("phrases", accelerator)
		return
	}
	v.submitShortcutFor("main", accelerator)
}

func (v *preferencesView) submitShortcutFor(target, accelerator string) {
	recording := v.recordingSignalFor(target)
	if !recording.Get() || v.busy.Get() {
		return
	}
	recording.Set(false)
	v.setNotice("", false)
	if target == "phrases" {
		if v.actions.phrasesShortcut != nil {
			v.actions.phrasesShortcut(accelerator)
		}
		return
	}
	if v.actions.shortcut != nil {
		v.actions.shortcut(accelerator)
	}
}

func (v *preferencesView) privacy() {
	v.group("记录权限", func() {
		v.row("暂停记录", "新的复制不保存，已有历史仍可使用。", func() {
			controlledSwitch(
				func() bool { return v.state.Get().Paused },
				func() bool { return v.actions.pause == nil },
				func(paused bool) { v.actions.pause(paused) },
			)
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		v.rowDynamic("剪贴板记录", func() string { return clipboardDescription(v.state.Get().ClipboardAccess) }, func() {
			ui.Column().Style(s.Width(160), s.Gap(8)).Children(func() {
				ui.DynamicOn(func() ClipboardAccess { return v.state.Get().ClipboardAccess }, func(access ClipboardAccess) {
					switch access {
					case clipboardAllowed:
						ui.Text("已允许自动记录").Style(s.TextColor(s.Palette.TextMuted))
					case clipboardDenied:
						ui.Text("记录已被拒绝").Style(s.TextColor(s.Palette.Danger))
					case clipboardDefault, clipboardAsk:
						ui.Button("开始记录").
							Disabled(func() bool { return v.state.Get().Paused || v.actions.request == nil }).
							OnClick(func() { v.actions.request() })
					case clipboardUnsupported:
						ui.Text("此系统无需单独授权").Style(s.TextColor(s.Palette.TextMuted))
					default:
						ui.Text("无法确认记录权限").Style(s.TextColor(s.Palette.Danger))
					}
					if access != clipboardUnsupported && access != clipboardDefault {
						ui.Button("记录权限设置…").
							Disabled(v.actions.clipboardSettings == nil).
							OnClick(func() { v.open(v.actions.clipboardSettings) })
					}
				})
			})
		})
	})
	v.exclusions()
	v.sensitive()
	v.imageText()
	v.group("自动粘贴", func() {
		v.row("辅助功能", "允许后，选完即可粘贴到原应用；未授权时仍可「仅复制」。", func() {
			ui.DynamicOn(func() [2]any {
				st := v.state.Get()
				return [2]any{st.Platform, st.Accessible}
			}, func(pair [2]any) {
				platform, accessible := pair[0].(string), pair[1].(bool)
				switch {
				case platform == "windows":
					ui.Text("已启用，选完直接粘贴回原应用").Style(s.TextColor(s.Palette.TextMuted))
				case platform != "darwin":
					ui.Text("此系统使用「仅复制」")
				case accessible:
					ui.Text("已允许").Style(s.TextColor(s.Palette.TextMuted))
				default:
					ui.Button("辅助功能设置…").
						Disabled(v.actions.accessibility == nil).
						OnClick(func() { v.open(v.actions.accessibility) })
				}
			})
		})
	})
	ui.Text("文字与图片仅保存在这台电脑。标记为机密的内容不会记录，识别到的密钥会遮罩。").
		Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}

func clipboardDescription(access ClipboardAccess) string {
	switch access {
	case clipboardDefault:
		return "先在其他应用复制普通文字，再点「开始记录」，由系统询问授权。"
	case clipboardAsk:
		return "每次询问时，后台不会读取。持续自动记录需在系统设置中改为「允许」。"
	case clipboardDenied:
		return "新的复制不会记录，历史与常用语仍可使用。请在系统设置中改为「允许」。"
	case clipboardAllowed:
		return "记录权限与自动粘贴权限独立，可分别调整。"
	case clipboardUnsupported:
		return "沿用当前系统的剪贴板采集方式。"
	default:
		return "已停止读取新的复制，请检查系统设置。"
	}
}

func (v *preferencesView) storage() {
	v.group("本地存储", func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
				ui.Text(func() string { return v.state.Get().Storage.Backend }).Style(s.FontWeight(500))
				ui.Text("历史与常用语在本机保存，重启后保留。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.Show(func() bool {
				st := v.state.Get().Storage
				return st.MigrationAvailable || st.CleanupPending
			}, func() {
				ui.Button(func() string {
					if v.state.Get().Storage.CleanupPending {
						return "重试清理"
					}
					return "一键迁移"
				}).Disabled(v.actions.migrate == nil).OnClick(func() { v.actions.migrate() })
			})
		})
		v.dataLocation()
	})
	v.group("历史保留策略", func() {
		notSQLite := func() bool { return v.state.Get().Storage.Backend != "sqlite" }
		v.row("历史内容容量(MiB)", "", func() {
			ui.NumberInput(v.maxMiB, 0, 1<<20, 1).
				Style(s.Width(180), s.Justify(s.End)).
				Disabled(notSQLite).
				OnChange(func() { v.retentionDirty = true })
		})
		v.row("保留天数", "", func() {
			ui.NumberInput(v.keepDays, 0, 36500, 1).
				Style(s.Width(180), s.Justify(s.End)).
				Disabled(notSQLite).
				OnChange(func() { v.retentionDirty = true })
		})
		v.row("最多保留条数", "", func() {
			ui.NumberInput(v.maxEntries, 0, maxRetainedEntries, 1).
				Style(s.Width(180), s.Justify(s.End)).
				Disabled(notSQLite).
				OnChange(func() { v.retentionDirty = true })
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(18)).Children(func() {
			ui.Text(func() string {
				if v.state.Get().Storage.Backend != "sqlite" {
					return "请先迁移到 SQLite，再设置历史保留策略。"
				}
				return "0 表示不限。保存后从最旧的历史开始清理，常用语始终保留。"
			}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Button("保存并清理").
				Disabled(func() bool { return v.state.Get().Storage.Backend != "sqlite" || v.actions.saveRetention == nil }).
				OnClick(func() {
					policy, err := v.retentionPolicy()
					if err != nil {
						v.setNotice(err.Error(), true)
					} else {
						v.actions.saveRetention(policy)
					}
				})
		})
	})
	v.transfer()
	v.group("清理历史", func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Text("仅清空复制历史，不删除常用语。").Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Button("清空…").
				Style(s.TextColor(s.Palette.Danger)).
				Disabled(v.actions.clear == nil).
				OnClick(func() { v.confirmClear.Set(true) })
		})
	})
}

func (v *preferencesView) retentionPolicy() (RetentionPolicy, error) {
	for _, value := range []float64{v.maxMiB.Peek(), v.keepDays.Peek(), v.maxEntries.Peek()} {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value != math.Trunc(value) || value > 1<<20 {
			return RetentionPolicy{}, errors.New("请输入 0 或正整数")
		}
	}
	p := RetentionPolicy{
		MaxMiB:     int(v.maxMiB.Peek()),
		KeepDays:   int(v.keepDays.Peek()),
		MaxEntries: int(v.maxEntries.Peek()),
	}
	return p, p.validate()
}

func (v *preferencesView) open(fn func() error) {
	if err := fn(); err != nil {
		v.setNotice(err.Error(), true)
	}
}
