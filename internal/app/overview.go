package app

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/rtc"
	"cdapp-go/internal/share"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
)

var watchWide = glyph("M4 10V4h6 M14 20h6v-6 M4 4l6 6 M14 14l6 6")
var watchFit = glyph("M10 4v6H4 M20 14h-6v6 M4 4l6 6 M14 14l6 6")
var watchStop = glyph("M3 4h18v13H3z M12 17v4 M8 21h8 M9 8l6 5 M9 13l6-5")
var watchMix = glyph("M3 7h4 M11 7h10 M3 17h10 M17 17h4 M7 4h4v6H7z M13 14h4v6h-4z")
var watchWhite = s.Hex("#F2F3F5")
var watchMuted = s.Hex("#B5BAC1")
var watchRed = s.Hex("#DA373C")

func (a *state) watchFull(on bool) {
	if a.media.fullscreen.Peek() == on {
		return
	}
	a.media.fullscreen.Set(on)
	if a.window != nil {
		a.window().SetFullScreen(on)
	}
}
func (a *state) hideOverview() {
	a.watchFull(false)
	a.media.zoomed.Set(false)
	a.media.overview.Set("")
}
func (a *state) toggleWatchZoom() {
	if a.media.fullscreen.Peek() {
		a.watchFull(false)
		return
	}
	toggle(a.media.zoomed)
}
func (a *state) watchChat() {
	a.hideOverview()
	m := a.media
	if m.room.Guild != a.guild.Peek().ID {
		a.selectGuildAt(m.guild, m.room.Channel)
		return
	}
	if list := a.channels.Peek(); list != nil {
		for _, ch := range *list {
			if ch.ID == m.room.Channel && a.canReadVoice(ch) {
				a.open(ch)
				return
			}
		}
	}
}
func watchTool(label string, icon *ui.SVG, click func()) ui.Element {
	return ui.Box().Role(ui.RoleButton).Focusable().Label(label).Tooltip(label).OnShortcut(0, ui.KeyEnter, click).OnClick(click).Style(s.Size(38), s.Shrink(0), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Hex("#35363C")))).Children(func() { ui.Icon(icon).Style(s.Size(21), s.TextColor(watchWhite)) })
}
func (a *state) watchOverview(id kook.ID) {
	m := a.media
	local := id == m.room.Me
	mix := ui.NewSignal(false)
	compact := func() bool { return m.zoomed.Get() || m.fullscreen.Get() }
	escape := func() {
		switch {
		case mix.Peek():
			mix.Set(false)
		case m.fullscreen.Peek():
			a.watchFull(false)
		case m.zoomed.Peek():
			m.zoomed.Set(false)
		default:
			a.hideOverview()
		}
	}
	ui.Shortcut(0, ui.KeyEscape, escape)
	ui.Shortcut(0, ui.KeyF11, func() { a.watchFull(!m.fullscreen.Peek()) })
	root := ui.Column().Focusable().AutoFocus().OnShortcut(0, ui.KeyEscape, escape)
	ui.Watch(func() [2]bool { return [2]bool{m.fullscreen.Get(), m.zoomed.Get()} }, func(next, prev [2]bool) { root.Focus() })
	root.Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.Background(s.Hex("#050506")), s.TextColor(watchWhite), s.Overflow(s.Clip)).Children(func() {
		ui.Show(func() bool { return !m.fullscreen.Get() }, func() {
			ui.Row().Style(s.Height(48), s.PaddingX(13), s.Gap(9), s.Align(s.Center)).Children(func() {
				ui.Icon(speaker).Style(s.Size(20), s.TextColor(watchMuted))
				ui.Text(m.name.Get).Style(s.FontWeight(s.Bold), s.MaxLines(1), s.MaxWidth(145), s.Ellipsis("…"))
				ui.Box().Style(s.Width(1), s.Height(17), s.Background(s.Hex("#3C3D44")), s.MarginX(3))
				ui.Dynamic(func() { m.voice.Get(); u := a.audienceUser(id); avatar(u.Avatar, u.Name(), 22) })
				ui.Text(func() string { m.voice.Get(); return a.audienceUser(id).Name() + " 的屏幕" }).Style(s.Grow(1), s.Width(0), s.MaxLines(1), s.Ellipsis("…"))
				ui.Dynamic(func() {
					st := m.videoStats.Get()
					if st.Height > 0 {
						label := fmt.Sprintf("%dp", st.Height)
						if st.FPS > 0 {
							label += fmt.Sprintf("  %d FPS", st.FPS)
						}
						ui.Text(label).Style(s.FontSize(12), s.TextColor(watchMuted))
					}
				})
				label := "直播"
				if local {
					label = "预览"
				}
				ui.Text(label).Style(s.Background(watchRed), s.Radius(4), s.Padding(2, 6), s.FontWeight(s.Bold), s.FontSize(12))
				watchTool("频道文字", bubble, a.watchChat)
			})
		})
		a.watchCanvas()
		a.watchControls(id, mix)
		ui.Show(mix.Get, func() {
			ui.OnCleanup(a.saveMix)
			ui.Row().Style(s.PaddingY(6), s.Justify(s.Center), s.Gap(8)).Children(func() {
				row := func(draw func()) {
					ui.Column().Style(s.Width(238), s.Shrink(1), s.Gap(5), s.Padding(9, 11), s.Radius(10), s.Background(panel), s.TextColor(white)).Children(draw)
				}
				row(func() { m.shareVolumeRow(id, "共享声音") })
				row(func() { m.micVolumeRow(id, m.room, "成员麦克风") })
			})
		}, func() { ui.Show(func() bool { return !compact() }, func() { a.watchParticipants(id) }) })
	})
}

