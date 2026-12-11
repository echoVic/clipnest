package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (v *preferencesView) exclusions() {
	v.group("排除应用", func() {
		ui.Show(func() bool { return v.state.Get().Platform != "darwin" }, func() {
			ui.Text("按应用排除记录仅适用于 macOS。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.Text("跳过这些应用的新复制，已有历史与常用语保留。").
					Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Button("添加应用…").Disabled(v.actions.addExcludedApp == nil).OnClick(func() { v.actions.addExcludedApp() })
			})
			ui.Show(func() bool { return len(v.state.Get().ExcludedApps) == 0 }, func() {
				ui.Text("尚未排除任何应用").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.For(func() []ExcludedApp { return v.state.Get().ExcludedApps }, func(app ExcludedApp) string { return app.BundleID }, func(app ExcludedApp) {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
							ui.Text(app.Name).Style(s.FontWeight(500))
							ui.Text(app.BundleID).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						})
						ui.Button("移除").Label("移除 " + app.Name).
							Disabled(v.actions.removeExcludedApp == nil).
							OnClick(func() { v.actions.removeExcludedApp(app.BundleID) })
					})
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Text("按检测时的前台应用判断；后台复制或快速切换可能无法识别真实来源。有规则但来源不明时会跳过。").
				Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}
