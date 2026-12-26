package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	"math"
	"time"
)

var (
	clipPlay   = glyph("M7 4L20 12L7 20Z")
	clipPause  = glyph("M7 5V19M16 5V19")
	clipMute   = glyph("M3 9H7L12 5V19L7 15H3Z M16 9L22 15 M22 9L16 15")
	clipExpand = glyph("M3 9V4H9M15 4H21V9 M21 15V20H15M9 20H3V15")
)

type chatPlayer struct {
	player   *ui.VideoPlayer
	expanded *ui.Signal[bool]
	gain     *ui.Signal[float64]
	rate     *ui.Signal[int]
	previous float64
}

func clipClock(d time.Duration) string {
	sec := int(max(0, d) / time.Second)
	if sec >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", sec/3600, sec/60%60, sec%60)
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}
func (m *chatPlayer) toggle() {
	if m.player.Playing() {
		m.player.Pause()
	} else {
		m.player.Play()
	}
}
func (m *chatPlayer) mute() {
	if v := m.gain.Peek(); v > 0 {
		m.previous = v
		m.gain.Set(0)
	} else {
		m.gain.Set(m.previous)
	}
}

func (m *chatPlayer) controls(visual bool) {
	p := m.player
	seek := ui.NewSignal(p.Position().Seconds())
	if visual {
		ui.Effect(func() { seek.Set(p.Position().Seconds()) })
	} else {
		// Media Foundation 无画面时不会持续触发 MyGo 的帧更新。
		ui.Watch(p.IsPlaying, func(on, prev bool) {
			c := ui.Current()
			var cancel func()
			var syncPosition func()
			syncPosition = func() {
				seek.Set(p.Position().Seconds())
				if on {
					cancel = c.After(200*time.Millisecond, syncPosition)
				}
			}
			syncPosition()
			ui.OnCleanup(func() {
				if cancel != nil {
					cancel()
				}
			})
		})
	}
	ui.Watch(seek.Get, func(v, prev float64) {
		if math.Abs(v-p.Position().Seconds()) > .3 {
			p.Seek(time.Duration(v * float64(time.Second)))
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
		ui.Text(func() string { return clipClock(time.Duration(seek.Get() * float64(time.Second))) }).Style(s.FontSize(12))
		ui.Dynamic(func() {
			d := p.Duration().Seconds()
			ui.Slider(seek, 0, max(.001, d)).Label("播放进度").Disabled(func() bool { return d <= 0 }).Style(s.Grow(1), s.Width(0))
		})
		ui.Text(func() string { return clipClock(p.Duration()) }).Style(s.FontSize(12), s.TextColor(soft))
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Dynamic(func() {
			if p.IsPlaying() {
				tool("暂停", clipPause, nil, m.toggle)
			} else {
				tool("播放", clipPlay, nil, m.toggle)
			}
		})
		ui.Dynamic(func() {
			if m.gain.Get() == 0 {
				tool("恢复声音", clipMute, nil, m.mute)
			} else {
				tool("播放静音", speaker, nil, m.mute)
			}
		})
		ui.Slider(m.gain, 0, 1).Label("播放音量").Style(s.Grow(1), s.Width(0), s.MaxWidth(98))
		ui.Spacer()
		rates := [...]float64{1, 1.25, 1.5, 2, .75}
		ui.Box().Label("切换倍速").Tooltip("切换倍速").OnClick(func() {
			next := (m.rate.Peek() + 1) % len(rates)
			p.SetRate(rates[next])
			m.rate.Set(next)
		}).Style(s.Cursor(s.CursorPointer), s.Padding(6), s.Radius(5), s.Hover(s.Background(hover))).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("%g×", rates[m.rate.Get()]) }).Style(s.FontSize(13))
		})
		if visual {
			ui.Dynamic(func() {
				if m.expanded.Get() {
					tool("退出放大", fitIcon, nil, func() { m.expanded.Set(false) })
				} else {
					tool("放大视频", clipExpand, nil, func() { m.expanded.Set(true) })
				}
			})
		}
	})
}

