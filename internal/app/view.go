package app

import (
	"cdapp-go/internal/kook"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"net/url"
	"strings"
	"time"
)

var (
	ink     = s.Palette.Background
	panel   = s.Palette.Surface
	surface = s.Palette.Surface
	hover   = s.Palette.SurfaceHover
	active  = s.Palette.SurfacePressed
	white   = s.Palette.Text
	soft    = s.Palette.TextMuted
	blue    = s.Palette.Accent
)

func mediaURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && (u.Hostname() == "kookapp.cn" || strings.HasSuffix(u.Hostname(), ".kookapp.cn") || strings.HasSuffix(u.Hostname(), ".kookapp.com") || strings.HasSuffix(u.Hostname(), ".kaiheila.cn"))
}
func avatar(src, name string, size float32) {
	if mediaURL(src) {
		netimage.Image(src, netimage.Options{MaxSide: 96, NoFade: true}).Style(s.Size(size), s.Radius(size/2), s.Shrink(0))
		return
	}
	ui.Box().Style(s.Size(size), s.Shrink(0), s.Radius(size/2), s.Background(active), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Text(initial(name)).Style(s.FontWeight(s.Bold)) })
}

func title(text string)         { ui.Text(text).Style(s.FontSize(16), s.FontWeight(s.Bold)) }
func note(text string)          { ui.Text(text).Style(s.FontSize(13), s.TextColor(soft)) }
func toggle(b *ui.Signal[bool]) { b.Set(!b.Get()) }
func initial(name string) string {
	for _, r := range name {
		return strings.ToUpper(string(r))
	}
	return "?"
}
func actionRow(selected func() bool, click func()) ui.Element {
	over := ui.NewSignal(false)
	color := func() s.Color {
		if selected != nil && selected() {
			return active
		}
		if over.Get() {
			return hover
		}
		return panel
	}
	return ui.Row().Style(tactile, s.Cursor(s.CursorPointer), s.FontWeight(s.Medium), s.Overflow(s.Clip), s.Background(color), s.Height(33), s.Shrink(0), s.Radius(6), s.Align(s.Center), s.PaddingX(11)).OnHover(over.Set).OnClick(click)
}

func (a *state) action(label string, selected func() bool, click func()) ui.Element {
	return actionRow(selected, click).Children(func() { ui.Text(label) })
}

const channelLock = "M13.5 5h1V4a3.5 3.5 0 0 1 7 0v1h1v6.5h-9z M16.4 5h3.2V4a1.6 1.6 0 0 0-3.2 0z"

var lockedHash = solidGlyph("M8.5 2h2l-1 6H12v2H9.2l-.7 4h6l.2-1h2l-.2 1H21l-.4 2h-4.4l-1 6h-2l1-6h-6l-1 6h-2l1-6H2l.4-2h4.1l.7-4H3l.4-2h4.1Z " + channelLock)
var lockedSpeaker = solidGlyph("M2 9h4l5-4v14l-5-4H2z M4 11v2h3l2 1.6V9.4L7 11z M14.2 13h2.1q-.2 1.8-2 3.2l-1.4-1.5q1-.7 1.3-1.7 M19 13h2q-.2 4.3-4 7l-1.3-1.6q2.9-2 3.3-5.4Z " + channelLock)

