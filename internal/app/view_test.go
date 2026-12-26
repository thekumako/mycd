package app

import (
	"cdapp-go/internal/kook"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestMotionSetting(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	w := ui.NewTester(View, 1000, 650)
	if err := w.Click("设置"); err != nil {
		t.Fatal(err)
	}
	w.Advance(time.Second)
	if w.Checked("减少动效") {
		t.Fatal("首次启动应开启动画")
	}
	if err := w.Click("减少动效"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Close()
	w = ui.NewTester(View, 1000, 650)
	defer w.Close()
	if err := w.Click("设置"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if !w.Checked("减少动效") {
		t.Fatal("重启后设置未生效")
	}
}
func TestRoom(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	w := ui.NewTester(func() {
		a := newState()
		g := kook.Guild{ID: "1", Name: "服务器"}
		ch := kook.Channel{ID: "2", Type: 1, Name: "聊天"}
		a.account.Set(new(kook.Client))
		a.guilds.Set(&[]kook.Guild{g})
		a.guild.Set(g)
		a.channels.Set(&[]kook.Channel{ch})
		a.channel.Set(ch)
		a.messages.Set(&[]kook.Message{{Author: kook.User{Username: "用户"}, Type: 1, Content: "这是一条文字消息"}})
		a.render()
	}, 1000, 650)
	defer w.Close()
	w.Advance(time.Second)
	if !w.HasText("这是一条文字消息") {
		t.Fatal(w.Texts())
	}
	if err := w.Click("频道"); err != nil {
		t.Fatal(err)
	}
	w.Advance(time.Second)
	if !w.HasText("这是一条文字消息") {
		t.Fatal("收起频道栏后消息不可见")
	}
}
