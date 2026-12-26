package app

import (
	"cdapp-go/internal/kook"
	"context"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"time"
)

type profileKey struct {
	account     *kook.Client
	guild, user kook.ID
}
type cachedProfile struct {
	at   time.Time
	info kook.Profile
}

func (a *state) canDM(u kook.User) bool {
	if u.ID == "" || u.ID == a.me.Peek().ID || u.ID == a.channel.Peek().Direct || u.Bot || u.System {
		return false
	}
	if list := a.members.Peek(); list != nil {
		for _, m := range *list {
			if m.ID == u.ID && (m.Bot || m.System) {
				return false
			}
		}
	}
	p := a.profiles[profileKey{a.account.Peek(), a.guild.Peek().ID, u.ID}].info
	return !bool(p.Bot) && !bool(p.System) && p.Status != "10"
}
func (a *state) profileAnchor(u kook.User, draw func()) {
	if u.ID == "" {
		draw()
		return
	}
	ui.DynamicOn(func() bool {
		_, ok := a.voicePeer(u.ID)
		return ok && u.ID != a.media.room.Me
	}, func(peer bool) {
		open := ui.NewSignal(false)
		btn := ui.Box().Style(s.Cursor(s.CursorPointer)).OnClick(func() { toggle(open) }).Children(draw)
		if peer {
			a.memberContext(btn, u)
		}
		a.profile(btn, open, u)
	})
}
func (a *state) profile(btn ui.Element, open *ui.Signal[bool], seed kook.User) {
	ui.Popover(btn, open, func(box ui.Element) {
		key := profileKey{a.account.Peek(), a.guild.Peek().ID, seed.ID}
		current := ui.NewSignal(&kook.Profile{User: seed})
		failure := ui.NewSignal("")
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		load := func() {
			failure.Set("")
			async(ctx, func() (kook.Profile, error) { return key.account.Profile(ctx, key.user, key.guild) }, func(p kook.Profile, err error) {
				if err != nil {
					failure.Set(err.Error())
					return
				}
				for k, v := range a.profiles {
					if time.Since(v.at) > 30*time.Second {
						delete(a.profiles, k)
					}
				}
				a.profiles[key] = cachedProfile{time.Now(), p}
				current.Set(&p)
			})
		}
		if hit, ok := a.profiles[key]; ok && time.Since(hit.at) < 30*time.Second {
			current.Set(&hit.info)
		} else {
			load()
		}
		box.Style(s.Width(256), s.Padding(14), s.Gap(8), s.Background(panel))
		ui.Dynamic(func() {
			p := current.Get()
			u := p.User
			avatar(u.Avatar, u.Name(), 60)
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(u.Name()).Style(s.MaxLines(1), s.Ellipsis("…"), s.FontWeight(s.Bold), s.FontSize(17), s.TextColor(nameColor(u, false)))
				if key.guild != "" && a.owner == u.ID {
					pill("服主")
				}
				badge(u)
				if p.Status == "10" {
					pill("已注销")
				}
			})
			sub := ""
			if u.Username != u.Name() {
				sub = u.Username
			}
			if p.Number != "" {
				sub += " #" + string(p.Number)
			}
			if sub != "" {
				note(sub)
			}
			if u.Online {
				if u.OS == "ios" || u.OS == "android" {
					note("手机在线")
				} else {
					note("在线")
				}
				if !p.Game.Hidden && p.Game.Name != "" {
					note(p.Game.Name + " " + p.Game.Desc)
				} else if p.Music.Name != "" {
					note(p.Music.Name + " " + p.Music.Singer)
				}
			} else {
				note("离线")
			}
			if p.Desc != "" {
				ui.Column().Style(s.Width(s.Fill), s.MaxHeight(124), s.Overflow(s.Scroll)).Children(func() {
					a.richText(p.Desc, richOptions{profile: true})
				})
			}
			inGuild := key.guild != "" && (p.Member == nil || *p.Member)
			if roles := a.roles.Get(); roles != nil && inGuild {
				ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
					for _, r := range *roles {
						if r.ID != "0" && slices.Contains(u.Roles, r.ID) {
							pill(r.Name)
						}
					}
				})
			}
			if p.Duration != "" {
				note(p.Duration)
			}
			if inGuild && p.JoinedAt > 0 {
				note("加入服务器于 " + time.UnixMilli(p.JoinedAt).Local().Format("2006年1月2日"))
			}
			if a.canDM(u) {
				ui.PrimaryButton("发送私信").OnClick(func() { open.Set(false); a.openDirect(u.ID, u.Name()) })
			}
			ui.Button("复制用户 ID").OnClick(func() { ui.Current().Clipboard().SetText(string(u.ID)); open.Set(false) })
		})
		ui.Dynamic(func() {
			if err := failure.Get(); err != "" {
				note(err)
				ui.Button("重新加载资料").OnClick(load)
			}
		})
	})
}
