package app

import (
	"cdapp-go/internal/kook"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

const defaultFolderColor = 9408511

type folderUI struct {
	fold         map[kook.ID]*ui.Signal[bool]
	path         string
	failed, busy *ui.Signal[bool]
	edit         *ui.Signal[*kook.Folder]
}

func newFolderUI() folderUI {
	return folderUI{fold: map[kook.ID]*ui.Signal[bool]{}, failed: ui.NewSignal(false), busy: ui.NewSignal(false), edit: ui.NewSignal[*kook.Folder](nil)}
}
func (a *state) loadOpenFolders(id kook.ID) {
	if a.config == "" || id == "" {
		return
	}
	f := &a.rail
	f.path = filepath.Join(filepath.Dir(a.config), "folders-"+hex.EncodeToString([]byte(id))+".json")
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var open []kook.ID
	if err == nil {
		err = json.Unmarshal(data, &open)
	}
	if err != nil {
		a.notice.Set("读取服务器文件夹状态失败 " + err.Error())
		return
	}
	for _, key := range open {
		f.folded(key).Set(false)
	}
}
func (f *folderUI) folded(key kook.ID) *ui.Signal[bool] {
	if f.fold[key] == nil {
		f.fold[key] = ui.NewSignal(true)
	}
	return f.fold[key]
}
func (a *state) saveOpenFolders() {
	f := &a.rail
	if f.path == "" || a.folders.Peek() == nil {
		return
	}
	open := []kook.ID{}
	for _, item := range *a.folders.Peek() {
		if item.ID != "" && !f.folded(item.ID).Peek() {
			open = append(open, item.ID)
		}
	}
	data, err := json.Marshal(open)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(f.path), 0700)
	}
	if err == nil {
		err = os.WriteFile(f.path, data, 0600)
	}
	if err != nil {
		a.notice.Set("保存服务器文件夹状态失败 " + err.Error())
	}
}

