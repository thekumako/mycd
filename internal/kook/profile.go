package kook

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

type Profile struct {
	User
	Number   ID `json:"identify_num"`
	Status   ID
	Desc     string
	JoinedAt int64  `json:"joined_at"`
	Member   *bool  `json:"is_member"`
	Duration string `json:"-"`
}

func (c *Client) Profile(ctx context.Context, id, g ID) (Profile, error) {
	var u Profile
	if id == "" || id == "." || id == ".." || strings.ContainsAny(string(id), "/?#%\\ \t\r\n") {
		return u, errors.New("用户 ID 无效")
	}
	args := url.Values{}
	if g != "" {
		args.Set("guild_id", string(g))
	}
	if err := c.call(ctx, "/api/v2/users/"+url.PathEscape(string(id))+"?"+args.Encode(), nil, &u); err != nil {
		return u, err
	}
	if u.ID != id {
		return u, errors.New("返回的用户资料 ID 不匹配")
	}
	args.Set("user_id", string(id))
	var panel struct {
		Desc     string
		Duration string `json:"joined_duration"`
		Game     GamePresence
		Avatar   string
		Number   ID `json:"identify_num"`
	}
	if err := c.call(ctx, "/api/v3/user/get-personal-panel?"+args.Encode(), nil, &panel); err != nil {
		return u, err
	}
	if strings.TrimSpace(panel.Desc) != "" {
		u.Desc = panel.Desc
	}
	u.Desc = strings.TrimSpace(u.Desc)
	u.Duration = strings.TrimSpace(panel.Duration)
	if u.JoinedAt > 0 && u.JoinedAt < 10000000000 {
		u.JoinedAt *= 1000
	}
	if u.Game.Hidden || panel.Game.Hidden {
		u.Game.Name = ""
	} else if u.Game.Name == "" {
		u.Game = panel.Game
	}
	if u.Number == "" {
		u.Number = panel.Number
	}
	if u.Avatar == "" {
		u.Avatar = panel.Avatar
	}
	return u, nil
}
