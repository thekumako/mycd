package app

import (
	"cdapp-go/internal/kook"
	"context"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

type channelChoice[T comparable] struct {
	value T
	name  string
}

var slowOptions = []channelChoice[int]{
	{0, "关闭"}, {5000, "5 秒"}, {10000, "10 秒"}, {15000, "15 秒"}, {30000, "30 秒"},
	{60000, "1 分钟"}, {120000, "2 分钟"}, {300000, "5 分钟"}, {600000, "10 分钟"}, {900000, "15 分钟"}, {1800000, "30 分钟"}, {3600000, "1 小时"}, {7200000, "2 小时"}, {21600000, "6 小时"},
}

func channelSelect[T comparable](title string, value *ui.Signal[T], choices []channelChoice[T]) {
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		note(title)
		ui.Spacer()
		ui.Row().Label(title).Style(s.Width(188), s.Height(32), s.Radius(6), s.Background(ink), s.PaddingX(10), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover))).Menu(func(m *ui.Menu) {
			for _, opt := range choices {
				m.Item(opt.name).Checked(opt.value == value.Peek()).OnClick(func() { value.Set(opt.value) })
			}
		}).Children(func() {
			ui.Text(func() string {
				v := value.Get()
				for _, opt := range choices {
					if opt.value == v {
						return opt.name
					}
				}
				return fmt.Sprint(v)
			}).Style(s.Width(0), s.Grow(1), s.MaxLines(1), s.Ellipsis("…"))
			ui.Icon(nextImage).Style(s.Size(13), s.TextColor(soft))
		})
	})
}

func (a *state) loadChannelEdit(e *channelEdit) {
	ctx, cancel := context.WithCancel(a.directory.ctx)
	ui.OnCleanup(cancel)
	failure := ui.NewSignal("")
	c := a.account.Peek()
	load := func() {
		failure.Set("")
		async(ctx, func() (kook.Channel, error) { return c.ChannelDetail(ctx, e.old.ID) }, func(ch kook.Channel, err error) {
			if a.channelEdit.Peek() != e {
				return
			}
			if err != nil {
				failure.Set(err.Error())
				return
			}
			next := *e
			next.loaded = true
			next.old, next.draft = ch, ch
			a.channelEdit.Set(&next)
		})
	}
	load()
	ui.Overlay(func() {
		ui.Box().Modal().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex("#05080F").Alpha(.63))).Children(func() {
			closeDialog := func() { a.channelEdit.Set(nil) }
			ui.Shortcut(0, ui.KeyEscape, closeDialog)
			ui.Column().Style(s.Width(360), s.Padding(18), s.Gap(12), s.Background(panel), s.Radius(10)).Children(func() {
				title(e.label)
				ui.Dynamic(func() {
					if msg := failure.Get(); msg != "" {
						note(msg)
						ui.Button("重新加载").OnClick(load)
					} else {
						note("正在读取频道设置…")
					}
				})
				ui.Button("取消").OnClick(closeDialog)
			})
		})
	})
}

