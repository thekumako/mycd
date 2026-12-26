package app

import (
	"encoding/json"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
)

type appearance struct {
	Light  bool
	Accent string
}

var swatches = []struct{ name, hex string }{
	{"樱粉", "#F06E8E"}, {"靛蓝", "#4581E1"}, {"橙色", "#F98D00"},
	{"紫色", "#B044B0"}, {"草绿", "#46A12F"}, {"天蓝", "#199BB6"}, {"红色", "#DD1818"},
}

func (v appearance) accent() (s.Color, bool) {
	for _, c := range swatches {
		if c.name == v.Accent {
			return s.Hex(c.hex), true
		}
	}
	return s.Color{}, false
}
func (v appearance) colors() *ui.Theme {
	base, _ := v.accent()
	t := ui.DarkTheme()
	light, dark := s.Hex("#FFFFFF"), s.Hex("#000000")
	t.Background = s.Hex("#1E1F22")
	t.Surface = s.Hex("#2C2D32")
	t.Text = s.Hex("#FAFAFA")
	t.TextMuted = s.Hex("#B5BAC1")
	over, down := base.MixOklab(dark, .10), base.MixOklab(light, .20)
	if v.Light {
		t = ui.LightTheme()
		t.Background = s.Hex("#FAFAFA")
		t.Surface = s.Hex("#F2F3F5")
		t.Text = s.Hex("#212121")
		t.TextMuted = base.MixOklab(s.Hex("#666666"), .93)
		over, down = base.MixOklab(light, .20), base.MixOklab(dark, .10)
	}
	t = t.WithAccent(base)
	t.AccentHover, t.AccentPressed = over, down
	t.SurfaceHover = t.Surface.MixOklab(over, .08)
	t.SurfacePressed = t.Surface.MixOklab(base, .18)
	t.Border = t.Surface.MixOklab(t.TextMuted, .16)
	if !v.Light {
		t.SurfaceHover = s.Hex("#383A40")
		t.SurfacePressed = s.Hex("#404249")
		t.Border = s.Hex("#242529")
	}
	t.Font = "HarmonyOS Sans SC"
	t.FontSize = 14
	t.Radius = 5
	return t
}
func (a *state) themePath() string { return filepath.Join(filepath.Dir(a.config), "theme.json") }
func (a *state) loadTheme() error {
	if a.config == "" {
		return errors.New("无法定位主题设置目录")
	}
	b, err := os.ReadFile(a.themePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var v appearance
	if err = json.Unmarshal(b, &v); err != nil {
		return fmt.Errorf("读取 %s 失败: %w", a.themePath(), err)
	}
	if _, ok := v.accent(); !ok {
		return fmt.Errorf("无效主题色 %q", v.Accent)
	}
	a.theme.Set(v)
	return nil
}
func (a *state) changeTheme(v appearance) {
	if a.config == "" {
		a.notice.Set("无法定位主题设置目录")
		return
	}
	data, err := json.Marshal(v)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(a.config), 0700)
	}
	if err == nil {
		err = os.WriteFile(a.themePath(), data, 0600)
	}
	if err != nil {
		a.notice.Set(err.Error())
		return
	}
	a.theme.Set(v)
	ui.Current().SetTheme(v.colors())
}
func (a *state) appearancePanel() {
	ui.Column().Style(s.Gap(24)).Children(func() {
		ui.Row().Style(s.Gap(18), s.Align(s.Stretch)).Children(func() {
			for _, light := range []bool{false, true} {
				label := "深色"
				if light {
					label = "浅色"
				}
				chosen := func() bool { return a.theme.Get().Light == light }
				ui.Column().Label(label).OnClick(func() { v := a.theme.Peek(); v.Light = light; a.changeTheme(v) }).Style(tactile, s.Width(0), s.Grow(1), s.Padding(16), s.Gap(14), s.Radius(7), s.BorderWidth(2), s.BorderColor(func() s.Color {
					if chosen() {
						return blue
					}
					return s.Palette.Border
				}), s.Background(panel), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover))).Children(func() {
					t := appearance{Light: light, Accent: a.theme.Peek().Accent}.colors()
					ui.Row().Style(s.Height(120), s.Background(t.Background), s.Radius(5), s.Padding(9), s.Gap(7), s.Align(s.Stretch)).Children(func() {
						ui.Column().Style(s.Gap(8), s.PaddingY(4)).Children(func() {
							for i := range 3 {
								c := t.Border
								if i == 0 {
									c = blue
								}
								ui.Box().Style(tint, s.Size(20), s.Radius(5), s.Background(c))
							}
						})
						ui.Column().Style(s.Background(t.Surface), s.Width(s.Percent(28)), s.Padding(7), s.Gap(9), s.Radius(4)).Children(func() {
							ui.Box().Style(s.Height(15), s.Background(blue.Alpha(.26)), tint, s.Radius(3))
							for i := range 3 {
								ui.Box().Style(s.Width(s.Percent(float32(90-12*i))), s.Height(5), s.Background(t.TextMuted.Alpha(.30)), s.Radius(2))
							}
						})
						ui.Column().Style(s.Grow(1), s.Background(t.Surface), s.Padding(9), s.Gap(10), s.Radius(4)).Children(func() {
							for i := range 2 {
								ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
									c := t.TextMuted.Alpha(.45)
									if i == 0 {
										c = blue
									}
									ui.Box().Style(tint, s.Size(20), s.Radius(10), s.Background(c))
									ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
										ui.Box().Style(s.Width(s.Percent(42)), s.Height(5), s.Background(t.TextMuted.Alpha(.65)), s.Radius(2))
										ui.Box().Style(s.Width(s.Percent(float32(90-20*i))), s.Height(4), s.Background(t.TextMuted.Alpha(.28)), s.Radius(2))
									})
								})
							}
							ui.Spacer()
							ui.Box().Style(s.Height(16), s.Background(t.Border), s.Radius(3))
						})
					})
					ui.Row().Style(s.Align(s.Center)).Children(func() {
						title(label)
						ui.Spacer()
						ui.Show(chosen, func() { ui.Icon(check).Style(a.arrival(0, 0, .6), s.Size(19), s.TextColor(blue)) })
					})
				})
			}
		})
		ui.Column().Style(tint, s.Background(panel), s.Padding(20), s.Gap(18), s.Radius(7)).Children(func() {
			title("主题色")
			ui.Row().Style(s.Gap(15)).Children(func() {
				for _, c := range swatches {
					chosen := func() bool { return a.theme.Get().Accent == c.name }
					ui.Box().Label(c.name).Style(tactile, s.Size(44), s.Radius(22), s.BorderWidth(2), s.BorderColor(func() s.Color {
						if chosen() {
							return s.Hex(c.hex)
						}
						return s.Transparent
					}), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Scale(1.08))).Tooltip(c.name).OnClick(func() { v := a.theme.Peek(); v.Accent = c.name; a.changeTheme(v) }).Children(func() {
						ui.Box().Style(s.Size(34), s.Radius(17), s.Background(s.Hex(c.hex)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Show(chosen, func() { ui.Icon(check).Style(a.arrival(0, 0, .5), s.Size(19), s.TextColor(s.Hex("#FFFFFF"))) })
						})
					})
				}
			})
		})
		ui.Row().Style(tint, s.Background(panel), s.Padding(20), s.Radius(7), s.Reverse(true), s.Align(s.Center)).Children(func() {
			ui.Switch(a.reduce, "").Label("减少动效")
			ui.Spacer()
			title("减少动效")
		})
	})
}
func glyph(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24"><path d="` + path + `" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
}

