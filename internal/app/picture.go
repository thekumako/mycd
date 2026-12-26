package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

var pictureClient = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || !mediaURL(req.URL.String()) {
		return errors.New("图片跳转地址不受支持")
	}
	return nil
}}
var downloads = make(chan struct{}, 6)

type rawPicture struct {
	data []byte
	at   time.Time
}

var pictures = struct {
	sync.Mutex
	items map[string]rawPicture
	size  int
}{items: make(map[string]rawPicture)}

func fetchPicture(ctx context.Context, url string) ([]byte, error) {
	if !mediaURL(url) {
		return nil, errors.New("图片来源不受支持")
	}
	select {
	case downloads <- struct{}{}:
		defer func() { <-downloads }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	pictures.Lock()
	old, ok := pictures.items[url]
	pictures.Unlock()
	if ok && time.Since(old.at) < 10*time.Minute {
		return old.data, nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := pictureClient.Do(req)
	if err != nil {
		return nil, errors.New("图片下载失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("图片请求失败 HTTP %d", resp.StatusCode)
	}
	const limit = 32 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, errors.New("图片超过 32 MiB")
	}
	if !strings.Contains(strings.ToLower(resp.Header.Get("Cache-Control")), "no-store") {
		pictures.Lock()
		defer pictures.Unlock()
		pictures.size -= len(pictures.items[url].data)
		pictures.items[url] = rawPicture{b, time.Now()}
		pictures.size += len(b)
		for pictures.size > 48<<20 {
			var key string
			var earliest time.Time
			for k, v := range pictures.items {
				if earliest.IsZero() || v.at.Before(earliest) {
					key, earliest = k, v.at
				}
			}
			pictures.size -= len(pictures.items[key].data)
			delete(pictures.items, key)
		}
	}
	return b, nil
}

type decodedPicture struct {
	still     ui.ImageSource
	animation ui.VideoDecoder
	w, h      float32
}

func isAPNG(data []byte) bool {
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return false
	}
	for pos := 8; pos+12 <= len(data); {
		switch string(data[pos+4 : pos+8]) {
		case "acTL":
			return true
		case "IDAT", "IEND":
			return false
		}
		pos += 12 + int(binary.BigEndian.Uint32(data[pos:]))
	}
	return false
}
func decodePicture(b []byte, side int) (decodedPicture, error) {
	var d decodedPicture
	gif := bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a"))
	if gif || isAPNG(b) {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return d, err
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > 12<<20 {
			return d, errors.New("动图尺寸超出限制")
		}
		d.w, d.h = float32(cfg.Width), float32(cfg.Height)
		if gif {
			d.animation, err = ui.NewGIFDecoder(b)
		} else {
			d.animation, err = ui.NewAPNGDecoder(b)
		}
		return d, err
	}
	bmp, err := ui.DecodeBitmapScaled(b, side)
	if err != nil {
		svg, parseErr := ui.ParseSVG(b)
		if parseErr != nil {
			return d, fmt.Errorf("图片解码失败: %w", err)
		}
		d.still = svg
	} else {
		d.still = bmp
	}
	d.w, d.h = ui.ImageSize(d.still)
	return d, nil
}
func (d decodedPicture) show(draw func(*ui.ImageElement, float32, float32)) {
	if d.animation == nil {
		draw(ui.Image(func() ui.ImageSource { return d.still }), d.w, d.h)
		return
	}
	player, err := ui.NewVideoPlayer(d.animation)
	if err != nil {
		note("动图播放失败：" + err.Error())
		return
	}
	ui.OnCleanup(player.Close)
	draw(ui.Video(player.SetLoop(true)), d.w, d.h)
}
func picture(url string, side int, draw func(*ui.ImageElement, float32, float32)) {
	ui.Errored(func(err error, retry func()) {
		tool("重新加载图片", refreshIcon, nil, func() {
			pictures.Lock()
			pictures.size -= len(pictures.items[url].data)
			delete(pictures.items, url)
			pictures.Unlock()
			retry()
		}).Style(s.Size(23)).Tooltip(err.Error())
	}, func() {
		item := ui.NewAsync(nil, func(ctx context.Context, _ int) (decodedPicture, error) {
			b, err := fetchPicture(ctx, url)
			if err != nil {
				return decodedPicture{}, err
			}
			return decodePicture(b, side)
		})
		ui.Loading(func() { ui.Box().Style(s.Size(20), s.Radius(4), s.Background(hover)) }, func() {
			ui.Dynamic(func() { item.Get().show(draw) })
		})
	})
}
