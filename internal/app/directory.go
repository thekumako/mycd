package app

import (
	"cdapp-go/internal/kook"
	"context"
	"errors"
	"fmt"
	"slices"
)

type memberRange struct {
	channel kook.ID
	count   int
	session string
}
type directoryState struct {
	ctx                      context.Context
	active                   map[kook.ID]bool
	sub                      memberRange
	updating, again, refresh bool
}

func (a *state) activate(id kook.ID) {
	d, c := &a.directory, a.account.Peek()
	if id == "" || d.ctx == nil || d.active[id] {
		return
	}
	sid := c.Session()
	if sid == "" {
		return
	}
	d.active[id] = true
	ctx := d.ctx
	async(ctx, func() (struct{}, error) { return struct{}{}, c.Activate(ctx, id, sid) }, func(_ struct{}, err error) {
		if c.Session() != sid {
			return
		}
		if err != nil {
			delete(d.active, id)
			a.notice.Set("激活服务器失败 " + err.Error())
		}
	})
}
func (a *state) syncMembers() {
	d, c := &a.directory, a.account.Peek()
	if d.ctx == nil || d.ctx.Err() != nil {
		return
	}
	if d.updating {
		d.again = true
		return
	}
	sid := c.Session()
	if sid == "" {
		return
	}
	old := d.sub
	if old.session != sid {
		old = memberRange{}
	}
	var next memberRange
	ch := a.channel.Peek()
	if ch.Type == 1 && ch.Direct == "" && !a.private.Peek() && a.people.Peek() {
		if users := a.members.Peek(); users != nil && len(*users) > 0 && a.messageAccess(ch)&kook.ChannelView != 0 {
			next = memberRange{ch.ID, len(*users), sid}
		}
	}
	if old == next {
		return
	}
	ctx := d.ctx
	d.updating = true
	async(ctx, func() (memberRange, error) {
		if old.channel != "" && old.channel != next.channel {
			if err := c.SubscribeMembers(ctx, old.channel, 0, sid); err != nil && !errors.Is(err, kook.ErrForbidden) {
				return old, fmt.Errorf("取消频道 %s 的订阅失败 %w", old.channel, err)
			}
			old = memberRange{}
		}
		if next.channel != "" {
			if err := c.SubscribeMembers(ctx, next.channel, next.count, sid); err != nil {
				return old, err
			}
		}
		return next, nil
	}, func(actual memberRange, err error) {
		d.updating = false
		d.sub = actual
		if err != nil && sid == c.Session() {
			if errors.Is(err, kook.ErrForbidden) {
				if a.channel.Peek().ID == next.channel && a.people.Peek() {
					a.notice.Set("没有订阅此频道成员动态的权限")
				}
			} else {
				a.notice.Set(fmt.Sprintf("更新成员订阅失败 %v", err))
			}
		}
		if d.again {
			d.again = false
			a.syncMembers()
		}
	})
}
func (a *state) refreshMembers() {
	if a.room == nil || a.private.Peek() || !a.people.Peek() {
		return
	}
	if a.memberBusy {
		a.directory.refresh = true
		return
	}
	a.members.Set(nil)
	a.loadMembers()
}
func (a *state) directoryEvent(e kook.DirectoryEvent) {
	if e.Folders != nil {
		if gs := a.guilds.Peek(); gs != nil && !a.rail.busy.Peek() {
			a.applyFolders(e.Folders, *gs)
		}
		return
	}
	m := a.media
	if e.Access && e.Guild == m.room.Guild && (e.RoleUser == "" || e.RoleUser == a.me.Peek().ID) {
		if v := m.voice.Peek(); v != nil && v.Status == "已连接" {
			a.loadVoiceAccess(m.voiceCtx, m.room)
		}
	}
	if e.Access {
		for key := range a.profiles {
			if key.guild == e.Guild && (e.RoleUser == "" || key.user == e.RoleUser) {
				delete(a.profiles, key)
			}
		}
	}
	if e.Guild != "" && e.Guild != a.guild.Peek().ID || e.Channel != "" && e.Channel != a.channel.Peek().ID {
		return
	}
	if e.Channels || e.Access && (e.RoleUser == "" || e.RoleUser == a.me.Peek().ID) {
		a.refreshOccupants(a.directory.ctx)
	}
	if e.Refresh {
		a.refreshMembers()
		return
	}
	current := a.members.Peek()
	if current == nil {
		return
	}
	index := map[kook.ID]int{}
	for i, u := range *current {
		index[u.ID] = i
	}
	var users []kook.User
	for _, patch := range e.Changes {
		if i, ok := index[patch.ID]; ok {
			if users == nil {
				users = slices.Clone(*current)
			}
			if err := patch.Apply(&users[i]); err != nil {
				a.notice.Set(fmt.Sprintf("更新成员 %s 的活动失败 %v", patch.ID, err))
				continue
			}
			delete(a.profiles, profileKey{a.account.Peek(), a.guild.Peek().ID, patch.ID})
		}
	}
	if users != nil {
		a.members.Set(&users)
	}
}
