package app

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/voice"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestReadVisibility(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	var focus, end *ui.Signal[bool]
	var query *ui.Signal[string]
	var reads []kook.ID
	var finish func(error)
	ch := kook.Channel{ID: "room", Type: 1}
	w := ui.NewTester(func() {
		a = newState()
		a.channel.Set(ch)
		a.messages.Set(&[]kook.Message{{ID: "one", Time: 10}})
		a.unread.Set(&kook.UnreadList{"room": {Count: 1}})
		focus, end, query = ui.NewSignal(false), ui.NewSignal(true), ui.NewSignal("")
		a.readVisible(ch, query, end.Get, focus, func(m kook.Message, done func(error)) { reads = append(reads, m.ID); finish = done })
	}, 800, 600)
	defer w.Close()
	wait := func() { w.Frame(); w.Advance(time.Second) }
	wait()
	focus.Set(true)
	w.Frame()
	w.Advance(100 * time.Millisecond)
	end.Set(false)
	wait()
	query.Set("search")
	end.Set(true)
	wait()
	a.settings.Set(true)
	query.Set("")
	wait()
	if len(reads) != 0 {
		t.Fatalf("后台、搜索或阅读历史时误报已读 %v", reads)
	}
	a.settings.Set(false)
	wait()
	if len(reads) != 1 || reads[0] != "one" {
		t.Fatalf("没有标记可见消息 %v", reads)
	}
	a.messages.Set(&[]kook.Message{{ID: "two", Time: 20}})
	wait()
	if len(reads) != 1 {
		t.Fatal("重复请求")
	}
	finish(nil)
	wait()
	if len(reads) != 2 || reads[1] != "two" {
		t.Fatalf("漏掉了请求期间到达的消息 %v", reads)
	}
	finish(nil)
	wait()
	if len(reads) != 2 {
		t.Fatal("重复标记同一条消息")
	}
}

func TestVoiceTextAccess(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	ch := kook.Channel{ID: "voice", Type: 2, Name: "游戏"}
	w := ui.NewTester(func() {
		a = newState()
		a.guild.Set(kook.Guild{ID: "guild"})
		a.media.room = kook.Room{Channel: ch.ID, Guild: "guild"}
		a.media.voice.Set(&voice.State{Me: "me", Status: "已连接"})
		a.channel.Set(ch)
		a.messages.Set(&[]kook.Message{})
		a.chat(ch, ui.NewSignal(""))
	}, 900, 600)
	defer w.Close()
	if a.canReadVoice(ch) {
		t.Fatal("无查看权限")
	}
	a.media.access.Set(kook.ChannelView)
	w.Frame()
	if !a.canReadVoice(ch) || !w.HasText("没有在该频道发消息的权限") {
		t.Fatal("只读频道状态错误")
	}
	a.media.access.Set(kook.ChannelView | kook.ChannelSend)
	w.Frame()
	if w.HasText("没有在该频道发消息的权限") {
		t.Fatal("已授权发送，仍显示只读")
	}
	a.media.voice.Set(nil)
	if a.canReadVoice(ch) {
		t.Fatal("退出语音后仍可打开频道文字")
	}
	a.exitVoiceChat()
	if a.channel.Peek().ID != "" {
		t.Fatal("离开后未关闭语音频道文字")
	}
}
