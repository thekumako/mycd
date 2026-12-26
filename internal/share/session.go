package share

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/rtc"
	"context"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"image"
	"sync"
	"time"
)

type Source struct {
	Kind int32
	ID   uint64
	Name string
	W, H int
}

func Sources() ([]Source, error) {
	if err := rtc.SDK(0); err != nil {
		return nil, err
	}
	buf := make([]rtc.Source, 512)
	n := rtc.Sources(&buf[0], int32(len(buf)))
	if n < 1 {
		return nil, fmt.Errorf("没有可用共享源 (%d)", n)
	}
	var list []Source
	for _, kind := range []int32{2, 1} {
		for _, s := range buf[:min(int(n), len(buf))] {
			if s.Kind != kind {
				continue
			}
			name := windows.ByteSliceToString(s.Name[:])
			if kind == 2 {
				if s.W <= 0 || s.H <= 0 {
					continue
				}
				name = fmt.Sprintf("屏幕 %d", len(list)+1)
			} else if name == "" {
				name = windows.ByteSliceToString(s.App[:])
				if name == "" {
					continue
				}
			}
			list = append(list, Source{kind, s.ID, name, int(s.W), int(s.H)})
		}
	}
	if len(list) == 0 {
		return nil, errors.New("未找到窗口或显示器")
	}
	return list, nil
}

type Tier struct{ Resolution, FPS int }
type Update struct {
	Tier
	Done func(error)
}

var ErrRefresh = errors.New("重新连接观看窗口")

func ShowViewer() error {
	if rtc.Viewer(1, 0) != 0 {
		return errors.New("观看窗口正在启动或已关闭")
	}
	return nil
}

func ViewerVoice(mic, deaf bool) error {
	var value int32
	if mic {
		value |= 1
	}
	if deaf {
		value |= 2
	}
	if rtc.Viewer(3, value) != 0 {
		return errors.New("更新观看窗口语音状态失败")
	}
	return nil
}

type VideoStats struct{ Width, Height, FPS int32 }
type Options struct {
	ToggleZoom      func()
	VideoChanged    func(VideoStats)
	AudienceChanged func([]kook.ID)
	VoiceControl    func(string)
	ViewerName      string
	HostWindow      uintptr
	ReturnToList    func()
	VolumeChanged   func(int)
	AudioFailed     func(error)
	Updates         <-chan Update
	Room            kook.Room
	Source          Source
	Resolution, FPS int
	Capture         int32
	Audio           bool
	Liver           kook.ID
	Volume          int32
}

