package app

import (
	"cdapp-go/internal/voice"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var talkKeys = []struct {
	key  int32
	name string
}{
	{0, "自由说话"}, {5, "鼠标侧键 1"}, {6, "鼠标侧键 2"}, {0xA3, "右 Ctrl"}, {0xA5, "右 Alt"}, {0x75, "F6"}, {0x76, "F7"}, {0x77, "F8"}, {0x78, "F9"}, {0x79, "F10"}, {0x7A, "F11"}, {0x7B, "F12"},
}

var talkCodes = func() map[ui.Key]int32 {
	keys := map[ui.Key]int32{
		ui.KeyEnter: 13, ui.KeyEscape: 27, ui.KeyBackspace: 8, ui.KeyTab: 9, ui.KeySpace: 32,
		ui.KeyDelete: 46, ui.KeyHome: 36, ui.KeyEnd: 35, ui.KeyPageUp: 33, ui.KeyPageDown: 34,
		ui.KeyLeft: 37, ui.KeyRight: 39, ui.KeyUp: 38, ui.KeyDown: 40, ui.KeyMinus: 189,
		ui.KeyEqual: 187, ui.KeyComma: 188, ui.KeyPeriod: 190, ui.KeySlash: 191,
	}
	for k := ui.KeyA; k <= ui.KeyZ; k++ {
		keys[k] = 'A' + int32(k-ui.KeyA)
	}
	for k := ui.Key0; k <= ui.Key9; k++ {
		keys[k] = '0' + int32(k-ui.Key0)
	}
	for k := ui.KeyF1; k <= ui.KeyF12; k++ {
		keys[k] = 112 + int32(k-ui.KeyF1)
	}
	return keys
}()
var talkModifiers = []struct {
	mod  ui.Modifiers
	flag int32
}{
	{ui.Ctrl, voice.TalkCtrl}, {ui.Alt, voice.TalkAlt}, {ui.Shift, voice.TalkShift}, {ui.Super, voice.TalkSuper},
}

func talkCode(k ui.KeyShortcut) int32 {
	code := talkCodes[k.Key]
	if code == 0 {
		return 0
	}
	for _, m := range talkModifiers {
		if k.Mods&m.mod != 0 {
			code |= m.flag
		}
	}
	return code
}
func talkShortcut(code int32) ui.KeyShortcut {
	for key, vk := range talkCodes {
		if code&255 != vk {
			continue
		}
		s := ui.KeyShortcut{Key: key}
		for _, m := range talkModifiers {
			if code&m.flag != 0 {
				s.Mods |= m.mod
			}
		}
		if talkCode(s) == code && (s.Mods&^ui.Shift != 0 || key >= ui.KeyF1 && key <= ui.KeyF12) {
			return s
		}
	}
	return ui.KeyShortcut{}
}
func talkName(key int32) string {
	for _, k := range talkKeys {
		if k.key == key {
			return k.name
		}
	}
	if k := talkShortcut(key); !k.IsZero() {
		return k.String()
	}
	return ""
}
func (a *state) talkPicker() {
	cfg := a.audio.cfg
	open := ui.NewSignal(false)
	anchor := ui.Row().Label("选择发言方式").OnClick(func() { toggle(open) }).Style(s.Align(s.Center), s.Height(36), s.Radius(6), s.Gap(6), s.PaddingX(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover))).Children(func() {
		ui.Icon(micIcon).Style(s.Size(20), s.TextColor(soft))
		ui.Text(func() string {
			if cfg.Get().TalkKey == 0 {
				return "自由说话"
			}
			return "按键说话"
		})
		ui.Spacer()
		ui.Text(func() string {
			if k := cfg.Get().TalkKey; k != 0 {
				return talkName(k)
			}
			return ""
		}).Style(s.TextColor(soft))
		a.chevron(open, 180)
	})
	ui.Popover(anchor, open, func(box ui.Element) {
		box.Style(s.Width(218), s.Padding(7), s.Background(panel), s.Radius(8), s.Gap(5))
		ui.ScrollView().Style(s.Height(268)).Children(func() {
			for i, k := range talkKeys {
				if i == 1 {
					divider()
					note("按键说话")
				}
				a.action(k.name, func() bool { return cfg.Get().TalkKey == k.key }, func() { a.chooseTalkKey(k.key); open.Set(false) })
			}
		})
	})
}
