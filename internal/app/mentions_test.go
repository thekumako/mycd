package app

import (
	"cdapp-go/internal/kook"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
)

func TestMessageMentionAndSpoilers(t *testing.T) {
	if got := quotePreview(kook.Quote{Type: "9", Content: "前(spl)隐藏(spl)后"}); got != "前[隐藏内容]后" {
		t.Fatal(got)
	}
	t.Setenv("APPDATA", t.TempDir())
	w := ui.NewTester(func() {
		a := newState()
		u := kook.User{ID: "123", Username: "Mia"}
		a.members.Set(&[]kook.User{u})
		a.profiles[profileKey{user: u.ID}] = cachedProfile{time.Now(), kook.Profile{User: u, Desc: "测试资料"}}
		a.rich("(met)123(met) 你好 (spl)秘密一(spl) 之后 ||秘密二|| (met)all(met)")
	}, 680, 480)
	defer w.Close()
	check := func() string { w.Advance(time.Second); s := strings.Join(w.Texts(), " "); return s }
	if s := check(); strings.Contains(s, "秘密") || !strings.Contains(s, "你好") {
		t.Fatal("隐藏段落的初始状态错误")
	}
	w.ClickAt(ui.Point{X: 16, Y: 10})
	if !strings.Contains(check(), "测试资料") {
		t.Fatal("点击提及未打开资料卡")
	}
	w.Key(0, ui.KeyEscape)
	if strings.Contains(check(), "测试资料") {
		t.Fatal("资料卡未关闭")
	}
	w.ClickAt(ui.Point{X: 110, Y: 10})
	s := check()
	if !strings.Contains(s, "秘密一") || strings.Contains(s, "秘密二") {
		t.Fatal("应只展开第一段")
	}
}
