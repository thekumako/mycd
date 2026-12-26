package app

import (
	"cdapp-go/internal/kook"
	"context"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
)

type permissionEditor struct {
	a                *state
	e                *channelEdit
	ctx              context.Context
	c                *kook.Client
	me               kook.ID
	base, draft      *ui.Signal[*kook.ChannelRules]
	selected         *ui.Signal[int]
	busy, adding     *ui.Signal[bool]
	failure, confirm *ui.Signal[string]
}

func (a *state) permissionEditor(e *channelEdit) {
	ctx, cancel := context.WithCancel(a.directory.ctx)
	ui.OnCleanup(cancel)
	p := &permissionEditor{a: a, e: e, ctx: ctx, c: a.account.Peek(), me: a.me.Peek().ID, base: ui.NewSignal[*kook.ChannelRules](nil), draft: ui.NewSignal[*kook.ChannelRules](nil), selected: ui.NewSignal(0), busy: ui.NewSignal(false), adding: ui.NewSignal(false), failure: ui.NewSignal(""), confirm: ui.NewSignal("")}
	p.run("加载", kook.PermissionRule{})
	ui.Overlay(func() {
		ui.Box().Modal().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex("#05080F").Alpha(.63))).Children(func() {
			ui.Shortcut(0, ui.KeyEscape, p.close)
			ui.Column().Style(a.dialogMotion(), s.Width(s.Fill), s.MaxWidth(742), s.Height(s.Fill), s.MaxHeight(578), s.Padding(18), s.Gap(12), s.Background(panel), s.Radius(12)).Children(func() {
				ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					title(e.label)
					ui.Text(e.old.Name).Style(s.Grow(1), s.Width(0), s.MaxLines(1), s.Ellipsis("…"), s.TextColor(soft))
					if e.old.Parent != "" && e.old.Parent != "0" {
						ui.Dynamic(func() {
							if r := p.base.Get(); r != nil {
								if r.Sync {
									note("已同步分组权限")
								} else {
									ui.Button("同步分组权限").Disabled(p.locked).OnClick(func() { p.confirm.Set("同步") })
								}
							}
						})
					}
					tool("关闭权限设置", closeIcon, nil, p.close)
				})
				ui.Row().Style(s.Grow(1), s.Height(0), s.Align(s.Stretch), s.Gap(16)).Children(func() {
					ui.Column().Style(s.Width(206), s.Gap(6), s.Padding(8), s.Background(ink), s.Radius(8)).Children(p.targets)
					ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(6)).Children(func() {
						ui.Dynamic(func() {
							if p.base.Get() == nil {
								if p.busy.Get() {
									note("正在读取权限")
								} else {
									ui.Button("重新加载").OnClick(func() { p.run("加载", kook.PermissionRule{}) })
								}
								return
							}
							p.matrix()
						})
					})
				})
				ui.Dynamic(func() {
					if msg := p.failure.Get(); msg != "" {
						ui.Text(msg).Style(s.TextColor(s.Hex("#EF6067")))
					}
				})
				p.footer()
			})
		})
	})
}

func (p *permissionEditor) dirty() bool {
	b, d := p.base.Get(), p.draft.Get()
	return b != nil && d != nil && (!slices.Equal(b.Roles, d.Roles) || !slices.Equal(b.Users, d.Users))
}
func (p *permissionEditor) locked() bool { return p.busy.Get() || p.confirm.Get() != "" || p.dirty() }
func (p *permissionEditor) close() {
	if p.busy.Peek() && p.base.Peek() != nil {
		return
	}
	if p.confirm.Peek() != "" {
		p.confirm.Set("")
		return
	}
	if p.dirty() {
		p.confirm.Set("放弃")
		return
	}
	p.a.channelEdit.Set(nil)
}

func (p *permissionEditor) run(action string, t kook.PermissionRule) {
	if p.busy.Peek() {
		return
	}
	p.busy.Set(true)
	p.failure.Set("")
	p.confirm.Set("")
	v, ch := p.a.guildInfo, p.e.old
	b, d := p.base.Peek(), p.draft.Peek()
	async(p.ctx, func() (kook.ChannelRules, error) {
		switch action {
		case "加载":
			return p.c.Rules(p.ctx, ch.ID)
		case "保存":
			return p.c.SaveRules(p.ctx, v, p.me, ch.ID, *b, *d)
		case "同步":
			return p.c.SyncRules(p.ctx, v, p.me, ch, *b)
		case "移除", "添加":
			return p.c.ChangeTarget(p.ctx, v, p.me, ch.ID, *b, t, action == "移除")
		}
		return kook.ChannelRules{}, fmt.Errorf("未知权限操作 %s", action)
	}, func(r kook.ChannelRules, err error) {
		p.busy.Set(false)
		if err != nil {
			p.failure.Set(err.Error())
			if action == "保存" {
				p.base.Set(&r)
				p.a.refreshOccupants(p.a.directory.ctx)
			}
			return
		}
		if action != "保存" {
			p.base.Set(nil)
			p.adding.Set(false)
			p.selected.Set(0)
		}
		p.draft.Set(&r)
		if action == "添加" {
			p.selected.Set(r.Index(t))
		}
		p.base.Set(&r)
		if action == "加载" && p.e.askSync {
			p.e.askSync = false
			if !r.Sync {
				p.confirm.Set("同步")
			}
		}
		if action != "加载" {
			p.a.refreshOccupants(p.a.directory.ctx)
		}
	})
}