func (a *state) watchControls(id kook.ID, mix *ui.Signal[bool]) {
	m := a.media
	local := id == m.room.Me
	ui.Row().Label("共享控制栏").Style(s.Height(58), s.Shrink(0), s.PaddingX(12), s.Gap(6), s.Align(s.Center), s.Background(s.Hex("#101115"))).Children(func() {
		if !local {
			value := m.shareVolumeSignal(id)
			ui.DynamicOn(func() bool { return value.Get() == 0 }, func(muted bool) {
				if muted {
					watchTool("恢复共享声音", speakerOff, func() {
						value.Set(float64(m.restoreVolume("share:"+id, 100)))
					})
				} else {
					watchTool("共享静音", speaker, func() { value.Set(0) })
				}
			})
			volumeSlider(value, 100, "共享音量").Style(s.Width(164), s.MinWidth(78), s.Shrink(1))
			ui.Text(func() string { return fmt.Sprintf("%.0f%%", value.Get()) }).Style(s.Width(42), s.FontSize(13), s.TextColor(watchMuted))
			watchTool("分开调节声音", watchMix, func() { toggle(mix) }).Style(s.Background(func() s.Color {
				if mix.Get() {
					return s.Hex("#41434B")
				}
				return s.Transparent
			}))
		}
		ui.Spacer()
		group := func(draw func()) {
			ui.Row().Style(s.Padding(4), s.Gap(3), s.Align(s.Center), s.Background(s.Hex("#17181C")), s.BorderColor(s.Hex("#2A2B30")), s.BorderWidth(1), s.Radius(13)).Children(draw)
		}
		group(func() {
			ui.Dynamic(func() {
				v := m.voice.Get()
				if v == nil {
					return
				}
				mic, ml := micIcon, "关闭麦克风"
				if !v.Mic {
					mic, ml = micOff, "开启麦克风"
				}
				head, hl := headsetIcon, "停止收听"
				if v.Deaf {
					head, hl = headsetOff, "恢复收听"
				}
				watchTool(ml, mic, func() { a.control("mic", 0) })
				watchTool(hl, head, func() { a.control("deaf", 0) })
			})
		})
		watchTool("离开语音", hangUp, func() { m.nextRoom = nil; m.leave() }).Style(s.Width(58), s.Height(46), s.Radius(12), s.Background(watchRed), s.Hover(s.Background(s.Hex("#A1282D"))))
		ui.Spacer()
		group(func() {
			watchTool("刷新画面", refreshIcon, a.refreshWatch)
			label := "停止观看"
			if local {
				label = "关闭预览"
			}
			watchTool(label, watchStop, m.stopWatching)
			ui.Dynamic(func() {
				if !m.fullscreen.Get() {
					if m.zoomed.Get() {
						watchTool("返回总览", watchFit, a.toggleWatchZoom)
					} else {
						watchTool("放大画面", watchWide, a.toggleWatchZoom)
					}
					watchTool("全屏", clipExpand, func() { a.watchFull(true) })
				} else {
					watchTool("退出全屏", watchFit, func() { a.watchFull(false) })
				}
			})
		})
	})
}

func trackWatchPanel(current *ui.Signal[ui.Element], box ui.Element) {
	current.Set(box)
	ui.OnCleanup(func() {
		if current.Peek() == box {
			current.Set(ui.Element{})
		}
	})
}

// 视频是独立的 Win32 子窗口。菜单展开时缩小可视区，避免隐藏窗口触发暂停订阅。
func watchArea(r ui.Rect, menu ui.Element) ui.Rect {
	if !menu.Valid() {
		return r
	}
	menu.Size().Get()
	p := r.Intersect(menu.Bounds())
	if p.Empty() {
		return r
	}
	left, top := p.X-r.X, p.Y-r.Y
	right, bottom := r.W-left-p.W, r.H-top-p.H
	if max(left, right)*r.H > max(top, bottom)*r.W {
		if right > left {
			r.X = p.X + p.W
		}
		r.W = max(left, right)
	} else {
		if bottom > top {
			r.Y = p.Y + p.H
		}
		r.H = max(top, bottom)
	}
	return r
}

