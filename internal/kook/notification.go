package kook

import (
	"encoding/json"
	"fmt"
)

type Notification struct {
	ID       ID   `json:"msg_id"`
	Author   ID   `json:"author_id"`
	ChatUser ID   `json:"chat_user_id"`
	Channel  ID   `json:"channel_id"`
	Mention  Flag `json:"mention"`
	Gift     Flag `json:"gift_triggered"`
}

func parseNotification(raw json.RawMessage) (Notification, bool, error) {
	var envelope struct {
		Type string
		Body struct{ Extra *Notification }
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Notification{}, false, fmt.Errorf("解析 KOOK 消息提醒失败: %w", err)
	}
	if envelope.Type != "desktop_notification" {
		return Notification{}, false, nil
	}
	if envelope.Body.Extra == nil {
		return Notification{}, false, fmt.Errorf("KOOK 消息提醒缺少 extra")
	}
	return *envelope.Body.Extra, true, nil
}
