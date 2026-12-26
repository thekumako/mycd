package app

import (
	"cdapp-go/internal/kook"

	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type gallery struct {
	urls  []string
	index int
}

type messageImages struct {
	id    kook.ID
	count int
}

func (a *state) openGallery(id kook.ID, index int) {
	var urls []string
	start := -1
	for _, msg := range *a.messages.Peek() {
		if msg.ID == id {
			start = len(urls)
		}
		switch msg.Type {
		case 2:
			if mediaURL(msg.Content) {
				urls = append(urls, msg.Content)
			}
		case 10:
			cards, err := parseCards(msg.Content)
			if err != nil {
				continue
			}
			for _, card := range cards {
				urls = append(urls, card.images()...)
			}
		}
	}
	if start < 0 || start+index >= len(urls) {
		a.notice.Set("图片消息已变更，请重新打开")
		return
	}
	a.gallery.Set(&gallery{urls, start + index})
}
func (a *state) photo(url string, g *messageImages, limit float32) {
	if !mediaURL(url) {
		note("图片来源不受支持")
		return
	}
	index := g.count
	g.count++
	picture(url, 720, func(img *ui.ImageElement, w, h float32) {

		factor := min(1, limit/w, 360/h)
		thumb := img.Fit(ui.Contain)
		size := thumb.Size()
		thumb.Style(s.Width(w*factor), s.MaxWidth(s.Fill), s.Height(func() float32 {
			if width := size.Get().Width; width > 0 {
				return width * h / w
			}
			return h * factor
		}), s.Radius(5), s.Cursor(s.CursorPointer)).Label("查看图片").Tooltip("查看图片").OnClick(func() { a.openGallery(g.id, index) })
	})
}

var (
	prevImage = glyph("M15 5l-7 7 7 7")
	nextImage = glyph("M9 5l7 7-7 7")
	plusIcon  = glyph("M4 12h16M12 4v16")
	fitIcon   = glyph("M3 9V4h5 M16 4h5v5 M3 15v5h5 M16 20h5v-5")
)

type imageFrame struct {
	w, h, fit, scale float32
	area             ui.Size
}

func frameFor(area, natural ui.Size, angle int, scale float32) imageFrame {
	w, h := natural.Width, natural.Height
	if angle%180 != 0 {
		w, h = h, w
	}
	fit := float32(1)
	if w > 0 && h > 0 && area.Width > 0 && area.Height > 0 {
		fit = min(1, area.Width/w, area.Height/h)
	}
	if scale == 0 {
		scale = fit
	}
	return imageFrame{w, h, fit, scale, area}
}
func (f imageFrame) clamp(p ui.Point) ui.Point {
	x, y := max(0, (f.w*f.scale-f.area.Width)/2), max(0, (f.h*f.scale-f.area.Height)/2)
	return ui.Point{X: max(-x, min(x, p.X)), Y: max(-y, min(y, p.Y))}
}

func (a *state) viewer() {
	ui.Dynamic(func() {
		g := a.gallery.Get()
		if g == nil {
			return
		}
		ui.Overlay(func() {
			closeView := func() { a.gallery.Set(nil) }
			move := func(step int) { a.gallery.Set(&gallery{g.urls, (g.index + step + len(g.urls)) % len(g.urls)}) }
			zoom := ui.NewSignal(float32(0))
			angle := ui.NewSignal(0)
			natural := ui.NewSignal(ui.Size{})
			offset := ui.NewSignal(ui.Point{})
			size := ui.NewSignal(ui.Size{})
			frame := func() imageFrame { return frameFor(size.Get(), natural.Get(), angle.Get(), zoom.Get()) }
			fit := func() { zoom.Set(0); offset.Set(ui.Point{}) }
			reset := func() { angle.Set(0); fit() }
			rotate := func() { angle.Set((angle.Peek() + 90) % 360); offset.Set(frame().clamp(offset.Peek())) }
			zoomAt := func(target, x, y float32) {
				f := frame()
				p := f.clamp(offset.Peek())
				target = min(8, max(min(.1, f.fit), target))
				r := target / f.scale
				zoom.Set(target)
				offset.Set(frame().clamp(ui.Point{X: x + (p.X-x)*r, Y: y + (p.Y-y)*r}))
			}
			bigger := func() { zoomAt(frame().scale*1.25, 0, 0) }
			smaller := func() { zoomAt(frame().scale*.8, 0, 0) }
			ui.Column().Style(a.dialogMotion(), s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(ink.Alpha(.98)), s.TextColor(white), s.Padding(12)).Modal().Focusable().AutoFocus().OnShortcut(0, ui.KeyEscape, closeView).OnShortcut(0, ui.KeyLeft, func() { move(-1) }).OnShortcut(0, ui.KeyRight, func() { move(1) }).
				OnShortcut(0, ui.KeyEqual, bigger).OnShortcut(ui.Shift, ui.KeyEqual, bigger).
				OnShortcut(0, ui.KeyMinus, smaller).OnShortcut(0, ui.Key0, reset).
				OnShortcut(0, ui.KeyR, rotate).OnShortcut(ui.Shift, ui.KeyR, rotate).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					if len(g.urls) > 1 {
						tool("上一张", prevImage, nil, func() { move(-1) })
						note(fmt.Sprintf("%d / %d", g.index+1, len(g.urls)))
						tool("下一张", nextImage, nil, func() { move(1) })
					}
					ui.Spacer()
					tool("复制图片链接", copyAsset, nil, func() { ui.Current().Clipboard().SetText(g.urls[g.index]) })
					tool("打开原图", openAsset, nil, func() { a.openAssetURL(g.urls[g.index]) })
					tool("缩小 (-)", minimize, nil, smaller)
					ui.Text(func() string { return fmt.Sprintf("%.0f%%", frame().scale*100) }).Style(s.Width(48))
					tool("放大 (+)", plusIcon, nil, bigger)
					tool("顺时针旋转 (R)", glyph("M20 10a8 8 0 1 0 0 5M20 4v6h-6"), nil, rotate)
					tool("适应窗口 (0)", fitIcon, nil, reset)
					tool("关闭预览", closeIcon, nil, closeView)
				})
				var origin ui.Point
				dragging := false
				box := ui.Box().Style(s.Grow(1), s.Height(0), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip)).OnScroll(func(e ui.ScrollEvent) bool {
					if e.DY == 0 {
						return false
					}
					f := frame()
					factor := float32(1.15)
					if e.DY > 0 {
						factor = 1 / factor
					}
					zoomAt(f.scale*factor, e.X-f.area.Width/2, e.Y-f.area.Height/2)
					return true
				}).OnPointer(func(e ui.PointerEvent) {
					switch e.Kind {
					case ui.PointerPress:
						if e.Button != 0 {
							return
						}
						f := frame()
						p := f.clamp(offset.Peek())
						if e.Clicks == 2 {
							x, y := e.X-f.area.Width/2, e.Y-f.area.Height/2
							if x < p.X-f.w*f.scale/2 || x > p.X+f.w*f.scale/2 || y < p.Y-f.h*f.scale/2 || y > p.Y+f.h*f.scale/2 {
								return
							}
							if f.scale < f.fit-.021 || f.scale > f.fit+.021 {
								fit()
							} else if f.fit >= .98 {
								zoomAt(2, x, y)
							} else {
								zoomAt(1, x, y)
							}
							return
						}
						dragging = true
						origin = ui.Point{X: e.Window.X - p.X, Y: e.Window.Y - p.Y}
					case ui.PointerMove:
						if dragging {
							offset.Set(frame().clamp(ui.Point{X: e.Window.X - origin.X, Y: e.Window.Y - origin.Y}))
						}
					case ui.PointerRelease, ui.PointerCancel:
						dragging = false
					}
				})
				ui.Watch(box.Size().Get, func(next, prev ui.Size) { size.Set(next) })
				box.Children(func() {
					picture(g.urls[g.index], 8192, func(img *ui.ImageElement, w, h float32) {

						natural.Set(ui.Size{Width: w, Height: h})
						img.Fit(ui.Contain).Style(s.Shrink(0), s.Dynamic(func() s.Attr {
							f := frame()
							p := f.clamp(offset.Get())
							return s.Of(s.Width(w*f.scale), s.Height(h*f.scale), s.Rotate(float32(angle.Get())), s.Translate(p.X, p.Y))
						}))
					})
				})
			})
		})
	})
}
