package app

import (
	"cdapp-go/internal/kook"
	"context"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

type messageEdit struct {
	text, failure *ui.Signal[string]
	saving        *ui.Signal[bool]
}

func (q *outbox) startEdit(m kook.Message) {
	if q.edits[m.ID] != nil {
		return
	}
	q.edits[m.ID] = &messageEdit{ui.NewSignal(m.Content), ui.NewSignal(""), ui.NewSignal(false)}
	q.changed()
}

func (a *state) editMessage(ch kook.Channel, m kook.Message, q *outbox) {
	e := q.edits[m.ID]
	closeEdit := func() { delete(q.edits, m.ID); q.changed() }
	cancel := func() {
		if !e.saving.Peek() {
			closeEdit()
		}
	}
	save := func() {
		text := e.text.Peek()
		if e.saving.Peek() || strings.TrimSpace(text) == "" {
			return
		}
		if reason := a.sendBlock(ch); reason != "" {
			e.failure.Set(reason)
			return
		}
		if text == m.Content {
			closeEdit()
			return
		}
		c := a.account.Peek()
		e.saving.Set(true)
		e.failure.Set("")
		ctx := context.Background()
		async(ctx, func() (bool, error) { return true, c.Modify(ctx, ch, m.ID, "update", text) }, func(_ bool, err error) {
			e.saving.Set(false)
			if err != nil {
				e.failure.Set("保存失败 " + err.Error())
				return
			}
			closeEdit()
			if a.activeOutbox(c, q) {
				a.applyMessageChange(m.ID, "update", text)
				a.refresh()
			}
		})
	}
	ui.TextArea(e.text).Lines(1, 6).OnTextKey(func(k ui.TextKey) bool {
		switch k.Key {
		case ui.KeyEscape:
			cancel()
			return true
		case ui.KeyEnter:
			if k.Mods&ui.Shift == 0 {
				save()
				return true
			}
		}
		return false
	}).Label("编辑消息").AutoFocus().Disabled(e.saving.Get).Style(s.Width(s.Fill), s.MinHeight(40), s.Background(a.dockColor), s.TextColor(white), s.Radius(6), s.Padding(8))
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Text(e.failure.Get).Style(s.Grow(1), s.Width(0), s.TextColor(s.Palette.Danger), s.MaxLines(2), s.FontSize(12))
		a.action("取消编辑", nil, cancel).Disabled(e.saving.Get).Style(s.Height(28))
		a.action("保存", nil, save).Disabled(func() bool { return e.saving.Get() || strings.TrimSpace(e.text.Get()) == "" }).Style(s.Height(28), s.Background(blue), s.TextColor(s.Hex("#FFFFFF")))
	})
}
