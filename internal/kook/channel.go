package kook

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

func (ch Channel) Restricted() bool {
	if bool(ch.Private || ch.Locked) || ch.ViewDenied {
		return true
	}
	if ch.ChannelRules == nil {
		return false
	}
	mask := ChannelView
	if ch.Type == 2 {
		mask |= VoiceConnect
	}
	for _, r := range ch.Roles {
		if r.Role == "0" && r.Deny&mask != 0 {
			return true
		}
	}
	return false
}

func (v GuildView) ChannelPermissions(me ID, ch Channel) VoiceAccess {
	var rules ChannelRules
	if ch.ChannelRules != nil {
		rules = *ch.ChannelRules
	}
	p := v.Permissions(me, rules)
	if ch.ViewDenied {
		p &^= ChannelView
	}
	return p
}

func (v GuildView) CanManage(me ID, ch Channel) bool {
	return v.ChannelPermissions(me, ch)&ManageChannels != 0
}

func (c *Client) SaveChannel(ctx context.Context, guild ID, old, ch Channel) (Channel, error) {
	return c.saveChannel(ctx, guild, old, ch, nil)
}
func (c *Client) saveChannel(ctx context.Context, guild ID, old, ch Channel, password *string) (Channel, error) {
	ch.Name = strings.TrimSpace(ch.Name)
	if ch.Name == "" || utf8.RuneCountInString(ch.Name) > 100 {
		return Channel{}, errors.New("名称须为 1 至 100 个字符")
	}
	body := map[string]any{}
	path, method := "/api/v2/channels", http.MethodPost
	if old.ID == "" {
		body["guild_id"] = guild
		if ch.Category {
			body["is_category"] = 1
		} else {
			body["is_category"] = 0
			body["type"] = ch.Type
			if ch.Parent != "" && ch.Parent != "0" {
				body["parent_id"] = ch.Parent
			}
		}
	} else {
		path += "/" + url.PathEscape(string(old.ID))
		method = http.MethodPatch
	}
	if ch.Name != old.Name {
		body["name"] = ch.Name
		if bool(ch.Category) && old.ID != "" {
			body["is_category"] = 1
		}
	}
	if !ch.Category && ch.Type == 2 && ch.Limit != old.Limit {
		if ch.Limit < 0 || ch.Limit > 99 {
			return Channel{}, errors.New("人数上限须在 0 至 99 之间")
		}
		body["limit_amount"] = ch.Limit
	}
	if !ch.Category {
		if old.ID != "" {
			if ch.Parent != old.Parent {
				body["parent_id"] = ch.Parent
			}
			if ch.Slow != old.Slow {
				body["slow_mode"] = ch.Slow
			}
		}
		switch ch.Type {
		case 1:
		case 2:
			if ch.Quality != old.Quality {
				body["voice_quality"] = ch.Quality
			}
			if password != nil {
				if utf8.RuneCountInString(*password) > 12 {
					return Channel{}, errors.New("频道密码最多 12 个字符")
				}
				body["password"] = *password
				body["has_password"] = *password != ""
			}
		case 4:
			if ch.Layout != old.Layout {
				body["default_layout"] = ch.Layout
			}
			if ch.SortOrder != old.SortOrder {
				body["sort_order"] = ch.SortOrder
			}
			if old.ID != "" && ch.ReplySlow != old.ReplySlow {
				body["slow_mode_reply"] = ch.ReplySlow
			}
		default:
			return Channel{}, errors.New("不支持的频道类型")
		}
	}
	if !bool(ch.Category) && (ch.Type == 1 || ch.Type == 4) && ch.Topic != old.Topic {
		if utf8.RuneCountInString(ch.Topic) > 500 {
			return Channel{}, errors.New("频道简介最多 500 个字符")
		}
		body["topic"] = ch.Topic
	}
	if len(body) == 0 {
		return old, nil
	}
	var saved Channel
	if err := c.request(ctx, method, path, body, &saved, ""); err != nil {
		return Channel{}, err
	}
	if saved.ID == "" || saved.ID == "." || saved.ID == ".." || old.ID != "" && saved.ID != old.ID {
		return Channel{}, errors.New("保存频道返回的 ID 无效")
	}
	return saved, nil
}

func (c *Client) SortChannel(ctx context.Context, id, parent ID, level int) (Channel, error) {
	if id == "" || id == "." || id == ".." || parent == "" || parent == id || level < 1 {
		return Channel{}, errors.New("频道排序参数无效")
	}
	var saved Channel
	if err := c.request(ctx, http.MethodPatch, "/api/v2/channels/"+url.PathEscape(string(id)), map[string]any{"level": level, "parent_id": parent}, &saved, ""); err != nil {
		return Channel{}, err
	}
	if saved.ID != id {
		return Channel{}, errors.New("频道排序返回的 ID 不匹配")
	}
	return saved, nil
}

func (c *Client) DeleteChannel(ctx context.Context, id ID) error {
	if id == "" || id == "." || id == ".." {
		return errors.New("删除频道的 ID 无效")
	}
	return c.request(ctx, http.MethodDelete, "/api/v2/channels/"+url.PathEscape(string(id)), nil, nil, "")
}