func standalone(id kook.ID) kook.Folder { return kook.Folder{Guilds: []kook.ID{id}} }
func folderList(raw []kook.Folder, gs []kook.Guild) []kook.Folder {
	seen := map[kook.ID]bool{}
	var out []kook.Folder
	for _, f := range raw {
		var ids []kook.ID
		for _, id := range f.Guilds {
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			if f.ID == "" || f.ID == "0" {
				out = append(out, standalone(id))
			} else {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			f.Guilds = ids
			out = append(out, f)
		}
	}
	for _, g := range gs {
		if !seen[g.ID] {
			out = append(out, standalone(g.ID))
		}
	}
	return out
}

func (a *state) loadFolders() {
	c, gs := a.account.Peek(), a.guilds.Peek()
	rail := &a.rail
	if rail.busy.Peek() {
		return
	}
	rail.busy.Set(true)
	async(context.Background(), func() ([]kook.Folder, error) { return c.Folders(context.Background()) }, func(raw []kook.Folder, err error) {
		if a.account.Peek() != c || a.guilds.Peek() != gs {
			return
		}
		rail.busy.Set(false)
		rail.failed.Set(err != nil)
		if err != nil {
			a.notice.Set("读取服务器文件夹失败 " + err.Error())
			return
		}
		a.applyFolders(raw, *gs)
	})
}
func (a *state) applyFolders(raw []kook.Folder, gs []kook.Guild) {
	list := folderList(raw, gs)
	a.rail.failed.Set(false)
	if old := a.folders.Peek(); old != nil && reflect.DeepEqual(*old, list) {
		return
	}
	a.folders.Set(&list)
}

type guildDrag struct {
	list *[]kook.Folder
	i, j int
}

func moveGuild(src, dst guildDrag, zone int) []kook.Folder {
	if src.list != dst.list || src == dst {
		return nil
	}
	list := slices.Clone(*src.list)
	from, to := list[src.i], list[dst.i]
	folder := src.j < 0 && from.ID != ""
	if folder && (dst.j >= 0 || zone == 0) || zone == 0 && (src.i == dst.i || dst.j >= 0) {
		return nil
	}
	if src.i == dst.i && src.j >= 0 && dst.j >= 0 {
		ids := slices.Clone(from.Guilds)
		gid := ids[src.j]
		ids = slices.Delete(ids, src.j, src.j+1)
		idx := dst.j
		if idx > src.j {
			idx--
		}
		if zone > 0 {
			idx++
		}
		list[src.i].Guilds = slices.Insert(ids, idx, gid)
		return list
	}
	moved := from
	target := dst.i
	if src.j >= 0 {
		moved = standalone(from.Guilds[src.j])
		list[src.i].Guilds = slices.Delete(slices.Clone(from.Guilds), src.j, src.j+1)
	}
	if src.j < 0 || len(list[src.i].Guilds) == 0 {
		if src.i == dst.i {
			list[src.i] = moved
			return list
		}
		list = slices.Delete(list, src.i, src.i+1)
		if target > src.i {
			target--
		}
	}
	switch {
	case zone == 0:
		if to.ID == "" {
			for {
				key := kook.ID(strconv.Itoa(10000000 + rand.IntN(89999999)))
				if !slices.ContainsFunc(list, func(f kook.Folder) bool { return f.ID == key }) {
					to.ID = key
					break
				}
			}
			color := defaultFolderColor
			to.Color = &color
		}
		to.Guilds = append(slices.Clone(to.Guilds), moved.Guilds[0])
		list[target] = to
	case dst.j >= 0:
		idx := dst.j
		if zone > 0 {
			idx++
		}
		list[target].Guilds = slices.Insert(slices.Clone(to.Guilds), idx, moved.Guilds[0])
	default:
		if zone > 0 {
			target++
		}
		list = slices.Insert(list, target, moved)
	}
	return list
}

func (a *state) syncFolders(base *[]kook.Folder, next []kook.Folder, settings bool) {
	if next == nil || a.folders.Peek() != base || a.rail.busy.Peek() || a.rail.failed.Peek() {
		return
	}
	if reflect.DeepEqual(*base, next) {
		a.rail.edit.Set(nil)
		return
	}
	c := a.account.Peek()
	a.rail.busy.Set(true)
	a.folders.Set(&next)
	async(context.Background(), func() (struct{}, error) {
		return struct{}{}, c.SaveFolders(context.Background(), next, settings)
	}, func(_ struct{}, err error) {
		if a.account.Peek() != c || a.folders.Peek() != &next {
			return
		}
		a.rail.busy.Set(false)
		if err != nil {
			a.folders.Set(base)
			a.notice.Set("服务器文件夹同步失败，已恢复原排列 " + err.Error())
			return
		}
		a.rail.edit.Set(nil)
		a.saveOpenFolders()
	})
}
func (a *state) folderMenu(d guildDrag) func(*ui.Menu) {
	return func(m *ui.Menu) {
		if d.list != a.folders.Peek() || a.rail.failed.Peek() {
			return
		}
		f := (*d.list)[d.i]
		if f.ID != "" {
			m.Item("文件夹设置").Disabled(a.rail.busy.Peek()).OnClick(func() { a.rail.edit.Set(&(*d.list)[d.i]) })
			m.Item("解散文件夹").Disabled(a.rail.busy.Peek()).OnClick(func() {
				var items []kook.Folder
				for _, id := range f.Guilds {
					items = append(items, standalone(id))
				}
				a.syncFolders(d.list, slices.Replace(slices.Clone(*d.list), d.i, d.i+1, items...), false)
			})
			m.Separator()
		}
		for _, fold := range []bool{false, true} {
			if !slices.ContainsFunc(*d.list, func(f kook.Folder) bool { return f.ID != "" && a.rail.folded(f.ID).Peek() != fold }) {
				continue
			}
			label := "展开所有文件夹"
			if fold {
				label = "折叠所有文件夹"
			}
			m.Item(label).OnClick(func() {
				for _, v := range *d.list {
					if v.ID != "" {
						a.rail.folded(v.ID).Set(fold)
					}
				}
				a.saveOpenFolders()
			})
		}
	}
}

func (a *state) guildTarget(el ui.Element, d guildDrag) ui.Element {
	if d.list == nil {
		return el
	}
	hint := ui.NewSignal(0)
	zone := func(src guildDrag, at ui.Point) int {
		r := el.Bounds()
		ratio := (at.Y - r.Y) / r.H
		if d.j < 0 && (src.j >= 0 || (*src.list)[src.i].ID == "") && ratio >= .28 && ratio <= .72 {
			return 0
		}
		if ratio < .5 {
			return -1
		}
		return 1
	}
	return el.DragFrom(func() any {
		if a.rail.busy.Peek() || a.rail.failed.Peek() {
			return nil
		}
		return d
	}).ContextMenu(a.folderMenu(d)).OnDragMove(func(src guildDrag, at ui.Point) {
		z := zone(src, at)
		if src.list != d.list || src == d || z == 0 && src.i == d.i || d.j >= 0 && src.j < 0 && (*src.list)[src.i].ID != "" {
			hint.Set(0)
			return
		}
		if z == 0 {
			z = 2
		}
		hint.Set(z)
	}).OnDragOver(func(src guildDrag, on bool) {
		if !on {
			hint.Set(0)
		}
	}).DrawOver(func(p *ui.Painter, r ui.Rect) {
		switch hint.Get() {
		case 2:
			p.Fill(r, blue.Alpha(.4), 12)
		case 1, -1:
			y := r.Y + 1
			if hint.Peek() == 1 {
				y = r.Y + r.H - 1
			}
			p.Line(r.X, y, r.X+r.W, y, 3, blue)
		}
	}).OnDrop(func(src guildDrag, at ui.Point) {
		a.syncFolders(d.list, moveGuild(src, d, zone(src, at)), false)
	})
}

func folderColor(c *int) s.Color {
	v := defaultFolderColor
	if c != nil {
		v = *c
	}
	return s.RGB(uint8(v>>16), uint8(v>>8), uint8(v))
}

func (a *state) folderEditor() {
	ui.Dynamic(func() {
		target := a.rail.edit.Get()
		if target == nil {
			return
		}
		name := ui.NewSignal(target.Name)
		initial := defaultFolderColor
		if target.Color != nil {
			initial = *target.Color
		}
		code := ui.NewSignal(fmt.Sprintf("#%06X", initial))
		failure := ui.NewSignal("")
		closePanel := func() {
			if !a.rail.busy.Peek() {
				a.rail.edit.Set(nil)
			}
		}
		submit := func() {
			raw := strings.TrimPrefix(strings.TrimSpace(code.Peek()), "#")
			v, err := strconv.ParseUint(raw, 16, 24)
			if err != nil || len(raw) != 6 {
				failure.Set("请输入六位十六进制颜色")
				return
			}
			color := int(v)
			base := a.folders.Peek()
			next := slices.Clone(*base)
			for i := range next {
				if next[i].ID == target.ID {
					if next[i].Name != target.Name || !reflect.DeepEqual(next[i].Color, target.Color) {
						failure.Set("文件夹已在其他设备修改，请重新打开设置")
						return
					}
					next[i].Name = name.Peek()
					next[i].Color = &color
					a.syncFolders(base, next, true)
					return
				}
			}
			failure.Set("文件夹已在其他设备解散")
		}
		ui.Overlay(func() {
			ui.Box().Modal().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex("#05080F").Alpha(.63))).Children(func() {
				ui.Shortcut(0, ui.KeyEscape, closePanel)
				ui.Column().Style(a.dialogMotion(), s.Width(384), s.Background(panel), s.Radius(12), s.Gap(12), s.Padding(20)).Children(func() {
					title("文件夹设置")
					note("文件夹名称")
					ui.TextInput(name).MaxLength(32).Placeholder("未命名文件夹").OnSubmit(submit).Label("文件夹名称")
					note("文件夹颜色")
					ui.Row().Style(s.Align(s.Center), s.Gap(9)).Children(func() {
						for i, v := range []int{defaultFolderColor, 0xff8080, 0xff80ff, 6730751, 3591294} {
							label := []string{"淡紫", "珊瑚红", "洋红", "天蓝", "翠绿"}[i]
							text := fmt.Sprintf("#%06X", v)
							ui.Box().Label(label).Tooltip(label).OnClick(func() { code.Set(text) }).Style(s.Size(32), s.Radius(16), s.Background(folderColor(&v)), s.Cursor(s.CursorPointer), s.BorderWidth(3), s.BorderColor(func() s.Color {
								if strings.EqualFold(text, code.Get()) {
									return white
								}
								return panel
							}))
						}
						ui.Spacer()
						ui.TextInput(code).MaxLength(7).Label("颜色代码").Style(s.Width(110))
					})
					ui.Dynamic(func() {
						if msg := failure.Get(); msg != "" {
							note(msg)
						}
					})
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Spacer()
						ui.Button("取消").Disabled(a.rail.busy.Get).OnClick(closePanel)
						ui.PrimaryButton("保存").Disabled(a.rail.busy.Get).OnClick(submit)
					})
				})
			})
		})
	})
}
