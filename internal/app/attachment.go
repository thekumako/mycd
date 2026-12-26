package app

import (
	"cdapp-go/internal/kook"
	"context"
	"crypto/rand"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

type pendingFile struct {
	local kook.LocalFile
	asset kook.Asset
	nonce string
}

type outbox struct {
	files    []*pendingFile
	revision *ui.Signal[int]
	draft    string
	reply    kook.Message
	edits    map[kook.ID]*messageEdit
	pending  []*delivery
	busy     bool
	cancel   context.CancelFunc
}

func (a *state) outbox(ch kook.Channel) *outbox {
	key := conversation{ch.ID, ch.Direct}
	q := a.outgoing[key]
	if q == nil {
		q = &outbox{revision: ui.NewSignal(0), edits: make(map[kook.ID]*messageEdit)}
		a.outgoing[key] = q
	}
	return q
}

func (q *outbox) changed()       { q.revision.Set(q.revision.Peek() + 1) }
func (q *outbox) hasFiles() bool { q.revision.Get(); return len(q.files) > 0 }

func (a *state) sendBlock(ch kook.Channel) string {
	if ch.ID == "" {
		return "请先选择会话"
	}
	if ch.Direct != "" {
		if ch.SystemChat {
			return "系统会话不能回复"
		}
		return ""
	}
	if ch.Type == 2 && !a.canReadVoice(ch) {
		return "请先加入该语音频道"
	}
	if ch.Type == 2 || a.guild.Get().ID != "" {
		const need = kook.ChannelView | kook.ChannelSend
		if a.messageAccess(ch)&need != need {
			return "没有在该频道发消息的权限"
		}
	}
	return ""
}

func (a *state) canAttach(ch kook.Channel) bool {
	if a.sendBlock(ch) != "" {
		return false
	}
	return ch.Direct != "" || ch.Type == 1 && a.guild.Get().ID == "" || a.messageAccess(ch)&kook.ChannelUpload != 0
}

func (a *state) pasteAttachment(ch kook.Channel, text string) bool {
	if text != "" {
		return false
	}
	data := ui.Current().Clipboard().Data(transfer.FileList, transfer.PNG)
	format, ok := data.Preferred(transfer.FileList, transfer.PNG)
	if !ok {
		return false
	}
	if format == transfer.FileList {
		paths, err := data.Files()
		if err != nil {
			a.notice.Set("读取剪贴板文件失败 " + err.Error())
			return true
		}
		a.stageFiles(ch, paths)
		return true
	}
	q := a.stageQueue(ch)
	if q == nil {
		return true
	}
	b, err := data.Read(transfer.PNG)
	if err != nil {
		a.notice.Set("读取截图失败 " + err.Error())
		return true
	}
	f, err := kook.ClipboardPNG(b)
	if err != nil {
		a.notice.Set(err.Error())
		return true
	}
	q.files = append(q.files, &pendingFile{local: f, nonce: rand.Text()})
	q.changed()
	return true
}

func (a *state) stageQueue(ch kook.Channel) *outbox {
	if !a.canAttach(ch) {
		a.notice.Set("当前不能添加附件")
		return nil
	}
	return a.outbox(ch)
}

func (a *state) stageFiles(ch kook.Channel, paths []string) {
	q := a.stageQueue(ch)
	if q == nil {
		return
	}
	var errs []string
	for _, p := range paths {
		f, err := kook.PickFile(p)
		if err != nil {
			errs = append(errs, filepath.Base(p)+"  "+err.Error())
			continue
		}
		q.files = append(q.files, &pendingFile{local: f, nonce: rand.Text()})
	}
	q.changed()
	if len(errs) > 0 {
		a.notice.Set(strings.Join(errs, "，"))
	}
}

func (a *state) chooseFiles(ch kook.Channel) {
	win := a.window()
	async(a.room, func() ([]string, error) {
		return mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择附件", Multiple: true})
	}, func(paths []string, err error) {
		if err != nil {
			a.notice.Set("打开文件选择器失败 " + err.Error())
			return
		}
		if len(paths) > 0 {
			a.stageFiles(ch, paths)
		}
	})
}

func fileSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func (a *state) attachmentTray(q *outbox) {
	ui.Dynamic(func() {
		if !q.hasFiles() {
			return
		}
		ui.ScrollView().Style(s.MaxHeight(132), s.Margin(4, 12, 0, 12), s.Radius(8), s.Background(a.dockColor)).Children(func() {
			for i, f := range q.files {
				ui.Row().Style(s.Height(42), s.PaddingX(10), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(fileIcon).Style(s.Size(18), s.TextColor(soft))
					ui.Text(f.local.Name()).Style(s.Grow(1), s.Width(0), s.MaxLines(1), s.Ellipsis("…"))
					note(fileSize(f.local.Size()))
					tool("移除 "+f.local.Name(), closeIcon, nil, func() {
						q.files = slices.Delete(q.files, i, i+1)
						q.changed()
					}).Style(s.Size(24))
				})
			}
		})
	})
}

var fileIcon = glyph("M5 3h9l5 5v13H5z M14 3v6h5 M8 13h8 M8 17h5")
var openAsset = glyph("M12 3v12 M7 10l5 5 5-5 M4 16v5h16v-5")
var copyAsset = glyph("M9 9h12v12H9z M5 15H3V3h12v2")

func (a *state) openAssetURL(raw string) {
	ui.Current().OpenURLThen(raw, func(err error) {
		if err != nil {
			a.notice.Set("打开附件失败 " + err.Error())
		}
	})
}
func (a *state) attachment(file kook.Attachment, kind string) {
	u, err := url.Parse(file.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		note("附件地址无效")
		return
	}
	name := file.Name
	if name == "" {
		name = path.Base(u.Path)
	}
	if kind != "文件" {
		a.playable(file.URL, name, kind)
		return
	}
	icon, label := fileIcon, "在浏览器中下载"
	if file.Size > 0 {
		kind += "  " + fileSize(file.Size)
	}
	ui.Row().Style(s.Height(62), s.MaxWidth(360), s.Gap(8), s.Align(s.Center), s.PaddingX(10), s.Background(panel), s.Radius(7)).Children(func() {
		ui.Icon(icon).Style(s.Size(24), s.TextColor(soft))
		ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(3)).Children(func() {
			ui.Text(name).Style(s.MaxLines(1), s.Ellipsis("…")).Tooltip(name)
			note(kind)
		})
		tool("复制附件链接", copyAsset, nil, func() { ui.Current().Clipboard().SetText(file.URL) }).Style(s.Size(26))
		tool(label, openAsset, nil, func() { a.openAssetURL(file.URL) }).Tooltip(label + "  " + u.Hostname()).Style(s.Size(26))
	})
}
