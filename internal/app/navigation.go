package app

import (
	"cdapp-go/internal/kook"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type destination struct {
	guild   kook.Guild
	channel kook.Channel
}

func (a *state) remember(ch kook.Channel) {
	i := a.position.Peek()
	d := destination{a.guild.Peek(), ch}
	if i >= 0 && a.history[i].channel.ID == ch.ID && a.history[i].guild.ID == d.guild.ID {
		a.history[i] = d
		return
	}
	a.history = append(a.history[:i+1], d)
	if len(a.history) > 100 {
		a.history = a.history[1:]
	}
	a.position.Set(len(a.history) - 1)
	a.forward.Set(false)
}
func (a *state) navigate(delta int) {
	i := a.position.Peek() + delta
	var d destination
	for {
		if i < 0 || i >= len(a.history) {
			return
		}
		d = a.history[i]
		if d.channel.Type != 2 {
			break
		}
		m := a.media
		v := m.voice.Peek()
		if m.room.Guild == d.guild.ID && m.room.Channel == d.channel.ID && v != nil && v.Status == "已连接" && m.access.Peek()&kook.ChannelView != 0 {
			break
		}
		i += delta
	}
	a.position.Set(i)
	a.forward.Set(i < len(a.history)-1)
	a.settings.Set(false)
	if d.guild.ID == "" {
		a.openInbox()
		a.open(d.channel)
		return
	}
	a.people.Set(true)
	if d.guild.ID != a.guild.Peek().ID || a.channels.Peek() == nil {
		a.selectGuildAt(d.guild, d.channel.ID)
		return
	}
	a.open(d.channel)
}
func (a *state) titleNavigation() {
	ui.Row().Style(s.Width(126), s.PaddingX(6), s.Gap(4)).Children(func() {
		tool("后退", glyph("M20 12H4m7-7-7 7 7 7"), nil, func() { a.navigate(-1) }).Style(s.Size(28)).Disabled(func() bool { return a.position.Get() < 1 })
		tool("前进", glyph("M4 12h16m-7-7 7 7-7 7"), nil, func() { a.navigate(1) }).Style(s.Size(28)).Disabled(func() bool { return !a.forward.Get() })
	})
	ui.Spacer()
	ui.Dynamic(func() {
		g := a.guild.Get()
		if a.private.Get() {
			ui.Icon(bubble).Style(s.Size(16), s.MarginRight(6))
			g.Name = "私信"
		} else if g.ID != "" {
			avatar(g.Icon, g.Name, 16)
			ui.Box().Style(s.Width(6))
		}
		ui.Text(g.Name).Style(s.MaxLines(1), s.Ellipsis("…"), s.MaxWidth(300), s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(white))
	})
	ui.Spacer()
}
