package app

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/share"
	"cdapp-go/internal/voice"
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
)

type lane struct {
	audience *ui.Signal[*[]kook.ID]
	status   *ui.Signal[string]
	stop     context.CancelFunc
	volume   chan int
}
type mediaUI struct {
	updates             chan share.Update
	retry               *ui.Signal[*voiceEntry]
	latency             *ui.Signal[int]
	updateBusy          *ui.Signal[bool]
	prefsPath           string
	volumeRevision      *ui.Signal[int]
	access              *ui.Signal[kook.VoiceAccess]
	accessSeq           uint64
	moderating          *ui.Signal[kook.ID]
	voiceCtx            context.Context
	levels              map[kook.ID]int
	noise               map[kook.ID]bool
	shareOpen           *ui.Signal[bool]
	windowSound         *ui.Signal[bool]
	watchList           *ui.Signal[bool]
	overview            *ui.Signal[kook.ID]
	peerPanel           *ui.Signal[ui.Element]
	movePanel           *ui.Signal[ui.Element]
	zoomed, fullscreen  *ui.Signal[bool]
	videoStats          *ui.Signal[share.VideoStats]
	speaking            *ui.Signal[*voice.State]
	holding             *ui.Signal[bool]
	talk                *voice.TalkControl
	talking             *ui.Signal[bool]
	room                kook.Room
	voice               *ui.Signal[*voice.State]
	name                *ui.Signal[string]
	guild               kook.Guild
	switches            *ui.Signal[voice.Switches]
	watching            kook.ID
	nextWatch           kook.ID
	roomLive            *ui.Signal[*kook.Occupants]
	nextRoom            *voiceEntry
	passwordDialog      *ui.Signal[*voiceEntry]
	shareLevels         map[kook.ID]int
	restore             map[kook.ID]int
	stop                context.CancelFunc
	commands            chan voice.Command
	gains               chan map[kook.ID]int32
	send, watch         lane
	volcPicker          bool
	sources             *ui.Signal[*[]share.Source]
	selected            *ui.Signal[int]
	res, fps, cap, gain *ui.Signal[int]
	audio               *ui.Signal[bool]
	pickerCancel        context.CancelFunc
}