func size(res, x, y int) (int32, int32) {
	w, h := res*16/9, res
	if x > 0 && y > 0 {
		if x <= w && y <= h {
			w, h = x, y
		} else if x*h >= y*w {
			h = y * w / x
		} else {
			w = x * h / y
		}
	}
	return int32(max(2, w&^1)), int32(max(2, h&^1))
}
func configure(o Options, s kook.Stream, x, y int) error {
	w, h := size(o.Resolution, x, y)
	var raw int32
	if rc := rtc.Encoder(w, h, int32(o.FPS), int32(s.Rate/1000), &raw); rc != 0 {
		return fmt.Errorf("设置编码失败 %d (%d)", rc, raw)
	}
	if s.Vendor != "agora" {
		return nil
	}
	layer := s.Medium
	if o.Capture == 2 && s.HEVC != nil {
		layer = s.HEVC
	}
	var lw, lh, fps, rate int32
	if layer != nil {
		if layer.Resolution < 2 || layer.Resolution > 4320 || layer.FPS < 1 || layer.FPS > 120 || layer.Bitrate < 0 {
			return errors.New("服务器返回了无效的小流档位")
		}
		lw, lh = size(layer.Resolution, int(w), int(h))
		fps = int32(min(o.FPS, layer.FPS))
		rate = int32(layer.Bitrate / 1000)
	}
	if rc := rtc.Low(lw, lh, fps, rate, &raw); rc != 0 {
		return fmt.Errorf("配置移动端小流失败 %d (%d)", rc, raw)
	}
	return nil
}
func preview(ctx context.Context, o Options, report func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if rc := rtc.LocalView(o.HostWindow); rc != 0 {
		return fmt.Errorf("无法打开本地共享预览 (%d)", rc)
	}
	defer rtc.Stop(2)
	report("正在打开预览")
	timeout := time.After(10 * time.Second)
	tick := time.NewTicker(60 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout:
			return errors.New("本地预览等待画面超时")
		case <-tick.C:
			var e rtc.Event
			for rtc.Poll(1, &e) != 0 {
				switch e.Kind {
				case 28:
					timeout = nil
					if rtc.Viewer(2, 2) != 0 {
						return errors.New("预览窗口已关闭")
					}
					report("正在预览")
				case 27:
					return fmt.Errorf("本地预览渲染失败 0x%08X", uint32(e.A))
				case 6:
					return nil
				case 23:
					return ErrRefresh
				case 24:
					o.VoiceControl("mic")
				case 31:
					o.ToggleZoom()
				case 30:
					o.ReturnToList()
				case 25:
					o.VoiceControl("deaf")
				}
			}
		}
	}
}
func Run(ctx context.Context, c *kook.Client, o Options, volume <-chan int, report func(string)) error {
	var remote int32
	vendor := ""
	var err error
	if o.Liver != "" {
		if o.Liver == o.Room.Me {
			return preview(ctx, o, report)
		}
		remote = 1
		o.Resolution = 720
		o.FPS = 30
	} else {
		o.Liver = o.Room.Me
		vendor, err = c.Vendor(ctx, o.Room)
		if err != nil {
			return err
		}
		if vendor == "volc" {
			// 火山引擎接收 WGC 的外部帧，编码由 SDK 协商。
			o.Capture = 1
		}
	}
	stream, err := c.Stream(ctx, o.Room, o.Liver, o.Resolution, o.FPS, vendor)
	if err != nil {
		return err
	}
	grant, agora, err := stream.Credentials()
	if err != nil {
		return err
	}
	if remote == 0 && (stream.Vendor != vendor || stream.Rate <= 0) {
		return errors.New("推流线路或码率与申请不符")
	}
	if err = rtc.SDK(agora); err != nil {
		return err
	}
	fields := []string{grant.AppID, grant.ChannelName, string(o.Room.Me), grant.Token, string(o.Liver)}
	var ptr [5]*byte
	for i, v := range fields {
		if v == "" {
			return fmt.Errorf("缺少共享参数 %d", i)
		}
		ptr[i], err = windows.BytePtrFromString(v)
		if err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var raw int32
	if remote == 1 {
		cfg := rtc.Watch{App: ptr[0], Room: ptr[1], UID: ptr[2], Token: ptr[3], Liver: ptr[4], Volume: o.Volume}
		title, err := windows.UTF16PtrFromString(o.ViewerName + " 的屏幕共享")
		if err != nil {
			return fmt.Errorf("观看窗口标题无效: %w", err)
		}
		if rc := rtc.View(agora, &cfg, &raw, title, o.HostWindow); rc != 0 {
			return fmt.Errorf("打开播放窗口失败 %d (%d)", rc, raw)
		}
	} else {
		w, h := size(o.Resolution, o.Source.W, o.Source.H)
		cfg := rtc.Live{App: ptr[0], Room: ptr[1], UID: ptr[2], Token: ptr[3], Kind: o.Source.Kind, ID: o.Source.ID, W: w, H: h, FPS: int32(o.FPS), Kbps: int32(stream.Rate / 1000)}
		if o.Audio {
			cfg.Audio = 1
		}
		if rc := rtc.Push(agora, &cfg, o.Capture, &raw); rc != 0 {
			return fmt.Errorf("启动共享失败 %d (%d)", rc, raw)
		}
	}
	defer rtc.Stop(remote)
	label := []string{"火山引擎", "声网"}[agora]
	lastStatus := ""
	notify := func(s string) {
		if s != lastStatus {
			lastStatus = s
			if remote == 1 {
				var code int32
				switch s {
				case "等待画面", "正在恢复画面":
					code = 1
				case "正在观看":
					code = 2
				case "对方暂停共享":
					code = 3
				}
				if rtc.Viewer(2, code) != 0 {
					report("观看窗口已关闭")
					return
				}
			}
			report(s)
		}
	}
	notify("正在连接")
	tick := time.NewTicker(60 * time.Millisecond)
	defer tick.Stop()
	start := time.Now()
	audioFailed := func(err error) error {
		o.Audio = false
		if o.AudioFailed == nil {
			return err
		}
		o.AudioFailed(err)
		return nil
	}
	var stats VideoStats
	var joined, frame, published, ready, hidden, subscribed, paused bool
	x, y := o.Source.W, o.Source.H
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case update := <-o.Updates:
			if !published || !ready {
				update.Done(errors.New("屏幕共享尚未就绪"))
				continue
			}
			tier := update.Tier
			changed, err := c.UpdateStream(ctx, o.Room, tier.Resolution, tier.FPS)
			if err != nil {
				update.Done(err)
				continue
			}
			next := o
			next.Resolution, next.FPS = tier.Resolution, tier.FPS
			stream.Rate = changed.Rate
			if changed.Medium != nil || changed.HEVC != nil {
				stream.Medium, stream.HEVC = changed.Medium, changed.HEVC
			}
			if err = configure(next, stream, x, y); err != nil {
				update.Done(err)
				return fmt.Errorf("应用共享画质失败: %w", err)
			}
			o = next
			update.Done(nil)
		case gain := <-volume:
			if rtc.Viewer(0, int32(gain)) != 0 {
				return errors.New("观看窗口不可用")
			}
			if rc := rtc.Gain(int32(gain), &raw); rc != 0 {
				return fmt.Errorf("调整观看音量失败 %d (%d)", rc, raw)
			}
		case <-tick.C:
			if !ready && !hidden && !paused && time.Since(start) > 25*time.Second {
				return errors.New(label + " 等待共享画面超时")
			}
			if remote == 0 && o.Audio && published {
				if rc := rtc.LoopError(); rc != 0 {
					if err := audioFailed(fmt.Errorf("共享声音中断 (%d)", rc)); err != nil {
						return err
					}
				}
			}
			var e rtc.Event
			for rtc.Poll(remote, &e) != 0 {
				if e.Kind == 26 {
					if joined && o.AudienceChanged != nil {
						o.AudienceChanged(viewers(remote, o.Liver, o.Room.Me))
					}
					continue
				}
				if e.Kind == 1 {
					if e.A < 0 {
						return fmt.Errorf("%s 连接失败 %d", label, e.A)
					}
					if e.A == 0 {
						joined = true
						if o.AudienceChanged != nil {
							o.AudienceChanged(viewers(remote, o.Liver, o.Room.Me))
						}
						if hidden && agora == 1 {
							if rc := rtc.PauseVideo(1, agora); rc != 0 {
								return fmt.Errorf("暂停视频订阅失败 %d", rc)
							}
						}
					}
					continue
				}
				if remote == 1 && e.Kind == 3 || remote == 0 && e.Kind == 4 {
					var fresh kook.Stream
					if remote == 1 {
						fresh, err = c.Stream(ctx, o.Room, o.Liver, 720, 30, "")
					} else {
						fresh, err = c.RefreshStream(ctx, o.Room, stream.Vendor)
					}
					if err != nil {
						return err
					}
					g, v, err := fresh.Credentials()
					if err != nil {
						return err
					}
					if v != agora || g.Token == "" {
						return errors.New("共享凭据续期失败")
					}
					token, err := windows.BytePtrFromString(g.Token)
					if err != nil {
						return err
					}
					if rc := rtc.Renew(remote, token, &raw); rc != 0 {
						return fmt.Errorf("续期失败 %d (%d)", rc, raw)
					}
					continue
				}
				if remote == 1 {
					switch e.Kind {
					case 2:
						subscribed = e.A == 1
						if subscribed && agora == 0 {
							if rc := rtc.Subscribe(&raw); rc != 0 {
								return fmt.Errorf("订阅失败 %d (%d)", rc, raw)
							}
							// 火山每次重新发布都会同时订阅音视频。
							if hidden {
								if rc := rtc.PauseVideo(1, agora); rc != 0 {
									return fmt.Errorf("暂停视频订阅失败 %d", rc)
								}
							}
						}
						if hidden {
							notify("仅收听声音")
						} else if paused {
							notify("对方暂停共享")
						} else if !ready || !subscribed {
							notify("等待画面")
						}
					case 4, 20, 29:
						switch e.Kind {
						case 4:
							stats.Width, stats.Height = e.B, e.C
						case 29:
							stats.Width, stats.Height = e.A, e.B
						case 20:
							stats.FPS = e.B
						}
						if o.VideoChanged != nil {
							o.VideoChanged(stats)
						}
						if !hidden && !paused && e.B > 0 {
							ready = true
							notify("正在观看")
						}
					case 6:
						return nil
					case 7:
						paused = e.A == 1
						if !hidden {
							if paused {
								notify("对方暂停共享")
							} else {
								start = time.Now()
								ready = false
								notify("正在恢复画面")
							}
						}
					case 22:
						if rc := rtc.Gain(e.A, &raw); rc != 0 {
							return fmt.Errorf("调整观看音量失败 %d (%d)", rc, raw)
						}
						o.VolumeChanged(int(e.A))
					case 23:
						return ErrRefresh
					case 24:
						o.VoiceControl("mic")
					case 31:
						o.ToggleZoom()
					case 30:
						o.ReturnToList()
					case 25:
						o.VoiceControl("deaf")
					case 21:
						if hidden != (e.A != 0) {
							if !joined || (agora == 0 && !subscribed) {
								hidden = e.A != 0
								start = time.Now()
								continue
							}
							if rc := rtc.PauseVideo(e.A, agora); rc != 0 {
								return fmt.Errorf("切换视频订阅失败 %d", rc)
							}
							hidden = e.A != 0
							if hidden {
								notify("仅收听声音")
							} else if paused {
								notify("对方暂停共享")
							} else {
								ready = false
								notify("正在恢复画面")
								start = time.Now()
							}
						}
					}
					continue
				}
				switch e.Kind {
				case 2, 3:
					oldW, oldH := size(o.Resolution, x, y)
					x, y = int(e.A), int(e.B)
					frame = true
					w, h := size(o.Resolution, x, y)
					if published && (o.Capture == 0 || w != oldW || h != oldH) {
						if err = configure(o, stream, x, y); err != nil {
							return err
						}
					}
				case 6:
					return fmt.Errorf("%s 推流错误 %d", label, e.A)
				case 7:
					if e.A == 3 {
						return fmt.Errorf("采集失败 %d", e.B)
					}
					if e.A == 1 && o.Capture == 0 && agora == 1 {
						frame = true
					}
				case 8:
					return errors.New("共享源已关闭")
				case 13:
					if err := audioFailed(fmt.Errorf("%s共享音轨创建失败 (%d)", label, e.A)); err != nil {
						return err
					}
				case 10:
					ready = true
					notify("正在共享")
				}
			}
			if remote == 0 && joined && frame && !published {
				if err = configure(o, stream, x, y); err != nil {
					return err
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if rc := rtc.Publish(&raw); rc != 0 {
					return fmt.Errorf("发布失败 %d (%d)", rc, raw)
				}
				published = true
				if o.Audio {
					var hwnd uint64
					if o.Source.Kind == 1 {
						hwnd = o.Source.ID
					}
					if rc := rtc.Loop(2-agora, hwnd); rc != 0 {
						if err := audioFailed(fmt.Errorf("共享声音采集失败 0x%08X", uint32(rc))); err != nil {
							return err
						}
					} else {
						defer rtc.Loop(0, 0)
					}
				}
				if o.Capture == 0 {
					ready = true
					notify("正在共享")
				}
			}
		}
	}
}

var previewMu sync.Mutex

func Previews(ctx context.Context, list []Source, kind int32, deliver func(int, *image.RGBA)) error {
	previewMu.Lock()
	defer previewMu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := rtc.SDK(0); err != nil {
		return err
	}
	if rc := rtc.PreviewOpen(); rc != 0 {
		return fmt.Errorf("启动共享预览失败 %d", rc)
	}
	defer rtc.PreviewClose()
	const maxW, maxH = 480, 270
	buf := make([]byte, maxW*maxH*4)
	for i, src := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if src.Kind != kind {
			continue
		}
		var w, h int32
		if rc := rtc.Thumbnail(kind, src.ID, maxW, maxH, &buf[0], &w, &h); rc != 0 || w <= 0 || w > maxW || h <= 0 || h > maxH {
			deliver(i, nil)
			continue
		}
		frame := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
		for j := 0; j < len(frame.Pix); j += 4 {
			frame.Pix[j], frame.Pix[j+1], frame.Pix[j+2], frame.Pix[j+3] = buf[j+2], buf[j+1], buf[j], 255
		}
		deliver(i, frame)
	}
	return nil
}
