package app

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/voice"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/skip2/go-qrcode"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"
)

type state struct {
	effects         effectPlayer
	emojis          emojiCache
	reacting        map[reactionKey]bool
	sortHint        *ui.Signal[string]
	sorting, sorted *channelMove
	channelEdit     *ui.Signal[*channelEdit]
	guildInfo       kook.GuildView
	refreshAgain    bool
	directory       directoryState
	lastText        map[kook.ID]kook.ID
	profiles        map[profileKey]cachedProfile
	owner           kook.ID
	occupants       *ui.Signal[*kook.Occupants]
	pendingVoice    []kook.VoiceEvent
	loadingVoice    bool
	history         []destination
	position        *ui.Signal[int]
	forward         *ui.Signal[bool]
	section         *ui.Signal[string]
	activity        *activityPrefs
	gallery         *ui.Signal[*gallery]
	clip            *chatPlayer
	rail            folderUI
	folders         *ui.Signal[*[]kook.Folder]
	roles           *ui.Signal[*[]kook.Role]
	memberBusy      bool
	memberOffset    int
	moreMembers     bool
	memberFailure   *ui.Signal[string]

	private                    *ui.Signal[bool]
	dialogs                    *ui.Signal[*[]kook.Dialog]
	me                         *ui.Signal[kook.User]
	reply, remove              *ui.Signal[kook.Message]
	collapsed                  map[kook.ID]*ui.Signal[bool]
	unread                     *ui.Signal[*kook.UnreadList]
	unreadPending, unreadAgain bool
	unreadSeq                  uint64
	audio                      *audioPrefs
	dialogCancel               context.CancelFunc
	inboxState                 *ui.Signal[inboxState]

	window                                 func() *mygo.Window
	icon                                   *ui.Bitmap
	theme                                  *ui.Signal[appearance]
	retry                                  *ui.Signal[bool]
	media                                  *mediaUI
	reduce, settings, side, people         *ui.Signal[bool]
	notice, status, filter, draft, network *ui.Signal[string]
	qr                                     *ui.Signal[*ui.Bitmap]
	rememberQR                             *ui.Signal[bool]
	account                                *ui.Signal[*kook.Client]
	guilds                                 *ui.Signal[*[]kook.Guild]
	guild                                  *ui.Signal[kook.Guild]
	channels                               *ui.Signal[*[]kook.Channel]
	channel                                *ui.Signal[kook.Channel]
	historyFailure                         *ui.Signal[string]
	messages, fragment                     *ui.Signal[*[]kook.Message]
	returnLatest                           func()
	members                                *ui.Signal[*[]kook.User]
	loginCancel, roomCancel, guildCancel   context.CancelFunc
	room                                   context.Context
	busy, again, enter                     bool
	outgoing                               map[conversation]*outbox
	config                                 string
}

