package app

import (
	"cdapp-go/internal/kook"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"regexp"
	"slices"
	"strings"
	"time"
)

var bubble = glyph("M20 11a9 9 0 0 1-12 9l-5 1 1-5A9 9 0 1 1 20 11 M7 11h.1 M11 11h.1 M15 11h.1")

type inboxState struct {
	page, total int
	loading     bool
	failure     string
	retry       int
}

func (a *state) fetchDialogs() { a.loadDialogs(1) }

func (a *state) loadDialogs(page int) {
	if a.dialogCancel != nil {
		a.dialogCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.dialogCancel = cancel
	c := a.account.Peek()
	state := a.inboxState.Peek()
	state.failure = ""
	state.loading = true
	a.inboxState.Set(state)
	async(ctx, func() (kook.DialogPage, error) { return c.Dialogs(ctx, page) }, func(result kook.DialogPage, err error) {
		if c != a.account.Peek() {
			return
		}
		state.loading = false
		if err != nil {
			state.failure = err.Error()
			state.retry = page
			a.inboxState.Set(state)
			return
		}
		state.total = max(1, result.Meta.Total)
		state.page = min(max(page, state.page), state.total)
		var previous []kook.Dialog
		if old := a.dialogs.Peek(); old != nil {
			previous = *old
		}
		list := mergeDialogs(result.Items, previous, state.total > 1)
		a.dialogs.Set(&list)
		a.inboxState.Set(state)
	})
}
func mergeDialogs(fresh, previous []kook.Dialog, keepOlder bool) []kook.Dialog {
	list := make([]kook.Dialog, 0, len(previous)+len(fresh))
	index := make(map[kook.ID]int)
	for _, d := range fresh {
		if _, exists := index[d.Code]; exists {
			continue
		}
		index[d.Code] = len(list)
		list = append(list, d)
	}
	for _, old := range previous {
		if i, ok := index[old.Code]; ok {
			d := &list[i]
			if old.Time > d.Time {
				*d = old
			} else if old.ReadAt > d.ReadAt {
				d.ReadAt = old.ReadAt
				if d.Time <= old.ReadAt {
					d.Unread = 0
				}
			}
		} else if keepOlder {
			list = append(list, old)
		}
	}
	slices.SortStableFunc(list, func(a, b kook.Dialog) int { return cmp.Compare(b.Time, a.Time) })
	return list
}

func (a *state) clearDialogUnread(id kook.ID, at int64) {
	list := a.dialogs.Peek()
	if list == nil {
		return
	}
	for i, d := range *list {
		if d.Code == id && d.Time <= at && d.Unread > 0 {
			next := slices.Clone(*list)
			next[i].Unread = 0
			next[i].ReadAt = at
			a.dialogs.Set(&next)
			return
		}
	}
}

func dialogCount(n int) string {
	if n > 99 {
		return "99+"
	}
	return fmt.Sprint(n)
}
func (a *state) inboxBadge() {
	ui.Dynamic(func() {
		ds := a.dialogs.Get()
		if ds == nil {
			return
		}
		n := 0
		for _, d := range *ds {
			n += d.Unread
		}
		if n > 0 {
			ui.Box().Tooltip(fmt.Sprintf("%d 条未读私信", n)).Style(s.Position(s.Absolute), s.Bottom(-2), s.Right(-2), s.Padding(1, 4), s.Radius(9), s.Background(s.Hex("#DA373C"))).Children(func() {
				ui.Text(dialogCount(n)).Style(s.FontSize(11), s.TextColor(s.Hex("#FFFFFF")), s.FontWeight(s.Bold))
			})
		}
	})
}

func (a *state) openInbox() {
	a.hideOverview()
	a.loadingVoice = false
	a.pendingVoice = nil
	a.occupants.Set(nil)
	if a.guildCancel != nil {
		a.guildCancel()
	}
	a.leave()
	a.people.Set(false)
	a.settings.Set(false)
	a.side.Set(true)
	a.guild.Set(kook.Guild{})
	a.channelEdit.Set(nil)
	a.guildInfo = kook.GuildView{}
	a.private.Set(true)
	a.filter.Set("")
	a.channels.Set(nil)
	a.fetchDialogs()
}
func (a *state) inbox() {
	ui.Row().Style(s.Align(s.Center)).Children(func() { title("私信"); ui.Spacer(); tool("刷新", refreshIcon, nil, a.fetchDialogs) })
	ui.TextInput(a.filter).Placeholder("搜索私信")
	selected := ui.NewSignal(a.channel.Peek().ID)
	choose := func(d kook.Dialog) {
		selected.Set(d.Code)
		if d.Target.ID == "" {
			a.notice.Set("私信会话不可用")
			return
		}
		a.open(kook.Channel{ID: d.Code, Direct: d.Target.ID, SystemChat: bool(d.Target.System), Name: d.Target.Name(), Type: 1})
	}
	items := func() []kook.Dialog {
		list := a.dialogs.Get()
		if list == nil {
			return nil
		}
		q := strings.TrimSpace(strings.ToLower(a.filter.Get()))
		if q == "" {
			return *list
		}
		var matches []kook.Dialog
		for _, d := range *list {
			if strings.Contains(strings.ToLower(d.Target.Name()), q) || strings.Contains(strings.ToLower(d.Target.Username), q) {
				matches = append(matches, d)
			}
		}
		return matches
	}
	more := func() {
		st := a.inboxState.Get()
		if st.loading || st.failure != "" || st.page >= st.total {
			return
		}
		ui.OnCleanup(ui.Current().After(0, func() {
			if a.inboxState.Peek() == st {
				a.loadDialogs(st.page + 1)
			}
		}))
	}
	ui.Effect(func() {
		ds := a.dialogs.Get()
		if strings.TrimSpace(a.filter.Get()) != "" || (ds != nil && len(*ds) == 0) {
			more()
		}
	})
	ui.Dynamic(func() {
		st := a.inboxState.Get()
		if st.loading || st.failure != "" || len(items()) > 0 {
			return
		}
		if a.filter.Get() != "" {
			note("没有匹配的私信")
		} else {
			note("暂无私信")
		}
	})
	list := ui.List(items, func(d kook.Dialog) kook.ID { return d.Code }, func(d kook.Dialog, r ui.ListRow) {
		ui.Effect(func() {
			if ds := a.dialogs.Get(); ds != nil && r.Index() >= len(*ds)-2 {
				more()
			}
		})
		u := d.Target
		ui.Row().Style(s.Align(s.Center), s.Gap(9), s.Height(53), s.Radius(5), s.PaddingX(8), s.Cursor(s.CursorPointer), s.Background(func() s.Color {
			if a.channel.Get().ID == d.Code {
				return active
			}
			if r.Selected() {
				return hover
			}
			return panel
		}), s.Hover(s.Background(hover))).OnClick(func() { choose(d) }).Children(func() {
			ui.Box().Style(s.Size(34)).Children(func() {
				avatar(u.Avatar, u.Name(), 34)
				color := soft
				status := "离线"
				if u.Online {
					color = s.Hex("#23A55A")
					status = "在线"
				}
				h := float32(12)
				if u.Online && (u.OS == "ios" || u.OS == "android") {
					h = 17
					status = "手机在线"
				}
				ui.Box().Tooltip(status).Style(s.Position(s.Absolute), s.Right(-1), s.Bottom(-1), s.Width(12), s.Height(h), s.Radius(6), s.BorderWidth(2), s.BorderColor(panel), s.Background(color))
			})
			ui.Column().Style(s.Width(0), s.Grow(1), s.Overflow(s.Clip), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Text(u.Name()).Style(s.FontWeight(s.Medium), s.MaxLines(1), s.Ellipsis("…"), s.Shrink(1))
					badge(u)
				})
				ui.Text(d.Preview).Style(s.FontSize(12), s.TextColor(soft), s.MaxLines(1), s.Ellipsis("…"))
			})
			ui.Dynamic(func() {
				if d.Unread > 0 && a.channel.Get().ID != d.Code {
					ui.Text(dialogCount(d.Unread)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Hex("#FFFFFF")), s.Background(s.Hex("#DA373C")), s.Radius(9), s.Padding(2, 5), s.Shrink(0))
				}
			})
		})
	}).Select(selected).RowLabel(func(d kook.Dialog) string { return d.Target.Name() }).OnActivate(choose).RowHeight(56).Overscan(3).RowStyle(s.Of(s.Padding(0)))
	list.Style(a.arrival(-10, 0, 1), s.Width(s.Fill), s.Grow(1), s.Height(0), s.Background(panel), s.Padding(0)).OnKey(func(e ui.KeyEvent) bool {
		if e.Key != ui.KeySpace {
			return false
		}
		for _, d := range items() {
			if d.Code == selected.Peek() {
				choose(d)
				return true
			}
		}
		return false
	})
	ui.Dynamic(func() {
		st := a.inboxState.Get()
		if st.loading {
			note("正在加载私信…")
		} else if st.failure != "" {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("私信加载失败").Tooltip(st.failure).Style(s.TextColor(s.Palette.Danger))
				ui.Button("重试").OnClick(func() { a.loadDialogs(st.retry) })
			})
		}
	})
}
func pill(v string) {
	ui.Text(v).Style(s.FontSize(11), s.Radius(3), s.Background(active), s.Padding(2, 5), s.Shrink(0))
}
func badge(u kook.User) {
	if u.System {
		pill("系统")
	} else if u.Bot {
		pill("机器人")
	}
}
func nameColor(u kook.User, member bool) s.Color {
	if member && !bool(u.Online) {
		return soft
	}
	if u.Color > 0 && u.Color <= 0xffffff {
		return s.Hex(fmt.Sprintf("#%06x", u.Color))
	}
	return white
}
func (a *state) memberList() {
	presence := ui.NewMemo(func() *map[kook.ID]string {
		labels := map[kook.ID]string{}
		if o := a.occupants.Get(); o != nil {
			for _, members := range *o {
				for _, member := range members {
					if member.Live.On {
						labels[member.ID] = "正在共享屏幕"
					} else {
						labels[member.ID] = "在语音频道中"
					}
				}
			}
		}
		return &labels
	})
	type item struct {
		header string
		user   kook.User
		key    string
	}

	rows := func() []item {
		members := a.members.Get()
		if members == nil {
			return nil
		}
		list := *members
		groups := map[kook.ID][]kook.User{}
		names := map[kook.ID]string{"": "在线", "-1": "离线"}
		var order []kook.ID
		for _, u := range list {
			id := u.Hoist.ID
			if roles := a.roles.Get(); roles != nil {
				for _, r := range *roles {
					if bool(r.Hoist) && r.ID != "0" && slices.Contains(u.Roles, r.ID) {
						id = r.ID
						u.Hoist.Name = r.Name
						break
					}
				}
			}
			if !u.Online {
				id = "-1"
			} else if id == "0" || u.Hoist.Name == "" {
				id = ""
			} else if _, ok := names[id]; !ok {
				order = append(order, id)
				names[id] = u.Hoist.Name
			}
			groups[id] = append(groups[id], u)
		}
		if roles := a.roles.Get(); roles != nil {
			positions := map[kook.ID]int{}
			for _, r := range *roles {
				positions[r.ID] = r.Position
			}
			slices.SortStableFunc(order, func(x, y kook.ID) int { return positions[x] - positions[y] })
		}
		rows := make([]item, 0, len(list)+len(order)+2)
		for _, id := range append(order, "", "-1") {
			users := groups[id]
			if len(users) == 0 {
				continue
			}
			rows = append(rows, item{header: fmt.Sprintf("%s   %d", names[id], len(users)), key: "group" + string(id)})
			for _, u := range users {
				rows = append(rows, item{user: u, key: "member" + string(u.ID)})
			}
		}
		return rows
	}
	scroll := ui.NewScrollState()
	ui.Watch(scroll.Y, func(y, prev float32) {
		if y > prev && scroll.MaxY()-y <= 120 && a.moreMembers && a.memberFailure.Peek() == "" {
			a.loadMembers()
		}
	})
	ui.List(rows, func(v item) string { return v.key }, func(v item, r ui.ListRow) {
		if v.header != "" {
			ui.Text(v.header).Style(s.FontSize(13), s.TextColor(soft), s.Padding(12, 5, 6, 5))
			return
		}
		u := v.user
		opacity := float32(1)
		if !u.Online {
			opacity = .58
		}
		open := ui.NewSignal(false)
		btn := ui.Row().OnClick(func() { toggle(open) }).Style(s.Cursor(s.CursorPointer), s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Opacity(opacity), s.Height(40), s.PaddingX(5), s.Radius(4), s.Hover(s.Background(hover))).Tooltip(u.Username)
		a.memberActions(btn, u)
		btn.Children(func() {
			avatar(u.Avatar, u.Name(), 32)
			ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(1)).Children(func() {
				ui.Text(u.Name()).Style(s.MaxLines(1), s.Ellipsis("…"), s.TextColor(nameColor(u, true)))
				if u.Online {
					ui.Dynamic(func() {
						activity := (*presence.Get())[u.ID]
						if activity == "" {
							if !u.Game.Hidden && u.Game.Name != "" {
								activity = "正在玩 " + u.Game.Name
							} else if u.Music.Name != "" {
								activity = "正在听 " + u.Music.Name
							}
						}
						if activity != "" {
							ui.Text(activity).Style(s.TextColor(soft), s.FontSize(12), s.MaxLines(1), s.Ellipsis("…"))
						}
					})
				}
			})
			badge(u)
			if u.Online && (u.OS == "ios" || u.OS == "android") {
				pill("手机")
			}
		})
		btn.OnPointer(func(e ui.PointerEvent) {
			if e.Kind == ui.PointerRelease && e.Button == 0 && e.Clicks == 2 && a.canDM(u) {
				open.Set(false)
				a.openDirect(u.ID, u.Name())
			}
		})
		a.profile(btn, open, u)
	}).EstimatedRowHeight(40).Overscan(3).RowStyle(s.Of(s.Padding(0))).Style(a.arrival(10, 0, 1), s.Width(s.Fill), s.Grow(1), s.Height(0), s.Background(panel), s.Padding(0)).TrackScroll(scroll)
}
func (a *state) historyEdge(source *ui.Signal[*[]kook.Message], cursor kook.ID, newer bool, hold func()) {
	ctx, ch, c := a.room, a.channel.Peek(), a.account.Peek()
	loading := ui.NewSignal(false)
	failure := ui.NewSignal("")
	done := ui.NewSignal(false)
	load := func() {
		if loading.Peek() || done.Peek() || ctx == nil || ctx.Err() != nil {
			return
		}
		if ch.Type == 2 && !a.canReadVoice(ch) {
			failure.Set("请先加入该语音频道")
			return
		}
		loading.Set(true)
		failure.Set("")
		async(ctx, func() ([]kook.Message, error) {
			if newer {
				return c.MessagesAfter(ctx, ch.ID, cursor)
			}
			return c.History(ctx, ch, cursor)
		}, func(page []kook.Message, err error) {
			loading.Set(false)
			current := source.Peek()
			if current == nil || len(*current) == 0 {
				return
			}
			edge := 0
			if newer {
				edge = len(*current) - 1
			}
			if (*current)[edge].ID != cursor {
				return
			}
			if err != nil {
				failure.Set(err.Error())
				return
			}
			if newer {
				all := joinHistory(*current, page)
				latest := a.messages.Peek()
				if len(page) < 50 || len(all) == len(*current) || latest != nil && len(*latest) > 0 && slices.ContainsFunc(all, func(m kook.Message) bool { return m.ID == (*latest)[0].ID }) {
					if latest != nil {
						all = joinHistory(all, *latest)
					}
					hold()
					a.messages.Set(&all)
					a.fragment.Set(nil)
					return
				}
				hold()
				source.Set(&all)
				return
			}
			all := joinHistory(page, *current)
			if len(all) == len(*current) {
				done.Set(true)
				return
			}
			source.Set(&all)
		})
	}
	ui.OnCleanup(ui.Current().After(65*time.Millisecond, load))
	ui.Dynamic(func() {
		if reason := failure.Get(); reason != "" {
			a.action("加载失败，点击重试", nil, load).Tooltip(reason)
			return
		}
		if done.Get() {
			note("已到达频道开头")
			return
		}
		if loading.Get() {
			note("加载中")
			return
		}
		label := "加载更早消息"
		if newer {
			label = "加载后续消息"
		}
		a.action(label, nil, load)
	})
}

