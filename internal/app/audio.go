package app

import (
	"cdapp-go/internal/rtc"
	"encoding/json"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
	"math"
	"os"
	"path/filepath"
	"time"
)

type audioConfig struct {
	Devices      [2]string
	Noise, Gate  bool
	Model        noiseModel
	Gain         int32
	Output       int
	EffectVolume int
	EffectsOff   uint16
	TalkKey      int32
	Shortcuts    [2]string
}
type audioPrefs struct {
	cfg         *ui.Signal[audioConfig]
	devices     *ui.Signal[*[2][]string]
	test        *ui.Signal[bool]
	level       *ui.Signal[int32]
	recording   *ui.Signal[bool]
	aiState     *ui.Signal[int32]
	meterCancel func()
}

func (a *state) setupAudio() {
	if err := rtc.Load(); err != nil {
		a.notice.Set(err.Error())
		return
	}
	cfg := audioConfig{Noise: true, Model: agoraNoise, Gain: 100, Output: 100, EffectVolume: 30}
	path := filepath.Join(filepath.Dir(a.config), "audio.json")
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &cfg)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		a.notice.Set(fmt.Sprintf("读取 %s 失败 %v", path, err))
		return
	}
	if cfg.Model != rnNoise && cfg.Model != agoraNoise {
		a.notice.Set(fmt.Sprintf("未知降噪模型 %q", cfg.Model))
		return
	}
	if talkName(cfg.TalkKey) == "" {
		a.notice.Set(fmt.Sprintf("按键说话键值无效 %d", cfg.TalkKey))
		return
	}
	if cfg.EffectVolume < 0 || cfg.EffectVolume > 100 {
		a.notice.Set(fmt.Sprintf("提示音音量超出范围 %d", cfg.EffectVolume))
		return
	}
	if cfg.Output < 0 || cfg.Output > 200 {
		a.notice.Set("语音输出音量超出范围")
		return
	}
	if cfg.Gain < 0 || cfg.Gain > 200 {
		a.notice.Set("麦克风音量超出范围")
		return
	}
	p := &audioPrefs{cfg: ui.NewSignal(cfg), devices: ui.NewSignal[*[2][]string](nil), test: ui.NewSignal(false), level: ui.NewSignal(int32(0)), aiState: ui.NewSignal(int32(0))}
	a.audio = p
	a.bindNoise()
	ui.OnCleanup(a.effects.close)
	a.setupVoiceKeys()
	a.scanDevices()
	for k, name := range cfg.Devices {
		if name == "" || p.devices.Peek() == nil {
			continue
		}
		found := false
		for i, n := range p.devices.Peek()[k] {
			if n == name {
				found = rtc.SelectDevice(int32(k), int32(i)) == 0
				break
			}
		}
		if !found {
			a.notice.Set("音频设备不可用，请重新选择：" + name)
		}
	}
	var pending func()
	window := ui.Current()
	save := func() {
		pending = nil
		v := p.cfg.Peek()
		path := filepath.Join(filepath.Dir(a.config), "audio.json")
		data, err := json.Marshal(v)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(path), 0700)
		}
		if err == nil {
			err = os.WriteFile(path, data, 0600)
		}
		if err != nil {
			a.notice.Set(err.Error())
		}
	}
	ui.OnCleanup(func() {
		if pending != nil {
			pending()
			save()
		}
	})
	ui.Watch(p.cfg.Get, func(v, prev audioConfig) {
		if v.TalkKey != prev.TalkKey {
			next := a.media.switches.Peek()
			next.Mic = false
			next.TalkKey = v.TalkKey
			a.media.switches.Set(next)
			a.saveMix()
		}
		if v.TalkKey != prev.TalkKey && a.media.talk != nil {
			a.media.talk.Mouse.Store(false)
			a.media.talk.Key.Store(v.TalkKey)
			a.media.holding.Set(false)
		}
		if v.Output != prev.Output && p.test.Peek() {
			if rc := rtc.Volume(int32(v.Output)); rc != 0 {
				a.notice.Set(fmt.Sprintf("设置回听音量失败 %d", rc))
			}
		}
		if v == prev {
			return
		}
		if pending != nil {
			pending()
			pending = nil
		}
		previous := prev
		previous.Gain, previous.Output = v.Gain, v.Output
		if previous == v {
			pending = window.After(180*time.Millisecond, save)
		} else {
			save()
		}
	})
	ui.Watch(a.settings.Get, func(on, prev bool) {
		if !on && p.test.Peek() {
			a.stopMeter()
		}
	})
	ui.OnCleanup(func() {
		if p.test.Peek() {
			a.stopMeter()
		}
	})
}
func (a *state) scanDevices() {
	var list [2][]string
	for k := range list {
		buf := make([]byte, 512*128)
		n := rtc.ListDevices(int32(k), &buf[0], 128)
		if n < 0 {
			a.audio.devices.Set(nil)
			a.notice.Set(fmt.Sprintf("枚举音频设备失败 %d", n))
			return
		}
		for i := 0; i < int(n); i++ {
			list[k] = append(list[k], windows.ByteSliceToString(buf[i*512:(i+1)*512]))
		}
	}
	a.audio.devices.Set(&list)
}
func (a *state) stopMeter() {
	p := a.audio
	if p.meterCancel != nil {
		p.meterCancel()
		p.meterCancel = nil
	}
	if rc := rtc.Meter(0); rc != 0 {
		a.notice.Set(fmt.Sprintf("停止麦克风回听失败 %d", rc))
	}
	p.test.Set(false)
	p.level.Set(0)
}
func (a *state) meter() {
	p := a.audio
	if p.test.Peek() {
		a.stopMeter()
		return
	}
	if rc := rtc.Volume(int32(p.cfg.Peek().Output)); rc != 0 {
		a.notice.Set(fmt.Sprintf("设置回听音量失败 %d", rc))
		return
	}
	if rc := rtc.Meter(1); rc != 0 {
		a.notice.Set(fmt.Sprintf("麦克风测试失败 %d", rc))
		return
	}
	p.test.Set(true)
	window := ui.Current()
	var step func()
	step = func() {
		if !p.test.Peek() {
			return
		}
		p.level.Set(rtc.Meter(2))
		p.meterCancel = window.After(60*time.Millisecond, step)
	}
	step()
}

