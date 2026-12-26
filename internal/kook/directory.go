package kook

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

func (c *Client) Activate(ctx context.Context, g ID, sid string) error {
	gid := url.QueryEscape(string(g))
	return c.request(ctx, http.MethodGet, "/api/v2/guild/view?id="+gid+"&active_id="+gid, nil, nil, sid)
}
func (c *Client) SubscribeMembers(ctx context.Context, ch ID, count int, sid string) error {
	start := 0
	if count == 0 {
		start = -1
	}
	return c.request(ctx, http.MethodPost, "/api/v3/guild/users-v4-subscribe", map[string]any{"channel_id": ch, "listen_start": start, "listen_end": count - 1}, nil, sid)
}

type DirectoryEvent struct {
	Folders           []Folder
	Guild, Channel    ID
	Channels, Refresh bool
	Access            bool
	RoleUser          ID
	Changes           []MemberChange
}
type MemberChange struct {
	Game                           json.RawMessage
	Music                          json.RawMessage
	ID                             ID
	Username, Nickname, Avatar, OS *string
	Online                         *Flag
	Roles                          *[]ID
	Color                          *int
	Hoist                          *Hoist `json:"hoist_info"`
}

func (m MemberChange) Apply(u *User) error {
	if m.Online != nil {
		u.Online = *m.Online
	}
	if m.Username != nil {
		u.Username = *m.Username
	}
	if m.Nickname != nil {
		u.Nickname = *m.Nickname
	}
	if m.Avatar != nil {
		u.Avatar = *m.Avatar
	}
	if m.OS != nil {
		u.OS = *m.OS
	}
	if m.Roles != nil {
		u.Roles = *m.Roles
	}
	if m.Color != nil {
		u.Color = *m.Color
	}
	if m.Hoist != nil {
		u.Hoist = *m.Hoist
	}
	if !u.Online {
		u.Game = GamePresence{}
		u.Music = MusicPresence{}
		return nil
	}
	if len(m.Game) > 0 {
		var game GamePresence
		if err := json.Unmarshal(m.Game, &game); err != nil {
			return err
		}
		u.Game = game
	}
	if len(m.Music) > 0 {
		var music MusicPresence
		if err := json.Unmarshal(m.Music, &music); err != nil {
			return err
		}
		u.Music = music
	}
	return nil
}
func directoryEvent(target ID, raw json.RawMessage) (DirectoryEvent, bool) {
	var e struct {
		Type string
		Body struct {
			MemberChange
			Folders []Folder
			UID     ID                            `json:"user_id"`
			Guild   ID                            `json:"guild_id"`
			Channel ID                            `json:"channel_id"`
			Refresh Flag                          `json:"is_refresh"`
			List    struct{ Data []MemberChange } `json:"user_list_data"`
		}
	}
	if len(raw) == 0 || json.Unmarshal(raw, &e) != nil {
		return DirectoryEvent{}, false
	}
	b := e.Body
	switch e.Type {
	case "guild_folders_updated":
		return DirectoryEvent{Folders: b.Folders}, b.Folders != nil
	case "updated_user_list":
		return DirectoryEvent{Channel: b.Channel, Refresh: bool(b.Refresh), Changes: b.List.Data}, b.Channel != ""
	case "user_state_change":
		b.MemberChange.ID = b.UID
		return DirectoryEvent{Guild: target, Changes: []MemberChange{b.MemberChange}}, b.UID != ""
	case "user_role_change":
		if b.Guild != "" {
			target = b.Guild
		}
		return DirectoryEvent{Guild: target, Access: true, RoleUser: b.UID, Refresh: true}, target != "" && b.UID != ""
	case "updated_role", "added_role", "deleted_role":
		return DirectoryEvent{Guild: target, Access: true, Refresh: true}, target != ""
	case "joined_guild", "exited_guild":
		return DirectoryEvent{Guild: target, Refresh: true}, target != ""
	case "added_channel", "updated_channel", "deleted_channel", "batch_added_channel", "batch_updated_channel", "batch_deleted_channel", "sort_channel":
		if b.Guild != "" {
			target = b.Guild
		}
		return DirectoryEvent{Guild: target, Channels: true, Access: e.Type == "updated_channel" || e.Type == "batch_updated_channel" || e.Type == "deleted_channel" || e.Type == "batch_deleted_channel"}, target != ""
	}
	return DirectoryEvent{}, false
}
