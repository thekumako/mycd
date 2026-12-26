package app

import (
	"cdapp-go/internal/kook"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"
)

type activityConfig struct{ Enabled, Game, Music bool }
type activityPrefs struct {
	cfg   *ui.Signal[activityConfig]
	games *ui.Signal[*[]kook.Game]
	now   *ui.Signal[activityStatus]
	err   *ui.Signal[string]
	busy  *ui.Signal[bool]
	ctx   context.Context

	sync     activitySync
	running  bool
	revision int
}
type activityStatus struct {
	Game  string
	ID    int64
	Music kook.Track
}
type activitySync struct {
	Session string
	ID      int64
	Track   kook.Track
}
type runningApps struct {
	names map[uint32]string
	music kook.Track
}

var getCaption = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowTextW")
var musicWindow = windows.NewCallback(func(hwnd windows.HWND, apps *runningApps) uintptr {
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil {
		return 1
	}
	player := apps.names[pid]
	switch player {
	case "spotify", "cloudmusic", "qqmusic", "kugou", "itunes", "foobar2000":
	default:
		return 1
	}
	if apps.music.Title != "" {
		return 1
	}
	var buf [512]uint16
	length, _, _ := getCaption.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if length == 0 {
		return 1
	}
	raw := strings.TrimPrefix(windows.UTF16ToString(buf[:]), "精简模式-QQ音乐-")
	title, artist, ok := strings.Cut(raw, " - ")
	if !ok || title == "" || artist == "" {
		return 1
	}
	if player == "spotify" || player == "kugou" || player == "foobar2000" {
		title, artist = artist, title
	}
	apps.music = kook.Track{Software: player, Title: title, Singer: artist}
	return 1
})

