package app

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/share"
	"cdapp-go/internal/voice"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func solidGlyph(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24"><path fill="currentColor" fill-rule="evenodd" d="` + path + `"/></svg>`))
}

var hangUp = solidGlyph("M1 13C1 5 23 5 23 13V15Q23 16 22 16.4L18 17.5Q16 18 16 16V13Q16 10 12 10Q8 10 8 13V16Q8 18 6 17.5L2 16.4Q1 16 1 15Z")
var dockMic = solidGlyph("M8 5a4 4 0 0 1 8 0v6a4 4 0 0 1-8 0Z M4 10h2v1a6 6 0 0 0 12 0v-1h2v1a8 8 0 0 1-7 7.94V21h3v2H8v-2h3v-2.06A8 8 0 0 1 4 11Z")
var dockHead = solidGlyph("M1.5 12a10.5 10.5 0 1 1 21 0v5a5 5 0 0 1-5 5H16a2 2 0 0 1-2-2v-4a4 4 0 0 1 4-4h2a8 8 0 0 0-16 0h2a4 4 0 0 1 4 4v4a2 2 0 0 1-2 2H6.5a5 5 0 0 1-5-5Z")
var dockGear = solidGlyph("M10 1h4l.8 3 1.8.8 2.7-1.5 2.7 3-1.6 2.6.7 1.9 2.4.8v3.1l-3 1-.8 1.7 1.1 2.4-2.7 2.2-2.5-1.3-1.7.6-.6 2h-3.6l-.7-2.4-2-.9-2.3 1-2.3-2.6 1.2-2.6-.7-1.8-2.5-.8v-3.5l2.7-.9.8-1.8-1.1-2.3 2.8-2.5 2.4 1.4 1.4-.5Z M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0")
var waveform = glyph("M3 9v6M7 5v14M12 2v20M17 7v10M21 10v4")
var broadcast = glyph("M4 5a15 15 0 0 1 15 15M4 10a10 10 0 0 1 10 10M4 15a5 5 0 0 1 5 5M4 20h.1")
var present = solidGlyph("M4 2H20a3 3 0 0 1 3 3v10a3 3 0 0 1-3 3H4a3 3 0 0 1-3-3V5a3 3 0 0 1 3-3Z M6 14Q6 8 13 8V5L19 10L13 15V12Q9 11 6 14Z M11 19H13V21H16V23H8V21H11Z")
var playScreen = glyph("M3 4H21V18H3ZM10 8L15 11L10 14ZM9 21H15")

func (m *mediaUI) latencyIcon() {
	hovered := ui.NewSignal(false)
	color := func() s.Color {
		ms := m.latency.Get()
		switch {
		case ms >= 200:
			return s.Hex("#EF5261")
		case ms >= 100:
			return s.Hex("#E8A034")
		case ms > 0:
			return s.Hex("#36BC79")
		default:
			return soft
		}
	}
	label := func() string {
		if ms := m.latency.Get(); ms > 0 {
			return fmt.Sprintf("%d ms", ms)
		}
		return "正在测量语音网关延迟"
	}
	icon := ui.Box().Label("语音网关延迟").Description(label).OnHover(hovered.Set).Style(
		s.Size(32), s.Radius(8), s.Background(func() s.Color { return color().Alpha(.09) }), s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Icon(broadcast).Style(s.Size(17), s.TextColor(color))
	})
	ui.Show(func() bool { return hovered.Get() || m.latency.Get() > 100 }, func() {
		ui.AttachTo(icon, ui.Placement{Side: ui.SideTop, Align: s.Center, Offset: 6}, func(tip ui.Element) {
			tip.IgnoreInput(true).Style(s.Padding(4, 8), s.Radius(5), s.Background(s.Palette.Inverse))
			ui.Text(label).Style(s.FontSize(13), s.TextColor(s.Palette.InverseText), s.NoWrap(true))
		})
	})
}

