package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func dataLocationReason(st PreferencesState) string {
	switch {
	case st.DataDirFixed:
		return "数据位置由启动参数 --data-dir 指定，不能在这里更改。"
	case st.Storage.Backend != "sqlite":
		return "请先迁移到 SQLite，再更改数据位置。"
	default:
		return ""
	}
}

// dataLocation is the data directory's row in the storage group.
func (v *preferencesView) dataLocation() {
	ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	reason := func() string { return dataLocationReason(v.state.Get()) }
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			ui.Text("数据位置").Style(s.FontWeight(500))
			ui.Text(func() string { return v.state.Get().DataDir }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		ui.Button("打开文件夹").Disabled(v.actions.openDataDir == nil).OnClick(func() { v.open(v.actions.openDataDir) })
		ui.Button("更改…").Disabled(func() bool { return reason() != "" || v.actions.pickDataDir == nil }).OnClick(func() { v.actions.pickDataDir() })
	})
	ui.Show(func() bool { return reason() != "" }, func() {
		ui.Text(reason).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	}, func() {
		ui.Show(func() bool { return !v.state.Get().DataDirDefault }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("换到别的位置后，可以随时搬回默认位置。").
					Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Button("恢复默认位置").Disabled(v.actions.restoreDataDir == nil).OnClick(func() { v.actions.restoreDataDir() })
			})
		})
	})
	ui.Show(func() bool { return v.state.Get().DataDirNotice != "" }, func() {
		ui.Text(func() string { return v.state.Get().DataDirNotice }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

// askMove shows the confirmation for moving to t.
func (v *preferencesView) askMove(t moveTarget) {
	v.moveTarget = t
	v.confirmMove.Set(true)
}

// moveDialog asks before Clipnest moves its data, or switches to the data a
// folder already has, and restarts.
func moveDialog(t moveTarget) (title, message, confirm string) {
	if t.existing {
		title, confirm = "改用这里的数据？", "改用这里的数据"
		message = "「" + t.dir + "」里已有 Clipnest 的数据。Clipnest 会重启并改用这份数据，当前位置的数据原样保留，两边不会合并。"
	} else {
		title, confirm = "把数据移到这里？", "移动并重启"
		message = "数据会复制到「" + t.dir + "」，校验无误后 Clipnest 重启并改用这里，新位置启动成功后删除旧位置的数据。移动期间不记录新的复制。"
	}
	if t.synced != "" {
		message += "\n\n这个文件夹由 " + t.synced + " 同步。同步中的数据库可能损坏，多台电脑同时使用也会冲突，建议选本机的文件夹。"
	}
	return title, message, confirm
}
