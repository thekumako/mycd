package app

import (
	"cdapp-go/internal/kook"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestOutboxAccessAndRecovery(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	w := ui.NewTester(func() { a = newState() }, 640, 400)
	defer w.Close()
	a.guild.Set(kook.Guild{ID: "guild"})
	a.me.Set(kook.User{ID: "self"})
	ch := kook.Channel{ID: "room", Type: 1}
	a.channel.Set(ch)
	q := a.outbox(ch)
	a.draft.Set("草稿")
	a.send()
	if a.draft.Peek() != "草稿" || len(q.pending) != 0 || a.canAttach(ch) {
		t.Fatal("只读频道不应提交草稿或允许附件")
	}
	ch.ChannelRules = &kook.ChannelRules{Users: []kook.PermissionRule{{UserID: "self", Allow: kook.ChannelView | kook.ChannelSend}}}
	a.channels.Set(&[]kook.Channel{ch})
	if a.sendBlock(ch) != "" || a.canAttach(ch) {
		t.Fatal("仅允许发文字")
	}
	dm := kook.Channel{ID: ch.ID, Direct: "peer"}
	if a.outbox(dm) == q || !a.canAttach(dm) {
		t.Fatal("私信与频道应独立")
	}
	dm.SystemChat = true
	if a.sendBlock(dm) == "" || a.canAttach(dm) {
		t.Fatal("系统会话不应允许回复")
	}
	d := &delivery{text: "未发送", reply: kook.Message{ID: "quote"}, state: failed}
	q.pending = append(q.pending, d)
	a.recoverDelivery(q, d)
	if a.draft.Peek() != "草稿" || len(q.pending) != 1 {
		t.Fatal("取回覆盖了已有草稿")
	}
	a.draft.Set("")
	a.recoverDelivery(q, d)
	if a.draft.Peek() != d.text || a.reply.Peek().ID != "quote" || len(q.pending) != 0 {
		t.Fatal("未恢复正文与引用")
	}
}
