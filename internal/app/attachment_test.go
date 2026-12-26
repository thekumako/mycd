package app

import (
	"bytes"
	"cdapp-go/internal/kook"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAttachmentTray(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	p := filepath.Join(dir, "文档.txt")
	if err := os.WriteFile(p, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	var a *state
	room := kook.Channel{ID: "a", Name: "文字频道", Type: 1}
	dm := kook.Channel{ID: "b", Direct: "user", Type: 1}
	w := ui.NewTester(func() {
		a = newState()
		a.channel.Set(room)
		a.messages.Set(&[]kook.Message{{ID: "1", Type: 4, File: kook.Attachment{Name: "资料.zip", URL: "https://x.test/data.zip", Size: 4096}}})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Dynamic(func() { a.chat(a.channel.Get(), ui.NewSignal("")) })
		})
	}, 800, 600)
	defer w.Close()
	w.Advance(time.Second)
	if !w.HasText("资料.zip") {
		t.Fatal("文件未显示")
	}
	if err := w.Click("复制附件链接"); err != nil {
		t.Fatal(err)
	}
	if w.Clipboard() != "https://x.test/data.zip" {
		t.Fatal("复制失败")
	}
	if !w.DropFiles(ui.Point{X: 320, Y: 558}, p) {
		t.Fatal("输入框未接收拖入文件")
	}
	w.Advance(time.Second)
	if !w.HasText("文档.txt") || len(a.outbox(room).files) != 1 || a.outbox(room).busy {
		t.Fatal("附件未暂存或提前上传")
	}
	a.channel.Set(dm)
	w.Advance(time.Second)
	if w.HasText("文档.txt") || len(a.outbox(dm).files) != 0 {
		t.Fatal("附件跨会话泄漏")
	}
	a.channel.Set(room)
	w.Advance(time.Second)
	if err := w.Click("移除 文档.txt"); err != nil {
		t.Fatal(err)
	}
	w.Advance(time.Second)
	if len(a.outbox(room).files) != 0 {
		t.Fatal("附件未移除")
	}
	w.ClickAt(ui.Point{X: 315, Y: 558})
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	w.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, buf.Bytes()))))
	w.Key(ui.Cmd, ui.KeyV)
	w.Advance(time.Second)
	if !w.HasText("截图.png") || len(a.outbox(room).files) != 1 {
		t.Fatal("未暂存粘贴的截图")
	}
	w.SetClipboard("普通文本")
	w.Key(ui.Cmd, ui.KeyV)
	w.Advance(time.Second)
	if a.draft.Peek() != "普通文本" || len(a.outbox(room).files) != 1 {
		t.Fatal("文字粘贴错误")
	}
	d, err := transfer.FileData(p)
	if err != nil {
		t.Fatal(err)
	}
	w.SetClipboardData(d)
	w.Key(ui.Cmd, ui.KeyV)
	w.Advance(time.Second)
	if len(a.outbox(room).files) != 2 {
		t.Fatal("未暂存剪贴板文件")
	}
}
