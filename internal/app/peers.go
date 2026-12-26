package app

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/share"
	"cdapp-go/internal/voice"
	"context"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"time"
)

type voiceDrag struct {
	Room kook.Room
	Peer kook.ID
}

func (a *state) loadVoiceAccess(ctx context.Context, r kook.Room) {
	c := a.account.Peek()
	m := a.media
	m.accessSeq++
	seq := m.accessSeq
	async(ctx, func() (kook.VoiceAccess, error) { return c.VoicePermissions(ctx, r) }, func(p kook.VoiceAccess, err error) {
		if seq != m.accessSeq || m.room != r || m.voice.Peek() == nil || m.voice.Peek().Status != "已连接" {
			return
		}
		if err != nil {
			m.access.Set(0)
			a.exitVoiceChat()
			a.notice.Set("读取语音管理权限失败 " + err.Error())
			return
		}
		m.access.Set(p)
		if p&kook.ChannelView == 0 {
			a.exitVoiceChat()
		}
	})
}
func (a *state) canMove(d voiceDrag, ch kook.Channel) bool {
	m := a.media
	if m.room != d.Room || d.Peer == d.Room.Me || m.access.Peek()&kook.VoiceManage == 0 || d.Room.Guild != a.guild.Peek().ID || ch.ID == d.Room.Channel || ch.Type != 2 || ch.Category {
		return false
	}
	var rules kook.ChannelRules
	if ch.ChannelRules != nil {
		rules = *ch.ChannelRules
	}
	return a.guildInfo.Permissions(a.me.Peek().ID, rules)&kook.ChannelView != 0
}
func (a *state) moderate(d voiceDrag, action string, target kook.ID, done func(error)) {
	m := a.media
	v := m.voice.Peek()
	if m.room != d.Room || v == nil || v.Status != "已连接" || !slices.ContainsFunc(v.Peers, func(p voice.Peer) bool { return p.Key() == d.Peer }) {
		done(fmt.Errorf("该成员已不在当前频道"))
		return
	}
	if m.moderating.Peek() != "" {
		done(fmt.Errorf("正在处理语音管理请求"))
		return
	}
	if action == "move" {
		list := a.channels.Peek()
		if list == nil || !slices.ContainsFunc(*list, func(ch kook.Channel) bool { return ch.ID == target && a.canMove(d, ch) }) {
			done(fmt.Errorf("目标频道不可见或无法移动"))
			return
		}
	}
	m.moderating.Set(d.Peer)
	ctx, c := m.voiceCtx, a.account.Peek()
	async(ctx, func() (struct{}, error) { return struct{}{}, c.ModerateVoice(ctx, d.Room, d.Peer, action, target) }, func(_ struct{}, err error) {
		m.moderating.Set("")
		if err != nil {
			done(fmt.Errorf("语音管理失败 %w", err))
			a.loadVoiceAccess(ctx, d.Room)
			return
		}
		done(nil)
		if action == "mute" || action == "unmute" || action == "deafen" || action == "undeafen" {
			current := m.voice.Peek()
			if current == nil || m.room != d.Room {
				return
			}
			next := *current
			next.Peers = slices.Clone(current.Peers)
			for i, p := range next.Peers {
				if p.Key() == d.Peer {
					if action == "mute" || action == "unmute" {
						next.Peers[i].IsServerMute = action == "mute"
					} else {
						next.Peers[i].IsServerMuteHeadset = action == "deafen"
					}
				}
			}
			m.voice.Set(&next)
		}
	})
}
func (a *state) basicMemberMenu(menu *ui.Menu, u kook.User) {
	id := u.ID
	if a.canDM(u) {
		menu.Item("发送私信").OnClick(func() { a.openDirect(id, u.Name()) })
	}
	menu.Item("复制用户 ID").OnClick(func() { ui.Current().Clipboard().SetText(string(id)) })
	menu.Item("提及").OnClick(func() { a.draft.Set(a.draft.Peek() + "(met)" + string(id) + "(met) ") })
}
func (a *state) voicePeer(id kook.ID) (voice.Peer, bool) {
	v := a.media.voice.Get()
	if v == nil || v.Status != "已连接" || a.media.room.Guild != a.guild.Get().ID {
		return voice.Peer{}, false
	}
	if id == v.Me {
		p := v.Self
		p.PeerID = v.Me
		return p, true
	}
	for _, p := range v.Peers {
		if p.Key() == id {
			return p, true
		}
	}
	return voice.Peer{}, false
}

