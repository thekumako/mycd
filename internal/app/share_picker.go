package app

import (
	"cdapp-go/internal/share"
	"context"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image"
)

func (a *state) sharePicker() {
	m := a.media
	ui.Show(m.shareOpen.Get, func() {
		queue := m.updates
		title := "屏幕共享"
		if queue != nil {
			title = "共享画质"
		} else {
			ui.OnCleanup(a.saveMix)
		}
		tab := ui.NewSignal(int32(2))
		quality := ui.NewSignal(false)
		picked := [3]int{-1, -1, -1}
		m.selected.Set(-1)
		ui.Overlay(func() {
			ui.Box().Modal().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Shortcut(0, ui.KeyEscape, m.dismissPicker)
				ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#05080F").Alpha(.63))).OnClick(m.dismissPicker)
				ui.Column().Style(a.dialogMotion(), s.Width(562), s.Padding(20, 24, 24, 24), s.Gap(12), s.Background(panel), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Row().Style(s.Align(s.Center)).Children(func() {
						ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold))
						ui.Spacer()
						tool("关闭共享选择器", closeIcon, nil, m.dismissPicker).Tooltip("关闭 (Esc)")
					})
					if queue != nil {
						a.liveQuality(queue)
						return
					}
					ui.Dynamic(func() {
						if quality.Get() {
							if m.volcPicker {
								a.shareQuality(m.res, m.fps, nil)
								note("火山引擎使用 WGC 采集")
							} else {
								a.shareQuality(m.res, m.fps, m.cap)
							}
							return
						}
						ui.Row().Style(s.Gap(24)).Children(func() {
							for _, kind := range []int32{2, 1} {
								label := []string{"", "窗口", "屏幕"}[kind]
								color := func() s.Color {
									if tab.Get() == kind {
										return blue
									}
									return soft
								}
								ui.Column().Label(label).Style(tactile, s.Gap(5), s.Cursor(s.CursorPointer)).OnClick(func() { tab.Set(kind) }).Children(func() {
									ui.Text(label).Style(tint, s.TextColor(color), s.FontWeight(s.Bold))
									ui.Box().Style(tint, s.Height(2), s.Background(func() s.Color {
										if tab.Get() == kind {
											return blue
										}
										return s.Transparent
									}))
								})
							}
						})
						ui.Dynamic(func() {
							kind := tab.Get()
							list := m.sources.Get()
							if list == nil {
								a.loading()
								return
							}
							var indices []int
							for i, src := range *list {
								if src.Kind == kind {
									indices = append(indices, i)
								}
							}
							if len(indices) == 0 {
								m.selected.Set(-1)
								note("没有可共享的" + []string{"", "窗口", "屏幕"}[kind])
								return
							}
							if kind == 2 && picked[kind] < 0 {
								picked[kind] = indices[0]
							}
							m.selected.Set(picked[kind])
							thumbs := a.thumbnails(*list, kind, indices)
							height := min(296, ((len(indices)+1)/2)*176-8)
							ui.ScrollView().Style(a.arrival(0, 6, 1), s.Height(height), s.Width(s.Fill)).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(12), s.Align(s.Start)).Children(func() {
									for _, i := range indices {
										source := (*list)[i]
										over := ui.NewSignal(false)
										ui.Column().Label(source.Name).OnHover(over.Set).Style(tactile, s.Width(250), s.Height(164), s.Gap(5), s.Cursor(s.CursorPointer)).OnClick(func() { picked[kind] = i; m.selected.Set(i) }).Children(func() {
											ui.Box().Style(tactile, s.Width(250), s.Height(140), s.Overflow(s.Clip), s.Radius(8), s.Background(s.Hex("#101114")), s.BorderWidth(2), s.BorderColor(func() s.Color {
												if m.selected.Get() == i {
													return blue
												}
												if over.Get() {
													return soft
												}
												return s.Palette.Border
											}), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
												ui.Dynamic(func() {
													if img := thumbs[i].Get(); img != nil {
														ui.Image(img).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
													} else {
														ui.Icon(monitor).Style(s.Size(28), s.TextColor(s.Hex("#B0B5BC")))
													}
												})
											})
											ui.Text(source.Name).Tooltip(source.Name).Style(s.AlignSelf(s.Center), s.MaxWidth(246), s.MaxLines(1), s.Ellipsis("…"))
										})
									}
								})
							})
						})
						ui.Row().Style(s.Align(s.Center), s.Gap(14), s.MarginTop(8)).Children(func() {
							ui.Dynamic(func() {
								if tab.Get() == 2 {
									ui.Checkbox(m.audio, "分享系统声音")
								} else {
									ui.Checkbox(m.windowSound, "分享程序声音")
								}
							})
							ui.Spacer()
							a.action("取消", nil, m.dismissPicker)
							ui.PrimaryButton("下一步").Style(s.Height(36), s.Width(72), s.Radius(8)).Disabled(func() bool { return m.selected.Get() < 0 }).OnClick(func() { quality.Set(true) })
						})
					})
					ui.Dynamic(func() {
						if !quality.Get() {
							return
						}
						ui.Row().Style(s.Align(s.Center), s.Gap(14), s.MarginTop(8)).Children(func() {
							ui.Spacer()
							a.action("上一步", nil, func() { quality.Set(false) })
							ui.PrimaryButton("开始共享").Style(s.Height(36), s.Radius(8)).OnClick(func() {
								src := (*m.sources.Peek())[m.selected.Peek()]
								audio := m.audio.Peek()
								if src.Kind == 1 {
									audio = m.windowSound.Peek()
								}
								capture := int32(m.cap.Peek())
								if m.volcPicker {
									capture = 1
								}
								a.startStream(share.Options{Source: src, Resolution: m.res.Peek(), FPS: m.fps.Peek(), Capture: capture, Audio: audio})
							})
						})
					})
				})
			})
		})
	})
}

