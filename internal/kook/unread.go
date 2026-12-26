package kook

import (
	"context"
	"encoding/json"
	"fmt"
)

type Unread struct {
	Guild           ID
	Count, Mentions int
	ReadAt          int64
}
type UnreadList map[ID]Unread

func (c *Client) Unread(ctx context.Context) (UnreadList, error) {
	var data map[ID]struct {
		ID       ID
		Channels json.RawMessage
	}
	if err := c.call(ctx, "/api/v2/messages/unread", nil, &data); err != nil {
		return nil, err
	}
	list := make(UnreadList)
	for key, g := range data {
		if g.ID != "" {
			key = g.ID
		}
		if len(g.Channels) == 0 || string(g.Channels) == "[]" {
			continue
		}
		var channels map[ID]struct {
			ID       ID
			Count    int   `json:"message_count"`
			Mentions int   `json:"mention_count"`
			ReadAt   int64 `json:"last_read_message_time"`
		}
		if err := json.Unmarshal(g.Channels, &channels); err != nil {
			return nil, fmt.Errorf("服务器 %s 的未读频道: %w", key, err)
		}
		for id, ch := range channels {
			if ch.ID != "" {
				id = ch.ID
			}
			if ch.Count > 0 || ch.Mentions > 0 {
				list[id] = Unread{key, ch.Count, ch.Mentions, ch.ReadAt}
			}
		}
	}
	return list, nil
}

func (c *Client) MarkRead(ctx context.Context, ch Channel, m Message) error {
	kind := "channel"
	if ch.Direct != "" {
		kind = "user_chat"
	}
	return c.call(ctx, "/api/v3/message/batch-clear", []map[string]any{{"channel_or_code": ch.ID, "msg_id": m.ID, "time": m.Time, "type": "message", "clear_type": kind}}, nil)
}