func (a *state) mediaBar() {
	m := a.media
	ui.Dynamic(func() {
		entry := m.retry.Get()
		if entry == nil || m.voice.Get() != nil {
			return
		}
		ui.Row().Style(s.Height(48), s.Align(s.Center), s.PaddingX(10), s.Gap(6)).Children(func() {
			ui.Text(entry.ch.Name).Style(s.Width(0), s.Grow(1), s.MaxLines(1), s.Ellipsis("…"))
			a.action("重新加入", nil, func() {
				if entry.ch.Locked {
					m.passwordDialog.Set(entry)
					return
				}
				a.enterVoice(*entry)
			})
			tool("关闭重试", closeIcon, nil, func() { m.retry.Set(nil) })
		})
	})
	ui.Show(func() bool { return m.voice.Get() != nil }, func() {
		ui.Column().Style(s.Height(102), s.Padding(9, 13, 12, 13), s.Gap(7), s.BorderWidth(0, 0, 1, 0), s.BorderColor(soft.Alpha(.09))).Children(func() {
			ui.Row().Style(s.Height(42), s.Align(s.Center), s.Gap(8)).Children(func() {
				m.latencyIcon()
				ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(1), s.Cursor(s.CursorPointer)).OnClick(func() {
					a.settings.Set(false)
					a.side.Set(true)
					a.filter.Set("")
					if m.guild.ID != "" && a.guild.Peek().ID != m.guild.ID {
						if m.access.Peek()&kook.ChannelView != 0 {
							a.selectGuildAt(m.guild, m.room.Channel)
						} else {
							a.selectGuild(m.guild)
						}
						return
					}
					if list := a.channels.Peek(); list != nil {
						for _, ch := range *list {
							if ch.ID != m.room.Channel {
								continue
							}
							if fold := a.collapsed[ch.Parent]; fold != nil {
								fold.Set(false)
							}
							if a.canReadVoice(ch) {
								a.open(ch)
							}
							return
						}
					}
				}).Children(func() {
					ui.Text(func() string {
						if v := m.voice.Get(); v != nil {
							if v.Status == "已连接" {
								return "语音已连接"
							}
							return v.Status
						}
						return ""
					}).Style(s.TextColor(func() s.Color {
						if a.theme.Get().Light {
							return s.Hex("#168652")
						}
						return s.Hex("#72DBA1")
					}), s.FontWeight(s.Medium), s.FontSize(16))
					ui.Text(func() string {
						name := m.guild.Name
						if name == "" {
							name = a.guild.Get().Name
						}
						if name == "" {
							return m.name.Get()
						}
						return m.name.Get() + " / " + name
					}).Style(s.TextColor(soft), s.FontSize(12), s.MaxLines(1), s.Ellipsis("…"))
				})
				tool("语音设置", waveform, nil, func() { a.section.Set("语音设置"); a.settings.Set(true) }).Style(s.Size(28))
				tool("离开语音", hangUp, nil, func() { m.nextRoom = nil; m.leave() }).Style(s.Size(30))
			})
			ui.Row().Style(s.Gap(8), s.Height(32)).Children(func() {
				button := func(label string, icon *ui.SVG, on func() bool) ui.Element {
					return ui.Box().Label(label).Tooltip(label).Style(s.Width(0), s.Grow(1), s.Height(32), s.Radius(7), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center), s.Background(func() s.Color {
						if on() {
							return blue
						}
						if a.theme.Get().Light {
							return s.Hex("#DEE1EA")
						}
						return s.Hex("#414249")
					}), s.Hover(s.Background(active))).Children(func() { ui.Icon(icon).Style(s.Size(22), s.TextColor(white)) })
				}
				release := func() {
					if m.talk != nil {
						m.talk.Mouse.Store(false)
					}
					if m.holding.Peek() {
						m.holding.Set(false)
						select {
						case m.commands <- voice.Command{Kind: "release"}:
						default:
							m.leave()
							a.notice.Set("语音繁忙，已断开以停止发言")
						}
					}
				}
				ui.OnCleanup(release)
				button("按住说话", dockMic, func() bool { return m.holding.Get() || m.talking.Get() }).OnPress(func(down bool) {
					if !down {
						release()
						return
					}
					if v := m.voice.Peek(); v != nil && v.Status == "已连接" && !v.Deaf && !v.Self.IsServerMuteHeadset && v.Self.CanSpeak() {
						if m.talk != nil && m.talk.Key.Load() != 0 {
							if !v.Mic {
								a.notice.Set("请先打开麦克风，再按住说话")
								return
							}
							m.talk.Mouse.Store(true)
							return
						}
						if v.Mic {
							return
						}
						m.holding.Set(true)
						a.control("hold", 0)
					}
				})
				ui.Dynamic(func() {
					if m.send.status.Get() != "" {
						open := ui.NewSignal(false)
						btn := button("管理屏幕共享", monitor, func() bool { return true }).OnClick(func() { toggle(open) })
						ui.Popover(btn, open, func(box ui.Element) {
							box.Style(s.Width(208), s.Padding(7), s.Background(panel), s.Gap(3))
							ui.Dynamic(func() {
								if m.send.status.Get() == "正在共享" {
									a.audienceList(&m.send)
									a.action("预览我的共享", nil, func() { open.Set(false); a.startStream(share.Options{Liver: m.room.Me}) })
									ui.Dynamic(func() {
										label := fmt.Sprintf("共享画质   %dp  %d 帧", m.res.Get(), m.fps.Get())
										if m.updateBusy.Get() {
											label = "正在应用画质…"
										}
										a.action(label, nil, func() {
											open.Set(false)
											m.shareOpen.Set(true)
										}).Disabled(m.updateBusy.Get)
									})
								} else {
									note(m.send.status.Get())
								}
							})
							a.action("停止共享", nil, func() { open.Set(false); m.send.stop() }).Style(s.TextColor(s.Hex("#EF6067")))
						})
					} else {
						button("共享屏幕", present, func() bool { return false }).OnClick(a.picker).Disabled(func() bool { v := m.voice.Get(); return v == nil || v.Status != "已连接" })
					}
				})
				ui.Dynamic(func() {
					active := m.watch.status.Get() != ""
					open := m.watchList
					btn := button("观看共享", playScreen, func() bool { return active || open.Get() }).OnClick(func() { toggle(open) })
					ui.Popover(btn, open, func(box ui.Element) {
						box.Style(s.Width(220), s.Padding(6), s.Background(panel))
						ui.Dynamic(func() {
							m.roomLive.Get()
							v := m.voice.Get()
							if v == nil {
								return
							}
							if status := m.watch.status.Get(); status != "" {
								note(status)
								if m.watching == v.Me {
									a.audienceList(&m.send)
								} else {
									a.audienceList(&m.watch)
								}
								if status != "正在启动" {
									a.action("返回观看", nil, func() {
										open.Set(false)
										m.overview.Set(m.watching)
									})
									a.action("刷新画面", nil, func() { open.Set(false); a.refreshWatch() })
								}
								stopLabel := "停止观看"
								if m.watching == v.Me {
									stopLabel = "关闭预览"
								}
								a.action(stopLabel, nil, func() { open.Set(false); m.stopWatching() })
							}
							found := false
							if m.send.status.Get() == "正在共享" && a.canWatch(v.Me) {
								found = true
								a.action("预览我的共享", func() bool { return m.watching == v.Me }, func() { open.Set(false); a.startStream(share.Options{Liver: v.Me}) })
							}
							for _, p := range v.Peers {
								if p.Key() == v.Me {
									continue
								}
								if a.canWatch(p.Key()) {
									found = true
									a.action(p.Name(), func() bool { return m.watching == p.Key() }, func() { open.Set(false); a.startStream(share.Options{Liver: p.Key()}) })
								}
							}
							if !found && !active {
								note("暂无成员共享屏幕")
							}
						})
					})
				})
				model := ui.NewSignal(false)
				noiseBtn := button("麦克风降噪", waveform, func() bool { return a.audio != nil && a.audio.cfg.Get().Noise }).Disabled(a.audio == nil).OnClick(func() { v := a.audio.cfg.Peek(); v.Noise = !v.Noise; a.audio.cfg.Set(v) })
				noiseBtn.OnPointer(func(e ui.PointerEvent) {
					if e.Button == 1 && e.Kind == ui.PointerRelease {
						model.Set(true)
					}
				})
				ui.Popover(noiseBtn, model, func(box ui.Element) {
					box.Style(s.Width(250), s.Padding(14), s.Background(panel), s.Radius(9), s.Gap(10))
					ui.Text("降噪模型").Style(s.FontSize(16), s.FontWeight(s.Bold))
					a.modelPicker()
					a.noiseStatus()
				})
			})
		})
	})
}