func (a *state) channelAction(ch kook.Channel, denied bool, selected func() bool, click func()) ui.Element {
	locked := denied || ch.Restricted()
	return actionRow(selected, click).Children(func() {
		icon := hashIcon
		if ch.Type == 2 {
			icon = speaker
			if locked {
				icon = lockedSpeaker
			}
		} else if locked {
			icon = lockedHash
		}
		badge := ui.Icon(icon).Style(s.Size(19), s.MarginRight(7), s.Shrink(0))
		if ch.Type == 1 {
			badge.Style(s.TextColor(soft))
		}
		if locked && !denied {
			if ch.Locked {
				badge.Tooltip("需要频道密码")
			} else {
				badge.Tooltip("私密频道")
			}
		}
		ui.Text(ch.Name).Style(s.Shrink(1), s.MaxLines(1), s.Ellipsis("…"))
	})
}
func (a *state) panelWidth(visible *ui.Signal[bool], size func() float32) func() float32 {
	w := ui.NewAnimated(0, ui.Snappy)
	ui.Watch(func() [2]bool {
		return [2]bool{visible.Get(), a.reduce.Get()}
	}, func(v, prev [2]bool) {
		var n float32
		if v[0] {
			n = 1
		}
		if v[1] {
			w.Jump(n)
		} else {
			w.Set(n)
		}
	})
	return func() float32 { return min(1, max(0, w.Get())) * size() }
}
func (a *state) render() {
	ui.Column().Style(tint, s.Blur(func() float32 {
		if a.media.shareOpen.Get() {
			return 3
		}
		return 0
	}), s.Width(s.Fill), s.Height(s.Fill), s.Background(panel), s.TextColor(white), s.FontSize(14), s.Gap(0)).Children(func() {
		ui.Row().Style(s.Height(func() float32 {
			if a.media.fullscreen.Get() {
				return 0
			}
			return 32
		}), s.Overflow(s.Clip), s.Align(s.Center)).DragWindow().Children(func() {
			a.titleNavigation()
			ui.Row().Style(s.Width(126)).Children(a.windowButtons)
		})
		a.noticeBar()
		workspace := ui.Row().Style(s.Grow(1), s.Height(0), s.Align(s.Stretch), s.Overflow(s.Clip))
		bounds := workspace.Size()
		workspace.Children(func() {
			ui.Dynamic(func() {
				if a.account.Get() == nil {
					a.welcome()
				} else {
					a.home(func() float32 { return bounds.Get().Width })
				}
			})

		})
		ui.Dynamic(func() {
			if msg := a.network.Get(); msg != "" {
				note(msg)
			}
		})
		a.viewer()
		a.settingsPage()
		a.sharePicker()
		a.voicePassword()
		a.channelEditor()
		a.folderEditor()
	})
}
func (a *state) welcome() {
	ui.Column().Style(s.Grow(1), s.Background(panel), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		if a.icon != nil {
			ui.Image(a.icon).Style(s.Size(40))
		}
		a.settingsButton()
		ui.Text("登录 KOOK").Style(s.FontSize(25), s.FontWeight(s.Bold))
		ui.Dynamic(func() {
			if img := a.qr.Get(); img != nil {
				ui.Box().Style(s.Padding(6), s.Background(s.Hex("#FFFFFF")), s.Radius(6)).Children(func() { ui.Image(img).Style(s.Size(200)) })
				ui.Checkbox(a.rememberQR, "记住登录")
			}
			t := a.status.Get()
			note(t)
			if a.retry.Get() {
				if t == "请选择登录方式" {
					ui.PrimaryButton("使用 cdapp 账号并自动登录").OnClick(a.useOriginal)
				} else {
					ui.PrimaryButton("重试").OnClick(a.restore)
				}
				a.action("扫码登录", nil, a.login)
			} else if t != "正在恢复 cdapp 登录…" && t != "正在获取二维码…" {
				ui.Row().Style(s.Gap(8)).Children(func() {
					a.action("刷新二维码", nil, a.login)
					if a.qr.Get() != nil {
						a.action("取消扫码", nil, a.cancelScan)
					}
					a.action("使用 cdapp 账号并自动登录", nil, a.useOriginal)
				})
			}
		})
	})
}
func (a *state) channelButton() { tool("频道", sideIcon, a.side.Get, func() { toggle(a.side) }) }
func (a *state) home(width func() float32) {
	sideWidth := func() float32 { return min(304, max(222, width()*.2375)) }
	memberWidth := func() float32 { return min(260, max(184, width()*.205)) }
	side := a.panelWidth(a.side, sideWidth)
	ui.Column().Style(s.Width(func() float32 {
		if a.media.zoomed.Get() || a.media.fullscreen.Get() {
			return 0
		}
		return 72 + side()
	}), s.Shrink(0), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Height(0), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Width(72), s.Shrink(0), s.Gap(9), s.Align(s.Center), s.PaddingY(6), s.BorderWidth(0, 1, 0, 0), s.BorderColor(soft.Alpha(.09))).Children(func() {
				ui.Box().Style(s.Size(44), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Background(func() s.Color {
					if a.private.Get() {
						return active
					}
					return panel
				}), s.BorderWidth(2), s.BorderColor(func() s.Color {
					if a.private.Get() {
						return blue
					}
					return s.Transparent
				}), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover))).Tooltip("私信").OnClick(a.openInbox).Children(func() { ui.Icon(bubble).Style(s.Size(26)); a.inboxBadge() })
				ui.Box().Style(s.Width(42), s.Background(s.Palette.Border), s.Height(1))
				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Height(0)).Children(func() {
					ui.Dynamic(func() {
						gs := a.guilds.Get()
						if gs == nil {
							tool("刷新", refreshIcon, nil, func() { a.list(a.account.Get(), kook.User{}) })
							return
						}
						ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							fs := a.folders.Get()
							show := func(g kook.Guild, d guildDrag) {
								a.guildTarget(ui.Box().Label(g.Name), d).Style(s.Size(44), s.Radius(14), s.Cursor(s.CursorPointer), s.Background(a.dockColor), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(2), s.BorderColor(func() s.Color {
									if !a.private.Get() && a.guild.Get().ID == g.ID {
										return white
									}
									return s.Transparent
								}), s.Hover(s.Background(hover))).OnClick(func() { a.selectGuild(g); a.people.Set(true); a.side.Set(true) }).Tooltip(g.Name).Children(func() {
									if mediaURL(g.Icon) {
										netimage.Image(g.Icon, netimage.Options{MaxSide: 96, NoFade: true}).Style(s.Size(40), s.Radius(12))
									} else {
										title(initial(g.Name))
									}
									a.unreadBadge([]kook.Guild{g}, 40)
									ui.Show(func() bool {
										v := a.media.voice.Get()
										return v != nil && v.Status == "已连接" && a.media.room.Guild == g.ID
									}, func() {
										ui.Box().Style(s.Position(s.Absolute), s.Right(-2), s.Top(-2), s.Size(16), s.Radius(8), s.Background(s.Hex("#248046")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
											ui.Icon(speaker).Style(s.Size(12), s.TextColor(s.Hex("#FFFFFF")))
										})
									})
								})
							}
							byID := map[kook.ID]kook.Guild{}
							for _, g := range *gs {
								byID[g.ID] = g
							}
							if fs != nil {
								for i, f := range *fs {
									d := guildDrag{fs, i, -1}
									var batch []kook.Guild
									for _, id := range f.Guilds {
										if g, ok := byID[id]; ok {
											batch = append(batch, g)
											delete(byID, id)
										}
									}
									if len(batch) == 0 {
										continue
									}
									if f.ID == "" {
										show(batch[0], d)
										continue
									}
									a.guildFolder(f, batch, d, func(g kook.Guild) {
										member := d
										for j, id := range f.Guilds {
											if id == g.ID {
												member.j = j
												break
											}
										}
										show(g, member)
									})
								}
							}
							for _, g := range *gs {
								if _, ok := byID[g.ID]; ok {
									show(g, guildDrag{})
								}
							}
							if a.rail.failed.Get() {
								tool("重新加载服务器文件夹", refreshIcon, nil, a.loadFolders)
							}

						})
					})
				})
			})
			ui.Column().Style(s.Width(side), s.Overflow(s.Clip), s.Shrink(0)).Children(func() {
				ui.Column().Style(tint, s.Width(sideWidth), s.Height(s.Fill), s.Background(panel), s.Gap(6), s.PaddingX(8)).Children(func() {
					ui.Dynamic(func() {
						if a.private.Get() {
							a.inbox()
							return
						}
						a.sortable(ui.Row().ContextMenu(a.channelMenu(kook.Channel{})), kook.Channel{}).Style(s.Height(49), s.PaddingX(9), s.Gap(8), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border)).Children(func() {
							ui.Text(func() string {
								if hint := a.sortHint.Get(); hint != "" {
									return hint
								}
								return a.guild.Get().Name
							}).Style(s.Grow(1), s.Width(0), s.FontSize(16), s.FontWeight(s.Bold), s.MaxLines(1), s.Ellipsis("…"))
							tool("刷新频道", refreshIcon, nil, func() { a.selectGuild(a.guild.Peek()) }).Style(s.Size(28))
						})
						ui.TextInput(a.filter).Placeholder("搜索频道").Style(s.Background(ink), s.Height(29), s.BorderWidth(0), s.Radius(5))
						ui.ScrollView().Style(s.Grow(1), s.Height(0)).Children(func() {
							ui.Dynamic(func() {
								cs := a.channels.Get()
								if cs == nil {
									a.loading()
									return
								}
								q := strings.ToLower(strings.TrimSpace(a.filter.Get()))
								show := func(ch kook.Channel) {
									if !strings.Contains(strings.ToLower(ch.Name), q) {
										return
									}
									if ch.Type == 1 {
										allowed := a.canReadText(ch)
										row := a.channelAction(ch, !allowed, func() bool { return a.channel.Get().ID == ch.ID }, func() {
											if allowed {
												a.open(ch)
											}
										}).ContextMenu(a.channelMenu(ch))
										if !allowed {
											row.Style(s.Opacity(.55), s.Cursor(s.CursorDefault)).Tooltip("没有查看该文字频道的权限").AccessDisabled(true)
										}
										a.sortable(row, ch).Children(func() {
											ui.Spacer()
											if allowed {
												a.channelUnread(ch.ID)
											}
										})
									} else if ch.Type == 4 {
										allowed := a.guildInfo.ChannelPermissions(a.me.Get().ID, ch)&kook.ChannelView != 0
										row := ui.Row().Label(ch.Name).Tooltip("帖子频道").ContextMenu(a.channelMenu(ch)).Style(s.Height(33), s.Radius(6), s.Align(s.Center), s.PaddingX(11), s.Gap(7), s.Hover(s.Background(hover)))
										if !allowed {
											row.Style(s.Opacity(.55)).AccessDisabled(true).Tooltip("没有查看该帖子频道的权限")
										}
										a.sortable(row, ch).Children(func() {
											ui.Icon(fileIcon).Style(s.Size(19), s.TextColor(soft))
											ui.Text(ch.Name).Style(s.Shrink(1), s.MaxLines(1), s.Ellipsis("…"))
											if !allowed || ch.Restricted() {
												ui.Icon(lockIcon).Style(s.Size(13), s.TextColor(soft))
											}
										})
									} else if ch.Type == 2 {
										a.voiceChannel(ch)
									}
								}
								ui.Column().Style(a.arrival(-10, 0, 1), s.Gap(2)).Children(func() {
									groups := make(map[kook.ID][]kook.Channel)
									for _, ch := range *cs {
										if bool(ch.Category) {
											groups[ch.ID] = nil
										}
									}
									for _, ch := range *cs {
										if bool(ch.Category) {
											continue
										}
										if _, ok := groups[ch.Parent]; ok {
											groups[ch.Parent] = append(groups[ch.Parent], ch)
										} else {
											show(ch)
										}
									}
									for _, cat := range *cs {
										if bool(cat.Category) {
											if q == "" {
												fold := a.collapsed[cat.ID]
												if fold == nil {
													fold = ui.NewSignal(false)
													a.collapsed[cat.ID] = fold
												}
												a.sortable(ui.Row().Label(cat.Name).ContextMenu(a.channelMenu(cat)), cat).Style(s.Padding(10, 7, 5, 7), s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer)).OnClick(func() { toggle(fold) }).Children(func() {
													a.chevron(fold, -90)
													ui.Text(cat.Name).Style(s.TextColor(soft), s.FontSize(13), s.FontWeight(s.Bold))
												})
											}
											a.channelGroup(a.collapsed[cat.ID], q != "", func() {
												for _, ch := range groups[cat.ID] {
													show(ch)
												}
											})
										}
									}
								})
							})
						})
					})
				})
			})
		})
		a.accountDock()
	})
	ui.Column().Style(s.Grow(1), s.Width(0), s.Overflow(s.Clip), s.Background(a.conversationColor)).Children(func() {
		ui.Dynamic(func() {
			if id := a.media.overview.Get(); id != "" {
				a.watchOverview(id)
				return
			}
			a.chatPane(memberWidth)
		})
	})
}
func (a *state) chatPane(memberWidth func() float32) {
	query := ui.NewSignal("")
	ui.Dynamic(func() { ch := a.channel.Get(); a.channelHeader(ch, query) })
	ui.Watch(a.channel.Get, func(ch, prev kook.Channel) { query.Set("") })
	ui.Row().Style(s.Height(0), s.Grow(1), s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(tint, s.Grow(1), s.Width(0), s.Background(a.conversationColor), s.Overflow(s.Clip)).Children(func() {
			ui.Dynamic(func() {
				ch := a.channel.Get()
				if ch.ID == "" {
					ui.Box().Style(s.Grow(1), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
						if a.private.Get() {
							note("选择一个私信会话")
						} else {
							note("请选择文字频道")
						}
					})
					return
				}
				a.chat(ch, query)
			})
		})
		ui.Column().Style(s.Width(a.panelWidth(a.people, memberWidth)), s.Shrink(0), s.Overflow(s.Clip)).Children(func() {
			ui.Column().Style(tint, s.Width(memberWidth), s.Background(panel), s.Height(s.Fill), s.Padding(6, 9), s.Gap(4)).Children(func() {

				ui.Dynamic(func() {
					if !a.people.Get() || a.private.Get() || a.channel.Get().ID == "" {
						return
					}
					ui.Show(func() bool { return a.members.Get() != nil }, a.memberList, func() {
						ui.Show(func() bool { return a.memberFailure.Get() == "" }, a.loading)
					})
					ui.Dynamic(func() {
						if failure := a.memberFailure.Get(); failure != "" {
							ui.Button("重新加载成员").Tooltip(failure).OnClick(a.loadMembers)
						}
					})
				})
			})
		})
	})
}
func (a *state) chat(ch kook.Channel, query *ui.Signal[string]) {
	ui.Show(func() bool { return a.messages.Get() != nil }, func() {
		ui.Show(func() bool { return len(*a.messages.Get()) == 0 }, func() {
			ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { note("频道内暂无消息") })
		}, func() {
			type entry struct {
				msg                   kook.Message
				older, newer, compact bool
				cursor                kook.ID
				source                *ui.Signal[*[]kook.Message]
				day                   string
				key                   string
			}
			fragment := a.fragment
			rows := func() []entry {
				source := fragment
				if source.Get() == nil {
					source = a.messages
				}
				ms := *source.Get()
				list := make([]entry, 0, len(ms)+1)
				q := strings.ToLower(strings.TrimSpace(query.Get()))
				lastDay := ""
				if (len(ms) >= 50 || source == fragment && len(ms) > 0) && q == "" {
					list = append(list, entry{older: true, source: source, cursor: ms[0].ID, key: "older-" + string(ms[0].ID)})
				}
				for i, m := range ms {
					if !matchMessage(m, q) {
						continue
					}
					day := time.UnixMilli(m.Time).Local().Format("2006年1月2日")
					compact := i > 0 && q == "" && day == lastDay && m.Author.ID != "" && !m.Author.System && ms[i-1].Author.ID == m.Author.ID && !ms[i-1].Author.System && m.Time-ms[i-1].Time <= 300000
					if day != lastDay {
						list = append(list, entry{key: "date-" + day, day: day})
						lastDay = day
					}
					key := string(m.ID)
					if key == "" {
						key = fmt.Sprintf("local-%d", i)
					}
					list = append(list, entry{msg: m, key: key, compact: bool(compact)})
				}
				if source == fragment && len(ms) > 0 && q == "" {
					id := ms[len(ms)-1].ID
					list = append(list, entry{newer: true, source: source, cursor: id, key: "newer-" + string(id)})
				}
				if len(list) == 0 {
					list = append(list, entry{key: "empty"})
				}
				return list
			}
			var timeline *ui.ListElement[entry, string]
			highlight := ui.NewSignal[kook.ID]("")
			var sequence int
			windowContext := ui.Current()
			var clearFlash func()
			ui.OnCleanup(func() {
				if clearFlash != nil {
					clearFlash()
				}
			})
			a.returnLatest = func() { sequence++; highlight.Set(""); query.Set(""); fragment.Set(nil); timeline.ScrollToEnd() }
			ui.OnCleanup(func() { sequence++; a.returnLatest = nil })
			focus := func(id kook.ID) bool {
				for i, e := range rows() {
					if e.msg.ID == id {
						timeline.ScrollTo(i, s.Center)
						highlight.Set(id)
						if clearFlash != nil {
							clearFlash()
						}
						clearFlash = windowContext.After(2*time.Second, func() { highlight.Set(""); clearFlash = nil })
						return true
					}
				}
				return false
			}
			jump := func(id kook.ID) {
				sequence++
				if focus(id) {
					return
				}
				if query.Peek() != "" {
					a.notice.Set("当前搜索结果中没有原消息，请清空搜索再试")
					return
				}
				if ch.Direct != "" {
					a.notice.Set("原消息不在已加载的私信记录中，请向上翻页后再试")
					return
				}
				if ch.Type == 2 && !a.canReadVoice(ch) {
					a.notice.Set("加入语音频道后才能查看更早消息")
					return
				}
				seq, ctx, c := sequence, a.room, a.account.Peek()
				async(ctx, func() ([]kook.Message, error) { return c.AroundMessage(ctx, ch, id) }, func(page []kook.Message, err error) {
					if seq != sequence || query.Peek() != "" {
						return
					}
					if err != nil {
						a.notice.Set(err.Error())
						return
					}
					fragment.Set(&page)
					focus(id)
				})
			}
			timeline = ui.List(rows, func(e entry) string { return e.key }, func(e entry, r ui.ListRow) {
				if e.day != "" {
					dateLine(e.day)
					return
				}
				if e.key == "empty" {
					note("已加载的消息中没有匹配结果")
					return
				}
				if e.older || e.newer {
					a.historyEdge(e.source, e.cursor, e.newer, func() { timeline.HoldPlace() })
					return
				}
				m := e.msg
				images := &messageImages{id: m.ID}
				padding := float32(8)
				if e.compact {
					padding = 3
				}
				row := ui.Row().Style(s.Gap(12), s.Align(s.Start), s.Width(s.Fill), s.Padding(padding, 18), s.Background(func() s.Color {
					if m.ID != "" && highlight.Get() == m.ID {
						return active
					}
					return s.Transparent
				}), s.Hover(s.Background(hover))).OnClick(func() { highlight.Set("") })
				if a.enter && m.ID == (*a.messages.Peek())[len(*a.messages.Peek())-1].ID {
					row = row.Style(a.arrival(0, 10, .995))
				}
				reactOpen, over := ui.NewSignal(false), ui.NewSignal(false)
				menu := a.messageMenu(m, func() { reactOpen.Set(true) })
				row.OnHover(over.Set).ContextMenu(menu).Children(func() {
					stamp := time.UnixMilli(m.Time).Local().Format("15:04")
					if e.compact {
						ui.Box().Style(s.Width(40), s.Height(21), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Show(over.Get, func() { ui.Text(stamp).Style(s.FontSize(11), s.TextColor(soft)) })
						})
					} else {
						a.profileAnchor(m.Author, func() { avatar(m.Author.Avatar, m.Author.Name(), 40) })
					}
					ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(5)).Children(func() {
						ui.Show(func() bool { return !e.compact || over.Get() || reactOpen.Get() }, func() {
							header := ui.Row().Style(s.Gap(10), s.Align(s.Center))
							if e.compact {
								header.Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Background(panel), s.Radius(5), s.ZIndex(2))
							}
							header.Children(func() {
								if !e.compact {
									a.profileAnchor(m.Author, func() {
										ui.Text(m.Author.Name()).Style(s.FontWeight(s.Bold), s.FontSize(16), s.TextColor(nameColor(m.Author, false)))
									})
									badge(m.Author)
									note(stamp)
									ui.Spacer()
								}
								ui.Row().Style(s.Align(s.Center), s.Height(24), s.Gap(3), s.Opacity(func() float32 {
									if over.Get() || reactOpen.Get() {
										return 1
									}
									return 0
								})).Children(func() {
									ui.Show(func() bool { return a.canReact(ch) }, func() {
										ui.Show(func() bool { return over.Get() && !reactOpen.Get() }, func() {
											for _, emoji := range []string{"❤️", "👍", "😂"} {
												ui.Box().Label("回应"+emoji).Style(s.Size(24), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center), s.Radius(5), s.Hover(s.Background(active))).OnClick(func() { a.react(m, emoji) }).Children(func() { ui.Text(emoji).Style(s.FontSize(16)) })
											}
										})
										btn := tool("添加回应", smileIcon, reactOpen.Get, func() { toggle(reactOpen) }).Style(s.Size(22))
										a.emojiPicker(btn, reactOpen, ch, func(e kook.Emoji) { a.react(m, e.ID) })
									})
									if a.sendBlock(ch) == "" {
										tool("回复", replyIcon, nil, func() { a.beginReply(m) }).Style(s.Size(22))
									}
									ui.Box().Label("更多消息操作").Style(s.Size(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(active))).Menu(menu).Children(func() { ui.Icon(moreMessageIcon).Style(s.Size(18), s.TextColor(soft)) })
								})
							})
						})
						if m.Quote.Content != "" {
							id := m.Quote.RongID
							if id == "" {
								id = m.Quote.MsgID
							}
							preview := ui.Row().Style(s.Height(23), s.PaddingX(8), s.BorderWidth(0, 0, 0, 2), s.BorderColor(soft), s.Align(s.Center))
							if id != "" {
								preview.Label("跳转到原消息").Tooltip("跳转到原消息").Style(s.Cursor(s.CursorPointer), s.Hover(s.Background(hover))).OnClick(func() { jump(id) })
							}
							preview.Children(func() {
								ui.Text(m.Quote.Author.Name()+"  "+quotePreview(m.Quote)).Style(s.TextColor(soft), s.FontSize(13), s.MaxLines(1), s.Ellipsis("…"), s.Width(0), s.Grow(1))
							})
						}
						draw := func() {
							switch m.Type {
							case 9:
								a.richMessage(m.Content, menu)
							case 1:
								a.inline(m.Content, nil)
							case 2:
								a.photo(m.Content, images, 340)
							case 10:
								a.card(m.Content, images)
							case 3:
								a.attachment(m.File, "视频")
							case 8:
								a.attachment(m.File, "音频")
							case 4:
								a.attachment(m.File, "文件")
							default:
								note(fmt.Sprintf("[消息类型 %d]", m.Type))
							}
							a.embeds(m.Embeds)
						}
						if (m.Type == 1 || m.Type == 9) && m.Author.ID != "" && m.Author.ID == a.me.Peek().ID {
							q := a.outbox(ch)
							ui.Show(func() bool { q.revision.Get(); return q.edits[m.ID] != nil }, func() { a.editMessage(ch, m, q) }, draw)
						} else {
							draw()
						}
						if len(m.Reactions) > 0 {
							ui.Row().Style(s.Wrap(true), s.Gap(5)).Children(func() {
								for _, r := range m.Reactions {
									if r.Emoji.ID == "" || r.Count < 1 {
										continue
									}
									name := r.Emoji.Name
									if name == "" {
										name = string(r.Emoji.ID)
									}
									tip := "添加回应"
									if r.Me {
										tip = "取消回应"
									}
									id := string(r.Emoji.ID)
									if kook.EmojiURL(id) != "" {
										ui.Row().Tooltip(tip+" "+name).Style(s.Align(s.Center), s.Gap(5), s.Height(27), s.PaddingX(7), s.Radius(6), s.Background(func() s.Color {
											if r.Me {
												return blue.Alpha(.22)
											}
											return panel
										}), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover))).Disabled(func() bool { return !a.canReact(ch) }).OnClick(func() { a.react(m, id) }).Children(func() { emojiGlyph(kook.Emoji{ID: id, Name: name}, 20); ui.Text(fmt.Sprint(r.Count)) })
									} else {
										a.action(fmt.Sprintf("%s  %d", reactionText(name), r.Count), func() bool { return bool(r.Me) }, func() { a.react(m, id) }).Disabled(func() bool { return !a.canReact(ch) }).Tooltip(tip).Style(s.Height(26), s.PaddingX(8))
									}
								}
							})
						}
					})
				})
			}).EstimatedRowHeight(78).Overscan(3).FollowEnd().RowStyle(s.Of(s.Padding(0))).Style(a.arrival(8, 0, 1), s.Grow(1), s.Height(0), s.Width(s.Fill), s.Padding(0), s.Background(a.conversationColor))
			a.latestButton(query, timeline.AtEnd)
			if a.window != nil {
				win := a.window()
				focused := ui.NewSignal(win.IsFocused())
				ui.OnCleanup(win.OnFocus(func() { focused.Set(true) }))
				ui.OnCleanup(win.OnBlur(func() { focused.Set(false) }))
				a.followRead(ch, query, func() bool { return fragment.Get() == nil && timeline.AtEnd() }, focused)
			}
		})
	}, func() {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				if failure := a.historyFailure.Get(); failure != "" {
					note("历史消息加载失败")
					a.action("重新加载消息", nil, a.refresh).Tooltip(failure)
					return
				}
				a.loading()
			})
		})
	})
	q := a.outbox(ch)
	a.deliveryTray(ch, q)
	a.composeStatus()
	a.attachmentTray(q)
	ui.Row().OnFileDrop(func(paths []string) { a.stageFiles(ch, paths) }).Style(s.Align(s.Center), s.Background(a.dockColor), s.Margin(8, 12, 12, 12), s.Radius(9), s.PaddingX(10), s.MinHeight(54), s.PaddingY(6), s.Shrink(0), s.Gap(8)).Children(func() {
		ui.Dynamic(func() {
			if reason := a.sendBlock(ch); reason != "" {
				note(reason)
				return
			}
			if a.canAttach(ch) {
				tool("添加附件", plusIcon, nil, func() { a.chooseFiles(ch) }).Style(s.Size(28))
			}
			prefix := "发消息到 # "
			if ch.Type == 2 {
				prefix = "发送到语音频道 "
			}
			if ch.Direct != "" {
				prefix = "发私信给 "
			}
			a.composer(ch, prefix+ch.Name)
			tool("发送", sendIcon, func() bool { return a.draft.Get() != "" || q.hasFiles() }, a.send)
		})
	})
}

