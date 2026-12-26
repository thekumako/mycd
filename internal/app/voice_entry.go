package app

import (
	"cdapp-go/internal/kook"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var lockIcon = glyph("M5 10H19V21H5ZM8 10V7A4 4 0 0 1 16 7V10M12 14V17")

type voiceEntry struct {
	ch       kook.Channel
	guild    kook.Guild
	password string
	retry    bool
}

func (a *state) voicePassword() {
	prompt := a.media.passwordDialog
	ui.Dynamic(func() {
		entry := prompt.Get()
		if entry == nil {
			return
		}
		pw := ui.NewSignal("")
		closePrompt := func() { pw.Set(""); prompt.Set(nil) }
		submit := func() {
			if pw.Peek() == "" {
				return
			}
			next := *entry
			next.password = pw.Peek()
			closePrompt()
			a.enterVoice(next)
		}
		ui.Overlay(func() {
			ui.Box().Modal().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex("#05080F").Alpha(.63))).Children(func() {
				ui.Shortcut(0, ui.KeyEscape, closePrompt)
				ui.Column().Style(a.dialogMotion(), s.Width(344), s.Padding(20), s.Gap(12), s.Background(panel), s.Radius(10)).Children(func() {
					title(entry.ch.Name)
					if entry.retry {
						note("频道密码错误，请重新输入")
					}
					ui.TextInput(pw).Password(true).Placeholder("语音频道密码").OnSubmit(submit)
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Spacer()
						ui.Button("取消").OnClick(closePrompt)
						ui.PrimaryButton("加入频道").OnClick(submit)
					})
				})
			})
		})
	})
}
