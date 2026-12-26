package app

import (
	"cdapp-go/internal/kook"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestTimelineWhileReading(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	ch := kook.Channel{ID: "room", Type: 1}
	author := kook.User{ID: "peer", Username: "小张"}
	var messages []kook.Message
	for i := 1; i <= 36; i++ {
		messages = append(messages, kook.Message{ID: kook.ID(fmt.Sprint(i)), Type: 1, Time: int64(i) * 1000, Author: author, Content: fmt.Sprintf("对话%d", i)})
	}
	w := ui.NewTester(func() {
		a = newState()
		a.channel.Set(ch)
		a.messages.Set(&messages)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { a.chat(ch, ui.NewSignal("")) })
	}, 650, 400)
	defer w.Close()
	w.Advance(time.Second)
	if !w.HasText("对话36") {
		t.Fatal(w.Texts())
	}
	w.Scroll(ui.Point{X: 200, Y: 120}, 0, -360)
	w.Advance(time.Second)
	if !w.HasText("回到最新消息") {
		t.Fatal(w.Texts())
	}
	updated := append(messages, kook.Message{ID: "37", Type: 1, Time: 380000, Author: author, Content: "下一场"})
	a.messages.Set(&updated)
	w.Advance(time.Second)
	if err := w.Click("1 条新消息"); err != nil {
		t.Fatal(err)
	}
	w.Advance(time.Second)
	if !w.HasText("下一场") || !w.HasText("小张") || w.HasText("1 条新消息") {
		t.Fatal(w.Texts())
	}
}

func TestOverlappingHistory(t *testing.T) {
	old := []kook.Message{{ID: "1", Time: 1}, {ID: "2", Time: 2, Content: "旧内容"}, {ID: "3", Time: 3}}
	page := []kook.Message{{ID: "2", Time: 2, Content: "新内容"}, {ID: "4", Time: 4}}
	got := joinHistory(old, page)
	if len(got) != 4 || got[1].Content != "新内容" || got[2].ID != "3" || got[3].ID != "4" {
		t.Fatal(got)
	}
}
