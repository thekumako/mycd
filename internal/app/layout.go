package app

import (
	"cdapp-go/internal/kook"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

var hashIcon = glyph("M10 3L6 21M18 3L14 21M4 9H21M3 15H20")
var searchIcon = glyph("M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0M15 15l6 6")

func (a *state) conversationColor() s.Color {
	if a.theme.Get().Light {
		return s.Hex("#FFFFFF")
	}
	return s.Hex("#323339")
}
func (a *state) dockColor() s.Color {
	if a.theme.Get().Light {
		return s.Hex("#EEF0F4")
	}
	return s.Hex("#36373E")
}

func (a *state) accountDock() {
	ui.Dynamic(func() {
		wide := a.side.Get()
		if !wide {
			ui.Column().Style(s.Align(s.Center), s.PaddingY(6)).Children(func() {
				if a.media.voice.Get() != nil {
					m := a.media
					if v := m.voice.Get(); v.Status == "已连接" {
						if m.send.status.Get() != "" {
							tool("停止共享", monitor, nil, m.send.stop)
						} else {
							tool("共享屏幕", present, nil, a.picker)
						}
						if m.watch.status.Get() != "" {
							tool("停止观看", playScreen, nil, m.stopWatching)
						}
						mic := micOff
						if v.Mic {
							mic = micIcon
						}
						head := headsetIcon
						if v.Deaf {
							head = headsetOff
						}
						tool("切换麦克风", mic, nil, func() { a.control("mic", 0) })
						tool("切换耳机", head, nil, func() { a.control("deaf", 0) })
					}
					tool("离开语音", hangUp, nil, func() { m.nextRoom = nil; m.leave(); m.closePanel() })
				}
				a.settingsButton()
			})
			return
		}
		ui.Column().Style(s.Background(a.dockColor), s.Radius(8), s.Margin(0, 8, 8, 8), s.Shrink(0), s.Overflow(s.Clip)).Children(func() {
			a.mediaBar()
			ui.Row().Style(s.Height(58), s.Padding(0, 12, 0, 9), s.Gap(5), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
				ui.Dynamic(func() {
					me := a.me.Get()
					if me.ID == "" {
						ui.Spacer()
						return
					}
					open := ui.NewSignal(false)
					btn := ui.Row().Style(s.Grow(1), s.Width(0), s.Padding(4), s.Radius(5), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover))).OnClick(func() { toggle(open) }).Children(func() {
						ui.Box().Style(s.Size(32), s.Shrink(0)).Children(func() {
							avatar(me.Avatar, me.Name(), 32)
							ui.Box().Style(s.Position(s.Absolute), s.Right(-2), s.Bottom(-2), s.Size(14), s.Radius(7), s.BorderWidth(2), s.BorderColor(a.dockColor), s.Background(func() s.Color {
								if a.network.Get() != "" {
									return s.Hex("#E8A034")
								}
								return s.Hex("#36BC79")
							}))
						})
						ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(1)).Children(func() {
							ui.Text(me.Name()).Style(s.FontSize(16), s.MaxLines(1), s.Ellipsis("…"), s.FontWeight(s.Bold))
							statusRow := ui.Row().Style(s.Gap(4), s.Width(s.Fill), s.Align(s.Center))
							space := statusRow.Size()
							statusRow.Children(func() {
								ui.Show(func() bool { v := a.media.voice.Get(); return v != nil && v.Status == "已连接" }, func() { ui.Icon(speaker).Style(s.Size(12), s.TextColor(s.Palette.Success)) })
								status := func(compact bool) string {
									if v := a.media.voice.Get(); v != nil {
										if v.Status != "已连接" {
											return v.Status
										}
										if sp := a.media.speaking.Get(); sp != nil && sp.LocalSpeaking {
											return "正在说话"
										}
										if a.audio != nil {
											if key := a.audio.cfg.Get().TalkKey; key != 0 {
												if !v.Mic {
													if compact {
														return "已静音"
													}
													return "按键说话已静音"
												}
												if a.media.talking.Get() {
													return "正在说话"
												}
												if compact {
													return "按键说话"
												}
												return "按住 " + talkName(key) + " 说话"
											}
										}
										if compact {
											return "语音中"
										}
										return "在语音频道中"
									}
									if a.network.Get() != "" {
										return "重新连接中"
									}
									return "在线"
								}
								ui.Text(func() string { return status(space.Get().Width < 106) }).Tooltip(func() string { return status(false) }).Style(s.Shrink(1), s.MaxLines(1), s.Ellipsis("…"), s.FontSize(13), s.TextColor(soft))
							})
						})
					})
					a.profile(btn, open, me)
				})
				controls := ui.NewMemo(func() [5]bool {
					v := a.media.voice.Get()
					if v == nil || v.Status != "已连接" {
						return [5]bool{}
					}
					return [5]bool{true, v.Mic, v.Deaf, v.Self.CanSpeak(), v.Self.IsServerMuteHeadset}
				})
				ui.Dynamic(func() {
					controls.Get()
					a.voiceButtons(a.media.voice.Peek())
				})
				a.settingsButton()
			})
		})
	})
}