func (a *state) memberActions(el ui.Element, u kook.User) {
	el.DragFrom(func() any {
		if _, ok := a.voicePeer(u.ID); ok && u.ID != a.media.room.Me && a.media.access.Peek()&kook.VoiceManage != 0 {
			return voiceDrag{a.media.room, u.ID}
		}
		return nil
	})
	a.memberContext(el, u)
}

func (a *state) memberContext(el ui.Element, u kook.User) {
	open := ui.NewSignal(false)
	el.ContextMenu(func(menu *ui.Menu) {
		if _, ok := a.voicePeer(u.ID); !ok {
			a.basicMemberMenu(menu, u)
			return
		}
		// 消息行的右键菜单会先于 PointerRelease 处理，空菜单让弹层接管这次点击。
		ui.Current().Post(func() {
			if _, ok := a.voicePeer(u.ID); ok && el.Valid() {
				open.Set(true)
			}
		})
	})
	ui.Show(open.Get, func() {
		p, ok := a.voicePeer(u.ID)
		if ok {
			room := a.media.room
			ui.Watch(func() bool {
				_, present := a.voicePeer(u.ID)
				return present && room == a.media.room
			}, func(present, _ bool) {
				if !present {
					open.Set(false)
				}
			})
			a.peerPopover(el, open, p, a.media.voice.Peek())
		}
	})
}

func (m *mediaUI) micVolume(id kook.ID) int {
	if n, ok := m.levels[id]; ok {
		return n
	}
	return 100
}

func (m *mediaUI) peerVolume(id kook.ID, n int) {
	prev := m.micVolume(id)
	if prev == n {
		return
	}
	if prev > 0 && n == 0 {
		m.restore[id] = prev
	}
	m.levels[id] = n
	m.volumeRevision.Set(m.volumeRevision.Peek() + 1)
	// 只有界面线程写入，接回尚未处理的音量，保留每位成员最后一次拖动的位置。
	var pending map[kook.ID]int32
	select {
	case pending = <-m.gains:
	default:
		pending = make(map[kook.ID]int32)
	}
	pending[id] = int32(n)
	m.gains <- pending
}

func (a *state) peerRow(el ui.Element, p voice.Peer, v *voice.State) {
	if p.Key() != v.Me && a.media.access.Get()&kook.VoiceManage != 0 {
		el.Drag(voiceDrag{a.media.room, p.Key()})
	}
	open := ui.NewSignal(false)
	el.OnPointer(func(e ui.PointerEvent) {
		if e.Button == 1 && e.Kind == ui.PointerRelease {
			open.Set(true)
		}
	})
	a.peerPopover(el, open, p, v)
}

