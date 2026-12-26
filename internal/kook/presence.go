package kook

import (
	"encoding/json"
	"maps"
	"slices"
)

type VoiceMember struct {
	ID                         ID
	Nickname, Username, Avatar string
	Live                       struct {
		On    Flag   `json:"in_live"`
		Count uint32 `json:"audience_count"`
		Limit uint32 `json:"audience_limit"`
	} `json:"live_info"`
}
type VoiceEvent struct {
	Type string
	Body struct {
		VoiceMember
		From    ID
		Channel struct {
			ID    ID
			Guild ID `json:"guild_id"`
		}
		User VoiceMember
	}
}

func voiceEvent(raw json.RawMessage) (VoiceEvent, bool) {
	var e VoiceEvent
	if len(raw) == 0 || json.Unmarshal(raw, &e) != nil {
		return e, false
	}
	switch e.Type {
	case "joined_channel", "exited_channel":
		return e, e.Body.ID != "" && e.Body.Channel.ID != ""
	case "live_status_changed":
		return e, e.Body.User.ID != "" && e.Body.Channel.ID != ""
	case "move_to_channel":
		return e, e.Body.ID != "" && e.Body.From != ""
	}
	return e, false
}

type Occupants map[ID][]VoiceMember

func Occupancy(list []Channel) Occupants {
	o := Occupants{}
	for _, ch := range list {
		if ch.Type != 2 || bool(ch.Category) {
			continue
		}
		o[ch.ID] = nil
		if ch.Users != nil {
			seen := map[ID]bool{}
			for _, u := range *ch.Users {
				if u.ID != "" && !seen[u.ID] {
					seen[u.ID] = true
					o[ch.ID] = append(o[ch.ID], u)
				}
			}
		}
	}
	return o
}
func (o Occupants) Updated(e VoiceEvent) *Occupants {
	next := maps.Clone(o)
	if next.Apply(e) {
		return &next
	}
	return nil
}

func (o Occupants) Apply(e VoiceEvent) bool {
	cid := e.Body.Channel.ID
	list, ok := o[cid]
	if !ok {
		return false
	}
	if e.Type == "live_status_changed" {
		for i := range list {
			if list[i].ID == e.Body.User.ID {
				list = slices.Clone(list)
				list[i].Live = e.Body.User.Live
				o[cid] = list
				return true
			}
		}
		if e.Body.User.Live.On {
			o[cid] = append(slices.Clip(list), e.Body.User)
			return true
		}
		return false
	}
	u := e.Body.VoiceMember
	for id, peers := range o {
		if id != cid && e.Type != "joined_channel" {
			continue
		}
		i := slices.IndexFunc(peers, func(v VoiceMember) bool { return v.ID == u.ID })
		if id == cid && e.Type == "joined_channel" {
			if i < 0 {
				o[id] = append(slices.Clip(peers), u)
			} else {
				next := slices.Clone(peers)
				if peers[i].Live.On && !u.Live.On {
					u.Live = peers[i].Live
				}
				next[i] = u
				o[id] = next
			}
		} else if i >= 0 {
			o[id] = slices.Delete(slices.Clone(peers), i, i+1)
		}
	}
	return true
}