func (a *state) channelHeader(ch kook.Channel, query *ui.Signal[string]) {
	ui.Row().Style(s.Height(49), s.PaddingX(12), s.Align(s.Center), s.Gap(8), s.Background(a.conversationColor), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		a.channelButton()
		if ch.ID == "" && a.private.Get() {
			ui.Icon(bubble).Style(s.TextColor(soft), s.Size(20))
			ui.Text("私信").Style(s.FontWeight(s.Bold), s.FontSize(16))
			return
		}
		if ch.Direct != "" {
			ui.Text("@").Style(s.TextColor(soft), s.FontSize(19))
		} else if ch.Type == 2 {
			ui.Icon(speaker).Style(s.TextColor(soft), s.Size(19))
		} else {
			ui.Icon(hashIcon).Style(s.TextColor(soft), s.Size(21))
		}
		heading := func() { ui.Text(ch.Name).Style(s.FontWeight(s.Bold), s.FontSize(16), s.MaxLines(1), s.Ellipsis("…")) }
		ui.Row().Style(s.Grow(1), s.Width(0), s.Overflow(s.Clip)).Children(func() {
			if ch.Direct != "" {
				a.profileAnchor(kook.User{ID: ch.Direct, Username: ch.Name}, heading)
			} else {
				heading()
			}
		})
		if ch.ID == "" {
			return
		}
		tool("刷新", refreshIcon, nil, a.refresh)
		if ch.Direct == "" {
			tool("成员", peopleIcon, a.people.Get, func() {
				a.settings.Set(false)
				toggle(a.people)
				a.syncMembers()
				if a.people.Get() && a.members.Peek() == nil {
					a.loadMembers()
				}
			})
		}
		ui.Row().Style(s.Width(182), s.Height(28), s.Align(s.Center), s.Gap(5), s.PaddingX(6), s.Radius(5), s.Background(ink)).Children(func() {
			ui.TextInput(query).Placeholder("搜索已加载的消息").Style(s.Width(0), s.Grow(1), s.FontSize(13), s.Height(27), s.BorderWidth(0), s.Background(s.Transparent))
			ui.Dynamic(func() {
				if query.Get() == "" {
					ui.Icon(searchIcon).Style(s.Size(16), s.TextColor(soft))
				} else {
					tool("清除搜索", closeIcon, nil, func() { query.Set("") }).Style(s.Size(22))
				}
			})
		})
	})
}
func matchMessage(m kook.Message, q string) bool {
	return q == "" || strings.Contains(strings.ToLower(m.Content), q) || strings.Contains(strings.ToLower(m.Author.Name()), q)
}
func dateLine(day string) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18, 8, 18), s.Gap(12), s.Align(s.Center)).Children(func() {
		rule := func() { ui.Box().Style(s.Grow(1), s.Height(1), s.Background(s.Palette.Border)) }
		rule()
		ui.Text(day).Style(s.TextColor(soft), s.FontWeight(s.Medium), s.FontSize(12))
		rule()
	})
}