func (a *state) guildFolder(f kook.Folder, guilds []kook.Guild, d guildDrag, show func(kook.Guild)) {
	folded := a.rail.folded(f.ID)
	color := folderColor(f.Color)
	name := f.Name
	if name == "" {
		name = "服务器文件夹"
	}
	ui.Column().Style(tint, s.Width(56), s.Align(s.Center), s.Radius(12), s.BorderWidth(1), s.PaddingY(1),
		s.BorderColor(func() s.Color {
			if folded.Get() {
				if !a.private.Get() {
					for _, g := range guilds {
						if g.ID == a.guild.Get().ID {
							return white
						}
					}
				}
				return s.Transparent
			}
			return color.Alpha(.42)
		}),
		s.Background(func() s.Color {
			if folded.Get() {
				return s.Transparent
			}
			return color.Alpha(.17)
		})).Children(func() {
		a.guildTarget(ui.Box(), d).Label(name).Tooltip(name).OnClick(func() { toggle(folded); a.saveOpenFolders() }).Style(tactile, s.Size(48), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center), s.Radius(9), s.Background(func() s.Color {
			if folded.Get() {
				return color.Alpha(.23)
			}
			return s.Transparent
		}), s.Hover(s.Background(hover))).Children(func() {
			ui.Dynamic(func() {
				if !folded.Get() {
					ui.Icon(folderGlyph).Style(a.arrival(0, 0, .72), s.Size(24), s.TextColor(color))
					return
				}
				ui.Column().Style(a.arrival(0, 0, .85), s.Gap(4), s.Align(s.Center)).Children(func() {
					for i := 0; i < min(4, len(guilds)); i += 2 {
						ui.Row().Style(s.Gap(4)).Children(func() {
							for _, g := range guilds[i:min(i+2, len(guilds))] {
								if mediaURL(g.Icon) {
									netimage.Image(g.Icon, netimage.Options{MaxSide: 96, NoFade: true}).Style(s.Size(18), s.Radius(5))
								} else {
									ui.Box().Style(s.Size(18), s.Align(s.Center), s.Justify(s.Center), s.Background(panel), s.Radius(5)).Children(func() { ui.Text(initial(g.Name)).Style(s.FontSize(10), s.FontWeight(s.Bold)) })
								}
							}
						})
					}
				})
				a.unreadBadge(guilds, 48)
			})
		})
		a.channelGroup(folded, false, func() {
			ui.Column().Style(s.Padding(8, 5, 4, 5), s.Gap(8), s.Align(s.Center)).Children(func() {
				for _, g := range guilds {
					show(g)
				}
			})
		})
	})
}
