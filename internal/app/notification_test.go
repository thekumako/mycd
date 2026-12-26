package app

import (
	"cdapp-go/internal/kook"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestNotificationHistory(t *testing.T) {
	var h notificationHistory
	current := kook.Channel{ID: "chat", Direct: "peer"}
	for _, tc := range []struct {
		n       kook.Notification
		viewing bool
		want    kook.Effect
	}{
		{kook.Notification{ID: "a", Author: "self"}, false, 0},
		{kook.Notification{ID: "b", Channel: "chat"}, true, 0},
		{kook.Notification{ID: "c", ChatUser: "peer"}, true, 0},
		{kook.Notification{ID: "d", Channel: "other", Mention: true}, true, kook.MentionNotice},
		{kook.Notification{ID: "d", Channel: "other", Mention: true}, false, 0},
		{kook.Notification{ID: "e", ChatUser: "peer"}, false, kook.MessageNotice},
		{kook.Notification{ID: "f", Gift: true}, false, 0},
	} {
		if got := h.effect(tc.n, "self", current, tc.viewing); got != tc.want {
			t.Fatalf("消息 %s 音效 %d", tc.n.ID, got)
		}
	}
}
func TestEffectSettings(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	cfg := ui.NewSignal(audioConfig{EffectVolume: 30})
	w := ui.NewTester(func() { a := newState(); a.audio = &audioPrefs{cfg: cfg}; a.effectSettings() }, 680, 800)
	defer w.Close()
	r, ok := w.Find("调整提示音音量")
	if !ok {
		t.Fatal("提示音音量滑块未显示")
	}
	w.Scroll(r.Center(), 0, -40)
	if cfg.Peek().EffectVolume != 35 {
		t.Fatal(cfg.Peek().EffectVolume)
	}
	if err := w.Click("麦克风静音"); err != nil {
		t.Fatal(err)
	}
	if cfg.Peek().enabled(kook.MicMute) || !cfg.Peek().enabled(kook.MicUnmute) {
		t.Fatal("关闭静音提示音影响了取消静音")
	}
}