func (p *permissionEditor) name(t kook.PermissionRule) string {
	if t.Role == "0" {
		return "全体成员"
	}
	if t.Role != "" {
		for _, role := range p.a.guildInfo.Roles {
			if role.ID == t.Role {
				return role.Name
			}
		}
		return "角色 " + string(t.Role)
	}
	if t.User.Nickname != "" {
		return t.User.Nickname
	}
	if t.User.Username != "" {
		return t.User.Username
	}
	return "成员 " + string(t.UserID)
}

func (p *permissionEditor) targets() {
	ui.Dynamic(func() {
		b := p.base.Get()
		if b == nil {
			return
		}
		if p.adding.Get() {
			p.addPanel(*b)
			return
		}
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			note("角色和成员")
			ui.Spacer()
			ui.Button("添加").Disabled(p.locked).OnClick(func() { p.adding.Set(true) })
		})
		ui.ScrollView().Style(s.Height(0), s.Grow(1)).Children(func() {
			ui.Column().Style(s.Gap(3)).Children(func() {
				for i, t := range b.All() {
					if i == len(b.Roles) {
						note("成员")
					}
					p.a.action(p.name(t), func() bool { return p.selected.Get() == i }, func() { p.selected.Set(i) }).Disabled(func() bool { return p.busy.Get() || p.confirm.Get() != "" }).Children(func() {
						ui.Spacer()
						ui.Dynamic(func() {
							if d := p.draft.Get(); d.At(i) != t {
								ui.Text("*").Style(s.TextColor(blue))
							}
						})
					})
				}
			})
		})
	})
}

func (p *permissionEditor) addPanel(b kook.ChannelRules) {
	query := ui.NewSignal("")
	found := ui.NewSignal[*[]kook.User](nil)
	searching := ui.NewSignal(false)
	page := 1
	var term string
	search := func(n int) {
		if searching.Peek() {
			return
		}
		term = query.Peek()
		searching.Set(true)
		p.failure.Set("")
		async(p.ctx, func() ([]kook.User, error) { return p.c.PermissionMembers(p.ctx, p.e.guild, term, n) }, func(users []kook.User, err error) {
			searching.Set(false)
			if err != nil {
				p.failure.Set(err.Error())
				return
			}
			page = n
			found.Set(&users)
		})
	}
	ui.Button("返回权限列表").OnClick(func() { p.adding.Set(false) })
	ui.TextInput(query).Placeholder("搜索角色或成员").OnSubmit(func() { search(1) })
	ui.Button("搜索服务器成员").OnClick(func() { search(1) }).Disabled(searching.Get)
	ui.ScrollView().Style(s.Grow(1), s.Height(0)).Children(func() {
		ui.Dynamic(func() {
			q := strings.ToLower(strings.TrimSpace(query.Get()))
			ui.Column().Style(s.Gap(4)).Children(func() {
				show := func(t kook.PermissionRule) {
					if b.Index(t) >= 0 {
						return
					}
					p.a.action(p.name(t), nil, func() { p.run("添加", t) }).Disabled(p.locked)
				}
				note("角色")
				for _, r := range p.a.guildInfo.Roles {
					if strings.Contains(strings.ToLower(r.Name), q) {
						show(kook.PermissionRule{Role: r.ID})
					}
				}
				note("成员")
				users := p.a.members.Peek()
				remote := found.Get()
				if remote != nil && query.Get() == term {
					users = remote
				}
				if users != nil {
					for _, u := range *users {
						if users != remote && !strings.Contains(strings.ToLower(u.Name()+" "+u.Username+" "+string(u.ID)), q) {
							continue
						}
						t := kook.PermissionRule{UserID: u.ID}
						t.User.Nickname = u.Nickname
						t.User.Username = u.Username
						show(t)
					}
				}
				if remote != nil && users == remote {
					if len(*remote) == 0 {
						note("没有匹配的成员")
					}
					if page > 1 {
						ui.Button("上一页").OnClick(func() { search(page - 1) }).Disabled(searching.Get)
					}
					if len(*remote) == 20 {
						ui.Button("下一页").OnClick(func() { search(page + 1) }).Disabled(searching.Get)
					}
				}
			})
		})
	})
}

