package app

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/rtc"
	"cdapp-go/internal/voice"
	"context"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"log"
	"slices"
	"sync"
	"time"
)

type joinNotices struct {
	previous   *voice.State
	quietUntil time.Time
}

func (j *joinNotices) update(a *state, ctx context.Context, c *kook.Client, v voice.State) {
	prev := j.previous
	j.previous = &v
	if v.Status != "已连接" {
		return
	}
	if prev == nil || prev.Status != "已连接" {
		j.quietUntil = time.Now().Add(time.Second)
		a.playEffect(ctx, c, kook.UserJoin, v.Self.Extra.Decorations.JoinVoice, false)
		return
	}
	var effect kook.Effect
	switch {
	case v.Deaf != prev.Deaf:
		effect = kook.Undeafen
		if v.Deaf {
			effect = kook.Deafen
		}
	case v.Mic != prev.Mic:
		effect = kook.MicMute
		if v.Mic {
			effect = kook.MicUnmute
		}
	case v.Talking != prev.Talking:
		effect = kook.TalkEnd
		if v.Talking {
			effect = kook.TalkStart
		}
	case v.Deaf || time.Now().Before(j.quietUntil):
		return
	case len(v.Peers) < len(prev.Peers) && len(prev.Peers)+1 < 30:
		effect = kook.UserLeave
	case len(v.Peers) > len(prev.Peers) && len(v.Peers)+1 <= 30:
		for _, p := range v.Peers {
			if p.Key() != v.Me && !slices.ContainsFunc(prev.Peers, func(old voice.Peer) bool { return p.Key() == old.Key() }) {
				a.playEffect(ctx, c, kook.UserJoin, p.Extra.Decorations.JoinVoice, false)
				return
			}
		}
	}
	if effect != 0 {
		a.playEffect(ctx, c, effect, "", false)
	}
}

type effectPlayer struct {
	cancel context.CancelFunc
	mu     sync.Mutex
	idle   *time.Timer
}

func (p *effectPlayer) close() {
	if p.cancel != nil {
		p.cancel()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.idle != nil {
		p.idle.Stop()
		p.idle = nil
		rtc.Effect(nil, 0, 0)
	}
}

func (p *effectPlayer) output(ctx context.Context, b []byte, volume int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	ms := rtc.Effect(&b[0], int32(len(b)), int32(volume))
	if ms < 0 {
		return fmt.Errorf("播放提示音失败 %d", ms)
	}
	if p.idle != nil {
		p.idle.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(time.Duration(ms)*time.Millisecond+2*time.Second, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.idle == timer {
			rtc.Effect(nil, 0, 0)
			p.idle = nil
		}
	})
	p.idle = timer
	return nil
}

func (cfg audioConfig) enabled(effect kook.Effect) bool { return cfg.EffectsOff&(1<<effect) == 0 }

func (a *state) playEffect(parent context.Context, c *kook.Client, effect kook.Effect, id kook.ID, preview bool) {
	if a.audio == nil {
		return
	}
	cfg := a.audio.cfg.Peek()
	if !preview && effect == kook.MentionNotice && !cfg.enabled(effect) {
		effect = kook.MessageNotice
	}
	if cfg.EffectVolume == 0 || !preview && !cfg.enabled(effect) {
		return
	}
	p := &a.effects
	if p.cancel != nil {
		p.cancel()
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	p.cancel = cancel
	go func() {
		defer cancel()
		play := func(item kook.ID) error {
			b, err := c.EffectAudio(ctx, effect, item)
			if err != nil {
				return err
			}
			return p.output(ctx, b, cfg.EffectVolume)
		}
		err := play(id)
		if err != nil && ctx.Err() == nil && id != "" && id != "0" {
			log.Printf("专属入场音 %s 不可用，播放 KOOK 默认入场音: %v", id, err)
			err = play("")
		}
		if err != nil && ctx.Err() != context.Canceled {
			mygo.RunOnMain(func() {
				if parent.Err() == nil {
					a.notice.Set(err.Error())
				}
			})
		}
	}()
}

func (a *state) effectSettings() {
	cfg := a.audio.cfg
	settingsGroup(func() {
		gain := ui.NewSignal(float64(cfg.Peek().EffectVolume))
		settingRow("提示音音量", func() {
			ui.Text(func() string { return fmt.Sprintf("%.0f%%", gain.Get()) }).Style(s.TextColor(soft))
			volumeSlider(gain, 100, "调整提示音音量").Style(s.Width(276))
		})
		ui.Watch(gain.Get, func(n, prev float64) {
			v := cfg.Peek()
			if v.EffectVolume == int(n) {
				return
			}
			v.EffectVolume = int(n)
			cfg.Set(v)
			if n == 0 {
				a.effects.close()
			}
		})
		for _, item := range []struct {
			id    kook.Effect
			label string
		}{
			{kook.UserJoin, "用户连接"}, {kook.UserLeave, "用户离开"}, {kook.ExitChannel, "语音连接断开"},
			{kook.MicMute, "麦克风静音"}, {kook.MicUnmute, "麦克风取消静音"},
			{kook.TalkStart, "按键说话开启"}, {kook.TalkEnd, "按键说话关闭"},
			{kook.Deafen, "耳机静音"}, {kook.Undeafen, "取消耳机静音"},
			{kook.MessageNotice, "普通消息通知"}, {kook.MentionNotice, "提及我的消息通知"},
		} {
			enabled := ui.NewSignal(cfg.Peek().enabled(item.id))
			switch item.id {
			case kook.UserJoin:
				divider()
				note("语音")
			case kook.MessageNotice:
				divider()
				note("消息")
			}
			ui.Row().Style(s.Height(34), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(item.label)
				ui.Spacer()
				tool("试听"+item.label, speaker, nil, func() { a.playEffect(context.Background(), a.account.Peek(), item.id, "", true) })
				ui.Switch(enabled, "").Label(item.label)
			})
			ui.Watch(enabled.Get, func(on, prev bool) {
				v := cfg.Peek()
				if on {
					v.EffectsOff &^= 1 << item.id
				} else {
					v.EffectsOff |= 1 << item.id
				}
				cfg.Set(v)
			})
		}
	})
}
