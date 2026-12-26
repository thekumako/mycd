package app

import (
	"cdapp-go/internal/kook"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) audienceUser(id kook.ID) kook.User {
	m := a.media
	user := kook.User{ID: id, Online: true}
	merge := func(name, avatar string) {
		if user.Username == "" && name != "" && name != string(id) && name != "未知用户" {
			user.Username = name
		}
		if user.Avatar == "" {
			user.Avatar = avatar
		}
	}
	if v := m.voice.Peek(); v != nil {
		if v.Me == id {
			me := a.me.Peek()
			merge(me.Name(), me.Avatar)
		}
		for _, p := range v.Peers {
			if p.Key() == id {
				merge(p.DisplayName, p.Avatar)
				merge(p.Username, p.Avatar)
				break
			}
		}
	}
	if o := m.roomLive.Peek(); o != nil {
		for _, u := range (*o)[m.room.Channel] {
			if u.ID == id {
				merge(u.Nickname, u.Avatar)
				merge(u.Username, u.Avatar)
				break
			}
		}
	}
	if users := a.members.Peek(); users != nil && a.guild.Peek().ID == m.room.Guild {
		for _, u := range *users {
			if u.ID == id {
				merge(u.Nickname, u.Avatar)
				merge(u.Username, u.Avatar)
				user.Bot = u.Bot
				user.System = u.System
				break
			}
		}
	}
	if user.Username == "" {
		user.Username = "用户 " + string(id)
	}
	return user
}

func audienceCount(n int, limit uint32) string {
	if limit > 0 {
		return fmt.Sprintf("%d/%d", n, limit)
	}
	return fmt.Sprint(n)
}

func (a *state) audienceList(l *lane) {
	ui.Dynamic(func() {
		ids := l.audience.Get()
		if ids == nil {
			return
		}
		if len(*ids) == 0 {
			note("暂无观众")
			return
		}
		m := a.media
		host := m.room.Me
		if l == &m.watch {
			host = m.watching
		}
		var limit uint32
		if o := m.roomLive.Get(); o != nil {
			for _, u := range (*o)[m.room.Channel] {
				if u.ID == host {
					limit = u.Live.Limit
					break
				}
			}
		}
		note("正在观看  " + audienceCount(len(*ids), limit))
		ui.ScrollView().Style(s.Height(float32(min(4, len(*ids)) * 32))).Children(func() {
			ui.Column().Children(func() {
				for _, id := range *ids {
					u := a.audienceUser(id)
					open := ui.NewSignal(false)
					row := ui.Row().Label(u.Name()).Style(s.Height(32), s.Gap(7), s.PaddingX(5), s.Radius(5), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover))).OnClick(func() { toggle(open) })
					row.Children(func() {
						avatar(u.Avatar, u.Name(), 22)
						ui.Text(u.Name()).Style(s.Grow(1), s.Width(0), s.MaxLines(1), s.Ellipsis("…"))
						if id == a.me.Peek().ID {
							note("你")
						}
					})
					a.profile(row, open, u)
					a.memberActions(row, u)
				}
			})
		})
	})
}
