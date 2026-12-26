package app

import (
	"cdapp-go/internal/kook"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
)

type conversation struct{ id, direct kook.ID }

type deliveryState int

const (
	waiting deliveryState = iota
	uploading
	sending
	failed
	uncertain
	verifying
)

type delivery struct {
	text, nonce string
	reply       kook.Message
	file        *pendingFile
	state       deliveryState
	failure     string
	progress    *ui.Signal[int]
}

func (a *state) activeOutbox(c *kook.Client, q *outbox) bool {
	ch := a.channel.Peek()
	return a.account.Peek() == c && a.room != nil && a.outgoing[conversation{ch.ID, ch.Direct}] == q
}

func (a *state) send() {
	ch := a.channel.Peek()
	if ch.ID == "" {
		return
	}
	if reason := a.sendBlock(ch); reason != "" {
		a.notice.Set(reason)
		return
	}
	q := a.outbox(ch)
	text, reply := a.draft.Peek(), a.reply.Peek()
	files := len(q.files) > 0
	if files && !a.canAttach(ch) {
		a.notice.Set("当前频道不允许上传附件")
		return
	}
	if strings.TrimSpace(text) != "" {
		q.pending = append(q.pending, &delivery{text: text, nonce: rand.Text(), reply: reply})
		reply = kook.Message{}
	} else if !files {
		return
	}
	if files {
		for _, f := range q.files {
			q.pending = append(q.pending, &delivery{file: f, nonce: f.nonce, reply: reply, progress: ui.NewSignal(0)})
			reply = kook.Message{}
		}
		q.files = nil
	}
	a.reply.Set(kook.Message{})

	a.draft.Set("")
	if a.returnLatest != nil && a.fragment.Peek() != nil {
		a.returnLatest()
	}
	q.changed()
	a.deliver(a.account.Peek(), ch, q)
}

func (q *outbox) discard(d *delivery) {
	q.pending = slices.DeleteFunc(q.pending, func(item *delivery) bool { return item == d })
	q.changed()
}

func (a *state) deliver(c *kook.Client, ch kook.Channel, q *outbox) {
	if q.busy || a.account.Peek() != c {
		return
	}
	for _, d := range q.pending {
		if d.state != waiting {
			continue
		}
		var reason string
		if ch.Type == 2 || a.channel.Peek().ID == ch.ID {
			reason = a.sendBlock(ch)
			if reason == "" && d.file != nil && !a.canAttach(ch) {
				reason = "当前频道不允许上传附件"
			}
		}
		if reason != "" {
			d.state, d.failure = failed, reason
			q.changed()
			continue
		}
		q.busy = true
		if f := d.file; f != nil && f.asset.URL == "" {
			ctx, cancel := context.WithCancel(context.Background())
			q.cancel = cancel
			d.state = uploading
			d.progress.Set(0)
			q.changed()
			async(context.Background(), func() (kook.Asset, error) {
				return c.Upload(ctx, f.local, func(n int) {
					mygo.RunOnMain(func() {
						if ctx.Err() == nil {
							d.progress.Set(n)
						}
					})
				})
			}, func(asset kook.Asset, err error) {
				stopped := ctx.Err() != nil
				cancel()
				q.cancel = nil
				q.busy = false
				if stopped {
					d.state, d.failure = failed, "已取消上传"
				} else if err != nil {
					d.state, d.failure = failed, err.Error()
				} else {
					f.asset = asset
					d.state = waiting
				}
				q.changed()
				a.deliver(c, ch, q)
			})
			return
		}
		d.state = sending
		q.changed()
		ctx := context.Background()
		async(ctx, func() (bool, error) {
			if d.file != nil {
				return true, c.SendAsset(ctx, ch, d.file.asset, d.reply.ID, d.nonce)
			}
			return true, c.Send(ctx, ch, d.text, d.reply.ID, d.nonce)
		}, func(_ bool, err error) {
			q.busy = false
			if err != nil {
				d.state = failed
				if errors.Is(err, kook.ErrDeliveryUnknown) {
					d.state = uncertain
				}
				d.failure = err.Error()
				q.changed()
			} else {
				q.discard(d)
				if a.activeOutbox(c, q) {
					a.refresh()
				}
			}
			a.deliver(c, ch, q)
		})
		return
	}
}

