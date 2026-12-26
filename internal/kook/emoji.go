package kook

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type Emoji struct {
	ID    string
	Name  string
	Guild ID
}

type EmojiGroup struct {
	Unlisted bool
	Guild    ID
	Name     string
	Items    []Emoji
}

var emojiPath = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}(/[A-Za-z0-9_-]{1,64}){1,2}$`)

func EmojiURL(id string) string {
	if !emojiPath.MatchString(id) {
		return ""
	}
	return "https://img.kookapp.cn/emojis/" + id + ".png"
}

func (e Emoji) Markup() string {
	if !emojiPath.MatchString(e.ID) {
		return e.ID
	}
	name := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("()[]", r) {
			return -1
		}
		return r
	}, e.Name)
	runes := []rune(strings.TrimSpace(name))
	name = string(runes[:min(32, len(runes))])
	if name == "" {
		name = "表情"
	}
	return "(emj)" + name + "(emj)[" + e.ID + "]"
}

func (c *Client) Emojis(ctx context.Context) ([]EmojiGroup, error) {
	var guilds []struct {
		ID     ID `json:"target_id"`
		Name   string
		Emojis []struct{ ID, Name string }
	}
	var personal struct {
		Items []struct {
			From int
			All  []struct {
				Code, Name string
				Status     int
			} `json:"all_emojis"`
		}
	}
	var joined []struct {
		ID ID `json:"target_id"`
	}
	done := make(chan error, 3)
	fetch := func(title, path string, dst any) {
		if err := c.call(ctx, path, nil, dst); err != nil {
			done <- fmt.Errorf("%s: %w", title, err)
			return
		}
		done <- nil
	}
	go fetch("服务器表情", "/api/v3/vip-expression/get-all-emojis", &guilds)
	go fetch("个人表情", "/api/v3/user-emoji/all", &personal)
	go fetch("已添加的表情组", "/api/v3/vip-expression/join-list", &joined)
	err := errors.Join(<-done, <-done, <-done)
	if personal.Items == nil && err == nil {
		err = errors.New("个人表情缺少 items")
	}
	personalGroup := EmojiGroup{Name: "个人表情"}
	seen := map[string]bool{}
	for _, g := range personal.Items {
		if g.From != 1 {
			continue
		}
		for _, e := range g.All {
			if e.Status != 0 || seen[e.Code] || !emojiPath.MatchString(e.Code) {
				continue
			}
			seen[e.Code] = true
			personalGroup.Items = append(personalGroup.Items, Emoji{ID: e.Code, Name: e.Name})
		}
	}
	out := []EmojiGroup{personalGroup}
	byID := map[ID]EmojiGroup{}
	for _, g := range guilds {
		group := EmojiGroup{Guild: g.ID, Name: g.Name}
		for _, e := range g.Emojis {
			if !strings.HasPrefix(e.ID, string(g.ID)+"/") || seen[e.ID] || !emojiPath.MatchString(e.ID) {
				continue
			}
			seen[e.ID] = true
			group.Items = append(group.Items, Emoji{ID: e.ID, Name: e.Name, Guild: g.ID})
		}
		if len(group.Items) > 0 {
			byID[g.ID] = group
		}
	}
	for _, item := range joined {
		if g, ok := byID[item.ID]; ok {
			out = append(out, g)
			delete(byID, item.ID)
		}
	}
	for _, g := range guilds {
		if group, ok := byID[g.ID]; ok {
			group.Unlisted = joined != nil
			out = append(out, group)
			delete(byID, g.ID)
		}
	}
	return out, err
}
