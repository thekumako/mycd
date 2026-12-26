package app

import (
	"cdapp-go/internal/kook"
	"encoding/json"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"net/url"
	"strings"
	"time"
)

type cardElement struct {
	Type, Content, Src, Title, Mode, Click, Theme, Color string
	Size, Value                                          json.RawMessage
	EndTime, Cols                                        json.Number
	Text                                                 *cardText
	Accessory                                            *cardElement
	Elements, Fields, Modules                            []cardElement
}
type cardText struct{ cardElement }

func (t *cardText) UnmarshalJSON(data []byte) error {
	if data[0] == '"' {
		t.Type = "plain-text"
		return json.Unmarshal(data, &t.Content)
	}
	return json.Unmarshal(data, &t.cardElement)
}

func parseCards(raw string) ([]cardElement, error) {
	var cards []cardElement
	if err := json.Unmarshal([]byte(raw), &cards); err != nil {
		return nil, err
	}
	if len(cards) == 0 {
		return nil, fmt.Errorf("卡片为空")
	}
	return cards[:min(10, len(cards))], nil
}

func (e cardElement) parts() []cardElement { return e.Modules[:min(50, len(e.Modules))] }

func (e cardElement) images() []string {
	var urls []string
	add := func(src string) {
		if mediaURL(src) {
			urls = append(urls, src)
		}
	}
	for _, m := range e.parts() {
		switch m.Type {
		case "image":
			add(m.Src)
		case "section":
			if m.Text != nil && m.Text.Type == "image" {
				add(m.Text.Src)
			}
			if m.Accessory != nil && m.Accessory.Type == "image" {
				add(m.Accessory.Src)
			}
		case "image-group", "container", "context":
			for _, v := range m.Elements {
				if v.Type == "image" {
					add(v.Src)
				}
			}
		}
	}
	return urls
}

func (e cardElement) tint() s.Color {
	hex := strings.TrimSpace(e.Color)
	if strings.HasPrefix(hex, "#") && (len(hex) == 4 || len(hex) == 7) {
		if c, err := s.ParseHex(hex); err == nil {
			return c
		}
	}
	switch strings.ToLower(e.Theme) {
	case "primary":
		return s.Hex("#5865F2")
	case "success":
		return s.Hex("#248046")
	case "danger":
		return s.Hex("#D83C3E")
	case "warning":
		return s.Hex("#DA9422")
	case "info":
		return s.Hex("#1677B7")
	default:
		return active
	}
}

func (e cardElement) link() string {
	if e.Click != "link" {
		return ""
	}
	var raw string
	if err := json.Unmarshal(e.Value, &raw); err != nil {
		return ""
	}
	return previewURL(raw)
}
func previewURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return u.String()
}

var cardExternal = glyph("M14 3h7v7 M21 3L10 14 M10 5H5a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5")

func cardSummary(raw string) string {
	cards, err := parseCards(raw)
	if err != nil {
		return "[卡片解析失败]"
	}
	first := ""
	set := func(prefix, text string) {
		if first == "" && strings.TrimSpace(text) != "" {
			first = prefix + " " + strings.TrimSpace(text)
		}
	}
	for _, c := range cards {
		for _, part := range c.parts() {
			switch part.Type {
			case "file":
				return shortCardText(strings.TrimSpace("[文件] " + part.Title))
			case "video":
				set("[视频]", part.Title)
			case "audio":
				set("[音频]", part.Title)
			case "header", "section":
				if part.Text != nil {
					set("[卡片消息]", part.Text.Content)
					for _, field := range part.Text.Fields {
						set("[卡片消息]", field.Content)
					}
				}
			case "context":
				for _, v := range part.Elements {
					set("[卡片消息]", v.Content)
				}
			}
		}
	}
	if first == "" {
		return "[卡片消息]"
	}
	return shortCardText(first)
}
func shortCardText(text string) string {
	runes := []rune(text)
	return string(runes[:min(len(runes), 200)])
}

func quotePreview(q kook.Quote) string {
	switch q.Type {
	case "9":
		return spoilers.ReplaceAllString(q.Content, "[隐藏内容]")
	case "10":
		return cardSummary(q.Content)
	case "4":
		if strings.HasPrefix(strings.TrimSpace(q.Content), "[") && json.Valid([]byte(q.Content)) {
			return cardSummary(q.Content)
		}
		return "[文件]"
	case "2":
		return "[图片]"
	case "3":
		return "[视频]"
	case "8":
		return "[语音]"
	}
	return q.Content
}

func (a *state) cardButton(e cardElement) {
	if e.Text == nil || e.Text.Content == "" {
		note("按钮缺少文字")
		return
	}
	link := e.link()
	tip := link
	if link == "" {
		tip = "暂不支持交互"
	}
	ui.Row().Label(e.Text.Content).Tooltip(tip).Disabled(func() bool { return link == "" }).OnClick(func() {
		ui.Current().OpenURLThen(link, func(err error) {
			if err != nil {
				a.notice.Set("打开卡片链接失败：" + err.Error())
			}
		})
	}).Style(s.Padding(7, 12), s.Radius(5), s.MaxWidth(s.Fill), s.Background(e.tint()), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Gap(5), s.Hover(s.Opacity(.85))).Children(func() {
		ui.Text(e.Text.Content).Style(s.MaxLines(1), s.Ellipsis("…"), s.FontWeight(s.Medium), s.FontSize(13))
		if link != "" {
			ui.Icon(cardExternal).Style(s.Size(14))
		}
	})
}

