package kook

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

type VoiceAccess uint64

const (
	ManageChannels VoiceAccess = 1 << 5
	ChannelUpload  VoiceAccess = 1 << 14
	ChannelView    VoiceAccess = 1 << 11
	ChannelSend    VoiceAccess = 1 << 12
	GuildKick      VoiceAccess = 1 << 6
	GuildBan       VoiceAccess = 1 << 7
	ServerDeafen   VoiceAccess = 1 << 24
	VoiceConnect   VoiceAccess = 1 << 15
	VoiceManage    VoiceAccess = 1 << 16
	ServerMute     VoiceAccess = 1 << 25
)

func (p *VoiceAccess) UnmarshalJSON(b []byte) error {
	n, err := strconv.ParseUint(strings.Trim(string(b), `"`), 10, 64)
	if err != nil {
		return err
	}
	*p = VoiceAccess(n)
	return nil
}

type voiceRoles struct {
	Master Flag `json:"is_master"`
	Mine   []ID `json:"my_roles"`
	Roles  []Role
}
type PermissionRule struct {
	Role   ID `json:"role_id"`
	UserID ID `json:"user_id"`
	User   struct {
		ID                 ID
		Username, Nickname string
	}
	Allow, Deny VoiceAccess
}
type ChannelRules struct {
	Sync  Flag             `json:"permission_sync"`
	Roles []PermissionRule `json:"permission_overwrites"`
	Users []PermissionRule `json:"permission_users"`
}

func (g voiceRoles) access(me ID, ch ChannelRules) VoiceAccess {
	var p, allow, deny VoiceAccess
	for _, r := range g.Roles {
		if r.ID == "0" || slices.Contains(g.Mine, r.ID) {
			p |= r.Permissions
		}
	}
	if g.Master || p&1 != 0 {
		return ^VoiceAccess(0)
	}
	for _, r := range ch.Roles {
		if r.Role == "0" {
			p = p&^r.Deny | r.Allow
		} else if slices.Contains(g.Mine, r.Role) {
			allow |= r.Allow
			deny |= r.Deny
		}
	}
	p = p&^deny | allow
	for _, r := range ch.Users {
		if me != "" && (r.UserID == me || r.User.ID == me) {
			p = p&^r.Deny | r.Allow
		}
	}
	return p
}
func (c *Client) VoicePermissions(ctx context.Context, r Room) (VoiceAccess, error) {
	var g voiceRoles
	var ch ChannelRules
	if err := c.call(ctx, "/api/v2/guild/view?id="+url.QueryEscape(string(r.Guild)), nil, &g); err != nil {
		return 0, err
	}
	if err := c.call(ctx, "/api/v3/channel/view?target_id="+url.QueryEscape(string(r.Channel)), nil, &ch); err != nil {
		return 0, err
	}
	const guildBits = GuildKick | GuildBan
	return g.access(r.Me, ch)&^guildBits | g.access(r.Me, ChannelRules{})&guildBits, nil
}
func (c *Client) ModerateVoice(ctx context.Context, r Room, peer ID, action string, target ID) error {
	if peer == "" || peer == r.Me {
		return errors.New("语音成员无效")
	}
	p, err := c.VoicePermissions(ctx, r)
	if err != nil {
		return err
	}
	switch action {
	case "kick":
		if p&VoiceManage != 0 {
			return c.call(ctx, "/api/v3/channel/kickout", map[string]ID{"channel_id": r.Channel, "user_id": peer}, nil)
		}
	case "move":
		if target == "" || target == r.Channel {
			return errors.New("目标频道无效")
		}
		if p&VoiceManage != 0 {
			return c.call(ctx, "/api/v3/channel/move-user", map[string]any{"target_id": target, "user_ids": []ID{peer}}, nil)
		}
	case "guildKick":
		if p&GuildKick != 0 {
			return c.call(ctx, "/api/v3/guild/kickout", map[string]ID{"guild_id": r.Guild, "target_id": peer}, nil)
		}
	case "ban":
		if p&GuildBan != 0 {
			return c.call(ctx, "/api/v3/blacklist/create", map[string]any{"guild_id": r.Guild, "target_id": peer, "remark": "", "del_msg_days": 0}, nil)
		}
	case "mute", "unmute", "deafen", "undeafen":
		bit, kind := ServerMute, 1
		if action == "deafen" || action == "undeafen" {
			bit, kind = ServerDeafen, 2
		}
		if p&bit != 0 {
			method := "POST"
			if action == "unmute" || action == "undeafen" {
				method = "DELETE"
			}
			return c.request(ctx, method, "/api/v2/guild-mutes", map[string]any{"type": kind, "guild_id": r.Guild, "user_id": peer}, nil, "")
		}
	}
	return errors.New("没有对应的语音管理权限")
}