var (
	check     = glyph("M4 12l5 5L20 6")
	minimize  = glyph("M4 12h16")
	maximize  = glyph("M5 5h14v14H5z")
	closeIcon = glyph("M5 5l14 14M5 19L19 5")
	speaker   = glyph("M3 9h4l5-4v14l-5-4H3z M16 9q3 3 0 6 M19 6q6 6 0 12")
	monitor   = glyph("M3 4h18v13H3z M12 17v4 M8 21h8")
)

func (a *state) windowButtons() {
	if a.window == nil {
		return
	}
	for _, item := range []struct {
		name  string
		icon  *ui.SVG
		click func()
	}{
		{"最小化", minimize, func() { a.window().Minimize() }}, {"最大化或还原", maximize, func() { a.window().ToggleMaximize() }}, {"关闭", closeIcon, func() { a.window().Close() }},
	} {
		bg := hover
		if item.icon == closeIcon {
			bg = s.Hex("#D52C42")
		}
		btn := ui.Box().Style(s.Width(42), s.Height(32), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(bg))).Tooltip(item.name).OnClick(item.click)
		if item.icon == maximize {
			btn = btn.MaximizeButton()
		}
		btn.Children(func() { ui.Icon(item.icon).Style(s.Size(15)) })
	}
}

var (
	sideIcon    = glyph("M3 4h18v16H3z M9 4v16")
	refreshIcon = glyph("M20 10a8 8 0 1 0-1 6 M20 4v6h-6")
	peopleIcon  = glyph("M14 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0 M2 20q0-6 8-6t8 6 M17 5q5 3 0 6 M19 14q3 1 3 5")
	sendIcon    = glyph("M3 3l18 9-18 9 3-9z M6 12h14")
	leaveIcon   = glyph("M10 4H4v16h6 M9 12h12 M16 7l5 5-5 5")
	micIcon     = glyph(micShape)
	micOff      = glyph(micShape + " M3 3l18 18")
	headsetIcon = glyph(headShape)
	headsetOff  = glyph(headShape + " M3 3l18 18")
	upIcon      = glyph("M5 15l7-7 7 7")
	downIcon    = glyph("M5 9l7 7 7-7")
)

