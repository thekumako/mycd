package app

import (
	"cdapp-go/internal/kook"
	"context"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"io"
	"strings"
	"time"
)

func draftString(t richtext.Text) string {
	var b strings.Builder
	for _, r := range t.Runs(0, t.Len()) {
		if at := r.Attributes.Attachment; at != nil {
			b.WriteString(at.Name)
		} else {
			b.WriteString(r.Text)
		}
	}
	return strings.ReplaceAll(b.String(), string(richtext.LineSeparator), "\n")
}

func draftText(raw string, draw func(id, name string) func(*ui.Painter, ui.Rect)) richtext.Text {
	matches := customEmoji.FindAllStringSubmatchIndex(raw, -1)
	if len(matches) == 0 {
		return richtext.NewText(raw)
	}
	var runs []richtext.Run
	pos := 0
	for _, m := range matches {
		if m[0] > pos {
			runs = append(runs, richtext.Run{Text: raw[pos:m[0]]})
		}
		at := &richtext.Attachment{Name: raw[m[0]:m[1]], Width: 21, Height: 21, Draw: draw(raw[m[4]:m[5]], raw[m[2]:m[3]])}
		runs = append(runs, richtext.Run{Text: string(richtext.ObjectReplacement), Attributes: richtext.Attributes{Attachment: at}})
		pos = m[1]
	}
	if pos < len(raw) {
		runs = append(runs, richtext.Run{Text: raw[pos:]})
	}
	return richtext.TextOf(richtext.Paragraph{Runs: runs})
}

type draftImage struct {
	decodedPicture
	bitmap *ui.Bitmap
	next   time.Time
}

func (d *draftImage) advance(now time.Time) error {
	f, err := d.animation.Next()
	if errors.Is(err, io.EOF) {
		if err = d.animation.Rewind(); err != nil {
			return err
		}
		f, err = d.animation.Next()
	}
	if err != nil {
		return err
	}
	if d.bitmap == nil {
		d.bitmap = ui.NewBitmap(f.Image)
		d.still = d.bitmap
	} else {
		d.bitmap.Update(f.Image)
	}
	if f.Duration <= 0 {
		f.Duration = 100 * time.Millisecond
	}
	d.next = now.Add(f.Duration)
	return nil
}

func (a *state) composer(ch kook.Channel, label string) {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	images := map[string]*draftImage{}
	revision := ui.NewSignal(0)
	draw := func(id, name string) func(*ui.Painter, ui.Rect) {
		d := images[id]
		if d == nil {
			d = &draftImage{}
			images[id] = d
			async(ctx, func() (decodedPicture, error) {
				data, err := fetchPicture(ctx, kook.EmojiURL(id))
				if err != nil {
					return decodedPicture{}, err
				}
				return decodePicture(data, 48)
			}, func(pic decodedPicture, err error) {
				if err != nil {
					a.notice.Set(fmt.Sprintf("表情 %s 加载失败：%v", name, err))
					return
				}
				d.decodedPicture = pic
				revision.Set(revision.Peek() + 1)
			})
		}
		return func(p *ui.Painter, r ui.Rect) {
			if d.animation != nil && (d.bitmap == nil || !a.reduce.Peek()) {
				if now := p.Now(); !now.Before(d.next) {
					if err := d.advance(now); err != nil {
						d.animation = nil
						a.notice.Set(fmt.Sprintf("表情 %s 播放失败：%v", name, err))
					}
				}
				if !a.reduce.Peek() {
					p.RepaintNext()
				}
			}
			if d.still != nil {
				p.Image(d.still, r, ui.Contain)
				return
			}
			p.Text(p.ShapeText(name, s.Of(s.FontSize(10)), r.W), r.X, r.Y+3, soft)
		}
	}
	mirror := a.draft.Peek()
	doc := richtext.NewDocument(draftText(mirror, draw))
	height := ui.NewSignal(float32(24))
	resize := ui.OnFrame(func(f ui.Frame) bool {
		if h, ok := doc.ContentHeight(); ok {
			next := min(float32(144), max(24, h))
			if height.Peek() != next {
				height.Set(next)
				return true
			}
		}
		return false
	})
	syncDraft := func() {
		mirror = draftString(doc.Text())
		a.draft.Set(mirror)
		resize.Start()
	}
	ui.Watch(doc.Version, func(v, prev uint64) { syncDraft() })
	ui.Watch(a.draft.Get, func(raw, prev string) {
		if raw != mirror {
			mirror = raw
			if raw == "" {
				clear(images)
			}
			doc.SetText(draftText(raw, draw))
			resize.Start()
		}
	})
	command := func(cmd string) bool {
		clip := ui.Current().Clipboard()
		switch cmd {
		case "copy", "cut":
			x, y := doc.Selection()
			if x != y {
				clip.SetText(draftString(doc.Text().Slice(min(x, y), max(x, y))))
				if cmd == "cut" {
					doc.InsertText("")
				}
			}
		case "paste", "pasteAndMatchStyle":
			text := clip.Text()
			if !a.pasteAttachment(ch, text) && text != "" {
				doc.Insert(draftText(strings.ReplaceAll(text, "\r\n", "\n"), draw))
			}
		default:
			return false
		}
		return true
	}
	editor := richtext.EditorBase(doc, richtext.EditorOptions{
		Label: label, Placeholder: label, NoMarkdown: true, FontSize: 15, LineHeight: 1.45,
		Theme: &richtext.Theme{Text: white, Muted: soft}, SpansVersion: revision.Get,
		OnCommand: command, Menu: func(m *ui.Menu) {
			m.Item("剪切").OnClick(func() { command("cut") })
			m.Item("复制").OnClick(func() { command("copy") })
			m.Item("粘贴").OnClick(func() { command("paste") })
			m.Item("全选").OnClick(func() { doc.SetSelection(0, doc.Text().Len()) })
		},
		OnKey: func(key ui.Key, mods ui.Modifiers) bool {
			if mods&ui.Cmd != 0 {
				switch key {
				case ui.KeyC:
					return command("copy")
				case ui.KeyX:
					return command("cut")
				case ui.KeyV:
					return command("paste")
				case ui.KeyB, ui.KeyI, ui.KeyU, ui.KeyK:
					return true
				}
			}
			switch key {
			case ui.KeyEnter:
				if mods&ui.Shift == 0 {
					syncDraft()
					a.send()
					return true
				}
			case ui.KeyEscape:
				if a.reply.Peek().ID != "" {
					a.reply.Set(kook.Message{})
					return true
				}
			}
			return false
		},
	})
	editor.Style(s.Width(0), s.Grow(1), s.MinHeight(0), s.Height(height.Get), s.Background(s.Transparent))
	ui.Watch(func() kook.ID { return a.reply.Get().ID }, func(id, prev kook.ID) {
		if id != "" && id != prev {
			editor.Focus()
		}
	})
	size := editor.Size()
	ui.Watch(func() float32 { return size.Get().Width }, func(w, prev float32) { resize.Start() })
	open := ui.NewSignal(false)
	btn := tool("选择表情", smileIcon, open.Get, func() { toggle(open) }).Style(s.Size(28))
	a.emojiPicker(btn, open, ch, func(e kook.Emoji) { doc.Insert(draftText(e.Markup(), draw)); editor.Focus() })
}
