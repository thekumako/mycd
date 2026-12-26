package app

import (
	"cdapp-go/internal/kook"
	"github.com/egoist/mygo/ui"
	"strings"
)

type channelDrag struct {
	list   *[]kook.Channel
	source kook.Channel
}

type channelMove struct {
	id, parent kook.ID
	level      int
	sync       bool
}

func groupID(id kook.ID) kook.ID {
	if id == "" {
		return "0"
	}
	return id
}

func sortBucket(ch kook.Channel) int {
	if ch.Type == 4 {
		return 1
	}
	return ch.Type
}

func planChannelMove(list []kook.Channel, src, dst kook.Channel, after bool) (channelMove, bool) {
	var move channelMove
	if src.ID == dst.ID {
		return move, false
	}
	parent := groupID(dst.Parent)
	into := dst.ID == "" || bool(dst.Category)
	if src.Category {
		if !dst.Category {
			return move, false
		}
		parent = "0"
		into = false
	} else {
		if dst.Category {
			parent = dst.ID
		}
		if !into && sortBucket(src) != sortBucket(dst) {
			into = true
		}
		if into && parent == groupID(src.Parent) {
			return move, false
		}
	}
	offset, count, old, index := 0, 0, -1, -1
	for _, ch := range list {
		if src.Category {
			if !ch.Category {
				if groupID(ch.Parent) == "0" {
					offset++
				}
				continue
			}
		} else {
			if bool(ch.Category) || groupID(ch.Parent) != parent {
				continue
			}
			if sortBucket(ch) != sortBucket(src) {
				if src.Type == 2 && sortBucket(ch) == 1 {
					offset++
				}
				continue
			}
		}
		if ch.ID == src.ID {
			old = count
			continue
		}
		if ch.ID == dst.ID {
			index = count
			if after {
				index++
			}
		}
		count++
	}
	if into {
		index = count
	}
	if index < 0 || index == old {
		return move, false
	}
	return channelMove{id: src.ID, parent: parent, level: offset + index + 1, sync: parent != "0" && parent != groupID(src.Parent)}, true
}

func (a *state) sortable(el ui.Element, ch kook.Channel) ui.Element {
	if ch.ID != "" {
		me := a.me.Get().ID
		if strings.TrimSpace(a.filter.Get()) != "" || !a.guildInfo.CanManage(me, kook.Channel{}) {
			return el
		}
		if a.guildInfo.CanManage(me, ch) {
			el.Drag(channelDrag{a.channels.Get(), ch}).OnDragging(func(on bool) {
				if !on {
					a.sortHint.Set("")
				}
			})
		}
	}
	hint := ui.NewSignal(0)
	plan := func(d channelDrag, at ui.Point) (channelMove, int) {
		if d.list != a.channels.Peek() || a.sorting != nil || a.channelEdit.Peek() != nil {
			return channelMove{}, 0
		}
		r := el.Bounds()
		after := at.Y >= r.Y+r.H/2
		move, ok := planChannelMove(*d.list, d.source, ch, after)
		if !ok {
			return move, 0
		}
		if !bool(d.source.Category) && (ch.ID == "" || bool(ch.Category) || sortBucket(ch) != sortBucket(d.source)) {
			return move, 2
		}
		if after {
			return move, 1
		}
		return move, -1
	}
	return el.OnDragMove(func(d channelDrag, at ui.Point) {
		move, pos := plan(d, at)
		if pos == hint.Peek() {
			return
		}
		hint.Set(pos)
		el.Repaint()
		switch pos {
		case -1:
			a.sortHint.Set("放在「" + ch.Name + "」之前")
		case 1:
			a.sortHint.Set("放在「" + ch.Name + "」之后")
		case 2:
			if move.parent == "0" {
				a.sortHint.Set("移至未分组")
				return
			}
			for _, cat := range *d.list {
				if cat.ID == move.parent {
					a.sortHint.Set("移入「" + cat.Name + "」")
					return
				}
			}
		default:
			a.sortHint.Set("")
		}
	}).OnDragOver(func(d channelDrag, on bool) {
		if !on {
			hint.Set(0)
			el.Repaint()
			a.sortHint.Set("")
		}
	}).DrawOver(func(p *ui.Painter, r ui.Rect) {
		switch hint.Get() {
		case 2:
			p.Fill(r, blue.Alpha(.22), 6)
		case -1, 1:
			y := r.Y + 1
			if hint.Peek() == 1 {
				y = r.Y + r.H - 1
			}
			p.Line(r.X+4, y, r.X+r.W-4, y, 2, blue)
		}
	}).OnDrop(func(d channelDrag, at ui.Point) {
		move, pos := plan(d, at)
		if pos == 0 {
			return
		}
		ctx, c := a.directory.ctx, a.account.Peek()
		a.sorting = &move
		async(ctx, func() (kook.Channel, error) {
			return c.SortChannel(ctx, move.id, move.parent, move.level)
		}, func(saved kook.Channel, err error) {
			if a.sorting != &move {
				return
			}
			if err != nil {
				a.sorting = nil
				a.notice.Set("频道排序失败 " + err.Error())
				return
			}
			a.sorted = &move
			a.refreshOccupants(ctx)
		})
	})
}

func (a *state) finishSort(move *channelMove) {
	a.sorted = nil
	a.sorting = nil
	if !move.sync || a.channelEdit.Peek() != nil {
		return
	}
	for _, ch := range a.guildInfo.Channels {
		if ch.ID != move.id || ch.Parent != move.parent {
			continue
		}
		if fold := a.collapsed[ch.Parent]; fold != nil {
			fold.Set(false)
		}
		var rules kook.ChannelRules
		if ch.ChannelRules != nil {
			rules = *ch.ChannelRules
		}
		if !rules.Sync && a.guildInfo.Permissions(a.me.Peek().ID, rules)&kook.ManageRoles != 0 {
			a.channelEdit.Set(&channelEdit{guild: a.guild.Peek().ID, old: ch, label: "频道权限", permissions: true, askSync: true})
		}
		return
	}
}
