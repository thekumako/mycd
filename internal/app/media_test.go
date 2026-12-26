package app

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/share"
	"cdapp-go/internal/voice"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestPicker(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	w := ui.NewTester(func() {
		a = newState()
		g := kook.Guild{ID: "1", Name: "服务器"}
		ch := kook.Channel{ID: "2", Name: "游戏大厅", Type: 2}
		a.account.Set(new(kook.Client))
		a.guild.Set(g)
		a.guilds.Set(&[]kook.Guild{g})
		a.channels.Set(&[]kook.Channel{ch})
		a.media.name.Set(ch.Name)
		a.media.voice.Set(&voice.State{Me: "3", Status: "已连接", Volume: 100})
		a.media.sources.Set(&[]share.Source{{Kind: 2, Name: "显示器 1   2560 × 1440"}, {Kind: 1, Name: "游戏窗口"}})
		a.media.shareOpen.Set(true)
		a.render()
	}, 960, 610)
	defer w.Close()
	w.Advance(time.Second)
	for _, label := range []string{"分享系统声音", "窗口", "游戏窗口", "分享程序声音", "屏幕", "窗口", "分享程序声音", "下一步", "WGC H.265", "30", "60", "720p"} {
		if err := w.Click(label); err != nil {
			t.Fatal(err)
		}
		w.Advance(400 * time.Millisecond)
	}
	m := a.media
	if m.selected.Peek() != 1 || m.cap.Peek() != 2 || m.fps.Peek() != 60 || m.res.Peek() != 720 || !m.audio.Peek() || m.windowSound.Peek() {
		t.Fatal("窗口共享选项不一致")
	}
	if err := w.Click("关闭共享选择器"); err != nil {
		t.Fatal(err)
	}
	w.Advance(time.Second)
	if err := w.RightClick("开启麦克风"); err != nil {
		t.Fatal(err)
	}
	if a.media.voice.Get() == nil || a.media.shareOpen.Get() || w.HasText("开始共享") {
		t.Fatal("关闭选择器后语音控制显示异常")
	}
}

func TestLiveQuality(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var m *mediaUI
	w := ui.NewTester(func() {
		a := newState()
		m = a.media
		m.updates = make(chan share.Update, 1)
		m.send.status.Set("正在共享")
		m.shareOpen.Set(true)
		a.sharePicker()
	}, 900, 560)
	defer w.Close()
	w.Advance(time.Second)
	click := func(s string) {
		t.Helper()
		if err := w.Click(s); err != nil {
			t.Fatal(err)
		}
		w.Advance(time.Second)
	}
	if w.HasText("声网采集") || w.HasText("开始共享") {
		t.Fatal("共享中不应修改采集方式")
	}
	click("720p")
	click("30")
	click("取消")
	if m.shareOpen.Peek() || len(m.updates) != 0 || m.res.Peek() != 1080 || m.fps.Peek() != 60 {
		t.Fatal("取消后画质变更")
	}
	m.shareOpen.Set(true)
	w.Advance(time.Second)
	click("720p")
	click("应用")
	if len(m.updates) != 1 || !m.updateBusy.Peek() {
		t.Fatal("没有提交画质变更")
	}
	req := <-m.updates
	if req.Tier.Resolution != 720 || req.Tier.FPS != 60 || m.res.Peek() != 1080 {
		t.Fatal("提交的画质或当前显示的画质错误")
	}
}