func newMedia() *mediaUI {
	m := &mediaUI{moderating: ui.NewSignal[kook.ID](""), retry: ui.NewSignal[*voiceEntry](nil), latency: ui.NewSignal(0), updateBusy: ui.NewSignal(false), roomLive: ui.NewSignal[*kook.Occupants](nil), passwordDialog: ui.NewSignal[*voiceEntry](nil), volumeRevision: ui.NewSignal(0), levels: make(map[kook.ID]int), noise: make(map[kook.ID]bool), access: ui.NewSignal(kook.VoiceAccess(0)), shareOpen: ui.NewSignal(false), windowSound: ui.NewSignal(false), holding: ui.NewSignal(false), talking: ui.NewSignal(false), speaking: ui.NewSignal[*voice.State](nil), voice: ui.NewSignalFunc[*voice.State](nil, func(x, y *voice.State) bool {
		if x == nil || y == nil {
			return x == y
		}
		return x.Me == y.Me && x.Self == y.Self && x.Status == y.Status && x.Mic == y.Mic && x.Deaf == y.Deaf && x.Volume == y.Volume && slices.Equal(x.Peers, y.Peers)
	}), name: ui.NewSignal(""), shareLevels: make(map[kook.ID]int), restore: make(map[kook.ID]int), sources: ui.NewSignal[*[]share.Source](nil),
		selected: ui.NewSignal(-1), res: ui.NewSignal(1080), fps: ui.NewSignal(60), cap: ui.NewSignal(1), audio: ui.NewSignal(false), gain: ui.NewSignal(100)}
	m.gains = make(chan map[kook.ID]int32, 1)
	m.send.audience = ui.NewSignal[*[]kook.ID](nil)
	m.watch.audience = ui.NewSignal[*[]kook.ID](nil)
	m.send.status = ui.NewSignal("")
	m.watch.status = ui.NewSignal("")
	m.watchList = ui.NewSignal(false)
	m.overview = ui.NewSignal[kook.ID]("")
	m.peerPanel = ui.NewSignal(ui.Element{})
	m.movePanel = ui.NewSignal(ui.Element{})
	m.zoomed = ui.NewSignal(false)
	m.fullscreen = ui.NewSignal(false)
	m.videoStats = ui.NewSignal(share.VideoStats{})
	m.switches = ui.NewSignal(voice.Switches{})
	return m
}
func (m *mediaUI) closePanel() { m.dismissPicker() }
func (m *mediaUI) dismissPicker() {
	m.shareOpen.Set(false)
	if m.pickerCancel != nil {
		m.pickerCancel()
		m.pickerCancel = nil
	}
	m.sources.Set(nil)
}
func (m *mediaUI) stopStreams() {
	m.nextWatch = ""
	if m.send.stop != nil {
		m.send.stop()
	}
	if m.watch.stop != nil {
		m.watch.stop()
	}
}
func (m *mediaUI) leave() {
	m.retry.Set(nil)
	m.stopStreams()
	if m.stop != nil {
		m.stop()
	}
	if m.pickerCancel != nil {
		m.pickerCancel()
	}
}
func (a *state) joinVoice(ch kook.Channel) {
	if a.media.stop != nil && a.media.room.Channel == ch.ID {
		return
	}
	entry := voiceEntry{ch: ch, guild: a.guild.Peek()}
	if ch.Locked {
		a.media.passwordDialog.Set(&entry)
		return
	}
	a.enterVoice(entry)
}
func (a *state) enterVoice(entry voiceEntry) {
	ch := entry.ch
	m := a.media
	if a.audio != nil && a.audio.test.Peek() {
		a.stopMeter()
	}
	if m.stop != nil {
		if ch.ID != m.room.Channel {
			m.nextRoom = &entry
			m.leave()
		}
		return
	}
	if m.send.stop != nil || m.watch.stop != nil {
		m.nextRoom = &entry
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.stop = cancel
	m.retry.Set(nil)
	m.latency.Set(0)
	m.voiceCtx = ctx
	m.moderating.Set("")
	m.access.Set(0)
	m.commands = make(chan voice.Command, 8)
	m.room = kook.Room{Guild: entry.guild.ID, Channel: ch.ID}
	a.settings.Set(false)
	m.name.Set(ch.Name)
	m.voice.Set(&voice.State{Status: "连接中"})
	m.guild = entry.guild
	m.roomLive.Set(nil)
	if entry.guild.ID == a.guild.Peek().ID {
		m.roomLive.Set(a.occupants.Peek())
	}
	a.notice.Set("")
	c, commands := a.account.Get(), m.commands
	volume := 100
	if a.audio != nil {
		volume = a.audio.cfg.Peek().Output
	}
	mix := a.initialMix()
	mix.OnSwitch = func(next voice.Switches) {
		mygo.RunOnMain(func() {
			if m.talk == mix.Talk && a.account.Peek() == c && next.TalkKey == mix.Talk.Key.Load() {
				m.switches.Set(next)
				a.saveMix()
			}
		})
	}
	m.gains = make(chan map[kook.ID]int32, 1)
	mix.Gains = m.gains
	mix.NoiseFailed = func(id kook.ID, err error) {
		mygo.RunOnMain(func() {
			if ctx.Err() != nil {
				return
			}
			m.noise[id] = false
			m.volumeRevision.Set(m.volumeRevision.Peek() + 1)
			a.notice.Set(err.Error())
			a.saveMix()
		})
	}
	m.talk = &voice.TalkControl{}
	mix.Talk = m.talk
	if a.audio != nil {
		m.talk.Key.Store(a.audio.cfg.Peek().TalkKey)
		m.talk.Recording.Store(a.audio.recording != nil && a.audio.recording.Peek())
	}
	go func() {
		notices := joinNotices{}
		syncing := false
		err := voice.Run(ctx, c, ch.ID, entry.password, volume, mix, commands, func(v voice.State) {
			mygo.RunOnMain(func() {
				if ctx.Err() != nil {
					return
				}
				if v.Me == "" {
					a.exitVoiceChat()
					m.access.Set(0)
					m.stopStreams()
					m.closePanel()
				}
				m.room.Me = v.Me
				if v.Status == "已连接" && m.voice.Peek().Status != "已连接" {
					a.loadVoiceAccess(ctx, m.room)
				}
				notices.update(a, ctx, c, v)
				m.latency.Set(v.GatewayMS)
				m.talking.Set(v.Talking)
				if !v.Mic || v.Deaf || !v.Self.CanSpeak() || v.Self.IsServerMuteHeadset {
					m.talk.Mouse.Store(false)
				}
				if !v.Self.CanSpeak() || v.Me == "" {
					m.holding.Set(false)
				}
				previous := m.voice.Peek()
				m.speaking.Set(&v)
				m.voice.Set(&v)
				if !syncing && v.Status == "已连接" && len(v.Peers) > 0 {
					syncing = true
					a.syncRoomLive(ctx, c, m.room)
				}
				if previous != nil && (previous.Mic != v.Mic || previous.Deaf != v.Deaf || previous.Self.IsServerMuteHeadset != v.Self.IsServerMuteHeadset) {
					a.syncViewerVoice()
				}
			})
		})
		mygo.RunOnMain(func() {
			if err != nil && ctx.Err() == nil {
				if errors.Is(err, kook.ErrVoicePassword) {
					entry.retry = entry.password != ""
					entry.password = ""
					m.passwordDialog.Set(&entry)
				} else {
					entry.password = ""
					m.retry.Set(&entry)
					a.notice.Set("语音连接结束  " + err.Error())
				}
			}
			if notices.previous != nil && notices.previous.Status == "已连接" && a.account.Peek() == c {
				a.playEffect(context.Background(), c, kook.ExitChannel, "", false)
			}
			cancel()
			m.stopStreams()
			m.closePanel()
			a.exitVoiceChat()
			m.stop = nil
			m.talk = nil
			m.talking.Set(false)
			m.holding.Set(false)
			m.speaking.Set(nil)
			m.voice.Set(nil)
			m.roomLive.Set(nil)
			m.name.Set("")
			a.resumeVoice()
		})
	}()
}
func (a *state) control(kind string, delta int) {
	v := a.media.voice.Peek()
	if v == nil || v.Status != "已连接" {
		return
	}
	if (kind == "mic" && !v.Mic || kind == "hold") && !v.Self.CanSpeak() {
		a.notice.Set("频道禁止发言")
		return
	}
	if kind == "deaf" && v.Self.IsServerMuteHeadset {
		a.notice.Set("频道禁止收听")
		return
	}
	select {
	case a.media.commands <- voice.Command{Kind: kind, Value: delta}:
	default:
		a.notice.Set("语音操作正在处理中")
	}
}
func (a *state) picker() {
	m := a.media
	m.dismissPicker()
	a.settings.Set(false)
	ctx, cancel := context.WithCancel(context.Background())
	m.pickerCancel = cancel

	m.selected.Set(-1)
	m.sources.Set(nil)
	m.shareOpen.Set(true)
	c, room := a.account.Peek(), m.room
	var vendor string
	async(ctx, func() ([]share.Source, error) {
		allowed, err := c.CanShare(ctx)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, errors.New("当前 KOOK 账号没有可用的屏幕共享权益")
		}
		vendor, err = c.Vendor(ctx, room)
		if err != nil {
			return nil, fmt.Errorf("查询共享线路: %w", err)
		}
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		return share.Sources()
	}, func(list []share.Source, err error) {
		if err != nil {
			m.closePanel()
			a.notice.Set(err.Error())
			return
		}
		m.volcPicker = vendor == "volc"
		m.sources.Set(&list)
	})
}
func (m *mediaUI) shareVolume(id kook.ID) int {
	if n, ok := m.shareLevels[id]; ok {
		return n
	}
	return 100
}
func (m *mediaUI) updateWatchGain(id kook.ID, n int) {
	if prev := m.gain.Peek(); prev > 0 && n == 0 {
		m.restore["share:"+id] = prev
	}
	m.shareLevels[id] = n
	m.gain.Set(n)
}
func (a *state) syncViewerVoice() {
	m := a.media
	v := m.voice.Peek()
	status := m.watch.status.Peek()
	if status == "" || status == "正在启动" || v == nil {
		return
	}
	if err := share.ViewerVoice(v.Mic, v.Deaf || v.Self.IsServerMuteHeadset); err != nil {
		a.notice.Set(err.Error())
	}
}
func (a *state) refreshWatch() {
	m := a.media
	if m.watch.stop == nil || !a.canWatch(m.watching) {
		a.notice.Set("该成员已停止共享")
		return
	}
	m.nextWatch = m.watching
	m.watch.stop()
}
func (a *state) startStream(o share.Options) {
	m := a.media
	l := &m.send
	if o.Liver != "" {
		if !a.canWatch(o.Liver) {
			a.notice.Set("成员已停止共享或离开当前频道")
			return
		}
		l = &m.watch
		if l.stop != nil {
			if o.Liver != m.watching || m.nextWatch != "" {
				m.nextWatch = o.Liver
				l.stop()
			} else {
				m.overview.Set(m.watching)
			}
			return
		}
	}
	if l.stop != nil || m.room.Me == "" {
		return
	}
	if o.Liver != "" {
		m.watching = o.Liver
		m.videoStats.Set(share.VideoStats{})
		m.gain.Set(m.shareVolume(o.Liver))
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.stop = cancel
	l.status.Set("正在启动")
	l.volume = make(chan int, 1)
	if o.Liver != "" {
		m.overview.Set(o.Liver)
		o.Volume = int32(m.gain.Peek())
		if a.window != nil {
			o.HostWindow = a.window().NativeHandle()
		}
		o.ReturnToList = func() {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					a.side.Set(true)
					m.watchList.Set(true)
				}
			})
		}
		for _, p := range m.voice.Peek().Peers {
			if p.Key() == o.Liver {
				o.ViewerName = p.Name()
				break
			}
		}
		id := o.Liver
		o.ToggleZoom = func() {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil && m.overview.Peek() == id {
					a.toggleWatchZoom()
				}
			})
		}
		o.VideoChanged = func(stats share.VideoStats) {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					m.videoStats.Set(stats)
				}
			})
		}
		o.VoiceControl = func(kind string) {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil && m.watching == id {
					a.control(kind, 0)
				}
			})
		}
		o.VolumeChanged = func(n int) {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil && m.watching == id {
					m.updateWatchGain(id, n)
				}
			})
		}
	} else {
		m.dismissPicker()
		o.AudioFailed = func(err error) {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					a.notice.Set("已继续共享画面，" + err.Error())
				}
			})
		}
		m.updates = make(chan share.Update, 1)
		o.Updates = m.updates
		m.updateBusy.Set(false)
	}
	o.AudienceChanged = func(ids []kook.ID) {
		mygo.RunOnMain(func() {
			if ctx.Err() != nil {
				return
			}
			if last := l.audience.Peek(); last != nil && slices.Equal(*last, ids) {
				return
			}
			l.audience.Set(&ids)
			if o.Liver != "" {
				names := make([]string, 0, len(ids))
				for _, id := range ids {
					names = append(names, a.audienceUser(id).Name())
				}
				if err := share.ViewerNames(names); err != nil {
					a.notice.Set(err.Error())
				}
			}
		})
	}
	o.Room = m.room
	a.notice.Set("")
	c := a.account.Get()
	go func() {
		err := share.Run(ctx, c, o, l.volume, func(status string) {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					l.status.Set(status)
					if o.Liver != "" {
						a.syncViewerVoice()
					}
				}
			})
		})
		mygo.RunOnMain(func() {
			if errors.Is(err, share.ErrRefresh) {
				if ctx.Err() == nil {
					m.nextWatch = o.Liver
				}
			} else if err != nil && !errors.Is(err, context.Canceled) {
				a.notice.Set(err.Error())
			}
			cancel()
			l.stop = nil
			l.audience.Set(nil)
			l.status.Set("")
			if o.Liver == "" {
				if m.watching == m.room.Me && m.watch.stop != nil {
					m.watch.stop()
				}
				m.dismissPicker()
				m.updates = nil
				m.updateBusy.Set(false)
			}
			if o.Liver != "" {
				a.saveMix()
				m.watchList.Set(false)
				m.overview.Set("")
				m.watching = ""
				next := m.nextWatch
				m.nextWatch = ""
				if next != "" && a.canWatch(next) {
					a.startStream(share.Options{Liver: next})
				} else {
					a.hideOverview()
				}
			}
			a.resumeVoice()
		})
	}()
}
func (a *state) resumeVoice() {
	m := a.media
	if m.nextRoom == nil || m.stop != nil || m.send.stop != nil || m.watch.stop != nil {
		return
	}
	entry := *m.nextRoom
	m.nextRoom = nil
	a.enterVoice(entry)
}
func (a *state) roster(v *voice.State) []voice.Peer {
	me := v.Self
	me.PeerID = v.Me
	user := a.me.Get()
	if me.Username == "" {
		me.Username = user.Username
	}
	if me.Avatar == "" {
		me.Avatar = user.Avatar
	}
	if me.DisplayName == "" && user.ID != "" {
		me.DisplayName = user.Name()
	}
	peers := []voice.Peer{me}
	for _, p := range v.Peers {
		if p.Key() != v.Me && (user.ID == "" || p.ID != user.ID) {
			peers = append(peers, p)
		}
	}
	return peers
}
func (a *state) presetVoice(kind string) {
	m := a.media
	cfg := m.switches.Peek()
	cfg.TalkKey = a.audio.cfg.Peek().TalkKey
	effect := kook.MicMute
	if kind == "deaf" {
		cfg.Deaf = !cfg.Deaf
		effect = kook.Undeafen
		if cfg.Deaf {
			effect = kook.Deafen
		}
	} else {
		cfg.Mic = !cfg.Mic || cfg.Deaf
		cfg.Deaf = false
		if cfg.Mic {
			effect = kook.MicUnmute
		}
	}
	m.switches.Set(cfg)
	a.saveMix()
	a.playEffect(context.Background(), a.account.Peek(), effect, "", false)
}
func (a *state) voiceButtons(v *voice.State) {
	preset := v == nil && a.audio != nil
	if preset {
		next := a.media.switches.Get()
		v = &voice.State{Status: "已连接", Mic: next.Mic && !next.Deaf, Deaf: next.Deaf}
	}
	connected := v != nil && v.Status == "已连接"
	hovered := ui.NewSignal(-1)
	for _, k := range []int{1, 0} {
		name, icon, cmd := "麦克风设置", micOff, "mic"
		if connected {
			name = "开启麦克风"
			if v.Mic {
				name, icon = "静音", dockMic
			} else if !v.Self.CanSpeak() {
				name = "频道禁止发言"
			}
		}
		if k == 0 {
			name, icon, cmd = "耳机设置", dockHead, "deaf"
			if connected {
				name = "停止收听"
				if v.Self.IsServerMuteHeadset {
					name, icon = "频道禁止收听", headsetOff
				} else if v.Deaf {
					name, icon = "恢复收听", headsetOff
				}
			}
		}
		if preset {
			name = "进房时" + name
		}
		btn := tool(name, icon, nil, func() {
			if preset {
				a.presetVoice(cmd)
				return
			}
			if !connected {
				a.section.Set("语音设置")
				a.settings.Set(true)
				return
			}
			a.control(cmd, 0)
		}).Style(s.Size(30))
		if a.audio != nil {
			btn.OnScroll(func(e ui.ScrollEvent) bool {
				return volumeWheel(e, a.audio.cfg.Peek().volume(k), 200, func(n int) { a.changeVolume(k, n) })
			})
			devices := a.devicePopup(btn, k, true)
			arrow := ui.Row().Label(deviceLabel[k]).Style(s.Width(21), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Radius(5), s.Hover(s.Background(hover)))
			list := a.devicePopup(arrow, k, false)
			a.quickVolume(btn, k, devices, list, hovered)
		}
	}
}

