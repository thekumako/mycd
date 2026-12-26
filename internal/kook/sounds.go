package kook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const itemHost = "https://img.kookapp.cn/"

var unsafeName = regexp.MustCompile(`[^a-zA-Z0-9.-]`)

func (c *Client) joinItem(ctx context.Context, root string, id ID) (string, error) {
	var index struct{ Items map[ID]string }
	b, err := os.ReadFile(filepath.Join(root, "index.json"))
	if err == nil {
		if err = json.Unmarshal(b, &index); err != nil {
			return "", fmt.Errorf("入场音索引: %w", err)
		}
		if src := index.Items[id]; src != "" {
			return src, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var items []struct {
		ID         ID
		Categories []string
		Resources  struct{ Src string }
	}
	if err = c.call(ctx, "/api/v3/item/list?id="+url.QueryEscape(string(id)), nil, &items); err != nil {
		return "", err
	}
	for _, item := range items {
		if item.ID == id && slices.Contains(item.Categories, "notice_voice") {
			return item.Resources.Src, nil
		}
	}
	return "", fmt.Errorf("KOOK 未返回入场音 %s", id)
}

type Effect uint8

const (
	UserJoin Effect = iota + 1
	UserLeave
	ExitChannel
	MicMute
	MicUnmute
	TalkEnd
	TalkStart
	Deafen
	Undeafen
	MessageNotice
	MentionNotice Effect = 13
)

var effectFiles = map[Effect]string{
	UserJoin: "user-join.mp3", UserLeave: "user-leave.mp3", ExitChannel: "exit-channel.mp3",
	MicMute: "mkf-mute.mp3", MicUnmute: "mkf-cancel-mute.mp3", TalkEnd: "key-talk-end.mp3", TalkStart: "key-talk-start.mp3",
	Deafen: "head-mute.mp3", Undeafen: "cancel-head-mute.mp3", MessageNotice: "mention.mp3", MentionNotice: "mention-self.mp3",
}

func (c *Client) EffectAudio(ctx context.Context, effect Effect, id ID) ([]byte, error) {
	name, ok := effectFiles[effect]
	if !ok {
		return nil, fmt.Errorf("未知 KOOK 音效 %d", effect)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	root := filepath.Join(dir, "io.github.mistyry.cdapp", "cache", "sounds")
	src := "https://static.kookapp.cn/app/assets/audio/" + name
	path := filepath.Join(root, "system", name)
	if id != "" && id != "0" {
		src, err = c.joinItem(ctx, root, id)
		if err != nil {
			return nil, err
		}
		name, ok := strings.CutPrefix(src, itemHost)
		if !ok {
			return nil, errors.New("KOOK 入场音域名无效")
		}
		name, _, _ = strings.Cut(name, "?")
		name, _, _ = strings.Cut(name, "#")
		name = unsafeName.ReplaceAllString(name, "_")
		if name == "" || strings.HasPrefix(name, ".") {
			return nil, errors.New("KOOK 入场音文件名无效")
		}
		path = filepath.Join(root, "item", name)
	}
	var reader io.ReadCloser
	file, err := os.Open(path)
	if err == nil {
		reader = file
	} else if errors.Is(err, os.ErrNotExist) {
		req, err := http.NewRequestWithContext(ctx, "GET", src, nil)
		if err != nil {
			return nil, err
		}
		resp, err := transport.Do(req)
		if err != nil {
			return nil, fmt.Errorf("KOOK 音效下载失败 %s", name)
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return nil, fmt.Errorf("KOOK 音效 %s HTTP %d", name, resp.StatusCode)
		}
		reader = resp.Body
	} else {
		return nil, err
	}
	defer reader.Close()
	const limit = 4 << 20
	b, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if len(b) == 0 || len(b) > limit {
		return nil, fmt.Errorf("KOOK 音效 %s 大小异常 %d", name, len(b))
	}
	return b, nil
}
