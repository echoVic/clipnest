package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type permissionPurpose uint8

const (
	permissionRecord permissionPurpose = iota
	permissionPaste
)

type permissionView struct {
	purpose permissionPurpose
	access  ClipboardAccess
	choose  func(string)
}

func (v *permissionView) draw() {
	c := ui.Current()
	applyPreferencesTheme(c)
	cancel := func() { v.choose("cancel") }
	ui.Shortcut(0, ui.KeyEscape, cancel)
	ui.Shortcut(ui.Cmd, ui.KeyW, cancel)

	title, heading := "剪贴板记录", "允许 Clipnest 记录复制内容"
	description := "文字与图片仅保存在这台电脑，标记为机密的内容不会记录。"
	primary, decision := "开始记录", "request"
	if v.purpose == permissionPaste {
		title, heading = "自动粘贴", "允许粘贴回原来的应用"
		description = "辅助功能用于发送粘贴按键，与剪贴板记录权限独立。"
		primary, decision = "打开系统设置…", "settings"
	} else if v.access == clipboardDenied || v.access == clipboardUnknown {
		heading = "剪贴板记录尚未获准"
		primary, decision = "记录权限设置…", "settings"
	}

	tb := c.TitleBar()
	ui.Column().Style(s.Size(s.Fill)).Children(func() {
		ui.Row().Style(
			s.Height(func() float32 { return max(36, tb.Get().Height) }),
			s.Align(s.Center), s.Justify(s.Center),
		).DragWindow().Children(func() {
			ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
		})
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(18, 24), s.Gap(18)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Row().Style(
						s.Size(46, 46), s.Align(s.Center), s.Justify(s.Center),
						s.Radius(14), s.Background(s.Palette.Surface),
					).Children(func() {
						ui.Icon(preferenceTabs[1].icon).Style(s.Size(26, 26), s.TextColor(s.Palette.Accent))
					})
					ui.Text(heading).Style(s.FontSize(18), s.FontWeight(s.Bold))
					ui.Text(description).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				settingsGroup("权限说明", false, func() {
					if v.purpose == permissionPaste {
						ui.Text("系统设置 → 隐私与安全性 → 辅助功能").Style(s.FontWeight(500))
						ui.Text("允许 Clipnest 后，重新选择内容即可自动粘贴。未授权时，可以「这次仅复制」，再手动按 ⌘V。").
							Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					} else {
						names := map[ClipboardAccess]string{
							clipboardDefault: "等待授权", clipboardAsk: "每次询问",
							clipboardDenied: "已拒绝", clipboardUnknown: "无法确认",
							clipboardAllowed: "已允许", clipboardUnsupported: "无需单独授权",
						}
						ui.Row().Style(s.Width(s.Fill)).Children(func() {
							ui.Text("当前系统权限").Style(s.Grow(1))
							ui.Text(names[v.access]).Style(s.TextColor(s.Palette.TextMuted))
						})
						ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
						ui.Text(clipboardDescription(v.access)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						ui.Text("一次读取成功不代表持续授权。自动记录需将系统中的「从其他 App 粘贴」设为「允许」。").
							Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Row().Style(s.Width(s.Fill), s.Padding(16, 24), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").AutoFocus().OnClick(func() { v.choose("cancel") })
			if v.purpose == permissionPaste {
				ui.Button("这次仅复制").OnClick(func() { v.choose("copy") })
			}
			if v.purpose == permissionRecord && v.access == clipboardAsk {
				ui.Button("记录权限设置…").OnClick(func() { v.choose("settings") })
			}
			ui.PrimaryButton(primary).OnClick(func() { v.choose(decision) })
		})
	})
}
