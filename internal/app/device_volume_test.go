package app

import (
	"cdapp-go/internal/voice"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestDeviceVolumeSync(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	var settings *ui.Signal[float64]
	w := ui.NewTester(func() {
		a = newState()
		a.audio = &audioPrefs{cfg: ui.NewSignal(audioConfig{Output: 103, Gain: 86})}
		a.media.voice.Set(&voice.State{Status: "已连接"})
		a.media.commands = make(chan voice.Command, 8)
		ui.Column().Children(func() {
			volumeSlider(a.deviceVolume(0), 200, "输出设备音量")
			settings = a.deviceVolume(0)
			volumeSlider(settings, 200, "语音输出音量")
			volumeSlider(a.deviceVolume(1), 200, "麦克风输入音量")
		})
	}, 400, 200)
	defer w.Close()
	r, ok := w.Find("输出设备音量")
	if !ok || len(a.media.commands) != 0 {
		t.Fatal("打开设备面板不应发送音量命令")
	}
	w.Scroll(r.Center(), 0, -40)
	if settings.Peek() != 105 || len(a.media.commands) != 1 {
		t.Fatalf("滚轮操作后音量 %v，命令数 %d", settings.Peek(), len(a.media.commands))
	}
	if cmd := <-a.media.commands; cmd.Kind != "volume" || cmd.Value != 105 {
		t.Fatal(cmd)
	}
	w.SendScroll(r.Center(), ui.ScrollEvent{DY: 40, Mods: ui.Ctrl})
	if settings.Peek() != 105 || len(a.media.commands) != 0 {
		t.Fatal("Ctrl 滚轮不应改变音量")
	}
	a.changeVolume(0, 199)
	w.Frame()
	w.Scroll(r.Center(), 0, -40)
	w.Scroll(r.Center(), 0, -40)
	if settings.Peek() != 200 || a.audio.cfg.Peek().Gain != 86 || len(a.media.commands) != 2 {
		t.Fatalf("输出上限 %v，命令数 %d", settings.Peek(), len(a.media.commands))
	}
}
