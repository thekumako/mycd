package app

import (
	"cdapp-go/internal/rtc"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

type noiseModel string

const (
	agoraNoise noiseModel = "agora"
	rnNoise    noiseModel = "rnnoise"
)

func (a *state) bindNoise() {
	p := a.audio
	window := ui.Current()
	ui.Watch(func() bool { return p.cfg.Get().Model == agoraNoise && a.account.Get() != nil }, func(enabled, previous bool) {
		if !enabled {
			p.aiState.Set(0)
			return
		}
		p.aiState.Set(2)
		active := true
		var cancel func()
		ui.OnCleanup(func() {
			active = false
			if cancel != nil {
				cancel()
			}
		})
		var poll func()
		poll = func() {
			state := rtc.AIStatus()
			p.aiState.Set(state)
			if state < 0 {
				a.notice.Set(fmt.Sprintf("Agora 降噪不可用 (%d)，已使用 RNNoise", state))
				return
			}
			cancel = window.After(time.Second, poll)
		}
		go func() {
			code := rtc.AIPrepare()
			mygo.RunOnMain(func() {
				if !active {
					return
				}
				if code != 0 {
					p.aiState.Set(code)
					a.notice.Set(fmt.Sprintf("Agora 降噪加载失败 (%d)，已使用 RNNoise", code))
					return
				}
				poll()
			})
		}()
	})
	ui.Effect(func() {
		cfg := p.cfg.Get()
		var flags int32
		if cfg.Noise {
			flags |= 1
		}
		if cfg.Gate {
			flags |= 2
		}
		if p.aiState.Get() == 1 && cfg.Model == agoraNoise {
			flags |= 4
		}
		if code := rtc.Filter(flags, cfg.Gain); code != 0 {
			a.notice.Set(fmt.Sprintf("设置音频处理失败 (%d)", code))
		}
	})
}

func (a *state) modelPicker() {
	p := a.audio
	ui.Row().Style(s.Gap(5), s.Padding(3), s.Background(ink), s.Radius(8)).Children(func() {
		for _, item := range []struct {
			value noiseModel
			name  string
		}{{agoraNoise, "Agora"}, {rnNoise, "RNNoise"}} {
			activeModel := func() bool { return p.cfg.Get().Model == item.value }
			a.action(item.name, activeModel, func() {
				cfg := p.cfg.Peek()
				cfg.Model = item.value
				p.cfg.Set(cfg)
			}).Focusable().Style(s.Width(105), s.Height(34), s.FontSize(15), s.Justify(s.Center), s.TextColor(func() s.Color {
				if activeModel() {
					return white
				}
				return soft
			}))
		}
	})
}
func (a *state) noiseStatus() {
	ui.Dynamic(func() {
		p := a.audio
		if p.cfg.Get().Model != agoraNoise {
			return
		}
		switch p.aiState.Get() {
		case 0:
			note("登录后可使用 Agora 降噪")
		case 1:
		case 2:
			note("正在加载 Agora 降噪，暂用 RNNoise")
		default:
			note("Agora 降噪不可用，当前使用 RNNoise")
		}
	})
}