func processes(music bool) ([]string, kook.Track, error) {
	apps := runningApps{names: map[uint32]string{}}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, kook.Track{}, err
	}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var names []string
	for err = windows.Process32First(snapshot, &e); err == nil; err = windows.Process32Next(snapshot, &e) {
		name := strings.ToLower(windows.UTF16ToString(e.ExeFile[:]))
		if strings.HasSuffix(name, ".exe") {
			name = strings.TrimSuffix(name, ".exe")
			apps.names[e.ProcessID] = name
			names = append(names, name)
		}
	}
	if closeErr := windows.CloseHandle(snapshot); closeErr != nil {
		return nil, kook.Track{}, closeErr
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, kook.Track{}, err
	}
	if music {
		if err := windows.EnumWindows(musicWindow, unsafe.Pointer(&apps)); err != nil {
			return nil, kook.Track{}, err
		}
	}
	slices.Sort(names)
	return slices.Compact(names), apps.music, nil
}
func detectActivity(cfg activityConfig, games *[]kook.Game) (activityStatus, error) {
	var status activityStatus
	if !cfg.Enabled || (!cfg.Game && !cfg.Music) {
		return status, nil
	}
	names, music, err := processes(cfg.Music)
	if err != nil {
		return status, err
	}
	status.Music = music
	if !cfg.Game || games == nil {
		return status, nil
	}
	for _, game := range *games {
		if game.ID <= 0 || game.Name == "" || game.Hidden || game.Shown != nil && !*game.Shown {
			continue
		}
		if game.Type != 1 && (game.Kind == 6 || game.Window != "" || game.Class != "") {
			continue
		}
		for _, name := range game.Names {
			if _, ok := slices.BinarySearch(names, name); ok {
				status.Game, status.ID = game.Name, game.ID
				if game.Type == 1 {
					return status, nil
				}
				break
			}
		}
	}
	return status, nil
}
func (a *state) setupActivity() {
	cfg := activityConfig{Game: true}
	path := filepath.Join(filepath.Dir(a.config), "activity.json")
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &cfg)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		a.notice.Set(fmt.Sprintf("读取 %s 失败 %v", path, err))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &activityPrefs{cfg: ui.NewSignal(cfg), games: ui.NewSignal[*[]kook.Game](nil), now: ui.NewSignal(activityStatus{}), err: ui.NewSignal(""), busy: ui.NewSignal(false), ctx: ctx}
	a.activity = p
	ui.OnCleanup(cancel)
	ui.Watch(p.cfg.Get, func(v, prev activityConfig) {
		if v == cfg {
			return
		}
		path := filepath.Join(filepath.Dir(a.config), "activity.json")
		b, err := json.Marshal(v)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(path), 0700)
		}
		if err == nil {
			err = os.WriteFile(path, b, 0600)
		}
		if err != nil {
			p.err.Set(err.Error())
			return
		}
		cfg = v
		p.revision++
		if c := a.account.Peek(); c != nil {
			p.update(c)
		}
	})
	ui.Watch(a.account.Get, func(c, prev *kook.Client) {
		if c != nil && p.cfg.Peek().Enabled {
			p.update(c)
		}
	})
	clock := ui.Current()
	var tick func()
	var stop func()
	tick = func() {
		if c := a.account.Peek(); c != nil && (p.cfg.Peek().Enabled || p.sync.ID != 0 || p.sync.Track.Title != "") {
			p.update(c)
		}
		stop = clock.After(6*time.Second, tick)
	}
	stop = clock.After(6*time.Second, tick)
	ui.OnCleanup(func() { stop() })
}
func (p *activityPrefs) update(c *kook.Client) {
	if p.running || p.busy.Peek() {
		return
	}
	cfg, games, last, revision := p.cfg.Peek(), p.games.Peek(), p.sync, p.revision
	if cfg.Enabled && cfg.Game && games == nil {
		p.change(c, nil)
		return
	}
	p.running = true
	var now activityStatus
	async(p.ctx, func() (activitySync, error) {
		var err error
		now, err = detectActivity(cfg, games)
		if err != nil {
			return last, err
		}
		sid := c.Session()
		if sid == "" {
			return last, errors.New("等待 KOOK 实时连接")
		}
		if last.Session != sid {
			last = activitySync{Session: sid}
		}
		if last.ID != now.ID {
			if err := c.ReportGame(p.ctx, now.ID, sid); err != nil {
				return last, err
			}
			last.ID = now.ID
		}
		if last.Track != now.Music {
			if err := c.ReportMusic(p.ctx, now.Music, sid); err != nil {
				return last, err
			}
			last.Track = now.Music
		}
		return last, nil
	}, func(sent activitySync, err error) {
		p.running = false
		p.sync = sent
		p.now.Set(now)
		if err != nil {
			p.err.Set("动态同步失败：" + err.Error())
		} else {
			p.err.Set("")
		}
		if p.revision != revision {
			p.update(c)
		}
	})
}
func (p *activityPrefs) change(c *kook.Client, action func() error) {
	if p.busy.Peek() {
		return
	}
	p.busy.Set(true)
	async(p.ctx, func() ([]kook.Game, error) {
		if action != nil {
			if err := action(); err != nil {
				return nil, err
			}
		}
		return c.Games(p.ctx)
	}, func(games []kook.Game, err error) {
		p.busy.Set(false)
		if err != nil {
			p.err.Set("游戏目录请求失败：" + err.Error())
			return
		}
		p.games.Set(&games)
		p.err.Set("")
		p.revision++
		if p.cfg.Peek().Enabled || p.sync.ID != 0 || p.sync.Track.Title != "" {
			p.update(c)
		}
	})
}

var editGame = glyph("M4 16L16 4l4 4L8 20H4z M13 7l4 4")
var hideGame = glyph("M2 12Q12-3 22 12Q12 27 2 12z M15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0")
var deleteGame = glyph("M3 6h18 M9 6V3h6v3 M6 6l1 15h10l1-15 M10 10v7 M14 10v7")