func View() { newState().render() }
func Desktop(window func() *mygo.Window, png []byte) {
	a := newState()
	a.window = window
	if a.config == "" {
		a.storageRecovery()
		return
	}
	var err error
	a.icon, err = ui.DecodeBitmap(png)
	if err != nil {
		a.notice.Set(err.Error())
	}
	ui.OnCleanup(func() {
		if a.loginCancel != nil {
			a.loginCancel()
		}
	})
	a.setupAudio()
	a.section.Set("语音设置")
	a.setupActivity()
	a.startLogin()
	a.render()
}
func (a *state) restore() {
	if a.loginCancel != nil {
		a.loginCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.loginCancel = cancel
	a.qr.Set(nil)
	a.status.Set("正在恢复 cdapp 登录…")
	a.retry.Set(false)
	var guilds []kook.Guild
	var me kook.User
	async(ctx, func() (*kook.Client, error) {
		c, list, err := restoreLogin(ctx)
		if err != nil || c == nil {
			return c, err
		}
		guilds = list
		me, err = c.Me(ctx)
		return c, err
	}, func(c *kook.Client, err error) {
		if errors.Is(err, kook.ErrExpired) {
			if saveErr := setAutomaticLogin(false); saveErr != nil {
				a.notice.Set(saveErr.Error())
			}
			a.login()
			return
		}
		if err == nil && c == nil {
			a.login()
			return
		}
		if err != nil {
			a.status.Set(err.Error())
			a.retry.Set(true)
			return
		}
		a.me.Set(me)
		a.account.Set(c)
		a.showGuilds(guilds, me)
		go a.listen(ctx, c)
	})
}
func newState() *state {
	a := &state{rail: newFolderUI(), sortHint: ui.NewSignal(""), reacting: make(map[reactionKey]bool), channelEdit: ui.NewSignal[*channelEdit](nil), outgoing: make(map[conversation]*outbox), lastText: make(map[kook.ID]kook.ID), profiles: make(map[profileKey]cachedProfile), occupants: ui.NewSignal[*kook.Occupants](nil), position: ui.NewSignal(-1), forward: ui.NewSignal(false), section: ui.NewSignal("外观"), gallery: ui.NewSignal[*gallery](nil), folders: ui.NewSignal[*[]kook.Folder](nil), roles: ui.NewSignal[*[]kook.Role](nil), memberFailure: ui.NewSignal(""), private: ui.NewSignal(false), inboxState: ui.NewSignal(inboxState{}), dialogs: ui.NewSignal[*[]kook.Dialog](nil), me: ui.NewSignalFunc(kook.User{}, func(x, y kook.User) bool { return reflect.DeepEqual(x, y) }), reply: ui.NewSignalFunc(kook.Message{}, func(x, y kook.Message) bool { return reflect.DeepEqual(x, y) }), remove: ui.NewSignalFunc(kook.Message{}, func(x, y kook.Message) bool { return reflect.DeepEqual(x, y) }), collapsed: map[kook.ID]*ui.Signal[bool]{}, unread: ui.NewSignal(&kook.UnreadList{}), theme: ui.NewSignal(appearance{Accent: "樱粉"}), retry: ui.NewSignal(false), media: newMedia(), reduce: ui.NewSignal(false), settings: ui.NewSignal(false), side: ui.NewSignal(true), people: ui.NewSignal(true),
		notice: ui.NewSignal(""), status: ui.NewSignal(""), filter: ui.NewSignal(""), draft: ui.NewSignal(""), network: ui.NewSignal(""),
		account: ui.NewSignal[*kook.Client](nil), qr: ui.NewSignal[*ui.Bitmap](nil), rememberQR: ui.NewSignal(false), guilds: ui.NewSignal[*[]kook.Guild](nil), channels: ui.NewSignal[*[]kook.Channel](nil), guild: ui.NewSignal(kook.Guild{}), channel: ui.NewSignal(kook.Channel{}), historyFailure: ui.NewSignal(""), messages: ui.NewSignal[*[]kook.Message](nil), fragment: ui.NewSignal[*[]kook.Message](nil), members: ui.NewSignal[*[]kook.User](nil)}
	ui.OnCleanup(a.media.leave)
	ui.OnCleanup(func() {
		for _, q := range a.outgoing {
			if q.cancel != nil {
				q.cancel()
			}
		}
	})
	if err := a.load(); err != nil {
		a.notice.Set(err.Error())
	}
	if a.config == "" {
		return a
	}
	if err := a.loadTheme(); err != nil {
		a.notice.Set(err.Error())
	}
	ui.Current().SetTheme(a.theme.Peek().colors())
	first := true
	windowContext := ui.Current()
	ui.Watch(a.reduce.Get, func(v, prev bool) {
		if v {
			windowContext.SetMotion(ui.MotionReduced)
		} else {
			windowContext.SetMotion(ui.MotionSystem)
		}
		if first {
			first = false
			return
		}
		if err := a.save(v); err != nil {
			a.notice.Set(err.Error())
		}
	})
	return a
}
func (a *state) load() error {
	dir, err := storageRoot()
	if err != nil {
		return err
	}
	a.config = filepath.Join(dir, "motion.json")
	b, err := os.ReadFile(a.config)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var v bool
	if err = json.Unmarshal(b, &v); err != nil {
		return fmt.Errorf("读取 %s 失败: %w", a.config, err)
	}
	a.reduce.Set(v)
	return nil
}
func (a *state) save(v bool) error {
	if a.config == "" {
		return errors.New("无法定位设置目录")
	}
	if err := os.MkdirAll(filepath.Dir(a.config), 0700); err != nil {
		return err
	}
	return os.WriteFile(a.config, fmt.Append(nil, v), 0600)
}

func async[T any](ctx context.Context, work func() (T, error), done func(T, error)) {
	go func() {
		v, err := work()
		mygo.RunOnMain(func() {
			if ctx.Err() == nil {
				done(v, err)
			}
		})
	}()
}
func (a *state) cancelScan() {
	a.loginCancel()
	a.rememberQR.Set(false)
	a.qr.Set(nil)
	a.status.Set("请选择登录方式")
	a.retry.Set(true)
}

func (a *state) login() {
	if a.loginCancel != nil {
		a.loginCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.loginCancel = cancel
	a.qr.Set(nil)
	a.retry.Set(false)
	a.status.Set("正在获取二维码…")
	var user kook.User
	async(ctx, func() (*kook.Client, error) {
		qr, err := kook.QR(ctx)
		if err != nil {
			return nil, err
		}
		confirmed := false
		defer func() {
			if confirmed {
				return
			}
			cancelCtx, stop := context.WithTimeout(context.Background(), 4*time.Second)
			defer stop()
			if cancelErr := kook.CancelQR(cancelCtx, qr); cancelErr != nil {
				mygo.RunOnMain(func() {
					if a.account.Peek() == nil {
						a.notice.Set("旧二维码撤销失败 " + cancelErr.Error())
					}
				})
			}
		}()
		png, err := qrcode.Encode(qr, qrcode.Medium, 480)
		if err != nil {
			return nil, err
		}
		image, err := ui.DecodeBitmap(png)
		if err != nil {
			return nil, err
		}
		mygo.RunOnMain(func() {
			if ctx.Err() == nil {
				a.qr.Set(image)
				a.status.Set("用 KOOK 手机端扫码登录")
			}
		})
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		deadline := time.NewTimer(5 * time.Minute)
		defer deadline.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-deadline.C:
				return nil, errors.New("二维码已过期")
			case <-tick.C:
				c, scanned, err := kook.Poll(ctx, qr)
				if err != nil {
					return nil, err
				}
				if c != nil {
					confirmed = true
					user, err = c.Me(ctx)
					if err != nil && !errors.Is(err, kook.ErrExpired) && ctx.Err() == nil {
						user, err = c.Me(ctx)
					}
					if err != nil {
						return nil, fmt.Errorf("验证扫码账号失败: %w", err)
					}
					if user.ID == "" {
						return nil, errors.New("扫码登录未返回账号 ID")
					}
					return c, nil
				}
				if scanned {
					mygo.RunOnMain(func() {
						if ctx.Err() == nil {
							a.status.Set("请在手机上确认登录")
						}
					})
				}
			}
		}
	}, func(c *kook.Client, err error) {
		a.qr.Set(nil)
		if err != nil {
			a.status.Set(err.Error())
			return
		}
		if err := rememberLogin(c, a.rememberQR.Peek()); err != nil {
			a.status.Set("保存登录选择失败 " + err.Error())
			return
		}
		a.me.Set(user)
		a.account.Set(c)
		a.list(c, user)
		go a.listen(ctx, c)
	})
}
func (a *state) listen(ctx context.Context, c *kook.Client) {
	var notified notificationHistory
	for ctx.Err() == nil {
		err := c.Listen(ctx, func(id kook.ID, direct bool) {
			mygo.RunOnMain(func() {
				if ctx.Err() != nil {
					return
				}
				if id == "" {
					a.directory.active = make(map[kook.ID]bool)
					a.directory.ctx = ctx
					a.syncUnread(ctx, c, true)
					a.fetchDialogs()
					a.activate(a.guild.Peek().ID)
					if a.media.stop != nil {
						a.activate(a.media.room.Guild)
					}
					a.syncMembers()
					if a.network.Peek() != "" {
						a.refreshOccupants(ctx)
						if a.guilds.Peek() != nil {
							a.loadFolders()
						}
						a.refreshMembers()
					}
					a.network.Set("")
				}
				if direct {
					a.fetchDialogs()
				} else if id != "" {
					a.syncUnread(ctx, c, false)
				}
				if a.room != nil && (id == "" || direct && a.private.Peek() || !direct && id == a.channel.Get().ID) {
					a.refresh()
				}
			})
		}, func(e kook.VoiceEvent) {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					a.presence(e)
				}
			})
		}, func(e kook.DirectoryEvent) {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					a.directoryEvent(e)
				}
			})
		}, func(n kook.Notification, err error) {
			mygo.RunOnMain(func() {
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					a.notice.Set(err.Error())
					return
				}
				viewing := a.window != nil && a.window().IsFocused() && !a.settings.Peek()
				if effect := notified.effect(n, a.me.Peek().ID, a.channel.Peek(), viewing); effect != 0 {
					a.playEffect(ctx, c, effect, "", false)
				}
			})
		})
		if err != nil {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					a.network.Set(err.Error() + "，正在重连")
				}
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(6 * time.Second):
		}
	}
}
func (a *state) list(c *kook.Client, verified kook.User) {
	a.notice.Set("")
	async(context.Background(), func() ([]kook.Guild, error) { return c.Guilds(context.Background()) }, func(g []kook.Guild, err error) {
		if a.account.Peek() != c {
			return
		}
		if err != nil {
			a.notice.Set(err.Error())
			return
		}
		a.showGuilds(g, verified)
	})
}
func (a *state) showGuilds(g []kook.Guild, verified kook.User) {
	c := a.account.Peek()
	a.rail.fold = make(map[kook.ID]*ui.Signal[bool])
	a.rail.path = ""
	a.rail.busy.Set(false)
	a.rail.edit.Set(nil)
	a.rail.failed.Set(false)
	a.folders.Set(nil)
	a.guilds.Set(&g)
	a.loadFolders()
	a.media.prefsPath = ""
	a.media.switches.Set(voice.Switches{})
	if verified.ID != "" {
		a.loadMix(verified.ID)
		a.loadOpenFolders(verified.ID)
	} else {
		async(context.Background(), func() (kook.User, error) { return c.Me(context.Background()) }, func(u kook.User, err error) {
			if a.account.Peek() != c || a.guilds.Peek() != &g {
				return
			}
			if err != nil {
				a.notice.Set(err.Error())
				return
			}
			a.me.Set(u)
			a.loadMix(u.ID)
			a.loadOpenFolders(u.ID)
		})
	}
	if len(g) > 0 {
		a.selectGuild(g[0])
	} else {
		a.openInbox()
	}
}
func (a *state) selectGuild(g kook.Guild) { a.selectGuildAt(g, "") }
func (a *state) selectGuildAt(g kook.Guild, target kook.ID) {
	a.hideOverview()
	if a.guildCancel != nil {
		a.guildCancel()
	}
	a.leave()
	ctx, cancel := context.WithCancel(context.Background())
	a.guildCancel = cancel
	a.private.Set(false)
	a.owner = ""
	a.roles.Set(nil)
	a.sortHint.Set("")
	a.sorting, a.sorted = nil, nil
	a.guildInfo = kook.GuildView{}
	a.refreshAgain = false
	a.channelEdit.Set(nil)
	a.guild.Set(g)
	a.activate(g.ID)
	a.channels.Set(nil)
	a.filter.Set("")
	a.notice.Set("")
	c := a.account.Get()
	a.occupants.Set(nil)
	a.pendingVoice = nil
	a.loadingVoice = true
	async(ctx, func() (kook.GuildView, error) { return c.GuildView(ctx, g.ID) }, func(view kook.GuildView, err error) {
		a.loadingVoice = false
		if a.refreshAgain {
			a.refreshAgain = false
			defer a.refreshOccupants(ctx)
		}
		if err != nil {
			a.notice.Set(err.Error())
			return
		}
		list := view.Channels
		a.guildInfo = view
		a.owner = view.Owner
		a.roles.Set(&view.Roles)
		a.setOccupants(list)
		for _, ch := range list {
			if a.collapsed[ch.ID] == nil {
				a.collapsed[ch.ID] = ui.NewSignal(false)
			}
		}
		a.channels.Set(&list)
		if target == "" {
			last := a.lastText[g.ID]
			if slices.ContainsFunc(list, func(ch kook.Channel) bool { return ch.ID == last && a.canReadText(ch) }) {
				target = last
			}
		}
		if target != "" {
			for _, ch := range list {
				if ch.ID == target && (a.canReadText(ch) || a.canReadVoice(ch)) {
					if fold := a.collapsed[ch.Parent]; fold != nil {
						fold.Set(false)
					}
					a.open(ch)
					return
				}
			}
			a.notice.Set("该频道已不可访问")
			return
		}
		for _, ch := range list {
			if a.canReadText(ch) {
				a.open(ch)
				break
			}
		}
	})
}
func (a *state) leave() {
	if a.roomCancel != nil {
		a.roomCancel()
		a.room = nil
	}
	if ch := a.channel.Peek(); ch.ID != "" {
		q := a.outbox(ch)
		q.draft, q.reply = a.draft.Peek(), a.reply.Peek()
	}
	a.reply.Set(kook.Message{})
	a.remove.Set(kook.Message{})
	clear(a.reacting)
	a.fragment.Set(nil)
	a.historyFailure.Set("")
	a.channel.Set(kook.Channel{})
	a.draft.Set("")
	a.messages.Set(nil)
	a.memberBusy = false
	a.moreMembers = false
	a.memberFailure.Set("")
	a.members.Set(nil)
	a.directory.refresh = false
	a.syncMembers()
	a.busy = false
	a.again = false
}
func (a *state) canReadText(ch kook.Channel) bool {
	return ch.Type == 1 && ch.Direct == "" && !bool(ch.Category) && a.guildInfo.ChannelPermissions(a.me.Get().ID, ch)&kook.ChannelView != 0
}

