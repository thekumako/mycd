package app

import (
	"cdapp-go/internal/kook"
	"context"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"maps"
	"slices"
	"time"
)

func (a *state) syncUnread(ctx context.Context, c *kook.Client, immediate bool) {
	if a.unreadPending && !immediate {
		a.unreadAgain = true
		return
	}
	a.unreadAgain = false
	a.unreadPending = true
	a.unreadSeq++
	seq := a.unreadSeq
	start := func() {
		if ctx.Err() != nil || seq != a.unreadSeq {
			return
		}
		a.unreadAgain = false
		async(ctx, func() (kook.UnreadList, error) { return c.Unread(ctx) }, func(next kook.UnreadList, err error) {
			if seq != a.unreadSeq {
				return
			}
			a.unreadPending = false
			if err != nil {
				a.notice.Set("读取未读消息失败 " + err.Error())
			} else if !maps.Equal(*a.unread.Peek(), next) {
				a.unread.Set(&next)
			}
			if a.unreadAgain {
				a.unreadAgain = false
				a.syncUnread(ctx, c, false)
			}
		})
	}
	if immediate {
		start()
		return
	}
	time.AfterFunc(900*time.Millisecond, func() { mygo.RunOnMain(start) })
}

func (a *state) channelUnread(id kook.ID) {
	ui.Dynamic(func() {
		u, ok := (*a.unread.Get())[id]
		if !ok {
			return
		}
		if u.Mentions > 0 {
			ui.Text(fmt.Sprintf("@%d", u.Mentions)).Style(s.Background(s.Hex("#DA373C")), s.TextColor(s.Hex("#FFFFFF")), s.Radius(8), s.Padding(1, 5), s.FontSize(11), s.Shrink(0))
			return
		}
		pill(fmt.Sprint(u.Count))
	})
}

func (a *state) unreadBadge(guilds []kook.Guild, size float32) {
	ui.Dynamic(func() {
		count, mentions := 0, 0
		for _, u := range *a.unread.Get() {
			if slices.ContainsFunc(guilds, func(g kook.Guild) bool { return u.Guild == g.ID }) {
				count += u.Count
				mentions += u.Mentions
			}
		}
		if count == 0 && mentions == 0 {
			return
		}
		if mentions > 0 {
			text := fmt.Sprint(mentions)
			if mentions > 99 {
				text = "99+"
			}
			ui.Box().Tooltip(fmt.Sprintf("%d 条提及", mentions)).Style(s.Position(s.Absolute), s.ZIndex(2), s.Bottom(-4), s.Right(-4), s.MinWidth(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center), s.PaddingX(4), s.BorderWidth(2), s.BorderColor(panel), s.Radius(10), s.Background(s.Hex("#DA373C"))).Children(func() { ui.Text(text).Style(s.FontSize(11), s.TextColor(s.Hex("#FFFFFF")), s.FontWeight(s.Bold)) })
		} else {
			ui.Box().Tooltip("有未读消息").Style(s.Position(s.Absolute), s.Left(-7), s.Top((size-10)/2), s.Width(4), s.Height(10), s.Radius(2), s.Background(white))
		}
	})
}

func (a *state) latestButton(query *ui.Signal[string], atEnd func() bool) {
	seen := ui.NewSignal[kook.ID]("")
	ui.Effect(func() {
		if atEnd() && a.fragment.Get() == nil && query.Get() == "" {
			list := a.messages.Get()
			if list != nil && len(*list) > 0 {
				seen.Set((*list)[len(*list)-1].ID)
			}
		}
	})
	ui.Dynamic(func() {
		history := a.fragment.Get() != nil
		if !history && (atEnd() || query.Get() != "") {
			return
		}
		label := "回到最新消息"
		if !history {
			id := seen.Get()
			if list := a.messages.Get(); list != nil && id != "" {
				i := slices.IndexFunc(*list, func(m kook.Message) bool { return m.ID == id })
				if i >= 0 && i < len(*list)-1 {
					label = fmt.Sprintf("%d 条新消息", len(*list)-1-i)
				}
			}
		}
		ui.Row().Style(s.Justify(s.Center), s.PaddingY(3), s.Background(a.conversationColor)).Children(func() {
			btn := a.action(label, nil, a.returnLatest).Style(s.Radius(15), s.Height(30))
			if label != "回到最新消息" {
				btn.Style(s.Background(blue), s.TextColor(s.Hex("#ffffff")))
			}
		})
	})
}

func (a *state) followRead(ch kook.Channel, query *ui.Signal[string], atEnd func() bool, focused *ui.Signal[bool]) {
	ctx, c := a.room, a.account.Peek()
	a.readVisible(ch, query, atEnd, focused, func(last kook.Message, done func(error)) {
		async(ctx, func() (bool, error) { return true, c.MarkRead(ctx, ch, last) }, func(_ bool, err error) {
			if err == nil {
				if ch.Direct != "" {
					a.clearDialogUnread(ch.ID, last.Time)
				} else {
					a.syncUnread(a.directory.ctx, c, true)
				}
			}
			done(err)
		})
	})
}

func (a *state) readVisible(ch kook.Channel, query *ui.Signal[string], atEnd func() bool, focused *ui.Signal[bool], mark func(kook.Message, func(error))) {
	var acknowledged int64
	var pending bool
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(stop)
	revision := ui.NewSignal(0)
	ui.Effect(func() {
		stop()
		revision.Get()
		if !focused.Get() || !atEnd() || query.Get() != "" || a.settings.Get() || a.gallery.Get() != nil || a.media.shareOpen.Get() || a.channel.Get().ID != ch.ID {
			return
		}
		list := a.messages.Get()
		if list == nil || len(*list) == 0 {
			return
		}
		last := (*list)[len(*list)-1]
		if last.ID == "" || last.Time <= acknowledged || pending {
			return
		}
		if ch.Direct == "" {
			u, ok := (*a.unread.Get())[ch.ID]
			if !ok || u.ReadAt >= last.Time {
				return
			}
		} else {
			ds := a.dialogs.Get()
			if ds == nil || !slices.ContainsFunc(*ds, func(d kook.Dialog) bool { return d.Code == ch.ID && d.Unread > 0 && d.Time <= last.Time }) {
				return
			}
		}
		cancel = ui.Current().After(450*time.Millisecond, func() {
			cancel = nil
			pending = true
			mark(last, func(err error) {
				pending = false
				if err != nil {
					a.notice.Set("标记已读失败 " + err.Error())
					return
				}
				acknowledged = last.Time
				revision.Set(revision.Peek() + 1)
			})
		})
	})
}