func (m *chatPlayer) view(visual bool, name string) {
	p := m.player
	ui.Watch(m.gain.Get, func(v, prev float64) { p.SetVolume(math.Expm1(math.Ln10*v) / 9) })
	ui.Dynamic(func() {
		if err := p.Err(); err != nil {
			ui.Text("播放失败，请检查媒体格式或网络").Tooltip(err.Error()).Style(s.TextColor(s.Palette.Danger))
			return
		}
		if visual {
			ui.Box().Style(s.Width(s.Fill), s.Height(210), s.Background(s.Hex("#101114")), s.Radius(6), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Video(p).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorPointer)).OnClick(m.toggle)
				ui.Show(func() bool { return !p.Ready() || p.Buffering() }, func() { ui.Text("正在缓冲…").Style(s.Position(s.Absolute), s.TextColor(s.Hex("#ffffff"))) })
			})
		} else {
			ui.Video(p).Style(s.Size(1))
		}
		m.controls(visual)
		if !visual {
			return
		}
		ui.Show(m.expanded.Get, func() {
			ui.Overlay(func() {
				closeView := func() { m.expanded.Set(false) }
				step := func(delta time.Duration) { p.Seek(max(0, min(p.Duration(), p.Position()+delta))) }
				ui.Column().Modal().Focusable().AutoFocus().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(ink), s.TextColor(white), s.Padding(14), s.Gap(6)).OnShortcut(0, ui.KeyEscape, closeView).OnShortcut(0, ui.KeySpace, m.toggle).OnShortcut(0, ui.KeyLeft, func() { step(-5 * time.Second) }).OnShortcut(0, ui.KeyRight, func() { step(5 * time.Second) }).Children(func() {
					ui.Row().Style(s.Align(s.Center)).Children(func() {
						ui.Text(name).Style(s.Grow(1), s.Width(0), s.MaxLines(1), s.Ellipsis("…"))
						tool("关闭放大", closeIcon, nil, closeView)
					})
					ui.Video(p).Fit(ui.Contain).Style(s.Grow(1), s.Height(0), s.Width(s.Fill), s.Background(s.Hex("#101114"))).OnClick(m.toggle)
					m.controls(true)
				})
			})
		})
	})
}

func (a *state) playable(raw, name, kind string) {
	current := ui.NewSignal[*chatPlayer](nil)
	failed := ui.NewSignal("")
	stop := func() {
		if m := current.Peek(); m != nil {
			current.Set(nil)
			if a.clip == m {
				a.clip = nil
			}
			m.player.Close()
		}
	}
	ui.OnCleanup(stop)
	start := func() {
		failed.Set("")
		p, err := video.OpenURL(raw)
		if err != nil {
			failed.Set("无法打开" + kind + "：" + err.Error())
			return
		}
		if a.clip != nil {
			a.clip.player.Pause()
		}
		m := &chatPlayer{player: p, expanded: ui.NewSignal(false), gain: ui.NewSignal(1.0), previous: 1, rate: ui.NewSignal(0)}
		a.clip = m
		current.Set(m)
	}
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(420), s.Background(panel), s.Radius(7), s.Padding(8, 10), s.Gap(5)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				if current.Get() == nil {
					tool("播放"+kind, clipPlay, nil, start)
				} else {
					tool("关闭播放", closeIcon, nil, stop)
				}
			})
			ui.Text(name).Style(s.Grow(1), s.Width(0), s.FontWeight(s.Medium), s.MaxLines(1), s.Ellipsis("…")).Tooltip(name)
			tool("复制附件链接", copyAsset, nil, func() { ui.Current().Clipboard().SetText(raw) }).Style(s.Size(27))
			tool("在浏览器中播放", cardExternal, nil, func() { a.openAssetURL(raw) }).Style(s.Size(27))
		})
		ui.Dynamic(func() {
			if msg := failed.Get(); msg != "" {
				note(msg)
			}
			if m := current.Get(); m != nil {
				ui.Watch(m.player.IsPlaying, func(on, prev bool) {
					if on && a.clip != m {
						if a.clip != nil {
							a.clip.player.Pause()
						}
						a.clip = m
					}
				})
				m.view(kind == "视频", name)
			}
		})
	})
}
