package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
	"regexp"
	"strings"
	"time"
)

type messageEmbed struct {
	Type, Title, Description, URL, Pic, Image, Code string
	OriginURL                                       string `json:"origin_url"`
	Site                                            string `json:"site_name"`
	Color                                           string `json:"theme_color"`
	Duration                                        json.Number
	ExpireTime                                      json.Number
	Modules                                         []json.RawMessage
	Data                                            struct {
		Name, Icon, Type string
		Channel          string `json:"channel_name"`
		Online           *int   `json:"online_count"`
		Members          *int   `json:"members_count"`
	}
}

var inviteCode = regexp.MustCompile("^[A-Za-z0-9_-]{1,32}$")

func (a *state) embeds(raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		note("消息预览格式错误")
		return
	}
	for _, item := range items {
		var e messageEmbed
		if err := json.Unmarshal(item, &e); err != nil {
			note("消息预览解析失败")
			continue
		}
		switch e.Type {
		case "link", "bili-video":
			a.linkPreview(e)
		case "invite":
			a.invitePreview(e)
		case "card":
			for _, mod := range e.Modules {
				var invite messageEmbed
				if err := json.Unmarshal(mod, &invite); err != nil {
					note("邀请信息格式错误")
					continue
				}
				if invite.Type == "invite" {
					a.invitePreview(invite)
				}
			}
		}
	}
}

func (a *state) openPreview(link string) {
	ui.Current().OpenURLThen(link, func(err error) {
		if err != nil {
			a.notice.Set("打开链接失败：" + err.Error())
		}
	})
}

func (a *state) linkPreview(e messageEmbed) {
	bili := e.Type == "bili-video"
	if bili {
		e.URL = cmp.Or(e.URL, e.OriginURL)
		e.Site = "哔哩哔哩视频"
		e.Image = e.Pic
	}
	link := previewURL(e.URL)
	if link == "" || e.Site == "" && e.Title == "" && e.Description == "" {
		return
	}
	open := func() { a.openPreview(link) }
	ui.Row().Style(s.Width(s.Fill), s.MaxWidth(450), s.Gap(12), s.Align(s.Center), s.Padding(12), s.Radius(6), s.Background(panel), s.BorderWidth(0, 0, 0, 4), s.BorderColor(cardElement{Color: e.Color}.tint())).Children(func() {
		ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(5)).Children(func() {
			if e.Site != "" {
				ui.Text(e.Site).Style(s.TextColor(soft), s.FontSize(12), s.MaxLines(1), s.Ellipsis("…"))
			}
			ui.Text(cmp.Or(e.Title, link)).Role(ui.RoleButton).Tooltip(link).OnClick(open).Style(s.TextColor(blue), s.FontWeight(s.Bold), s.FontSize(16), s.MaxLines(2), s.Ellipsis("…"), s.Cursor(s.CursorPointer))
			if e.Description != "" {
				ui.Text(e.Description).Style(s.FontSize(13), s.MaxLines(3), s.Ellipsis("…"))
			}
			if bili {
				if e.Duration != "" {
					seconds, err := e.Duration.Float64()
					if err != nil || seconds < 0 || seconds > float64(math.MaxInt64/int64(time.Second)) {
						note("视频时长无效")
					} else if seconds > 0 {
						note(clipClock(time.Duration(math.Round(seconds)) * time.Second))
					}
				}
				if mediaURL(e.Image) {
					picture(e.Image, 820, func(img *ui.ImageElement, w, h float32) {
						img.Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(200), s.Radius(5), s.Cursor(s.CursorPointer)).Tooltip(link).OnClick(open)
					})
				}
			}
		})
		if !bili && mediaURL(e.Image) {
			picture(e.Image, 168, func(img *ui.ImageElement, w, h float32) {
				img.Fit(ui.Cover).Style(s.Size(84), s.Radius(5)).Tooltip(link).OnClick(open)
			})
		}
	})
}

func (a *state) invitePreview(e messageEmbed) {
	d := e.Data
	if d.Name == "" && e.Code == "" && d.Channel == "" {
		return
	}
	var expiry int64
	if e.ExpireTime != "" {
		n, err := e.ExpireTime.Int64()
		if err != nil || n < 0 {
			note("邀请过期时间无效")
			return
		}
		expiry = n
	}
	expired := ui.NewSignal(expiry > 0 && expiry <= time.Now().UnixMilli())
	if expiry > 0 && !expired.Peek() {
		ui.OnCleanup(ui.Current().After(time.Until(time.UnixMilli(expiry)), func() { expired.Set(true) }))
	}
	ui.Row().Style(s.Width(s.Fill), s.MaxWidth(450), s.Padding(12), s.Radius(6), s.Gap(10), s.Background(panel), s.Align(s.Center)).Children(func() {
		name := cmp.Or(d.Name, "服务器邀请")
		avatar(d.Icon, name, 44)
		ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(3)).Children(func() {
			if d.Name != "" {
				note("服务器邀请")
			}
			ui.Text(name).Style(s.FontWeight(s.Bold), s.MaxLines(1), s.Ellipsis("…"))
			if d.Channel != "" {
				ui.Text("#"+d.Channel).Style(s.MaxLines(1), s.Ellipsis("…"), s.TextColor(soft), s.FontSize(13))
			}
			ui.Dynamic(func() {
				if expired.Get() {
					note("已过期")
					return
				}
				var counts []string
				if d.Type == "voice" && (d.Online == nil || *d.Online == 0) && (d.Members == nil || *d.Members == 0) {
					return
				}
				if d.Online != nil && *d.Online >= 0 {
					counts = append(counts, fmt.Sprintf("%d 人在线", *d.Online))
				}
				if d.Members != nil && *d.Members >= 0 {
					counts = append(counts, fmt.Sprintf("%d 位成员", *d.Members))
				}
				if len(counts) > 0 {
					note(strings.Join(counts, "   "))
				}
			})
		})
		if inviteCode.MatchString(e.Code) {
			link := "https://kook.top/" + e.Code
			ui.Dynamic(func() {
				if expired.Get() {
					return
				}
				ui.PrimaryButton("查看邀请").Tooltip(link).OnClick(func() {
					if expiry > 0 && time.Now().UnixMilli() >= expiry {
						expired.Set(true)
						return
					}
					a.openPreview(link)
				})
			})
		}
	})
}
