package app

import (
	"cdapp-go/internal/kook"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestAccountLogout(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	var stopped, restarted bool
	w := ui.NewTester(func() {
		a = newState()
		a.loginCancel = func() { stopped = true }
		a.account.Set(new(kook.Client))
		a.me.Set(kook.User{ID: "11", Username: "小周"})
		a.settings.Set(true)
		a.section.Set("我的账号")
		a.settingsPage()
	}, 900, 560)
	defer w.Close()
	w.Advance(time.Second)
	if !w.HasText("KOOK ID 11") {
		t.Fatal(w.Texts())
	}
	click := func(label string) {
		t.Helper()
		if err := w.Click(label); err != nil {
			t.Fatal(err, w.Texts())
		}
		w.Advance(time.Second)
	}
	click("退出登录")
	click("取消")
	if stopped || w.HasText("确认退出登录") {
		t.Fatal("取消退出失败")
	}
	q := a.outbox(kook.Channel{ID: "room"})
	q.pending = []*delivery{{state: uncertain}}
	click("退出登录")
	click("确认退出登录")
	if !w.HasText("请先处理待发消息再退出登录") || stopped {
		t.Fatal(w.Texts())
	}
	q.pending = nil
	if err := a.logout(func() { restarted = true }); err != nil {
		t.Fatal(err)
	}
	if !stopped || !restarted {
		t.Fatal("未停止会话或重启")
	}
	if enabled, err := automaticLogin(); err != nil || enabled {
		t.Fatal(enabled, err)
	}
	next := ui.NewTester(func() { b := newState(); b.startLogin(); b.render() }, 900, 560)
	defer next.Close()
	next.Advance(time.Second)
	if !next.HasText("使用 cdapp 账号并自动登录") || !next.HasText("扫码登录") {
		t.Fatal(next.Texts())
	}
}