func (a *state) peerPopover(el ui.Element, open *ui.Signal[bool], p voice.Peer, v *voice.State) {
	m := a.media
	id := p.Key()
	d := voiceDrag{m.room, id}
	ui.Popover(el, open, func(box ui.Element) {
		trackWatchPanel(m.peerPanel, box)
		ui.OnCleanup(a.saveMix)
		box.Style(s.Width(238), s.MaxHeight(500), s.Overflow(s.Scroll), s.Padding(9), s.Gap(4), s.Background(panel), s.Radius(8))
		item := func(label string, fn func()) { a.action(label, nil, func() { open.Set(false); fn() }) }
		if id == v.Me {
			mic, head := "开启麦克风", "关闭耳机"
			if v.Mic {
				mic = "关闭麦克风"
			}
			if v.Deaf {
				head = "恢复收听"
			}
			item(mic, func() { a.control("mic", 0) })
			item(head, func() { a.control("deaf", 0) })
		} else {
			watching := m.watching == id
			live := a.canWatch(id)
			m.micVolumeRow(id, d.Room, "用户音量")
			if live || watching {
				m.shareVolumeRow(id, "屏幕共享音量")
			}
			if watching {
				item("停止观看", m.stopWatching)
			} else if live {
				item("观看共享", func() { a.startStream(share.Options{Liver: id}) })
			}
			noise := ui.NewSignal(m.noise[id])
			settingRow("降噪", func() { ui.Switch(noise, "").Label("降噪") })
			ui.Watch(m.volumeRevision.Get, func(_, _ int) { noise.Set(m.noise[id]) })
			ui.Watch(noise.Get, func(on, old bool) {
				if on == m.noise[id] || m.room != d.Room || m.voice.Peek() == nil {
					return
				}
				value := 0
				if on {
					value = 1
				}
				select {
				case m.commands <- voice.Command{Kind: "noise", Peer: id, Value: value}:
					m.noise[id] = on
				default:
					noise.Set(old)
					a.notice.Set("语音操作正在处理中")
				}
			})
			access := m.access.Peek()
			failure := ui.NewSignal("")
			busy := func() bool { return m.moderating.Get() != "" }
			submit := func(action string, target kook.ID) {
				failure.Set("")
				a.moderate(d, action, target, func(err error) {
					if err == nil {
						open.Set(false)
						return
					}
					a.notice.Set(err.Error())
					if open.Peek() {
						failure.Set(err.Error())
					}
				})
			}
			ui.Show(func() bool { return failure.Get() != "" }, func() { ui.Text(failure.Get).Style(s.MaxLines(2), s.FontSize(12), s.TextColor(s.Palette.Danger)) })
			act := func(action string) { submit(action, "") }
			modItem := func(label, key string) { a.action(label, nil, func() { act(key) }).Disabled(busy) }
			if access&kook.ServerMute != 0 {
				if p.IsServerMute {
					modItem("解除服务器禁麦", "unmute")
				} else {
					modItem("服务器禁麦", "mute")
				}
			}
			if access&kook.ServerDeafen != 0 {
				if p.IsServerMuteHeadset {
					modItem("解除服务器静音", "undeafen")
				} else {
					modItem("服务器静音", "deafen")
				}
			}
			if access&kook.VoiceManage != 0 {
				ui.Dynamic(func() {
					var targets []kook.Channel
					if list := a.channels.Get(); list != nil {
						for _, ch := range *list {
							if a.canMove(d, ch) {
								targets = append(targets, ch)
							}
						}
					}
					if len(targets) == 0 {
						return
					}
					moving := ui.NewSignal(false)
					window := ui.Current()
					var cancel func()
					stop := func() {
						if cancel != nil {
							cancel()
							cancel = nil
						}
					}
					ui.OnCleanup(stop)
					hoverMenu := func(in bool) {
						stop()
						if in {
							if !busy() {
								moving.Set(true)
							}
							return
						}
						cancel = window.After(200*time.Millisecond, func() { moving.Set(false); cancel = nil })
					}
					show := func() { stop(); moving.Set(true) }
					btn := ui.Column().OnHover(hoverMenu).Children(func() {
						a.action("移动到其他语音频道", moving.Get, show).Focusable().OnShortcut(0, ui.KeyRight, show).Disabled(busy).Children(func() { ui.Spacer(); ui.Icon(nextImage).Style(s.Size(14)) })
					})
					ui.Popover(btn, moving, func(body ui.Element) {
						trackWatchPanel(m.movePanel, body)
						body.Style(s.Width(190), s.Padding(5), s.Background(panel)).OnHover(hoverMenu)
						ui.ScrollView().Style(s.Height(min(float32(230), float32(len(targets))*33))).Children(func() {
							ui.Column().Children(func() {
								for i, ch := range targets {
									option := a.action(ch.Name, nil, func() { moving.Set(false); submit("move", ch.ID) }).Disabled(busy).Focusable().OnShortcut(0, ui.KeyLeft, func() { moving.Set(false) })
									if i == 0 {
										option.AutoFocus()
									}
								}
							})
						})
					}, ui.Placement{Side: ui.SideRight})
				})
			}
			armed := ui.NewSignal("")
			for _, op := range []struct {
				perm       kook.VoiceAccess
				label, key string
			}{{kook.VoiceManage, "移出语音频道", "kick"}, {kook.GuildKick, "踢出服务器", "guildKick"}, {kook.GuildBan, "踢出并加入黑名单", "ban"}} {
				if access&op.perm == 0 {
					continue
				}
				ui.Dynamic(func() {
					label := op.label
					confirm := armed.Get() == op.key
					if confirm {
						label = "确认" + label + "？"
					}
					a.action(label, nil, func() {
						if confirm {
							act(op.key)
						} else {
							armed.Set(op.key)
						}
					}).Disabled(busy).Style(s.TextColor(s.Hex("#EF6067")))
				})
			}
		}
		if id != v.Me && a.canDM(kook.User{ID: id}) {
			item("发送私信", func() { a.openDirect(id, p.Name()) })
		}
		item("复制用户 ID", func() { ui.Current().Clipboard().SetText(string(id)) })
		item("提及", func() { a.draft.Set(a.draft.Peek() + "(met)" + string(id) + "(met) ") })
	}, ui.Placement{Side: ui.SideRight})
}
func (m *mediaUI) micVolumeRow(id kook.ID, room kook.Room, label string) {
	value := ui.NewSignal(float64(m.micVolume(id)))
	ui.Watch(m.volumeRevision.Get, func(_, _ int) { value.Set(float64(m.micVolume(id))) })
	ui.Watch(value.Get, func(next, _ float64) {
		if m.room == room && m.voice.Peek() != nil {
			m.peerVolume(id, int(next))
		}
	})
	m.volumeRow(label, id, value, 200)
}