var speakerOff = glyph("M3 9h4l5-4v14l-5-4H3z M16 10l5 5 M21 10l-5 5")

func (a *state) canReadVoice(ch kook.Channel) bool {
	m := a.media
	v := m.voice.Get()
	return ch.Type == 2 && ch.ID == m.room.Channel && a.guild.Get().ID == m.room.Guild && v != nil && v.Status == "已连接" && m.access.Get()&kook.ChannelView != 0
}

func (a *state) exitVoiceChat() {
	if a.channel.Peek().Type != 2 {
		return
	}
	list := a.channels.Peek()
	if list != nil {
		var first kook.Channel
		for _, ch := range *list {
			if !a.canReadText(ch) {
				continue
			}
			if ch.ID == a.lastText[a.guild.Peek().ID] {
				a.open(ch)
				return
			}
			if first.ID == "" {
				first = ch
			}
		}
		if first.ID != "" {
			a.open(first)
			return
		}
	}
	a.leave()
}

func (a *state) voiceChannel(ch kook.Channel) {
	m := a.media
	type member struct {
		peer                    voice.Peer
		joined, connected, live bool
		selfMic, selfDeaf       bool
		access                  kook.VoiceAccess
	}
	members := ui.NewMemoFunc(func() []member {
		v := m.voice.Get()
		joined := v != nil && m.room.Channel == ch.ID
		var peers []voice.Peer
		live := map[kook.ID]bool{}
		o := a.occupants.Get()
		if joined {
			if room := m.roomLive.Get(); room != nil {
				o = room
			}
		}
		if o != nil {
			for _, u := range (*o)[ch.ID] {
				if joined && v.Status != "已连接" && u.ID == a.me.Peek().ID {
					continue
				}
				live[u.ID] = bool(u.Live.On)
				peers = append(peers, voice.Peer{PeerID: u.ID, Username: u.Username, DisplayName: u.Nickname, Avatar: u.Avatar})
			}
		}
		connected := joined && v.Status == "已连接"
		if connected {
			peers = a.roster(v)
		}
		rows := make([]member, 0, len(peers))
		for _, p := range peers {
			id := p.Key()
			entry := member{peer: p, joined: joined, connected: connected, live: live[id]}
			if connected {
				entry.access = m.access.Get()
				if id == v.Me {
					entry.selfMic, entry.selfDeaf = v.Mic, v.Deaf
					entry.live = m.send.status.Get() == "正在共享"
				}
			}
			rows = append(rows, entry)
		}
		return rows
	}, slices.Equal[[]member])
	joinedHere := ui.NewMemo(func() bool { return m.voice.Get() != nil && m.room.Channel == ch.ID })
	readable := ui.NewMemo(func() bool { return a.canReadVoice(ch) })
	count := ui.NewMemo(func() int { return len(members.Get()) })
	ui.Dynamic(func() {
		joined := joinedHere.Get()
		canRead := readable.Get()
		const required = kook.ChannelView | kook.VoiceConnect
		allowed := a.guildInfo.ChannelPermissions(a.me.Get().ID, ch)&required == required
		over, armed := ui.NewSignal(false), ui.NewSignal(false)
		activate := func() {
			if joined && m.watching != "" {
				m.overview.Set(m.watching)
				return
			}
			if canRead {
				a.open(ch)
				return
			}
			if !joined && allowed {
				armed.Set(false)
				a.joinVoice(ch)
			}
		}
		row := a.channelAction(ch, !allowed && !joined, func() bool { return joined || over.Get() || armed.Get() }, func() {
			if joined && m.watching != "" || canRead || armed.Peek() {
				activate()
				return
			}
			if !joined && allowed {
				armed.Set(true)
			}
		}).ContextMenu(a.channelMenu(ch))
		if canRead || (!joined && allowed) {
			row.Focusable().Role(ui.RoleButton).OnFocus(func(on bool) {
				if !on {
					armed.Set(false)
				}
			}).OnShortcut(0, ui.KeyEnter, activate).OnShortcut(0, ui.KeySpace, activate)
		} else if !joined {
			row.Style(s.Opacity(.55), s.Cursor(s.CursorDefault)).Tooltip("没有连接此语音频道的权限").AccessDisabled(true)
		}
		a.sortable(row, ch).OnDragOver(func(d voiceDrag, on bool) { over.Set(on && a.canMove(d, ch)) }).OnDrop(func(d voiceDrag, at ui.Point) {
			if a.canMove(d, ch) {
				a.moderate(d, "move", ch.ID, func(err error) {
					if err != nil {
						a.notice.Set(err.Error())
					}
				})
			}
		}).Children(func() {
			ui.Spacer()
			ui.Show(armed.Get, func() { note("再次点击加入") })
			if canRead {
				a.channelUnread(ch.ID)
				tool("频道文字", bubble, func() bool { return a.channel.Get().ID == ch.ID }, func() { a.open(ch) }).Style(s.Size(23), s.MarginRight(5))
			}
			ui.Dynamic(func() {
				n := count.Get()
				if ch.Limit > 0 {
					note(fmt.Sprintf("%d/%d", n, ch.Limit))
				} else if n > 0 {
					note(fmt.Sprint(n))
				}
			})
		})
	})
	ui.For(members.Get, func(r member) kook.ID { return r.peer.Key() }, func(r member) {
		p, joined, connected := r.peer, r.joined, r.connected
		v := m.voice.Peek()
		row := ui.Row().Label(p.Name()).Style(s.Align(s.Center), s.Gap(8), s.Padding(0, 8, 0, 30), s.Height(32), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover)))
		u := kook.User{ID: p.Key(), Username: p.Username, Nickname: p.DisplayName, Avatar: p.Avatar, Online: true}
		open := ui.NewSignal(false)
		if !joined && p.Key() == a.me.Peek().ID {
			row.Tooltip("已在其他设备连接").Style(s.Opacity(.65))
		}
		showProfile := func() { toggle(open) }
		row.Role(ui.RoleButton).Focusable().OnShortcut(0, ui.KeyEnter, showProfile).OnShortcut(0, ui.KeySpace, showProfile).OnClick(showProfile)
		a.profile(row, open, u)
		if connected {
			a.peerRow(row, p, v)
		} else {
			row.ContextMenu(func(menu *ui.Menu) { a.basicMemberMenu(menu, u) })
		}
		row.Children(func() {
			ui.Box().Style(s.Size(26), s.Radius(13), s.Align(s.Center), s.Justify(s.Center), s.Background(func() s.Color {
				if cur := m.speaking.Get(); connected && cur != nil && cur.IsSpeaking(p) {
					return s.Palette.Success
				}
				return panel
			})).Children(func() { avatar(p.Avatar, p.Name(), 22) })
			ui.Text(p.Name()).Style(s.Grow(1), s.Width(0), s.MaxLines(1), s.Ellipsis("…"), s.TextColor(soft))
			self := connected && p.Key() == v.Me
			if !self {
				ui.Dynamic(func() {
					m.volumeRevision.Get()
					if level, ok := m.levels[p.Key()]; ok && level == 0 {
						ui.Icon(speakerOff).Style(s.Size(14), s.TextColor(soft)).Tooltip("已在本地静音")
					}
				})
			}
			if !p.CanSpeak() {
				ui.Icon(micOff).Style(s.Size(14), s.TextColor(s.Palette.Danger)).Tooltip("频道禁止发言")
			} else if self && !r.selfMic || !self && p.PausedProducer {
				ui.Icon(micOff).Style(s.Size(14), s.TextColor(soft)).Tooltip("已关闭麦克风")
			}
			if p.IsServerMuteHeadset {
				ui.Icon(headsetOff).Style(s.Size(14), s.TextColor(s.Palette.Danger)).Tooltip("频道禁止收听")
			} else if self && r.selfDeaf || !self && p.PausedHeadset {
				ui.Icon(headsetOff).Style(s.Size(14), s.TextColor(soft)).Tooltip("已关闭耳机")
			}
			if r.live {
				badge := ui.Box().Style(s.Background(s.Hex("#DA373C")), s.Padding(2, 5), s.Radius(4))
				watchable := connected
				badge.Tooltip(func() string {
					if self {
						return "预览我的共享"
					}
					tip := "正在共享"
					if watchable {
						tip = "观看共享"
					}
					if o := a.occupants.Get(); o != nil {
						for _, user := range (*o)[ch.ID] {
							if user.ID == p.Key() && user.Live.Limit > 0 {
								return tip + "  正在观看 " + audienceCount(int(user.Live.Count), user.Live.Limit)
							}
						}
					}
					return tip
				})
				if watchable {
					badge.OnClick(func() { a.startStream(share.Options{Liver: p.Key()}) })
				}
				badge.Children(func() { ui.Text("直播").Style(s.FontSize(11), s.TextColor(s.Hex("#FFFFFF"))) })
			}
		})
	})
}
