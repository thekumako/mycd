package kook

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

type Hoist struct {
	ID   ID `json:"role_id"`
	Name string
}

func (h *Hoist) UnmarshalJSON(data []byte) error {
	if string(data) == "[]" || string(data) == "null" {
		return nil
	}
	type raw Hoist
	return json.Unmarshal(data, (*raw)(h))
}

type Quote struct {
	Type    json.Number
	RongID  ID `json:"rong_id"`
	MsgID   ID `json:"msg_id"`
	Content string
	Author  User
}
type Dialog struct {
	Code    ID
	Target  User   `json:"target_info"`
	Preview string `json:"last_msg_content"`
	Unread  int    `json:"unread_count"`
	Time    int64  `json:"latest_msg_time"`
	ReadAt  int64  `json:"last_read_time"`
}

func (c *Client) OpenDialog(ctx context.Context, id ID) (ID, error) {
	var d Dialog
	if err := c.call(ctx, "/api/v3/user-chat/create", map[string]ID{"target_id": id}, &d); err != nil {
		return "", err
	}
	if d.Code == "" {
		return "", fmt.Errorf("用户 %s 的私信会话缺少编号", id)
	}
	return d.Code, nil
}

type DialogPage struct {
	Items []Dialog
	Meta  struct {
		Total int `json:"page_total"`
	}
}

func (c *Client) Dialogs(ctx context.Context, page int) (DialogPage, error) {
	var p DialogPage
	if err := c.call(ctx, fmt.Sprintf("/api/v3/user-chat/list?page=%d&page_size=50", page), nil, &p); err != nil {
		return p, err
	}
	if p.Items == nil {
		return p, fmt.Errorf("私信列表第 %d 页缺少 items", page)
	}
	for _, d := range p.Items {
		if d.Code == "" || d.Target.ID == "" {
			return p, fmt.Errorf("私信列表第 %d 页缺少会话或用户编号", page)
		}
	}
	return p, nil
}
func (c *Client) Me(ctx context.Context) (User, error) {
	var u User
	err := c.call(ctx, "/api/v3/user/me", nil, &u)
	return u, err
}
func (c *Client) directHistory(ctx context.Context, code, before ID) ([]Message, error) {
	q := url.Values{"chat_code": {string(code)}, "page_size": {"50"}}
	if before != "" {
		q.Set("msg_id", string(before))
		q.Set("flag", "before")
	}
	var p struct{ Items []Message }
	err := c.call(ctx, "/api/v3/direct-message/list?"+q.Encode(), nil, &p)
	sort.SliceStable(p.Items, func(i, j int) bool { return p.Items[i].Time < p.Items[j].Time })
	return p.Items, err
}
func (ch Channel) api() string {
	if ch.Direct != "" {
		return "/api/v3/direct-message/"
	}
	return "/api/v3/message/"
}
func (c *Client) Modify(ctx context.Context, ch Channel, id ID, action, value string) error {
	b := map[string]any{"msg_id": id}
	switch action {
	case "delete":
		path := "/api/v2/messages/0/"
		if ch.Direct != "" {
			path = "/api/v2/user-chats/message/"
		}
		return c.call(ctx, "DELETE "+path+url.PathEscape(string(id)), nil, nil)
	case "update":
		b["content"] = value
	case "add-reaction", "delete-reaction":
		if strings.Count(value, "/") == 2 {
			path := "/api/v2/messages/reaction"
			if ch.Direct != "" {
				path = "/api/v2/user-chats/reaction"
			}
			method := http.MethodPost
			if action == "delete-reaction" {
				method = http.MethodDelete
			}
			return c.request(ctx, method, path, map[string]string{"id": string(id), "emoji": value}, nil, "")
		}
		b["emoji"] = value
	default:
		return fmt.Errorf("未知消息操作 %q", action)
	}
	return c.call(ctx, ch.api()+action, b, nil)
}

type Folder struct {
	ID     ID     `json:"id"`
	Name   string `json:"name"`
	Color  *int   `json:"color"`
	Guilds []ID   `json:"guild_ids"`
}

func (c *Client) SaveFolders(ctx context.Context, items []Folder, settings bool) error {
	if len(items) == 0 {
		return fmt.Errorf("服务器列表为空")
	}
	seen := map[ID]bool{}
	for _, f := range items {
		if len(f.Guilds) == 0 || f.ID == "" && len(f.Guilds) != 1 || len([]rune(f.Name)) > 32 || f.Color != nil && (*f.Color < 0 || *f.Color > 0xffffff) {
			return fmt.Errorf("服务器文件夹 %s 的数据无效", f.ID)
		}
		for _, id := range f.Guilds {
			if id == "" || seen[id] {
				return fmt.Errorf("服务器列表有空白或重复项 %s", id)
			}
			seen[id] = true
		}
	}
	body := map[string]any{"folders": items}
	if !settings {
		body["type"] = 0
	}
	return c.call(ctx, "/api/v3/guild/sort", body, nil)
}

func (c *Client) Folders(ctx context.Context) ([]Folder, error) {
	var page struct{ Items []Folder }
	err := c.call(ctx, "/api/v3/guild/folders?page_size=1024", nil, &page)
	if err == nil && page.Items == nil {
		err = fmt.Errorf("服务器文件夹响应缺少 items")
	}
	return page.Items, err
}

type Role struct {
	Permissions VoiceAccess
	ID          ID `json:"role_id"`
	Name        string
	Position    int
	Hoist       Flag
	Color       int
}

type GuildView struct {
	access   voiceRoles
	Owner    ID
	Roles    []Role
	Channels []Channel
}

func (c *Client) GuildView(ctx context.Context, g ID) (GuildView, error) {
	var info struct {
		Owner ID `json:"user_id"`
		voiceRoles
		Channels []struct {
			Channel
			Children []Channel `json:"channels"`
		}
	}
	if err := c.call(ctx, "/api/v2/guild/view?id="+url.QueryEscape(string(g)), nil, &info); err != nil {
		return GuildView{}, err
	}
	sort.SliceStable(info.Roles, func(i, j int) bool { return info.Roles[i].Position < info.Roles[j].Position })
	view := GuildView{Roles: info.Roles, Owner: info.Owner, access: info.voiceRoles}
	seen := map[ID]bool{}
	add := func(ch Channel) {
		if ch.ID == "" || seen[ch.ID] {
			return
		}
		seen[ch.ID] = true
		if ch.Type == 0 {
			ch.Category = true
		}
		view.Channels = append(view.Channels, ch)
	}
	for _, row := range info.Channels {
		add(row.Channel)
		for _, child := range row.Children {
			if child.Parent == "" {
				child.Parent = row.ID
			}
			add(child)
		}
	}
	if len(view.Channels) == 0 {
		var err error
		view.Channels, err = c.Channels(ctx, g)
		return view, err
	}
	return view, nil
}
