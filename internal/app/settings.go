package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func divider() { ui.Box().Style(s.Height(1), s.Background(s.Palette.Border), s.MarginY(5)) }
func settingsGroup(fn func()) {
	ui.Column().Style(s.Background(panel), s.Padding(10, 18), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(7), s.Gap(4), s.Shrink(0)).Children(fn)
}
func settingRow(label string, fn func()) {
	ui.Row().Style(s.Height(46), s.Align(s.Center), s.Gap(10)).Children(func() { ui.Text(label); ui.Spacer(); fn() })
}

var (
	gameIcon    = glyph("M7 5h10q3 0 4 7l1 5q0 4-4 2l-3-3H9l-3 3q-4 2-4-2l1-5q1-7 4-7z M6 11h4 M8 9v4 M15 12h.3 M18 10h.3")
	paletteIcon = glyph("M12 3a9 9 0 1 0 0 18q3 0 2-3t3-3q5 0 4-5t-9-7z M7 11h.5 M10 7h.5 M15 7h.5 M17 11h.5")
)

func (a *state) settingsPage() {
	ui.Show(a.settings.Get, func() {
		ui.Overlay(func() {
			closePage := func() { a.settings.Set(false) }
			ui.Row().Modal().Style(a.dialogMotion(), s.Position(s.Absolute), s.Top(36), s.Left(0), s.Bottom(0), s.Right(0), s.Background(ink), s.TextColor(white), s.Padding(16, 22), s.Gap(26), s.Align(s.Stretch), s.Justify(s.Center)).Children(func() {
				ui.Shortcut(0, ui.KeyEscape, closePage)
				ui.Column().Style(s.Width(194), s.Gap(8), s.PaddingY(8)).Children(func() {
					nav := func(label string, icon *ui.SVG) {
						ui.Row().Label(label).OnClick(func() { a.section.Set(label) }).Style(tactile, s.Height(40), s.PaddingX(12), s.Gap(10), s.Align(s.Center), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover)), s.Background(func() s.Color {
							if a.section.Get() == label {
								return active
							}
							return ink
						})).Children(func() {
							ui.Icon(icon).Style(s.Size(18), s.TextColor(func() s.Color {
								if a.section.Get() == label {
									return blue
								}
								return soft
							}))
							ui.Text(label)
						})
					}
					note("个人设置")
					nav("我的账号", glyph("M16 8a4 4 0 1 1-8 0a4 4 0 1 1 8 0 M4 21v-2a8 5 0 0 1 16 0v2"))
					if a.activity != nil {
						nav("动态", gameIcon)
					}
					nav("语音设置", micIcon)
					if a.audio != nil {
						nav("提示音", speaker)
					}
					divider()
					note("应用设置")
					nav("外观", paletteIcon)
					nav("存储", glyph("M3 6h7l2 2h9v12H3z M3 10h18"))
					nav("快捷键", glyph("M2 5h20v14H2z M5 9h1 M9 9h1 M13 9h1 M17 9h1 M5 12h1 M9 12h1 M13 12h1 M17 12h1 M8 15h8"))
				})
				ui.Column().Style(s.Grow(1), s.Width(0), s.MaxWidth(770), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Align(s.Center)).Children(func() {
						ui.Text(a.section.Get).Style(s.FontSize(25), s.FontWeight(s.Bold))
						ui.Spacer()
						tool("关闭设置", closeIcon, nil, closePage).Tooltip("关闭设置 (Esc)")
					})
					ui.Dynamic(func() {
						if msg := a.notice.Get(); msg != "" {
							ui.Text(msg).Style(s.TextColor(s.Palette.Danger))
						}
					})
					last := a.section.Peek()
					ui.Dynamic(func() {
						page := a.section.Get()
						order := map[string]int{"我的账号": -1, "动态": 0, "语音设置": 1, "提示音": 2, "外观": 3, "存储": 4, "快捷键": 5}
						dy := float32(14)
						if order[last] > order[page] {
							dy = -14
						}
						last = page
						ui.ScrollView().Style(a.arrival(0, dy, 1), s.Grow(1), s.Height(0)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(8, 10, 26, 0)).Children(func() {
								switch page {
								case "我的账号":
									a.accountPanel()
								case "存储":
									a.storagePanel()
								case "快捷键":
									a.shortcutPanel()
								case "外观":
									a.appearancePanel()
								case "提示音":
									a.effectSettings()
								case "语音设置":
									a.audioPanel()
								case "动态":
									a.activityPanel()
								}
							})
						})
					})
				})
			})
		})
	})
}