func (a *state) setOutput(value int) {
	value = min(200, max(0, value))
	if v := a.media.voice.Peek(); v != nil && v.Status == "已连接" {
		a.control("volume", value)
	}
	if a.audio != nil {
		cfg := a.audio.cfg.Peek()
		cfg.Output = value
		a.audio.cfg.Set(cfg)
	}
}

func volumeWheel(e ui.ScrollEvent, n, hi int, apply func(int)) bool {
	if e.DY == 0 || e.Mods&ui.Ctrl != 0 {
		return false
	}
	next := min(hi, (n/5+1)*5)
	if e.DY > 0 {
		next = max(0, ((n+4)/5-1)*5)
	}
	if next != n {
		apply(next)
	}
	return true
}

func volumeSlider(value *ui.Signal[float64], hi int, label string) ui.Element {
	return ui.StepSlider(value, 0, float64(hi), 1).Label(label).OnScroll(func(e ui.ScrollEvent) bool {
		return volumeWheel(e, int(value.Peek()), hi, func(n int) { value.Set(float64(n)) })
	})
}

func (cfg audioConfig) volume(k int) int {
	if k == 1 {
		return int(cfg.Gain)
	}
	return cfg.Output
}

func (a *state) changeVolume(k, n int) {
	cfg := a.audio.cfg.Peek()
	if cfg.volume(k) == n {
		return
	}
	if k == 1 {
		cfg.Gain = int32(n)
		a.audio.cfg.Set(cfg)
	} else {
		a.setOutput(n)
	}
}

func (a *state) deviceVolume(k int) *ui.Signal[float64] {
	cfg := a.audio.cfg
	value := ui.NewSignal(float64(cfg.Peek().volume(k)))
	ui.Watch(cfg.Get, func(next, prev audioConfig) { value.Set(float64(next.volume(k))) })
	ui.Watch(value.Get, func(next, prev float64) { a.changeVolume(k, int(next)) })
	return value
}

