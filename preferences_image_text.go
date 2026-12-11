package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (v *preferencesView) imageText() {
	v.group("图片文字", func() {
		ui.DynamicOn(func() [2]string {
			st := v.state.Get()
			return [2]string{st.Platform, st.Storage.Backend}
		}, func(pair [2]string) {
			platform, backend := pair[0], pair[1]
			switch {
			case platform != "darwin" && platform != "windows":
				ui.Text("图片文字识别仅适用于 macOS 和 Windows。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			case backend != "sqlite":
				ui.Text("迁移到 SQLite 后可识别图片文字。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			default:
				// The field's label names the switch and toggles it when clicked.
				v.row("识别图片文字", "在本机识别截图中的文字，不联网，可搜索和复制。关闭后删除已识别的文字。", func() {
					controlledSwitch(
						func() bool { return v.state.Get().Storage.ImageText },
						func() bool { return v.actions.imageText == nil },
						func(on bool) { v.actions.imageText(on) },
					)
				})
				ui.Show(func() bool { return v.state.Get().ImageTextNote != "" }, func() {
					ui.Text(func() string { return v.state.Get().ImageTextNote }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
			}
		})
	})
}
