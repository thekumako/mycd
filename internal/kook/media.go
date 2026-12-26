package kook

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"
)

func (c *Client) VoiceURL(ctx context.Context, id ID, password string) (string, error) {
	var v struct {
		URL string `json:"gateway_url"`
	}
	err := c.call(ctx, "/api/v2/channels/token/"+url.PathEscape(string(id)), map[string]any{"invisible_join": false, "ip_discovery": []string{}, "password": password, "streaming": `[null,null,"",""]`}, &v)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(v.URL)
	if err != nil || u.Scheme != "wss" || u.Host == "" {
		return "", errors.New("语音网关地址无效")
	}
	return v.URL, nil
}

type Grant struct {
	AppID       string
	ChannelName string
	Token       string
}
type Layer struct {
	Resolution int
	FPS        int `json:"frame_rate"`
	Bitrate    int
}
type Stream struct {
	Vendor string
	Agora  Grant  `json:"agora_options"`
	Volc   Grant  `json:"volc_options"`
	Rate   int    `json:"max_bitrate"`
	Medium *Layer `json:"medium_layer_options"`
	HEVC   *Layer `json:"medium_layer_options_h265"`
}

func (s Stream) Credentials() (Grant, int32, error) {
	switch s.Vendor {
	case "agora":
		return s.Agora, 1, nil
	case "volc":
		return s.Volc, 0, nil
	}
	return Grant{}, 0, fmt.Errorf("不支持的共享线路 %q", s.Vendor)
}

type Room struct{ Guild, Channel, Me ID }

func (c *Client) CanShare(ctx context.Context) (bool, error) {
	var data struct {
		Items []struct {
			ID     int
			Expire int64
		}
	}
	if err := c.call(ctx, "/api/v3/product/golive-info", nil, &data); err != nil {
		return false, fmt.Errorf("查询屏幕共享资格: %w", err)
	}
	if data.Items == nil {
		return false, errors.New("KOOK 屏幕共享资格缺少 items")
	}
	now := time.Now().Unix()
	for _, item := range data.Items {
		if (item.ID == 10015 || item.ID == 10016) && item.Expire > now {
			return true, nil
		}
	}
	return false, nil
}

func (c *Client) Vendor(ctx context.Context, r Room) (string, error) {
	q := url.Values{"role": {"live"}, "guild_id": {string(r.Guild)}, "channel_id": {string(r.Channel)}, "check_module": {"golive"}, "live_user_id": {string(r.Me)}, "support_volc": {"true"}, "support_agora": {"true"}}
	var data struct {
		Vendor string `json:"live_vendor"`
	}
	err := c.call(ctx, "/api/v3/gateway/check-join?"+q.Encode(), nil, &data)
	if err == nil && data.Vendor != "agora" && data.Vendor != "volc" {
		return "", fmt.Errorf("不支持的共享线路 %q", data.Vendor)
	}
	return data.Vendor, err
}
func (c *Client) Stream(ctx context.Context, r Room, liver ID, res, fps int, vendor string) (Stream, error) {
	body := map[string]any{"support_agora": true, "support_volc": true, "ip_discovery": []string{}, "role": "audience", "channel_id": r.Channel, "live_user_id": liver, "resolution": res, "frame_rate": fps}
	if liver == r.Me {
		body["role"] = "live"
		body["mode"] = 0
		body["support_agora"] = vendor == "agora"
		body["support_volc"] = vendor == "volc"
	}
	var s Stream
	err := c.call(ctx, "/api/v3/gateway/go-live", body, &s)
	return s, err
}
func (c *Client) UpdateStream(ctx context.Context, r Room, res, fps int) (Stream, error) {
	var next Stream
	err := c.call(ctx, "/api/v3/gateway/go-live-update", map[string]any{"channel_id": r.Channel, "live_user_id": r.Me, "mode": 0, "resolution": res, "frame_rate": fps}, &next)
	if err != nil {
		return next, err
	}
	if next.Rate < 1000 {
		return next, errors.New("修改共享画质时未收到有效码率")
	}
	return next, nil
}
func (c *Client) RefreshStream(ctx context.Context, r Room, vendor string) (Stream, error) {
	s := Stream{Vendor: vendor}
	err := c.call(ctx, "/api/v3/gateway/go-live-refresh", map[string]any{"channel_id": r.Channel}, &s)
	return s, err
}