var deviceLabel = [2]string{"输出设备", "输入设备"}

func deviceName(name string) string {
	if name == "" {
		return "系统默认"
	}
	return name
}

func (a *state) quickVolume(btn ui.Element, k int, devices, arrow *ui.Signal[bool], hovered *ui.Signal[int]) {
	win := ui.Current()
	open := ui.NewSignal(false)
	dragging, inside, focused := false, false, false
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(stop)
	schedule := func() {
		stop()
		if dragging || inside || focused {
			return
		}
		cancel = win.After(150*time.Millisecond, func() {
			cancel = nil
			if hovered.Peek() == k {
				hovered.Set(-1)
			}
		})
	}
	hover := func(in bool) {
		inside = in
		if in {
			stop()
			if !devices.Peek() && !arrow.Peek() {
				hovered.Set(k)
			}
		} else {
			schedule()
		}
	}
	btn.OnHover(hover).Focusable().OnFocus(func(on bool) {
		focused = on && btn.FocusVisible()
		if focused {
			stop()
			hovered.Set(k)
		} else {
			schedule()
		}
	})
	ui.Effect(func() {
		if devices.Get() || arrow.Get() || a.settings.Get() {
			if hovered.Peek() == k {
				hovered.Set(-1)
			}
			open.Set(false)
			return
		}
		open.Set(hovered.Get() == k)
	})
	ui.Watch(open.Get, func(on, was bool) {
		if !on && was && hovered.Peek() == k {
			hovered.Set(-1)
		}
	})
	ui.PopoverBase(btn, open, func(box ui.Element) {
		a.deviceMotion(box, ui.SideTop)
		ui.OnCleanup(func() { dragging = false; inside = false })
		value := a.deviceVolume(k)
		label := [2]string{"扬声器音量", "麦克风音量"}[k]
		percent := func() string { return fmt.Sprintf("%.0f%%", value.Get()) }
		box.Style(s.Width(62), s.Padding(8, 4), s.Gap(4), s.Background(panel), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10), s.Align(s.Center), s.TextColor(white)).OnHover(hover)
		box.OnScroll(func(e ui.ScrollEvent) bool {
			return volumeWheel(e, int(value.Peek()), 200, func(n int) { value.Set(float64(n)) })
		})
		ui.Text(percent).Style(s.FontSize(14), s.FontWeight(s.Bold))
		const span = 124
		set := func(n float64) { value.Set(max(0, min(200, n))) }
		track := ui.Box().Label(label).Role(ui.RoleSlider).Range(0, 200, value.Get).Step(1).Value(percent).Focusable().Style(s.Width(38), s.Height(span+16), s.Cursor(s.CursorPointer))
		track.OnFocus(func(on bool) {
			focused = on && track.FocusVisible()
			if focused {
				stop()
			} else {
				schedule()
			}
		}).OnPointer(func(e ui.PointerEvent) {
			if e.Button != 0 && e.Kind != ui.PointerCancel {
				return
			}
			switch e.Kind {
			case ui.PointerPress:
				dragging = true
				stop()
			case ui.PointerRelease, ui.PointerCancel:
				dragging = false
				schedule()
				return
			}
			if dragging {
				set(math.Round(200 * (1 - (float64(e.Y)-8)/span)))
			}
		}).OnKey(func(e ui.KeyEvent) bool {
			if e.Mods != 0 {
				return false
			}
			v := value.Peek()
			switch e.Key {
			case ui.KeyUp, ui.KeyRight:
				set(v + 1)
			case ui.KeyDown, ui.KeyLeft:
				set(v - 1)
			case ui.KeyPageUp:
				set(v + 10)
			case ui.KeyPageDown:
				set(v - 10)
			case ui.KeyHome:
				set(0)
			case ui.KeyEnd:
				set(200)
			default:
				return false
			}
			return true
		}).Children(func() {
			height := func() float32 { return float32(value.Get()) * span / 200 }
			ui.Box().Style(s.Position(s.Absolute), s.Left(16), s.Top(8), s.Width(6), s.Height(span), s.Radius(3), s.Background(active))
			ui.Box().Style(s.Position(s.Absolute), s.Left(16), s.Bottom(8), s.Width(6), s.Height(height), s.Radius(3), s.Background(blue))
			ui.Box().Style(s.Position(s.Absolute), s.Left(11), s.Bottom(height), s.Size(16), s.Radius(8), s.Background(white), s.BorderColor(blue), s.BorderWidth(2))
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Center})
}

func (a *state) deviceMotion(box ui.Element, side ui.Side) {
	if a.reduce.Peek() {
		return
	}
	offset := float32(-12)
	if side == ui.SideTop {
		offset = 12
	}
	box.Style(ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 190 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 140 * time.Millisecond, ExitEase: ui.EaseInOut, Flip: true,
	}),
		s.Enter(s.Opacity(0), s.Y(offset)), s.Exit(s.Opacity(0), s.Y(offset)))
}

