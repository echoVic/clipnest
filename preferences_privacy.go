package main

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var secretModes = []struct{ mode, label string }{
	{secretsMask, "遮罩后记录"}, {secretsSkip, "不记录"}, {secretsOff, "不识别"},
}

// sensitive draws the secret, clear and ignore settings. Each change saves the
// whole settings value; the rule input keeps its draft until the rule is saved.
func (v *preferencesView) sensitive() {
	save := func(change func(*PrivacySettings)) {
		next := v.state.Peek().Privacy.clone()
		change(&next)
		v.actions.savePrivacy(next)
	}
	disabled := v.actions.savePrivacy == nil
	v.group("敏感内容", func() {
		v.row("密钥、令牌与银行卡号", "识别常见格式的密钥、令牌，以及整条复制的银行卡号。遮罩后列表和搜索只显示首尾，粘贴仍是原文。", func() {
			labels := make([]string, len(secretModes))
			for i, m := range secretModes {
				labels[i] = m.label
			}
			controlledSelect(
				func() string {
					mode := v.state.Get().Privacy.Secrets
					for _, m := range secretModes {
						if m.mode == mode {
							return m.label
						}
					}
					return ""
				},
				labels, "密钥、令牌与银行卡号", 180,
				func() bool { return disabled },
				func(selected string) {
					for _, m := range secretModes {
						if m.label == selected {
							save(func(p *PrivacySettings) { p.Secrets = m.mode })
						}
					}
				},
			)
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		v.row("清空时删除", "复制后 5 分钟内剪贴板被清空（密码管理器常这样做）时，删除刚记下的那条。", func() {
			controlledSwitch(
				func() bool { return v.state.Get().Privacy.ClearSync },
				func() bool { return disabled },
				func(on bool) { save(func(p *PrivacySettings) { p.ClearSync = on }) },
			)
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("忽略内容").Style(s.FontWeight(500))
			ui.Text("文字匹配任一正则表达式时不记录，图片不受影响。区分大小写，可用 (?i)、^、$。").
				Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.TextInput(v.ignoreDraft).
				Placeholder(`例如 ^\d{6}$`).
				OnSubmit(v.addIgnoreRule).
				Label("添加忽略规则").
				Style(s.Grow(1), s.MinWidth(0)).
				Disabled(disabled)
			ui.Button("添加").
				Disabled(func() bool { return disabled || strings.TrimSpace(v.ignoreDraft.Get()) == "" }).
				OnClick(v.addIgnoreRule)
		})
		ui.Show(func() bool { return len(v.state.Get().Privacy.Ignore) == 0 }, func() {
			ui.Text("尚未添加规则").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		ui.For(func() []string { return v.state.Get().Privacy.Ignore }, func(rule string) string { return rule }, func(rule string) {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Text(rule).Style(s.Grow(1), s.MinWidth(0))
					ui.Button("移除").Label("移除 " + rule).Disabled(disabled).OnClick(func() {
						save(func(p *PrivacySettings) {
							p.Ignore = slices.DeleteFunc(p.Ignore, func(r string) bool { return r == rule })
						})
					})
				})
			})
		})
	})
}

// addIgnoreRule checks the drafted rule before saving it, so a mistake keeps
// the draft for editing.
func (v *preferencesView) addIgnoreRule() {
	rule := strings.TrimSpace(v.ignoreDraft.Peek())
	if rule == "" || v.busy.Peek() || v.actions.savePrivacy == nil {
		return
	}
	next := v.state.Peek().Privacy.clone()
	next.Ignore = append(next.Ignore, rule)
	if _, err := next.compile(); err != nil {
		v.setNotice(err.Error(), true)
		return
	}
	v.setNotice("", false)
	v.actions.savePrivacy(next)
}