func (a *state) activityPanel() {
	p := a.activity
	c := a.account.Get()
	if c == nil {
		note("登录 KOOK 后可设置动态")
		return
	}
	if p.games.Peek() == nil {
		p.change(c, nil)
	}
	ui.Dynamic(func() {
		if msg := p.err.Get(); msg != "" {
			ui.Text(msg).Style(s.TextColor(s.Palette.Danger))
		}
	})
	note("动态")
	settingsGroup(func() {
		for i, label := range []string{"分享动态", "正在玩", "正在听"} {
			cfg := p.cfg.Peek()
			sw := ui.NewSignal([]bool{cfg.Enabled, cfg.Game, cfg.Music}[i])
			settingRow(label, func() { ui.Switch(sw, "").Label(label) })
			ui.Watch(sw.Get, func(on, old bool) {
				v := p.cfg.Peek()
				switch i {
				case 0:
					v.Enabled = on
				case 1:
					v.Game = on
				case 2:
					v.Music = on
				}
				p.cfg.Set(v)
			})
		}
	})
	note("当前动态")
	settingsGroup(func() {
		ui.Dynamic(func() {
			cfg, status := p.cfg.Get(), p.now.Get()
			for i, label := range []string{"当前正在玩", "当前正在听"} {
				value := []string{status.Game, status.Music.Title}[i]
				if !cfg.Enabled || !([]bool{cfg.Game, cfg.Music}[i]) {
					value = "已关闭"
				} else if value == "" {
					value = "无"
				}
				settingRow(label, func() { note(value) })
			}
		})
	})
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		note("自定义正在玩")
		ui.Spacer()
		tool("刷新游戏目录", refreshIcon, nil, func() { p.change(c, nil) })
	})
	process, name := ui.NewSignal(""), ui.NewSignal("")
	editing := ui.NewSignal(false)
	remove := ui.NewSignal(int64(0))
	settingsGroup(func() {
		settingRow("自定义进程", func() {
			ui.Button("添加进程").Disabled(p.busy.Get).OnClick(func() { process.Set(""); name.Set(""); editing.Set(true) })
		})
		ui.Dynamic(func() {
			if !editing.Get() {
				return
			}
			if process.Get() == "" {
				list, _, err := processes(false)
				if err != nil {
					note(err.Error())
					return
				}
				query := ui.NewSignal("")
				ui.TextInput(query).Placeholder("搜索运行中的进程")
				ui.ScrollView().Style(s.Height(158)).Children(func() {
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						ui.Dynamic(func() {
							filter := strings.ToLower(strings.TrimSpace(query.Get()))
							for _, n := range list {
								if strings.Contains(n, filter) {
									a.action(n, nil, func() { name.Set(n); process.Set(n) })
								}
							}
						})
					})
				})
			} else {
				note(process.Get())
				ui.TextInput(name).Placeholder("显示名称")
				note("保存后会同步到 KOOK 自定义游戏列表")
			}
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("取消").OnClick(func() { editing.Set(false) })
				if proc := process.Get(); proc != "" {
					ui.PrimaryButton("保存").Disabled(func() bool { return p.busy.Get() || strings.TrimSpace(name.Get()) == "" }).OnClick(func() {
						label := strings.TrimSpace(name.Peek())
						p.change(c, func() error { return c.SaveGame(p.ctx, label, proc) })
						editing.Set(false)
					})
				}
			})
		})
		ui.Dynamic(func() {
			if p.busy.Get() {
				note("正在同步游戏目录…")
				return
			}
			games := p.games.Get()
			if games == nil {
				return
			}
			for _, g := range *games {
				if g.Type != 1 || len(g.Names) == 0 {
					continue
				}
				divider()
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Width(0)).Children(func() { ui.Text(g.Name); note(g.Names[0]) })
					if g.Hidden {
						pill("已隐藏")
					} else if p.now.Get().ID == g.ID {
						pill("运行中")
					}
					if remove.Get() == g.ID {
						a.action("取消", nil, func() { remove.Set(0) })
						a.action("从 KOOK 删除", nil, func() { remove.Set(0); p.change(c, func() error { return c.DeleteGame(p.ctx, g.ID) }) })
						return
					}
					tool("重命名", editGame, nil, func() { process.Set(g.Names[0]); name.Set(g.Name); editing.Set(true) })
					label := "隐藏"
					if g.Hidden {
						label = "显示"
					}
					tool(label, hideGame, func() bool { return !g.Hidden }, func() { p.change(c, func() error { return c.HideGame(p.ctx, g) }) })
					tool("删除", deleteGame, nil, func() { remove.Set(g.ID) })
				})
			}
		})
	})
}