func (a *state) devicePopup(btn ui.Element, k int, quick bool) *ui.Signal[bool] {
	open := ui.NewSignal(false)
	toggleList := func() {
		if !open.Peek() {
			a.scanDevices()
		}
		toggle(open)
	}
	if quick {
		btn.OnPointer(func(e ui.PointerEvent) {
			if e.Button == 1 && e.Kind == ui.PointerRelease {
				toggleList()
			}
		})
	} else {
		btn.OnClick(toggleList).Children(func() { a.chevron(open, 180) })
	}
	p := a.audio
	ui.Popover(btn, open, func(box ui.Element) {
		a.deviceMotion(box, ui.SideBottom)
		box.Style(s.Width(336), s.Padding(10), s.Gap(4), s.Radius(10), s.FontSize(14), s.Background(panel))
		gain := a.deviceVolume(k)
		ui.Row().Style(s.Align(s.Center), s.PaddingX(8), s.Height(28), s.Gap(8)).Children(func() {
			ui.Icon([]*ui.SVG{headsetIcon, micIcon}[k]).Style(s.Size(21), s.TextColor(soft))
			ui.Text(deviceLabel[k]).Style(s.FontWeight(s.Medium))
			ui.Spacer()
			ui.Text(func() string { return fmt.Sprintf("%.0f%%", gain.Get()) }).Style(s.TextColor(soft))
		})
		ui.Column().Style(s.PaddingX(8), s.Width(s.Fill)).Children(func() { volumeSlider(gain, 200, deviceLabel[k]+"音量").Style(s.Width(s.Fill)) })
		if k == 1 {
			a.talkPicker()
		}
		ui.Dynamic(func() {
			devices := p.devices.Get()
			if devices == nil {
				note("设备列表不可用")
				a.action("重新加载设备", nil, a.scanDevices)
				return
			}
			list := append([]string{""}, devices[k]...)
			ui.ScrollView().Style(s.Height(min(266, float32(len(list))*38)), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					for i, name := range list {
						label := deviceName(name)
						selected := p.cfg.Get().Devices[k] == name
						color := white
						if selected {
							color = blue
						}
						ui.Row().Label(label).Tooltip(label).Style(s.Height(38), s.PaddingX(8), s.Gap(8), s.Align(s.Center), s.Radius(4), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover))).OnClick(func() {
							if rc := rtc.SelectDevice(int32(k), int32(i-1)); rc != 0 {
								open.Set(false)
								a.notice.Set(fmt.Sprintf("切换 %s 失败 %d", label, rc))
								return
							}
							cfg := p.cfg.Peek()
							cfg.Devices[k] = name
							p.cfg.Set(cfg)
							open.Set(false)
						}).Children(func() {
							ui.Text(label).Style(s.Width(0), s.Grow(1), s.MaxLines(1), s.Ellipsis("…"), s.TextColor(color))
							if selected {
								ui.Icon(check).Style(s.Size(21), s.TextColor(blue))
							}
						})
					}
				})
			})
		})
		if quick || !a.settings.Peek() {
			divider()
			if k == 1 {
				a.action("设置快捷键", nil, func() { open.Set(false); a.section.Set("快捷键"); a.settings.Set(true) }).Style(s.PaddingX(8), s.Height(36))
			}
			a.action("语音设置", nil, func() { open.Set(false); a.section.Set("语音设置"); a.settings.Set(true) }).Style(s.PaddingX(8), s.Height(36))
		}
	})
	return open
}
func (a *state) audioPanel() {
	p := a.audio
	if p == nil {
		note("音频设备未初始化")
		return
	}
	ui.Row().Style(s.Align(s.Center)).Children(func() { note("设备和音量"); ui.Spacer(); tool("刷新设备", refreshIcon, nil, a.scanDevices) })
	settingsGroup(func() {
		for _, k := range []int{1, 0} {
			settingRow(deviceLabel[k], func() {
				btn := ui.Row().Label("选择"+deviceLabel[k]).Style(s.Width(276), s.Height(35), s.Background(hover), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(5), s.PaddingX(10), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer)).Children(func() {
					ui.Icon([]*ui.SVG{headsetIcon, micIcon}[k]).Style(s.Size(20), s.TextColor(soft))
					ui.Dynamic(func() {
						name := deviceName(p.cfg.Get().Devices[k])
						ui.Text(name).Style(s.Width(0), s.Grow(1), s.MaxLines(1), s.Ellipsis("…")).Tooltip(name)
					})
				})
				a.devicePopup(btn, k, false)
			})
		}
		divider()
		for k, label := range []string{"语音输出音量", "麦克风输入音量"} {
			v := a.deviceVolume(k)
			settingRow(label, func() {
				ui.Text(func() string { return fmt.Sprintf("%.0f%%", v.Get()) }).Style(s.TextColor(soft))
				volumeSlider(v, 200, label).Style(s.Width(276))
			})
		}
		divider()
		ui.Row().Style(s.Align(s.Center), s.Gap(18), s.Height(48)).Children(func() {
			ui.Dynamic(func() {
				label := "测试麦克风"
				if p.test.Get() {
					label = "停止测试"
				}
				ui.Button(label).Disabled(func() bool { return a.media.voice.Get() != nil }).Tooltip("本机回听，建议佩戴耳机").OnClick(a.meter)
			})
			ui.Box().Style(s.Grow(1), s.Height(7), s.Radius(3), s.Background(s.Palette.Border)).Children(func() {
				ui.Box().Style(s.Width(func() s.Length {
					if !p.test.Get() {
						return s.Percent(0)
					}
					return s.Percent(float32(min(100, p.level.Get())))
				}), s.Height(7), s.Radius(3), s.Background(blue))
			})
		})
	})
	note("发言方式")
	settingsGroup(func() {
		a.talkPicker()
		ui.Show(func() bool { return p.cfg.Get().TalkKey != 0 }, func() { note("开麦后按住选定键发言，松开即停止。游戏在前台时也可用。") })
	})
	note("音频设置")
	settingsGroup(func() {
		noise := ui.NewSignal(p.cfg.Peek().Noise)
		settingRow("麦克风降噪", func() { ui.Switch(noise, "").Label("麦克风降噪") })
		ui.Watch(p.cfg.Get, func(v, prev audioConfig) { noise.Set(v.Noise) })
		settingRow("降噪模型", a.modelPicker)
		a.noiseStatus()
		ui.Watch(noise.Get, func(on, old bool) { v := p.cfg.Peek(); v.Noise = on; p.cfg.Set(v) })
		gate := ui.NewSignal(p.cfg.Peek().Gate)
		settingRow("语音活动检测", func() { ui.Switch(gate, "").Label("语音活动检测") })
		ui.Watch(gate.Get, func(on, old bool) { v := p.cfg.Peek(); v.Gate = on; p.cfg.Set(v) })
	})
	ui.OnCleanup(func() {
		if p.test.Peek() {
			a.stopMeter()
		}
	})
}