func (m *mediaUI) setShareVolume(id kook.ID, n int) {
	if m.watching != id {
		prev := m.shareVolume(id)
		if n == prev {
			return
		}
		if prev > 0 && n == 0 {
			m.restore["share:"+id] = prev
		}
		m.shareLevels[id] = n
		m.volumeRevision.Set(m.volumeRevision.Peek() + 1)
		return
	}
	if m.gain.Peek() == n {
		return
	}
	m.updateWatchGain(id, n)
	select {
	case <-m.watch.volume:
	default:
	}
	m.watch.volume <- n
}

func (m *mediaUI) shareVolumeSignal(id kook.ID) *ui.Signal[float64] {
	value := ui.NewSignal(float64(m.shareVolume(id)))
	ui.Watch(func() int {
		m.volumeRevision.Get()
		gain := m.gain.Get()
		if m.watching == id {
			return gain
		}
		return m.shareVolume(id)
	}, func(n, _ int) { value.Set(float64(n)) })
	ui.Watch(value.Get, func(next, _ float64) { m.setShareVolume(id, int(next)) })
	return value
}

func (m *mediaUI) shareVolumeRow(id kook.ID, label string) {
	m.volumeRow(label, "share:"+id, m.shareVolumeSignal(id), 100)
}

func (m *mediaUI) restoreVolume(key kook.ID, hi int) int {
	if last := m.restore[key]; last > 0 {
		return min(hi, last)
	}
	return 100
}

func (m *mediaUI) volumeRow(label string, key kook.ID, value *ui.Signal[float64], hi int) {
	ui.Row().Style(s.Align(s.Center), s.PaddingX(6)).Children(func() {
		ui.Text(label)
		ui.Spacer()
		ui.Text(func() string { return fmt.Sprintf("%.0f%%", value.Get()) }).Style(s.TextColor(soft))
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.PaddingX(6)).Children(func() {
		volumeSlider(value, hi, label).Style(s.Width(168))
		ui.Dynamic(func() {
			if value.Get() == 0 {
				tool("取消静音", headsetOff, nil, func() {
					value.Set(float64(m.restoreVolume(key, hi)))
				}).Style(s.Size(26))
			} else {
				tool("静音", speaker, nil, func() { value.Set(0) }).Style(s.Size(26))
			}
		})
	})
}