func (a *state) thumbnails(list []share.Source, kind int32, indices []int) []*ui.Signal[*ui.Bitmap] {
	thumbs := make([]*ui.Signal[*ui.Bitmap], len(list))
	for _, i := range indices {
		thumbs[i] = ui.NewSignal[*ui.Bitmap](nil)
	}
	if a.media.pickerCancel == nil {
		return thumbs
	}
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	go func() {
		err := share.Previews(ctx, list, kind, func(i int, frame *image.RGBA) {
			if frame == nil {
				return
			}
			img := ui.NewBitmap(frame)
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					thumbs[i].Set(img)
				}
			})
		})
		if err != nil {
			mygo.RunOnMain(func() {
				if ctx.Err() == nil {
					a.notice.Set(fmt.Sprintf("加载预览失败：%v", err))
				}
			})
		}
	}()
	return thumbs
}

func (a *state) liveQuality(queue chan share.Update) {
	m := a.media
	res, fps := ui.NewSignal(m.res.Peek()), ui.NewSignal(m.fps.Peek())
	failure := ui.NewSignal("")
	a.shareQuality(res, fps, nil)
	ui.Show(func() bool { return failure.Get() != "" }, func() {
		ui.Text(failure.Get).Style(s.TextColor(s.Hex("#EF6067")), s.MaxLines(3), s.Ellipsis("…")).Tooltip(failure.Peek())
	})
	apply := func() {
		tier := share.Tier{Resolution: res.Peek(), FPS: fps.Peek()}
		request := share.Update{Tier: tier, Done: func(err error) {
			mygo.RunOnMain(func() {
				if queue != m.updates {
					return
				}
				m.updateBusy.Set(false)
				if err != nil {
					if m.shareOpen.Peek() {
						failure.Set(err.Error())
					} else {
						a.notice.Set(err.Error())
					}
					return
				}
				m.res.Set(tier.Resolution)
				m.fps.Set(tier.FPS)
				m.dismissPicker()
			})
		}}
		select {
		case queue <- request:
			failure.Set("")
			m.updateBusy.Set(true)
		default:
			failure.Set("正在处理上一次画质调整，请稍后重试")
		}
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(14), s.MarginTop(8)).Children(func() {
		ui.Spacer()
		ui.Dynamic(func() {
			if m.updateBusy.Get() {
				note("正在应用画质…")
				return
			}
			a.action("取消", nil, m.dismissPicker)
			ui.PrimaryButton("应用").Style(s.Height(36), s.Width(72), s.Radius(8)).Disabled(func() bool {
				return res.Get() == m.res.Get() && fps.Get() == m.fps.Get()
			}).OnClick(apply)
		})
	})
}

func (a *state) shareQuality(res, fps, capture *ui.Signal[int]) {
	ui.Column().Style(a.arrival(10, 0, 1), s.Gap(20), s.PaddingY(12)).Children(func() {
		options := func(label string, val *ui.Signal[int], nums []int, names []string) {
			ui.Column().Style(s.Gap(10)).Children(func() {
				note(label)
				ui.Row().Style(s.Gap(10)).Children(func() {
					for i, n := range nums {
						a.action(names[i], func() bool { return val.Get() == n }, func() { val.Set(n) }).Disabled(a.media.updateBusy.Get).Style(s.Grow(1), s.Width(0), s.BorderWidth(1), s.BorderColor(func() s.Color {
							if val.Get() == n {
								return blue
							}
							return s.Palette.Border
						}), s.Justify(s.Center))
					}
				})
			})
		}
		options("分辨率", res, []int{720, 1080}, []string{"720p", "1080p"})
		options("帧率", fps, []int{30, 60}, []string{"30", "60"})
		if capture != nil {
			options("声网采集", capture, []int{0, 1, 2}, []string{"SDK", "WGC H.264", "WGC H.265"})
		}
	})
}
