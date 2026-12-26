package app

import (
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var voiceKeys = [...]struct{ label, command string }{{"开关麦克风", "mic"}, {"开关耳机", "deaf"}}

func (a *state) setupVoiceKeys() {
	p := a.audio
	p.recording = ui.NewSignal(false)
	var active [2]string
	release := func() {
		for i, key := range active {
			if key != "" {
				mygo.GlobalShortcut.Unregister(key)
				active[i] = ""
			}
		}
	}
	ui.OnCleanup(release)
	ui.Watch(func() [2]string {
		v := a.media.voice.Get()
		if a.account.Get() == nil || v != nil && v.Status != "已连接" || p.recording.Get() {
			return [2]string{}
		}
		return p.cfg.Get().Shortcuts
	}, func(keys, prev [2]string) {
		release()
		for i, key := range keys {
			if key == "" {
				continue
			}
			action := voiceKeys[i]
			if err := mygo.GlobalShortcut.Register(key, func() {
				if a.account.Peek() == nil || p.recording.Peek() {
					return
				}
				if a.media.voice.Peek() == nil {
					a.presetVoice(action.command)
				} else {
					a.control(action.command, 0)
				}
			}); err != nil {
				a.notice.Set(fmt.Sprintf("%s快捷键 %s 注册失败：%v", action.label, key, err))
				continue
			}
			active[i] = key
		}
	})
}

func talkConflict(key int32, shortcut ui.KeyShortcut) bool {
	switch key {
	case 0xA3:
		return shortcut.Mods&ui.Ctrl != 0
	case 0xA5:
		return shortcut.Mods&ui.Alt != 0
	}
	return key != 0 && key == talkCode(shortcut)
}

func (a *state) checkTalkKey(key int32) error {
	v := a.audio.cfg.Peek()
	for i, binding := range v.Shortcuts {
		k, err := ui.ParseKeyShortcut(binding)
		if err != nil {
			return err
		}
		if talkConflict(key, k) {
			return fmt.Errorf("%s 与%s快捷键冲突", talkName(key), voiceKeys[i].label)
		}
	}
	return nil
}
func (a *state) chooseTalkKey(key int32) {
	if err := a.checkTalkKey(key); err != nil {
		a.notice.Set(err.Error())
		return
	}
	v := a.audio.cfg.Peek()
	v.TalkKey = key
	a.audio.cfg.Set(v)
}

func (a *state) shortcutPanel() {
	p := a.audio
	if p == nil {
		note("音频设备未初始化")
		return
	}
	record := func(on bool) {
		if t := a.media.talk; t != nil {
			t.Recording.Store(on)
		}
		p.recording.Set(on)
	}
	ui.OnCleanup(func() { record(false) })
	note("语音快捷键")
	settingsGroup(func() {
		for i, action := range voiceKeys {
			settingRow(action.label, func() {
				initial, err := ui.ParseKeyShortcut(p.cfg.Peek().Shortcuts[i])
				if err != nil {
					ui.Text(err.Error()).Style(s.TextColor(s.Palette.Danger))
				}
				value := ui.NewSignal(initial)
				ui.ShortcutRecorder(value).Label("录入"+action.label).Placeholder("未设置").OnRecording(record).Validate(func(k ui.KeyShortcut) error {
					v := p.cfg.Peek()
					if talkConflict(v.TalkKey, k) {
						return fmt.Errorf("与按键说话冲突")
					}
					key := k.Accelerator()
					if key == v.Shortcuts[1-i] {
						return fmt.Errorf("已用于%s", voiceKeys[1-i].label)
					}
					if err := mygo.GlobalShortcut.Register(key, func() {}); err != nil {
						return fmt.Errorf("系统快捷键不可用")
					}
					mygo.GlobalShortcut.Unregister(key)
					return nil
				}).Style(s.Width(238), s.Height(34))
				ui.Watch(value.Get, func(k, prev ui.KeyShortcut) {
					if k == prev {
						return
					}
					v := p.cfg.Peek()
					v.Shortcuts[i] = k.Accelerator()
					p.cfg.Set(v)
				})
			})
			if i == 0 {
				divider()
			}
		}
	})
	note("登录后全局生效。退格清除，Esc 取消。")
	settingsGroup(func() {
		settingRow("发言方式", a.talkPicker)
		divider()
		settingRow("按键说话", func() {
			ui.Dynamic(func() {
				key := p.cfg.Get().TalkKey
				value := ui.NewSignal(talkShortcut(key))
				placeholder := "录入组合键"
				if key != 0 {
					placeholder = talkName(key)
				}
				ui.ShortcutRecorder(value).Label("录入按键说话").Placeholder(placeholder).OnRecording(record).Validate(func(k ui.KeyShortcut) error {
					if talkCode(k) == 0 {
						return fmt.Errorf("此键无法用于按键说话")
					}
					return a.checkTalkKey(talkCode(k))
				}).Style(s.Width(238), s.Height(34))
				ui.Watch(value.Get, func(k, prev ui.KeyShortcut) {
					if k != prev {
						a.chooseTalkKey(talkCode(k))
					}
				})
			})
		})
	})
	note("录入后切换为按键说话。开麦后按住组合键发言，松开即停止。")
}