func (p *permissionEditor) matrix() {
	ch := p.e.old
	access := p.a.guildInfo.Permissions(p.me, *p.base.Peek())
	ui.Row().Style(s.Align(s.Center), s.Height(32)).Children(func() {
		ui.Dynamic(func() {
			t := p.base.Get().At(p.selected.Get())
			ui.Text(p.name(t)).Style(s.Grow(1), s.Width(0), s.MaxLines(1), s.Ellipsis("…"), s.FontWeight(s.Bold))
			if t.Role != "0" {
				ui.Button("移除权限项").Disabled(p.locked).OnClick(func() { p.confirm.Set("移除") })
			}
		})
	})
	ui.ScrollView().Style(s.Grow(1), s.Height(0)).Children(func() {
		ui.Column().Style(s.Gap(3), s.PaddingRight(12)).Children(func() {
			group := func(name string, bits []int) {
				ui.Text(name).Style(s.MarginTop(10), s.TextColor(soft), s.FontSize(13))
				for _, bit := range bits {
					p.permissionRow(bit, access)
				}
			}
			group("通用权限", []int{3, 5, 10, 11})
			group("文字权限", []int{12, 13, 14, 17, 18})
			if ch.Category || ch.Type == 4 {
				group("帖子权限", []int{29})
			}
			if ch.Category || ch.Type == 2 {
				group("语音权限", []int{15, 16, 20, 22, 23, 24, 25, 27, 28, 30, 31})
			}
		})
	})
}

var permissionNames = [...]string{3: "创建服务器邀请", 5: "频道管理", 10: "管理角色权限", 11: "查看文字与语音频道", 12: "发布消息", 13: "管理消息", 14: "上传文件", 15: "语音连接", 16: "语音管理", 17: "提及全体成员", 18: "添加反应", 20: "被动连接语音频道", 22: "使用自由麦", 23: "说话", 24: "服务器静音", 25: "服务器闭麦", 27: "播放伴奏", 28: "屏幕分享", 29: "回复帖子", 30: "开启录音", 31: "发起组队"}

func (p *permissionEditor) permissionRow(bit int, access kook.VoiceAccess) {
	mask := kook.VoiceAccess(1) << bit
	name := permissionNames[bit]
	ui.Row().Style(s.Height(34), s.Align(s.Center), s.Gap(3)).Children(func() {
		ui.Text(name).Style(s.Width(0), s.Grow(1), s.MaxLines(1), s.Ellipsis("…"))
		for i, label := range []string{"拒绝", "继承", "允许"} {
			selected := func() bool {
				t := p.draft.Get().At(p.selected.Get())
				if t.Deny&mask != 0 {
					return i == 0
				}
				if t.Allow&mask != 0 {
					return i == 2
				}
				return i == 1
			}
			color := func() s.Color {
				if !selected() {
					return ink
				}
				if i == 0 {
					return s.Hex("#B73540")
				}
				if i == 2 {
					return s.Hex("#197748")
				}
				return active
			}
			ui.Box().Label(label+name).Style(s.Width(54), s.Height(28), s.Radius(5), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Background(color), s.Hover(s.BorderWidth(1), s.BorderColor(soft))).Disabled(func() bool {
				return p.busy.Get() || p.confirm.Get() != "" || access&mask == 0 || bit == 20 && p.draft.Get().At(p.selected.Get()).Allow&(1<<15) != 0
			}).OnClick(func() {
				d := p.draft.Peek()
				t := d.At(p.selected.Peek())
				t.Allow &^= mask
				t.Deny &^= mask
				if i == 0 {
					t.Deny |= mask
				} else if i == 2 {
					t.Allow |= mask
				}
				next := d.With(t, false)
				if p.a.guildInfo.Permissions(p.me, next)&kook.ManageRoles == 0 {
					p.failure.Set("不可移除自己的权限管理能力")
					return
				}
				p.failure.Set("")
				p.draft.Set(&next)
			}).Children(func() {
				ui.Text(label).Style(s.FontSize(13), s.TextColor(func() s.Color {
					if selected() && i != 1 {
						return s.Hex("#FFFFFF")
					}
					if selected() {
						return white
					}
					return soft
				}))
			})
		}
	})
}

func (p *permissionEditor) footer() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Dynamic(func() {
			action := p.confirm.Get()
			if action != "" {
				msg := map[string]string{"放弃": "放弃所有未保存的修改？", "移除": "移除该对象的频道权限设置？", "同步": "用分组权限覆盖本频道的权限设置？"}[action]
				ui.Text(msg).Style(s.Grow(1), s.Width(0))
				ui.Button("取消").OnClick(func() { p.confirm.Set("") })
				ui.PrimaryButton("确认" + action).OnClick(func() {
					if action == "放弃" {
						p.a.channelEdit.Set(nil)
						return
					}
					p.run(action, p.base.Peek().At(p.selected.Peek()))
				})
				return
			}
			if p.busy.Get() {
				note("处理中…")
			} else if p.dirty() {
				note("有未保存的修改")
			}
			ui.Spacer()
			ui.Button("关闭").OnClick(p.close)
			ui.PrimaryButton("保存权限").Disabled(func() bool { return p.busy.Get() || !p.dirty() }).OnClick(func() { p.run("保存", kook.PermissionRule{}) })
		})
	})
}
