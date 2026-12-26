package app

import (
	"cdapp-go/internal/kook"
	"slices"
)

type notificationHistory []kook.ID

func (h *notificationHistory) effect(n kook.Notification, me kook.ID, ch kook.Channel, viewing bool) kook.Effect {
	if n.ID != "" {
		if slices.Contains(*h, n.ID) {
			return 0
		}
		if len(*h) == 500 {
			*h = (*h)[1:]
		}
		*h = append(*h, n.ID)
	}
	author := n.Author
	if author == "" {
		author = n.ChatUser
	}
	if n.Gift || author != "" && author == me {
		return 0
	}
	if viewing {
		if n.Channel != "" && n.Channel != "0" && n.Channel == ch.ID {
			return 0
		}
		if (n.Channel == "" || n.Channel == "0") && n.ChatUser != "" && n.ChatUser == ch.Direct {
			return 0
		}
	}
	if n.Mention {
		return kook.MentionNotice
	}
	return kook.MessageNotice
}