func joinHistory(first, second []kook.Message) []kook.Message {
	seen := make(map[kook.ID]bool, len(second))
	for _, m := range second {
		seen[m.ID] = true
	}
	all := make([]kook.Message, 0, len(first)+len(second))
	for _, m := range first {
		if !seen[m.ID] {
			all = append(all, m)
		}
	}
	all = append(all, second...)
	slices.SortStableFunc(all, func(a, b kook.Message) int { return cmp.Compare(a.Time, b.Time) })
	return all
}

type reactionKey struct {
	message kook.ID
	emoji   string
}

func (a *state) modify(m kook.Message, op, value string) {
	ctx, ch, c := a.room, a.channel.Peek(), a.account.Peek()
	key := reactionKey{m.ID, value}
	if a.reacting[key] {
		return
	}
	a.reacting[key] = true
	async(ctx, func() (bool, error) { return true, c.Modify(ctx, ch, m.ID, op, value) }, func(_ bool, err error) {
		delete(a.reacting, key)
		if err != nil {
			a.notice.Set(err.Error())
			return
		}
		a.applyMessageChange(m.ID, op, value)
		if a.busy {
			a.again = true
		}
	})
}

func (a *state) applyMessageChange(id kook.ID, op, value string) {
	for _, source := range []*ui.Signal[*[]kook.Message]{a.messages, a.fragment} {
		current := source.Peek()
		if current == nil {
			continue
		}
		i := slices.IndexFunc(*current, func(msg kook.Message) bool { return msg.ID == id })
		if i < 0 {
			continue
		}
		list := slices.Clone(*current)
		if op == "update" {
			list[i].Content = value
		} else if op == "delete" {
			list = slices.Delete(list, i, i+1)
		} else {
			rs := slices.Clone(list[i].Reactions)
			j := slices.IndexFunc(rs, func(r kook.Reaction) bool { return string(r.Emoji.ID) == value })
			if op == "add-reaction" {
				if j < 0 {
					var r kook.Reaction
					r.Emoji.ID = kook.ID(value)
					r.Emoji.Name = value
					rs = append(rs, r)
					j = len(rs) - 1
				}
				if !rs[j].Me {
					rs[j].Me = true
					rs[j].Count++
				}
			} else if j >= 0 && rs[j].Me {
				rs[j].Count--
				rs[j].Me = false
				if rs[j].Count == 0 {
					rs = slices.Delete(rs, j, j+1)
				}
			}
			list[i].Reactions = rs
		}
		if source == a.fragment && len(list) == 0 {
			source.Set(nil)
		} else {
			source.Set(&list)
		}
	}
}

