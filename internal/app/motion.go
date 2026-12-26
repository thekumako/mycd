package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

var tint = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 230 * time.Millisecond, Oklab: true}, Colors: true})
var tactile = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Oklab: true}, Colors: true, Pose: true}), s.Pressed(s.Scale(.965)))

func (a *state) arrival(x, y, scale float32) s.Attr {
	if a.reduce.Peek() {
		return tint
	}
	return s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 220 * time.Millisecond, Oklab: true}, Colors: true, Pose: true, Opacity: true, ExitDuration: 160 * time.Millisecond}),
		s.Enter(s.Opacity(0), s.Translate(x, y), s.Scale(scale)))
}
func (a *state) dialogMotion() s.Attr {
	if a.reduce.Peek() {
		return tint
	}
	return s.Of(a.arrival(0, 6, .98), s.Exit(s.Scale(.985), s.Opacity(0)))
}
func (a *state) noticeBar() {
	ui.Dynamic(func() {
		msg := a.notice.Get()
		if msg == "" {
			return
		}
		ui.OnCleanup(ui.Current().After(6*time.Second, func() {
			if a.notice.Peek() == msg {
				a.notice.Set("")
			}
		}))
		ui.Row().Style(a.arrival(0, -12, 1), s.Exit(s.Y(-8), s.Opacity(0)), s.Background(panel), s.MarginX(12), s.PaddingX(14), s.Radius(5), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(msg).Style(s.TextColor(s.Palette.Danger), s.Grow(1))
			tool("关闭提示", closeIcon, nil, func() { a.notice.Set("") })
		})
	})
}
func (a *state) loading() {
	ui.Column().Style(s.Gap(17), s.Padding(10), a.arrival(0, 5, 1)).Children(func() {
		var phase *ui.Animated
		if !a.reduce.Get() && !a.settings.Get() && a.gallery.Get() == nil {
			phase = ui.Loop(1200*time.Millisecond, ui.Linear)
		}
		bar := func(w, h, r float32) {
			ui.Box().Style(s.Width(w), s.Height(h), s.Radius(r), s.Background(s.Palette.Border), s.Overflow(s.Clip)).Children(func() {
				if phase != nil {
					ui.Box().Style(s.Width(52), s.Height(h), ui.GradientFill(ui.LinearGradient{Angle: 105, Stops: []ui.GradientStop{{Color: soft.Alpha(0)}, {Color: soft.Alpha(.18), At: .5}, {Color: soft.Alpha(0), At: 1}}}), s.X(func() float32 { return (w+52)*phase.Get() - 52 }))
				}
			})
		}
		for _, width := range []float32{120, 92, 136, 108} {
			ui.Row().Style(s.Align(s.Center), s.Gap(11)).Children(func() {
				bar(32, 32, 16)
				ui.Column().Style(s.Gap(6)).Children(func() { bar(width*.58, 9, 4); bar(width, 8, 4) })
			})
		}
	})
}

func (a *state) channelGroup(fold *ui.Signal[bool], search bool, children func()) {
	if search {
		ui.Column().Style(s.Gap(4)).Children(children)
		return
	}
	initial := float32(1)
	if fold.Peek() {
		initial = 0
	}
	fraction := ui.NewAnimated(initial, ui.Animation{Duration: 200 * time.Millisecond})
	ui.Watch(func() [2]bool { return [2]bool{fold.Get(), a.reduce.Get()} }, func(v, old [2]bool) {
		goal := float32(1)
		if v[0] {
			goal = 0
		}
		if v[1] {
			fraction.Jump(goal)
		} else {
			fraction.Set(goal)
		}
	})
	ui.Show(func() bool { return !fold.Get() || fraction.Get() > 0 }, func() {
		wrap := ui.Column().Style(s.Overflow(s.Clip), s.Shrink(0))
		wrap.Children(func() {
			body := ui.Column().Style(s.Shrink(0), s.Gap(4), s.Width(s.Fill)).Children(children)
			size := body.Size()
			wrap.Style(s.Dynamic(func() s.Attr {
				f := fraction.Get()
				if f == 1 {
					return s.Of(s.Height(s.Auto), s.Opacity(1))
				}
				return s.Of(s.Height(size.Get().Height*f), s.Opacity(f))
			}))
		})
	})
}