func countdownText(mode string, left int64) string {
	if left <= 0 {
		return "已结束"
	}
	d, h, m, sec := left/86400, left/3600%24, left/60%60, left%60
	switch mode {
	case "hour":
		return fmt.Sprintf("%02d:%02d:%02d", left/3600, m, sec)
	case "second":
		clock := fmt.Sprintf("%02d:%02d:%02d", h, m, sec)
		if d > 0 {
			return fmt.Sprintf("%d天 %s", d, clock)
		}
		return clock
	}
	if d > 0 {
		return fmt.Sprintf("%d天 %02d时 %02d分", d, h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%02d时 %02d分", h, m)
	}
	return fmt.Sprintf("%02d分 %02d秒", m, sec)
}

func cardCountdown(e cardElement) {
	end, err := e.EndTime.Int64()
	if err != nil || end <= 0 {
		note("倒计时结束时间无效")
		return
	}
	label := ui.NewSignal("")
	c := ui.Current()
	var cancel func()
	var tick func()
	tick = func() {
		left := end - time.Now().UnixMilli()
		label.Set(countdownText(e.Mode, left/1000))
		if left < 1000 {
			return
		}
		delay := time.Duration(left%1000+1) * time.Millisecond
		if e.Mode != "hour" && e.Mode != "second" && left > 3600000 {
			delay = time.Duration(left%60000+1) * time.Millisecond
		}
		cancel = c.After(delay, tick)
	}
	tick()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.Text(label.Get).Tooltip(time.UnixMilli(end).Local().Format("2006-01-02 15:04:05")).Style(s.FontWeight(s.Bold), s.FontSize(19))
}

func (a *state) cardField(e cardElement) {
	if e.Type == "kmarkdown" {
		a.rich(e.Content)
	} else {
		a.inline(e.Content, nil)
	}
}

func (a *state) cardSection(e cardElement, g *messageImages) {
	if e.Text != nil && e.Text.Type == "image" {
		a.photo(e.Text.Src, g, 420)
	}
	acc := func() {
		if e.Accessory == nil {
			return
		}
		switch e.Accessory.Type {
		case "button":
			a.cardButton(*e.Accessory)
		case "image":
			limit := float32(84)
			if string(e.Accessory.Size) == `"sm"` {
				limit = 48
			}
			a.photo(e.Accessory.Src, g, limit)
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		if e.Mode == "left" {
			acc()
		}
		ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(6)).Children(func() {
			if e.Text == nil || e.Text.Type == "image" {
				return
			}
			t := e.Text
			if t.Type != "paragraph" {
				a.cardField(t.cardElement)
				return
			}
			cols := int64(1)
			if t.Cols != "" {
				n, err := t.Cols.Int64()
				if err != nil {
					note("卡片列数无效")
					return
				}
				cols = min(3, max(1, n))
			}
			for i := 0; i < len(t.Fields); i += int(cols) {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for j := i; j < i+int(cols); j++ {
						ui.Column().Style(s.Width(0), s.Grow(1)).Children(func() {
							if j < len(t.Fields) {
								a.cardField(t.Fields[j])
							}
						})
					}
				})
			}
		})
		if e.Mode != "left" {
			acc()
		}
	})
}

func (a *state) cardPart(e cardElement, g *messageImages) {
	switch e.Type {
	case "header":
		if e.Text == nil {
			note("卡片缺少标题")
			return
		}
		if e.Text.Type == "kmarkdown" {
			a.rich(e.Text.Content)
		} else {
			title(e.Text.Content)
		}
	case "section":
		a.cardSection(e, g)
	case "image":
		a.photo(e.Src, g, 420)
	case "file", "video", "audio":
		var size int64
		if len(e.Size) > 0 {
			if err := json.Unmarshal(e.Size, &size); err != nil {
				note("附件大小无效")
			}
		}
		kind := map[string]string{"audio": "音频", "video": "视频", "file": "文件"}[e.Type]
		a.attachment(kook.Attachment{Name: e.Title, URL: e.Src, Size: size}, kind)
	case "divider":
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	case "countdown":
		cardCountdown(e)
	case "container":
		for _, img := range e.Elements {
			if img.Type == "image" {
				a.photo(img.Src, g, 420)
			}
		}
	case "context", "image-group", "action-group":
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			for _, v := range e.Elements {
				switch v.Type {
				case "image":
					w := float32(134)
					if len(e.Elements) == 2 || len(e.Elements) == 4 {
						w = 204
					} else if len(e.Elements) == 1 {
						w = 420
					}
					if e.Type == "context" {
						w = 22
					}
					a.photo(v.Src, g, w)
				case "button":
					a.cardButton(v)
				case "plain-text":
					note(v.Content)
				case "kmarkdown":
					a.rich(v.Content)
				}
			}
		})
	default:
		note("暂不支持的卡片模块 " + e.Type)
	}
}
func (a *state) card(raw string, g *messageImages) {
	cards, err := parseCards(raw)
	if err != nil {
		note("卡片解析失败：" + err.Error())
		return
	}
	for _, card := range cards {
		width := float32(450)
		if string(card.Size) == `"sm"` {
			width = 338
		}
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(width), s.Gap(10), s.Padding(14), s.Radius(7), s.BorderWidth(0, 0, 0, 4), s.BorderColor(card.tint()), s.Background(panel), s.Align(s.Start)).Children(func() {
			for _, m := range card.parts() {
				a.cardPart(m, g)
			}
			if len(card.Modules) > 50 {
				note("卡片内容过长，已截断")
			}
		})
	}
}