func (a *state) open(ch kook.Channel) {
	if ch.Type == 1 && ch.Direct == "" {
		list := a.channels.Peek()
		i := slices.IndexFunc(*list, func(current kook.Channel) bool { return current.ID == ch.ID })
		if i < 0 || !a.canReadText((*list)[i]) {
			a.notice.Set("没有查看该文字频道的权限")
			return
		}
		ch = (*list)[i]
	}
	if ch.Type == 2 && !a.canReadVoice(ch) {
		a.notice.Set("加入语音频道并获得查看权限后才能打开频道文字")
		return
	}
	a.hideOverview()
	if a.channel.Get() == ch {
		return
	}
	a.leave()
	a.room, a.roomCancel = context.WithCancel(context.Background())
	a.channel.Set(ch)
	if !a.private.Peek() && ch.Type == 1 {
		a.lastText[a.guild.Peek().ID] = ch.ID
	}
	a.remember(ch)
	q := a.outbox(ch)
	a.reply.Set(q.reply)
	a.draft.Set(q.draft)
	a.notice.Set("")
	a.refresh()
	if a.people.Get() {
		a.loadMembers()
	}
}
func (a *state) loadMembers() {
	if a.room == nil || a.private.Peek() || a.memberBusy {
		return
	}
	c, ctx, g, ch := a.account.Get(), a.room, a.guild.Get(), a.channel.Get()
	a.memberBusy = true
	a.memberFailure.Set("")
	prev := a.members.Peek()
	if prev == nil {
		a.memberOffset = 0
		a.moreMembers = false
	}
	offset := a.memberOffset
	async(ctx, func() ([]kook.User, error) { return c.Members(ctx, g.ID, ch.ID, offset) }, func(m []kook.User, err error) {
		a.memberBusy = false
		if a.directory.refresh {
			a.directory.refresh = false
			a.refreshMembers()
			return
		}
		if err != nil {
			a.memberFailure.Set(err.Error())
			return
		}
		a.memberOffset += len(m)
		a.moreMembers = len(m) == 50
		if prev != nil {
			latest := a.members.Peek()
			if latest != nil {
				seen := map[kook.ID]bool{}
				for _, user := range *latest {
					seen[user.ID] = true
				}
				m = slices.DeleteFunc(m, func(user kook.User) bool {
					if seen[user.ID] {
						return true
					}
					seen[user.ID] = true
					return false
				})
				if len(m) == 0 {
					a.moreMembers = false
					return
				}
				m = append(slices.Clone(*latest), m...)
			}
		}
		a.members.Set(&m)
		a.syncMembers()
	})
}
func (a *state) mergeHistory(m []kook.Message) {
	old := a.messages.Get()
	a.enter = old != nil && len(m) > 0 && (len(*old) == 0 || m[len(m)-1].ID != (*old)[len(*old)-1].ID)
	if old != nil && len(*old) > 50 && len(m) > 0 {
		if i := slices.IndexFunc(*old, func(v kook.Message) bool { return v.ID == m[0].ID }); i > 0 {
			m = append(slices.Clone((*old)[:i]), m...)
		}
	}
	if old == nil || !reflect.DeepEqual(*old, m) {
		a.messages.Set(&m)
	}
}

func (a *state) refresh() {
	if a.busy {
		a.again = true
		return
	}
	a.busy = true
	a.historyFailure.Set("")
	c, ctx, ch := a.account.Get(), a.room, a.channel.Get()
	async(ctx, func() ([]kook.Message, error) { return c.History(ctx, ch, "") }, func(m []kook.Message, err error) {
		a.busy = false
		if errors.Is(err, kook.ErrForbidden) && ch.Type == 1 && ch.Direct == "" {
			list := slices.Clone(*a.channels.Peek())
			for i := range list {
				if list[i].ID == ch.ID {
					list[i].ViewDenied = true
					break
				}
			}
			a.leave()
			a.channels.Set(&list)
			a.notice.Set("没有查看“" + ch.Name + "”的权限")
			return
		}
		if err != nil {
			if a.messages.Peek() == nil {
				a.historyFailure.Set(err.Error())
			} else {
				a.notice.Set(err.Error())
			}
		} else {
			a.mergeHistory(m)
		}
		if a.again {
			a.again = false
			time.AfterFunc(400*time.Millisecond, func() {
				mygo.RunOnMain(func() {
					if ctx.Err() == nil {
						a.refresh()
					}
				})
			})
		}
	})
}