var replyIcon = glyph("M10 5L3 12L10 19V15Q17 14 21 20Q21 8 10 9Z")
var moreMessageIcon = glyph("M5 12h.5M12 12h.5M19 12h.5")

func (a *state) messageAccess(ch kook.Channel) kook.VoiceAccess {
	if ch.Type == 2 {
		if a.media.room.Channel != ch.ID {
			return 0
		}
		return a.media.access.Get()
	}
	if list := a.channels.Get(); list != nil {
		for _, current := range *list {
			if current.ID == ch.ID {
				return a.guildInfo.ChannelPermissions(a.me.Get().ID, current)
			}
		}
		return 0
	}
	return a.guildInfo.ChannelPermissions(a.me.Get().ID, ch)
}
func (a *state) canReact(ch kook.Channel) bool {
	const required = kook.ChannelView | 1<<18
	return a.me.Get().ID != "" && (ch.Direct != "" || a.messageAccess(ch)&required == required)
}
func (a *state) react(m kook.Message, id string) {
	if !a.canReact(a.channel.Peek()) {
		a.notice.Set("没有添加回应的权限")
		return
	}
	op := "add-reaction"
	for _, r := range m.Reactions {
		if string(r.Emoji.ID) == id && r.Me {
			op = "delete-reaction"
			break
		}
	}
	a.modify(m, op, id)
}
func (a *state) messageMenu(m kook.Message, more func()) func(*ui.Menu) {
	return func(menu *ui.Menu) {
		menu.Item("复制整条消息").OnClick(func() {
			content := m.Content
			if m.Type == 10 {
				content = cardSummary(content)
			}
			ui.Current().Clipboard().SetText(content)
		})
		if m.Type == 10 {
			menu.Item("复制卡片 JSON").OnClick(func() { ui.Current().Clipboard().SetText(m.Content) })
		}
		ch := a.channel.Peek()
		if a.sendBlock(ch) == "" {
			menu.Item("回复").OnClick(func() { a.beginReply(m) })
		}
		if a.canReact(ch) {
			menu.Submenu("回应", func(sub *ui.Menu) {
				for _, v := range []string{"👍", "❤️", "😂", "🎉"} {
					sub.Item(v).OnClick(func() { a.react(m, v) })
				}
				sub.Separator()
				sub.Item("更多表情").OnClick(more)
			})
		}
		if m.Author.ID != "" && m.Author.ID == a.me.Peek().ID {
			if (m.Type == 1 || m.Type == 9) && a.sendBlock(ch) == "" {
				menu.Item("编辑").OnClick(func() { a.outbox(ch).startEdit(m) })
			}
			menu.Item("撤回").Danger().OnClick(func() { a.remove.Set(m) })
		} else if ch.Direct == "" && a.messageAccess(ch)&(kook.ChannelView|1<<13) == kook.ChannelView|1<<13 {
			menu.Item("撤回").Danger().OnClick(func() { a.remove.Set(m) })
		}
	}
}
func replySummary(m kook.Message) string {
	return m.Author.Name() + "  " + quotePreview(kook.Quote{Type: json.Number(fmt.Sprint(m.Type)), Content: m.Content})
}
func (a *state) beginReply(m kook.Message) {
	a.reply.Set(m)
}