func (a *state) channelFields(e *channelEdit, kind *ui.Signal[int], topic, limit *ui.Signal[string]) (func(), func(*kook.Channel) kook.ChannelOptions) {
	ch := e.draft
	create := e.old.ID == ""
	parent := ui.NewSignal(groupID(ch.Parent))
	groups := []channelChoice[kook.ID]{{"0", "未分组"}}
	for _, g := range a.guildInfo.Channels {
		if g.Category {
			groups = append(groups, channelChoice[kook.ID]{g.ID, g.Name})
		}
	}
	slow, reply := ui.NewSignal(ch.Slow), ui.NewSignal(ch.ReplySlow)
	layout, order := ui.NewSignal(max(1, ch.Layout)), ui.NewSignal(max(1, ch.SortOrder))
	quality := ui.NewSignal(ch.Quality)
	if ch.Quality == "" {
		quality.Set("2")
	}
	pw, clearPW, reveal := ui.NewSignal(""), ui.NewSignal(false), ui.NewSignal(false)
	private := ui.NewSignal(false)
	roles := a.guildInfo.Roles
	selected := make(map[kook.ID]*ui.Signal[bool])
	for _, r := range roles {
		if r.ID != "0" {
			selected[r.ID] = ui.NewSignal(false)
		}
	}
	show := func() {
		if ch.Category {
			return
		}
		channelSelect("所属分组", parent, groups)
		ui.Dynamic(func() {
			k := kind.Get()
			if k == 1 || k == 4 {
				note("频道简介")
				ui.TextInput(topic).MaxLength(500).Placeholder("选填")
			}
			if !create {
				label := "慢速模式"
				if k == 4 {
					label = "发帖慢速模式"
				}
				channelSelect(label, slow, slowOptions)
			}
			if k == 4 {
				if !create {
					channelSelect("回复慢速模式", reply, slowOptions)
				}
				channelSelect("默认布局", layout, []channelChoice[int]{{1, "列表"}, {2, "图集"}})
				channelSelect("帖子排序", order, []channelChoice[int]{{1, "最新回复"}, {2, "最新发布"}})
			}
			if k == 2 {
				ui.Row().Style(s.Align(s.Center)).Children(func() {
					note("人数上限，0 表示不限")
					ui.Spacer()
					ui.TextInput(limit).Label("人数上限").Style(s.Width(88))
				})
				channelSelect("语音质量", quality, []channelChoice[kook.ID]{{"1", "流畅"}, {"2", "正常"}, {"3", "高质量"}})
				ui.Row().Style(s.Align(s.Center)).Children(func() {
					note("频道密码")
					ui.Spacer()
					if ch.Locked {
						ui.Checkbox(clearPW, "清空密码")
					}
				})
				ui.Dynamic(func() {
					if clearPW.Get() {
						note("保存后将移除频道密码")
						return
					}
					placeholder := "选填，最多 12 个字符"
					if ch.Locked {
						placeholder = "已设置，留空保持不变"
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.TextInput(pw).MaxLength(12).Password(func() bool { return !reveal.Get() }).Placeholder(placeholder).Label("频道密码").Style(s.Width(0), s.Grow(1))
						ui.Checkbox(reveal, "显示密码")
					})
				})
			}
		})
		if create && a.guildInfo.Permissions(a.me.Peek().ID, kook.ChannelRules{})&kook.ManageRoles != 0 {
			ui.Checkbox(private, "私密频道")
			ui.Dynamic(func() {
				if !private.Get() {
					return
				}
				note("允许查看的角色")
				for _, r := range roles {
					if r.ID != "0" {
						ui.Checkbox(selected[r.ID], r.Name)
					}
				}
				ui.Text("创建后逐项设置权限，期间频道可能短暂可见。设置失败将自动删除本次新建的频道。").Style(s.FontSize(13), s.TextColor(soft))
			})
		}
	}
	read := func(d *kook.Channel) kook.ChannelOptions {
		var opt kook.ChannelOptions
		if ch.Category {
			return opt
		}
		if parent.Peek() != groupID(ch.Parent) {
			d.Parent = parent.Peek()
		}
		d.Slow = slow.Peek()
		switch d.Type {
		case 4:
			if create || layout.Peek() != max(1, ch.Layout) {
				d.Layout = layout.Peek()
			}
			if create || order.Peek() != max(1, ch.SortOrder) {
				d.SortOrder = order.Peek()
			}
			d.ReplySlow = reply.Peek()
		case 2:
			if quality.Peek() != "2" || create || ch.Quality != "" {
				d.Quality = quality.Peek()
			}
			password := strings.TrimSpace(pw.Peek())
			if clearPW.Peek() {
				password = ""
			}
			if clearPW.Peek() || password != "" {
				opt.Password = &password
			}
		}
		opt.Private = private.Peek()
		if opt.Private {
			for _, r := range roles {
				if r.ID != "0" && selected[r.ID].Peek() {
					opt.Roles = append(opt.Roles, r.ID)
				}
			}
		}
		return opt
	}
	return show, read
}
