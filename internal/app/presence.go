package app

import (
	"cdapp-go/internal/kook"
	"context"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"maps"
	"slices"
	"time"
)

func (a *state) setOccupants(list []kook.Channel) {
	o := kook.Occupancy(list)
	for _, e := range a.pendingVoice {
		o.Apply(e)
	}
	a.pendingVoice = nil
	a.occupants.Set(&o)
	if a.media.room.Guild == a.guild.Peek().ID {
		a.media.roomLive.Set(&o)
	}
}
func (m *mediaUI) stopWatching() {
	m.nextWatch = ""
	if m.watch.stop != nil {
		m.watch.stop()
	}
}
func (a *state) canWatch(id kook.ID) bool {
	m := a.media
	v := m.voice.Peek()
	if v == nil || v.Status != "已连接" || id == "" || m.nextRoom != nil {
		return false
	}
	if id == v.Me {
		return m.send.status.Peek() == "正在共享" && m.send.stop != nil
	}
	peers := m.roomLive.Peek()
	if peers == nil && m.room.Guild == a.guild.Peek().ID {
		peers = a.occupants.Peek()
	}
	if peers == nil {
		return false
	}
	for _, u := range (*peers)[m.room.Channel] {
		if u.ID == id && u.Live.On {
			for _, p := range v.Peers {
				if p.Key() == id {
					return true
				}
			}
		}
	}
	return false
}
func (a *state) presence(e kook.VoiceEvent) {
	if e.Type == "move_to_channel" {
		m := a.media
		if m.stop == nil || m.voiceCtx.Err() != nil || m.room.Channel != e.Body.From || m.room.Channel == e.Body.ID {
			return
		}
		if list := a.channels.Peek(); list != nil && a.guild.Peek().ID == m.room.Guild {
			for _, ch := range *list {
				if ch.ID == e.Body.ID && ch.Type == 2 && !bool(ch.Category) {
					a.joinVoice(ch)
					return
				}
			}
		}
		ctx, c, g := m.voiceCtx, a.account.Peek(), m.guild
		async(ctx, func() (kook.GuildView, error) { return c.GuildView(ctx, g.ID) }, func(view kook.GuildView, err error) {
			if err != nil {
				a.notice.Set(err.Error())
				return
			}
			for _, ch := range view.Channels {
				if ch.ID == e.Body.ID && ch.Type == 2 && !bool(ch.Category) {
					a.enterVoice(voiceEntry{ch: ch, guild: g})
					return
				}
			}
			a.notice.Set("无法访问目标语音频道")
		})
		return
	}
	m := a.media
	if m.voice.Peek() != nil {
		if e.Body.Channel.ID == m.room.Channel {
			if (e.Type == "exited_channel" && e.Body.ID == m.watching) || (e.Type == "live_status_changed" && e.Body.User.ID == m.watching && !e.Body.User.Live.On) {
				if m.watch.stop != nil {
					m.watch.stop()
				}
			}
		}
		if e.Body.Channel.ID == m.room.Channel && (a.guild.Peek().ID != m.room.Guild || a.loadingVoice) {
			room := m.roomLive.Peek()
			if room == nil {
				room = &kook.Occupants{m.room.Channel: nil}
			}
			if updated := room.Updated(e); updated != nil {
				m.roomLive.Set(updated)
			}
		}
	}
	if e.Body.Channel.Guild != "" && e.Body.Channel.Guild != a.guild.Peek().ID {
		return
	}
	if a.loadingVoice {
		a.pendingVoice = append(a.pendingVoice, e)
		return
	}
	if current := a.occupants.Peek(); current != nil {
		if updated := current.Updated(e); updated != nil {
			if m.room.Guild == a.guild.Peek().ID {
				m.roomLive.Set(updated)
			}
			a.occupants.Set(updated)
		}
	}
}

// 网关断线或跨服时可能漏掉开播通知。只比对当前语音房，查询期间收到的推送优先。
func (a *state) syncRoomLive(ctx context.Context, c *kook.Client, room kook.Room) {
	m := a.media
	delay := 12 * time.Second
	var refresh func()
	later := func() {
		time.AfterFunc(delay, func() {
			if ctx.Err() == nil {
				mygo.RunOnMain(refresh)
			}
		})
	}
	refresh = func() {
		if ctx.Err() != nil {
			return
		}
		v := m.voice.Peek()
		if v == nil || v.Status != "已连接" || len(v.Peers) == 0 {
			later()
			return
		}
		before := m.roomLive.Peek()
		async(ctx, func() (kook.GuildView, error) { return c.GuildView(ctx, room.Guild) }, func(view kook.GuildView, err error) {
			defer later()
			if err != nil {
				if delay == 12*time.Second {
					a.notice.Set("核对语音频道共享状态失败 " + err.Error())
				}
				delay = min(time.Minute, 2*delay)
				return
			}
			delay = 12 * time.Second
			if m.roomLive.Peek() != before || a.loadingVoice && a.guild.Peek().ID == room.Guild {
				return
			}
			for _, ch := range view.Channels {
				if ch.ID != room.Channel || ch.Users == nil {
					continue
				}
				list := kook.Occupancy([]kook.Channel{ch})[room.Channel]
				next := kook.Occupants{}
				if before != nil {
					if slices.Equal((*before)[room.Channel], list) {
						return
					}
					next = maps.Clone(*before)
				}
				next[room.Channel] = list
				m.roomLive.Set(&next)
				if a.guild.Peek().ID == room.Guild {
					a.occupants.Set(&next)
				}
				if m.watch.stop != nil && m.watching != room.Me && !a.canWatch(m.watching) {
					m.watch.stop()
				}
				return
			}
		})
	}
	refresh()
}
func (a *state) refreshOccupants(ctx context.Context) {
	g, c := a.guild.Peek(), a.account.Peek()
	if a.loadingVoice {
		a.refreshAgain = true
		return
	}
	if g.ID == "" {
		return
	}
	a.loadingVoice = true
	move := a.sorted
	async(ctx, func() (kook.GuildView, error) { return c.GuildView(ctx, g.ID) }, func(view kook.GuildView, err error) {
		if a.guild.Peek() != g {
			return
		}
		a.loadingVoice = false
		if a.refreshAgain {
			a.refreshAgain = false
			defer a.refreshOccupants(ctx)
		}
		if err != nil {
			if move != nil {
				a.sorted, a.sorting = nil, nil
			}
			pending := a.pendingVoice
			a.pendingVoice = nil
			for _, e := range pending {
				a.presence(e)
			}
			a.notice.Set(err.Error())
			return
		}
		for _, ch := range view.Channels {
			if a.collapsed[ch.ID] == nil {
				a.collapsed[ch.ID] = ui.NewSignal(false)
			}
		}
		a.guildInfo = view
		current := a.channel.Peek()
		revoked := current.Type == 1 && current.Direct == ""
		for _, ch := range view.Channels {
			if current.ID == ch.ID {
				if revoked {
					revoked = !a.canReadText(ch)
				}
				if !revoked && (current.Name != ch.Name || current.Parent != ch.Parent) {
					current.Parent, current.Name = ch.Parent, ch.Name
					a.channel.Set(current)
				}
			}
			if ch.ID == a.media.room.Channel {
				a.media.name.Set(ch.Name)
			}
		}
		if revoked {
			a.leave()
			a.notice.Set("该文字频道已不可访问")
		}
		a.owner = view.Owner
		a.roles.Set(&view.Roles)
		a.channels.Set(&view.Channels)
		a.setOccupants(view.Channels)
		if move != nil {
			a.finishSort(move)
		}
	})
}