func (a *state) composeStatus() {
	ui.Dynamic(func() {
		m := a.remove.Get()
		if m.ID != "" {
			ui.Row().Style(s.Align(s.Center)).Children(func() {
				note("撤回这条消息？")
				a.action("确认撤回", nil, func() { a.remove.Set(kook.Message{}); a.modify(m, "delete", "") })
				a.action("取消", nil, func() { a.remove.Set(kook.Message{}) })
			})
			return
		}
		m = a.reply.Get()
		if m.ID == "" {
			return
		}
		ui.Row().Style(s.Align(s.Center), s.PaddingX(15), s.Gap(8)).Children(func() {
			preview := replySummary(m)
			ui.Text("回复 "+preview).Style(s.Width(0), s.Grow(1), s.TextColor(soft), s.MaxLines(1), s.Ellipsis("…"))
			a.action("取消", nil, func() {
				a.reply.Set(kook.Message{})
			})
		})
	})
}

var tags = regexp.MustCompile(`\((met|chn|rol)\)([A-Za-z0-9_-]{1,64})\((met|chn|rol)\)`)
var spoilers = regexp.MustCompile(`(?s)\(spl\)(.+?)\(spl\)|\|\|(.+?)\|\|`)
var escapeLabel = strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`, "*", "\\*", "_", "\\_", "~", "\\~", "<", "\\<", "&", "\\&", "\x60", "\\\x60", "(", "\\(", ")", "\\)")

func (a *state) rich(content string) {
	a.richMessage(content, nil)
}

type richOptions struct {
	menu    func(*ui.Menu)
	profile bool
}

func (a *state) richMessage(content string, menu func(*ui.Menu)) {
	a.richText(content, richOptions{menu: menu})
}
func (a *state) richText(content string, options richOptions) {
	matches := spoilers.FindAllStringSubmatchIndex(content, -1)
	if len(matches) == 0 {
		a.richParts(content, nil, options)
		return
	}
	shown := make([]bool, len(matches))
	version := ui.NewSignal(0)
	ui.Dynamic(func() {
		version.Get()
		var b strings.Builder
		start := 0
		hidden := make(map[string]func())
		for i, m := range matches {
			b.WriteString(content[start:m[0]])
			if shown[i] {
				j := 2
				if m[j] < 0 {
					j = 4
				}
				b.WriteString(content[m[j]:m[j+1]])
			} else {
				dest := fmt.Sprintf("#mycd-reveal-%d", i)
				hidden[dest] = func() { shown[i] = true; version.Set(version.Peek() + 1) }
				b.WriteString("[显示隐藏内容](" + dest + ")")
			}
			start = m[1]
		}
		b.WriteString(content[start:])
		a.richParts(b.String(), hidden, options)
	})
}

func (a *state) richParts(content string, hidden map[string]func(), options richOptions) {
	menu := options.menu
	view := func(part string, opts *markdown.Options) *markdown.ViewElement {
		v := markdown.View(part, opts)
		if menu != nil {
			v.ContextMenu(func(m *ui.Menu) {
				menu(m)
				m.Separator()
				m.EditItems()
			})
		}
		return v
	}
	users := make(map[string]kook.User)
	text := tags.ReplaceAllStringFunc(content, func(tag string) string {
		p := tags.FindStringSubmatch(tag)
		if p[1] != p[3] {
			return tag
		}
		id := kook.ID(p[2])
		switch p[1] {
		case "met":
			if id == "all" {
				return "@全体成员"
			}
			if id == "here" {
				return "@在线成员"
			}
			u := kook.User{ID: id, Username: "未知用户"}
			if id == a.me.Get().ID {
				u = a.me.Get()
			} else if list := a.members.Get(); list != nil {
				if i := slices.IndexFunc(*list, func(u kook.User) bool { return u.ID == id }); i >= 0 {
					u = (*list)[i]
				}
			}
			if options.profile {
				return "@" + escapeLabel.Replace(u.Name())
			}
			dest := "#mycd-member-" + string(id)
			users[dest] = u
			return "[@" + escapeLabel.Replace(u.Name()) + "](" + dest + ")"
		case "chn":
			if list := a.channels.Get(); list != nil {
				for _, ch := range *list {
					if ch.ID == id {
						return "#" + escapeLabel.Replace(ch.Name)
					}
				}
			}
			return "#未知频道"
		case "rol":
			if list := a.roles.Get(); list != nil {
				for _, r := range *list {
					if r.ID == id {
						return "@" + escapeLabel.Replace(r.Name)
					}
				}
			}
			return "@未知角色"
		}
		return tag
	})
	a.inlineParts(text, !options.profile, func(part string) {
		opts := &markdown.Options{PreserveLineBreaks: true}
		if options.profile {
			opts.Theme = &markdown.Theme{FontSize: 13}
		}
		if len(users) == 0 && len(hidden) == 0 {
			view(part, opts)
			return
		}
		selected := ui.NewSignal("")
		opts.OnLink = func(dest string) {
			if reveal, ok := hidden[dest]; ok {
				reveal()
				return
			}
			if _, ok := users[dest]; ok {
				selected.Set(dest)
				return
			}
			if ui.SafeToOpen(dest) {
				ui.Current().OpenURL(dest)
			}
		}
		anchor := view(part, opts)
		ui.Dynamic(func() {
			if u, ok := users[selected.Get()]; ok {
				open := ui.NewSignal(true)
				a.profile(anchor.Element, open, u)
				ui.Watch(open.Get, func(next, prev bool) {
					if !next {
						selected.Set("")
					}
				})
			}
		})
	})
}

var customEmoji = regexp.MustCompile("\\(emj\\)([^\\n]{1,64}?)\\(emj\\)\\[([A-Za-z0-9_-]{1,64}(?:/[A-Za-z0-9_-]{1,64}){1,2})\\]")

func (a *state) inline(text string, rich func(string)) {
	a.inlineParts(text, true, rich)
}
func (a *state) inlineParts(text string, jumbo bool, rich func(string)) {
	matches := customEmoji.FindAllStringSubmatchIndex(text, -1)
	draw := func(part string) {
		if part == "" {
			return
		}
		if rich != nil {
			rich(part)
		} else {
			ui.Text(part).Style(s.FontSize(15))
		}
	}
	if len(matches) == 0 {
		draw(text)
		return
	}
	size := float32(24)
	if jumbo && len(matches) <= 3 && strings.TrimSpace(customEmoji.ReplaceAllString(text, "")) == "" {
		size = 58
	}
	ui.Row().Style(s.Wrap(true), s.Gap(3), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
		start := 0
		for _, m := range matches {
			draw(text[start:m[0]])
			name, id := text[m[2]:m[3]], text[m[4]:m[5]]
			ui.Box().Style(s.Size(size), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center)).Tooltip(name).Children(func() {
				picture(kook.EmojiURL(id), 160, func(img *ui.ImageElement, _, _ float32) {
					img.Fit(ui.Contain).Style(s.Size(size))
				})
			})
			start = m[1]
		}
		draw(text[start:])
	})
}