func (a *state) verifyDelivery(ch kook.Channel, q *outbox, d *delivery) {
	if ch.Type == 2 && !a.canReadVoice(ch) {
		a.notice.Set("请先加入原语音频道再核对消息")
		return
	}
	c, me := a.account.Peek(), a.me.Peek().ID
	before := a.messages.Peek()
	d.state = verifying
	q.changed()
	ctx := context.Background()
	async(ctx, func() ([]kook.Message, error) { return c.History(ctx, ch, "") }, func(list []kook.Message, err error) {
		d.state = uncertain
		if err != nil {
			d.failure = "核对失败 " + err.Error()
			q.changed()
			return
		}
		if a.activeOutbox(c, q) && a.messages.Peek() == before {
			a.mergeHistory(list)
		}
		for _, m := range list {
			if m.Nonce != "" && string(m.Nonce) == d.nonce && m.Author.ID == me {
				q.discard(d)
				return
			}
		}
		d.failure = "已刷新最近记录，未匹配到发送标识，请核对后再操作"
		q.changed()
	})
}

func (a *state) recoverDelivery(q *outbox, d *delivery) {
	if a.reply.Peek().ID != "" || d.file == nil && a.draft.Peek() != "" {
		a.notice.Set("请先处理当前草稿或回复")
		return
	}
	if d.file != nil {
		q.files = append(q.files, d.file)
	} else {
		a.draft.Set(d.text)
	}
	a.reply.Set(d.reply)
	q.discard(d)
}

func (a *state) deliveryTray(ch kook.Channel, q *outbox) {
	ui.Dynamic(func() {
		q.revision.Get()
		if len(q.pending) == 0 {
			return
		}
		ui.ScrollView().Style(s.MaxHeight(142), s.Margin(4, 12, 0, 12), s.Radius(8), s.Background(a.dockColor)).Children(func() {
			for _, d := range q.pending {
				ui.Row().Style(s.Height(44), s.PaddingX(10), s.Gap(8), s.Align(s.Center)).Children(func() {
					label := d.text
					if d.file != nil {
						label = d.file.local.Name() + "  " + fileSize(d.file.local.Size())
					} else {
						label = spoilers.ReplaceAllString(label, "[隐藏内容]")
					}
					ui.Column().Style(s.Width(0), s.Grow(1)).Children(func() {
						if d.reply.ID != "" {
							label = "回复 " + d.reply.Author.Name() + "　" + label
						}
						ui.Text(label).Style(s.MaxLines(1), s.Ellipsis("…"))
						if d.state == failed || d.state == uncertain {
							msg := "发送失败  " + d.failure
							if d.state == uncertain {
								msg = "未收到回执，请先核对"
								if strings.HasPrefix(d.failure, "核对失败") {
									msg = "核对失败，请稍后重试"
								} else if strings.HasPrefix(d.failure, "已刷新") {
									msg = "未匹配到发送标识，请检查最近消息"
								}
							}
							ui.Text(msg).Tooltip(d.failure).Style(s.MaxLines(1), s.Ellipsis("…"), s.TextColor(s.Palette.Danger), s.FontSize(12))
						}
					})
					action := func(label string, fn func()) { a.action(label, nil, fn).Style(s.Height(27)) }
					switch d.state {
					case waiting:
						note("排队中")
						action("取消", func() { q.discard(d) })
					case uploading:
						ui.Text(func() string { return fmt.Sprintf("上传中 %d%%", d.progress.Get()) })
						action("取消上传", func() { q.cancel() })
					case sending:
						note("正在发送")
					case verifying:
						note("正在核对")
					case failed, uncertain:
						remove := "删除"
						if d.state == uncertain {
							remove = "忽略"
							action("核对", func() { a.verifyDelivery(ch, q, d) })
						} else {
							action("重试", func() { d.state = waiting; d.failure = ""; q.changed(); a.deliver(a.account.Peek(), ch, q) })
						}
						action("取回编辑", func() { a.recoverDelivery(q, d) })
						action(remove, func() { q.discard(d) })
					}
				})
			}
		})
	})
}