const micShape = "M9 6a3 3 0 0 1 6 0v5a3 3 0 0 1-6 0z M5 10v1a7 7 0 0 0 14 0v-1 M12 18v3 M9 21h6"
const headShape = "M3 15v-3a9 9 0 0 1 18 0v3 M3 14h4v6H5q-2 0-2-2z M21 14h-4v6h2q2 0 2-2z"

func tool(label string, icon *ui.SVG, selected func() bool, click func()) ui.Element {
	color := func() s.Color {
		if selected != nil && selected() {
			return blue
		}
		return soft
	}
	return ui.Box().Label(label).Role(ui.RoleButton).Tooltip(label).OnClick(click).Style(tactile, s.Size(34), s.Shrink(0), s.Cursor(s.CursorPointer), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(hover)), s.Pressed(s.Background(active))).Children(func() { ui.Icon(icon).Style(s.Size(22), s.TextColor(color)) })
}
func (a *state) settingsButton() {
	tool("设置", dockGear, a.settings.Get, func() { toggle(a.settings) })
}

func (a *state) chevron(open *ui.Signal[bool], angle float32) {
	start := float32(0)
	if open.Peek() {
		start = angle
	}
	rotation := ui.NewAnimated(start, ui.Snappy)
	ui.Watch(func() [2]bool { return [2]bool{open.Get(), a.reduce.Get()} }, func(v, prev [2]bool) {
		target := float32(0)
		if v[0] {
			target = angle
		}
		if v[1] {
			rotation.Jump(target)
		} else {
			rotation.Set(target)
		}
	})
	ui.Icon(downIcon).Style(s.Size(18), s.TextColor(soft), s.Rotate(rotation.Get))
}

var folderGlyph = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path fill="currentColor" d="M1 5a3 3 0 0 1 3-3h5l3 3h8a3 3 0 0 1 3 3v11a3 3 0 0 1-3 3H4a3 3 0 0 1-3-3z"/></svg>`))