func (a *state) watchCanvas() {
	m := a.media
	canvas := ui.Box().Label("共享画面").Style(s.Grow(1), s.Height(0), s.MarginX(10), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex("#000000")), s.Overflow(s.Clip))
	canvas.Children(func() {
		ui.Text(m.watch.status.Get).Style(s.TextColor(watchMuted))
	})
	if a.window == nil {
		return
	}
	win := ui.Current()
	size := canvas.Size()
	scale := win.Scale()
	var last [4]int32
	place := func(rect [4]int32) {
		if rect == last {
			return
		}
		rc := rtc.Viewport(rect[0], rect[1], rect[2], rect[3])
		if rc == 0 {
			last = rect
		} else if rc != -1 {
			a.notice.Set(fmt.Sprintf("定位共享画面失败 %d", rc))
		}
	}
	ui.OnCleanup(func() { place([4]int32{}) })
	ui.Watch(func() [4]int32 {
		size.Get()
		win.Size().Get()
		status := m.watch.status.Get()
		if status == "" || status == "正在启动" || m.shareOpen.Get() || a.settings.Get() || m.passwordDialog.Get() != nil {
			return [4]int32{}
		}
		factor := scale.Get() * win.Zoom()
		px := func(v float32) int32 { return int32(math.Round(float64(v * factor))) }
		r := watchArea(canvas.Bounds(), m.peerPanel.Get())
		r = watchArea(r, m.movePanel.Get())
		return [4]int32{px(r.X), px(r.Y), px(r.W), px(r.H)}
	}, func(next, prev [4]int32) { place(next) })
}

func (a *state) watchParticipants(id kook.ID) {
	m := a.media
	page := ui.NewSignal(0)
	row := ui.Row().Style(s.Height(104), s.Padding(6, 8), s.Gap(8), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip))
	size := row.Size()
	row.Children(func() {
		ui.Dynamic(func() {
			v := m.voice.Get()
			if v == nil {
				return
			}
			m.roomLive.Get()
			m.send.status.Get()
			peers := a.roster(v)
			per := max(1, int(size.Get().Width-100)/156)
			pages := (len(peers) + per - 1) / per
			index := min(page.Get(), pages-1)
			if pages > 1 {
				watchTool("上一组成员", prevImage, func() { page.Set((index + pages - 1) % pages) })
			}
			for _, p := range peers[index*per : min(len(peers), (index+1)*per)] {
				pid := p.Key()
				active := pid == id
				live := active || a.canWatch(pid)
				card := ui.Column().Label(p.Name()).Style(s.Width(148), s.Height(90), s.Align(s.Center), s.Justify(s.Center), s.Radius(9), s.BorderWidth(2), s.Background(s.Hex("#23252B")), s.BorderColor(func() s.Color {
					if cur := m.speaking.Get(); cur != nil && cur.IsSpeaking(p) {
						return s.Palette.Success
					}
					if active {
						return s.Hex("#8A92C9")
					}
					return s.Transparent
				}))
				if live {
					card.Style(s.Cursor(s.CursorPointer), s.Background(s.Hex("#282D3B")), s.Hover(s.Background(s.Hex("#353C51"))))
					if active {
						card.Tooltip("放大画面").OnClick(a.toggleWatchZoom)
					} else {
						card.Tooltip("切换共享").OnClick(func() { a.startStream(share.Options{Liver: pid}) })
					}
				}
				if v.Status == "已连接" {
					a.peerRow(card, p, v)
				}
				card.Children(func() {
					avatar(p.Avatar, p.Name(), 44)
					if live {
						ui.Text("直播").Style(s.Position(s.Absolute), s.Top(4), s.Right(5), s.Background(watchRed), s.Padding(1, 4), s.Radius(4), s.FontSize(11))
					}
					ui.Row().Style(s.Position(s.Absolute), s.Left(6), s.Bottom(4), s.MaxWidth(134), s.Align(s.Center), s.Gap(4)).Children(func() {
						if live {
							ui.Icon(monitor).Style(s.Size(14))
						}
						if !p.CanSpeak() || pid == v.Me && !v.Mic || pid != v.Me && p.PausedProducer {
							ui.Icon(micOff).Style(s.Size(14), s.TextColor(watchMuted))
						}
						if p.IsServerMuteHeadset || pid == v.Me && v.Deaf || pid != v.Me && p.PausedHeadset {
							ui.Icon(headsetOff).Style(s.Size(14), s.TextColor(watchMuted))
						}
						ui.Text(p.Name()).Style(s.Shrink(1), s.FontSize(12), s.MaxLines(1), s.Ellipsis("…"))
					})
				})
			}
			if pages > 1 {
				watchTool("下一组成员", nextImage, func() { page.Set((index + 1) % pages) })
			}
		})
	})
}
