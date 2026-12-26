package app

import (
	"cdapp-go/internal/kook"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
)

type channelEdit struct {
	guild                        kook.ID
	old, draft                   kook.Channel
	remove                       bool
	label                        string
	permissions, askSync, loaded bool
}

func (a *state) channelMenu(ch kook.Channel) func(*ui.Menu) {
	return func(menu *ui.Menu) {
		guild, me := a.guild.Peek().ID, a.me.Peek().ID
		if guild == "" || a.private.Peek() {
			return
		}
		add := func(label string, old, draft kook.Channel, remove bool) {
			menu.Item(label).OnClick(func() {
				if a.guild.Peek().ID == guild {
					a.channelEdit.Set(&channelEdit{guild: guild, old: old, draft: draft, remove: remove, label: label})
				}
			})
		}
		if (ch.ID == "" || bool(ch.Category)) && a.guildInfo.CanManage(me, kook.Channel{}) {
			add("创建频道", kook.Channel{}, kook.Channel{Parent: ch.ID, Type: 1}, false)
			if ch.ID == "" {
				add("创建分组", kook.Channel{}, kook.Channel{Category: true}, false)
			}
		}
		if ch.ID == "" {
			return
		}
		noun := "频道"
		if ch.Category {
			noun = "分组"
		}
		var rules kook.ChannelRules
		if ch.ChannelRules != nil {
			rules = *ch.ChannelRules
		}
		if a.guildInfo.Permissions(me, rules)&kook.ManageRoles != 0 {
			menu.Item(noun + "权限").OnClick(func() {
				if a.guild.Peek().ID == guild {
					a.channelEdit.Set(&channelEdit{guild: guild, old: ch, label: noun + "权限", permissions: true})
				}
			})
		}
		if a.guildInfo.CanManage(me, ch) {
			add("编辑"+noun, ch, ch, false)
			add("删除"+noun, ch, ch, true)
			menu.Separator()
		}
		menu.Item("复制" + noun + " ID").OnClick(func() { ui.Current().Clipboard().SetText(string(ch.ID)) })
	}
}

func (a *state) channelEditor() {
	ui.Dynamic(func() {
		e := a.channelEdit.Get()
		if e == nil {
			return
		}
		if e.permissions {
			a.permissionEditor(e)
			return
		}
		if e.old.ID != "" && !e.remove && !e.loaded {
			a.loadChannelEdit(e)
			return
		}
		name, topic := ui.NewSignal(e.draft.Name), ui.NewSignal(e.draft.Topic)
		kind, limit := ui.NewSignal(e.draft.Type), ui.NewSignal(strconv.Itoa(e.draft.Limit))
		fields, read := a.channelFields(e, kind, topic, limit)
		busy, failure := ui.NewSignal(false), ui.NewSignal("")
		closePanel := func() {
			if !busy.Peek() {
				a.channelEdit.Set(nil)
			}
		}
		submit := func() {
			if busy.Peek() {
				return
			}
			if a.guild.Peek().ID != e.guild || a.private.Peek() {
				closePanel()
				return
			}
			target := kook.Channel{}
			if e.old.ID != "" {
				for _, ch := range a.guildInfo.Channels {
					if ch.ID == e.old.ID {
						target = ch
						break
					}
				}
				if target.ID == "" || target.Name != e.old.Name {
					failure.Set("频道已变更，请重新打开菜单")
					return
				}
			}
			if !a.guildInfo.CanManage(a.me.Peek().ID, target) {
				failure.Set("没有管理频道的权限")
				return
			}
			draft := e.draft
			draft.Name = strings.TrimSpace(name.Peek())
			draft.Type = kind.Peek()
			draft.Topic = topic.Peek()
			if !e.remove && draft.Type == 2 {
				n, err := strconv.Atoi(strings.TrimSpace(limit.Peek()))
				if err != nil || n < 0 || n > 99 {
					failure.Set("人数上限须在 0 至 99 之间")
					return
				}
				draft.Limit = n
			}
			opt := read(&draft)
			view, me := a.guildInfo, a.me.Peek().ID
			ctx, c := a.directory.ctx, a.account.Peek()
			failure.Set("")
			busy.Set(true)
			async(ctx, func() (kook.Channel, error) {
				if e.remove {
					return kook.Channel{}, c.DeleteChannel(ctx, e.old.ID)
				}
				return c.ConfigureChannel(ctx, e.guild, e.old, draft, opt, view, me)
			}, func(_ kook.Channel, err error) {
				if a.channelEdit.Peek() != e {
					return
				}
				busy.Set(false)
				if err != nil {
					failure.Set(e.label + "失败 " + err.Error())
					if opt.Private {
						a.refreshOccupants(ctx)
					}
					return
				}
				closePanel()
				if e.remove && a.channel.Peek().ID == e.old.ID {
					a.leave()
				}
				if e.old.ID == "" {
					a.filter.Set("")
					if fold := a.collapsed[draft.Parent]; fold != nil {
						fold.Set(false)
					}
				}
				a.refreshOccupants(ctx)
			})
		}
		ui.Overlay(func() {
			ui.Box().Modal().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex("#05080F").Alpha(.63))).Children(func() {
				ui.Shortcut(0, ui.KeyEscape, closePanel)
				ui.Column().Style(a.dialogMotion(), s.Width(446), s.MaxHeight(s.Percent(94)), s.Padding(20), s.Gap(12), s.Background(panel), s.Radius(10)).Children(func() {
					title(e.label)
					label := "保存"
					if e.remove {
						ui.Text("确认删除「" + e.old.Name + "」？此操作无法撤销。").Style(s.TextColor(white))
						label = "确认删除"
					} else {
						if e.old.ID == "" {
							label = "创建"
						}
						ui.ScrollView().Style(s.Shrink(1)).Disabled(busy.Get).Children(func() {
							ui.Column().Style(s.Gap(12), s.PaddingRight(10)).Children(func() {
								if e.old.ID == "" && !e.draft.Category {
									ui.Row().Style(s.Gap(8)).Children(func() {
										for _, opt := range []channelChoice[int]{{1, "文字频道"}, {2, "语音频道"}, {4, "帖子频道"}} {
											a.action(opt.name, func() bool { return kind.Get() == opt.value }, func() { kind.Set(opt.value) })
										}
									})
								}
								note("名称")
								ui.TextInput(name).MaxLength(100).Placeholder("输入名称").OnSubmit(submit).Label("频道名称")
								fields()
							})
						})
					}
					ui.Dynamic(func() {
						if msg := failure.Get(); msg != "" {
							ui.Text(msg).Style(s.TextColor(s.Hex("#EF6067")))
						}
					})
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Spacer()
						ui.Button("取消").Disabled(busy.Get).OnClick(closePanel)
						btn := ui.PrimaryButton(label).Disabled(busy.Get).OnClick(submit)
						if e.remove {
							btn.Style(s.Background(s.Hex("#C93440")))
						}
					})
				})
			})
		})
	})
}
