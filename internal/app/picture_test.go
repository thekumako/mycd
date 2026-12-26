package app

import (
	"bytes"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"
)

func TestAnimatedEmoji(t *testing.T) {
	g := gif.GIF{Delay: []int{10, 10}}
	for _, ink := range []color.RGBA{{R: 255, A: 255}, {G: 255, A: 255}} {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{ink, color.Black}))
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &g); err != nil {
		t.Fatal(err)
	}
	const url = "https://img.kookapp.cn/emojis/test/animation.png"
	pictures.Lock()
	pictures.items[url] = rawPicture{buf.Bytes(), time.Now()}
	pictures.size += buf.Len()
	pictures.Unlock()
	defer func() { pictures.Lock(); delete(pictures.items, url); pictures.size -= buf.Len(); pictures.Unlock() }()
	w := ui.NewTester(func() { picture(url, 160, func(img *ui.ImageElement, _, _ float32) { img.Style(s.Size(32)) }) }, 32, 32)
	defer w.Close()
	for _, want := range []color.RGBA{{R: 255, A: 255}, {G: 255, A: 255}, {R: 255, A: 255}} {
		deadline := time.Now().Add(2 * time.Second)
		for w.Image().RGBAAt(16, 16) != want {
			if time.Now().After(deadline) {
				t.Fatalf("动图画面 %v，预期 %v", w.Image().RGBAAt(16, 16), want)
			}
			time.Sleep(5 * time.Millisecond)
			w.Frame()
		}
	}
}
