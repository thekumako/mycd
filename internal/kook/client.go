package kook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

const base = "https://www.kookapp.cn"

type Client struct {
	token   string
	session atomic.Pointer[string]
}

var ErrDeliveryUnknown = errors.New("未收到明确的发送回执")
var ErrExpired = errors.New("KOOK 登录已失效")
var ErrForbidden = errors.New("KOOK HTTP 403")

func Restore(ctx context.Context) (*Client, []Guild, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, nil, err
	}
	path := filepath.Join(dir, "io.github.mistyry.cdapp", "credentials", "kook.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var saved struct{ Token string }
	if err = json.Unmarshal(data, &saved); err != nil {
		return nil, nil, fmt.Errorf("无法解析 %s: %w", path, err)
	}
	if saved.Token == "" {
		return nil, nil, fmt.Errorf("%s 缺少 KOOK 登录凭证", path)
	}
	c := &Client{token: saved.Token}
	guilds, err := c.Guilds(ctx)
	return c, guilds, err
}

var transport = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c *Client) call(ctx context.Context, path string, body, out any) error {
	method := "GET"
	if strings.HasPrefix(path, "DELETE ") {
		method = "DELETE"
		path = strings.TrimPrefix(path, "DELETE ")
	}
	if body != nil {
		method = http.MethodPost
	}
	return c.request(ctx, method, path, body, out, "")
}
func (c *Client) request(ctx context.Context, method, path string, body, out any, session string) error {
	var data bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&data).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, &data)
	if err != nil {
		return errors.New("KOOK 请求地址无效")
	}
	if session != "" {
		req.Header.Set("x-client-sessionid", session)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.do(req, path, out)
}

func (c *Client) do(req *http.Request, path string, out any) error {
	req.Header.Set("Referer", base+"/app/")
	req.Header.Set("Origin", base)
	req.Header.Set("Accept-Language", "zh-CN")
	req.Header.Set("x-client-version", "0.112.0")
	req.Header.Set("x-client-utm", "official.site....web")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) KOOK/0.112.0 Chrome/138.0.7204.251 Electron/37.6.0 Safari/537.36")
	if c.token != "" {
		req.Header.Set("Authorization", c.token)
	}
	sending := path == "/api/v3/message/create" || path == "/api/v3/direct-message/create"
	unconfirmed := func(err error) error {
		if sending {
			return fmt.Errorf("%w: %w", ErrDeliveryUnknown, err)
		}
		return err
	}
	r, err := transport.Do(req)
	if err != nil {
		var e *url.Error
		if errors.As(err, &e) {
			return unconfirmed(fmt.Errorf("KOOK 网络请求失败: %w", e.Err))
		}
		return unconfirmed(errors.New("KOOK 连接失败"))
	}
	defer r.Body.Close()
	if r.StatusCode == http.StatusUnauthorized {
		return ErrExpired
	}
	if r.StatusCode == http.StatusForbidden {
		return ErrForbidden
	}
	if r.StatusCode == http.StatusNoContent {
		if req.Method == http.MethodDelete && out == nil {
			return nil
		}
		if req.Method == http.MethodGet && strings.HasPrefix(path, "/api/v2/messages/") {
			if page, ok := out.(*[]Message); ok {
				*page = []Message{}
				return nil
			}
		}
	}
	if r.StatusCode != 200 {
		if r.StatusCode >= 500 || r.StatusCode == 408 {
			return unconfirmed(fmt.Errorf("KOOK HTTP %d", r.StatusCode))
		}
		return fmt.Errorf("KOOK HTTP %d", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		return unconfirmed(err)
	}
	b = bytes.TrimSpace(b)
	if sending && (len(b) == 0 || b[0] != '{') {
		return ErrDeliveryUnknown
	}
	if len(b) > 0 && b[0] == '{' {
		var env struct {
			Code *int
			Data json.RawMessage
		}
		if err = json.Unmarshal(b, &env); err != nil {
			return unconfirmed(fmt.Errorf("KOOK 响应无效: %w", err))
		}
		if sending && env.Code == nil {
			return ErrDeliveryUnknown
		}
		if env.Code != nil {
			if *env.Code == 40012 && strings.HasPrefix(path, "/api/v3/message/view?") {
				return errMessageGone
			}
			if *env.Code == 401 {
				return ErrExpired
			}
			if *env.Code == 40310 && strings.HasPrefix(path, "/api/v2/channels/token/") {
				return ErrVoicePassword
			}
			if *env.Code != 0 {
				return fmt.Errorf("KOOK 接口错误 %d", *env.Code)
			}
			b = env.Data
		}
	}
	if out == nil {
		return nil
	}
	if len(b) == 0 || string(b) == "null" {
		return errors.New("KOOK 响应缺少数据")
	}
	return json.Unmarshal(b, out)
}

func QR(ctx context.Context) (string, error) {
	var raw json.RawMessage
	if err := new(Client).call(ctx, "/api/v3/user/login-qr-code?remember=true", nil, &raw); err != nil {
		return "", err
	}
	var q struct{ Content string }
	var err error
	if raw[0] == '"' {
		err = json.Unmarshal(raw, &q.Content)
	} else {
		err = json.Unmarshal(raw, &q)
	}
	if err != nil {
		return "", err
	}
	if q.Content == "" {
		return "", errors.New("登录二维码为空")
	}
	return q.Content, nil
}
func CancelQR(ctx context.Context, qr string) error {
	return new(Client).call(ctx, "/api/v3/user/qr-code-cancel", map[string]string{"code": qr}, nil)
}

func Poll(ctx context.Context, qr string) (*Client, bool, error) {
	var p struct {
		Info struct {
			Status *int `json:"login_status"`
			Token  string
		}
	}
	if err := new(Client).call(ctx, "/api/v3/user/qr-code-info?content="+url.QueryEscape(qr), nil, &p); err != nil {
		return nil, false, err
	}
	if p.Info.Status != nil {
		switch *p.Info.Status {
		case 0:
			return nil, false, nil
		case 1:
			return nil, true, nil
		case 2:
			if p.Info.Token == "" {
				return nil, false, errors.New("登录凭据缺失")
			}
			return &Client{token: p.Info.Token}, true, nil
		}
	}
	return nil, false, errors.New("二维码已失效")
}

type ID string

func (i *ID) UnmarshalJSON(b []byte) error {
	if b[0] == '"' {
		return json.Unmarshal(b, (*string)(i))
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*i = ID(n)
	return nil
}

type Guild struct {
	Icon string
	ID   ID
	Name string
}
type Flag bool

func (f *Flag) UnmarshalJSON(b []byte) error {
	switch string(b) {
	case "true", "1":
		*f = true
	case "false", "0":
		*f = false
	default:
		return errors.New("KOOK 返回了无效的布尔字段")
	}
	return nil
}

var ErrVoicePassword = errors.New("需要正确的语音频道密码")

type Channel struct {
	Slow      int `json:"slow_mode"`
	ReplySlow int `json:"slow_mode_reply"`
	Layout    int `json:"default_layout"`
	SortOrder int `json:"sort_order"`
	Quality   ID  `json:"voice_quality"`
	*ChannelRules
	Topic      string
	Locked     Flag `json:"has_password"`
	Private    Flag `json:"is_private"`
	ViewDenied bool `json:"-"`
	Users      *[]VoiceMember
	Limit      int `json:"limit_amount"`
	Direct     ID
	SystemChat bool `json:"-"`
	ID         ID
	Name       string
	Type       int
	Category   Flag `json:"is_category"`
	Parent     ID   `json:"parent_id"`
}
type GamePresence struct {
	Name, Desc string
	Hidden     bool
}
type MusicPresence struct {
	Name   string `json:"music_name"`
	Singer string
}
type User struct {
	Game                       GamePresence
	Music                      MusicPresence
	Roles                      []ID
	ID                         ID
	Bot                        Flag
	System                     Flag `json:"is_sys"`
	Color                      int
	OS                         string
	Hoist                      Hoist `json:"hoist_info"`
	Username, Nickname, Avatar string
	Online                     Flag
}

func (u User) Name() string {
	if u.Nickname != "" {
		return u.Nickname
	}
	return u.Username
}

type Reaction struct {
	Emoji struct {
		ID   ID
		Name string
	}
	Count int
	Me    Flag
}

func (m *Message) UnmarshalJSON(data []byte) error {
	type raw Message
	v := struct {
		*raw
		RongID      ID              `json:"rong_id"`
		MsgID       ID              `json:"msg_id"`
		Timestamp   int64           `json:"msg_timestamp"`
		Attachments json.RawMessage `json:"attachments"`
	}{raw: (*raw)(m)}
	if err := json.Unmarshal(data, &v); err != nil {
		return fmt.Errorf("解析消息: %w", err)
	}
	if v.RongID != "" {
		m.ID = v.RongID
	} else if v.MsgID != "" {
		m.ID = v.MsgID
	}
	if m.Time == 0 {
		m.Time = v.Timestamp
	}
	return m.readAttachment(v.Attachments)
}

type Message struct {
	Nonce     ID
	Embeds    json.RawMessage
	File      Attachment
	UpdatedAt int64 `json:"updated_at"`
	Reactions []Reaction
	ID        ID
	Quote     Quote
	Author    User
	Content   string
	Type      int
	Time      int64 `json:"create_at"`
}

func (c *Client) Guilds(ctx context.Context) ([]Guild, error) {
	var list []Guild
	err := c.call(ctx, "/api/v3/guild/index?guild_id=none&type=-1", nil, &list)
	return list, err
}
func (c *Client) Channels(ctx context.Context, id ID) ([]Channel, error) {
	var list []Channel
	for page := 1; ; page++ {
		var p struct {
			Items []Channel
			Meta  struct {
				Total int `json:"page_total"`
			}
		}
		if err := c.call(ctx, fmt.Sprintf("/api/v3/channel/list?guild_id=%s&page=%d&page_size=50", url.QueryEscape(string(id)), page), nil, &p); err != nil {
			return nil, err
		}
		for i, ch := range p.Items {
			if ch.Type == 0 {
				p.Items[i].Category = true
			}
		}
		list = append(list, p.Items...)
		if page >= p.Meta.Total {
			return list, nil
		}
	}
}
func (c *Client) History(ctx context.Context, ch Channel, before ID) ([]Message, error) {
	if ch.Direct != "" {
		return c.directHistory(ctx, ch.ID, before)
	}
	return c.historyPage(ctx, ch.ID, "before", before)
}

var errMessageGone = errors.New("原消息已被删除，或你没有权限查看")

func (c *Client) MessagesAfter(ctx context.Context, channel, id ID) ([]Message, error) {
	return c.historyPage(ctx, channel, "after", id)
}

func (c *Client) AroundMessage(ctx context.Context, ch Channel, id ID) ([]Message, error) {
	var loc struct {
		ID      ID
		Channel ID `json:"channel_id"`
	}
	if err := c.call(ctx, "/api/v3/message/view?msg_id="+url.QueryEscape(string(id)), nil, &loc); err != nil {
		return nil, err
	}
	if loc.ID != id || loc.Channel != ch.ID {
		return nil, fmt.Errorf("原消息 %s 与当前频道不匹配", id)
	}
	after, err := c.MessagesAfter(ctx, ch.ID, id)
	if err != nil {
		return nil, err
	}
	var before ID
	if len(after) > 0 {
		before = after[0].ID
	}
	page, err := c.History(ctx, ch, before)
	if err != nil {
		return nil, err
	}
	page = append(page, after...)
	for _, m := range page {
		if m.ID == id {
			return page, nil
		}
	}
	return nil, errMessageGone
}

func (c *Client) historyPage(ctx context.Context, id ID, flag string, before ID) ([]Message, error) {
	var list []Message
	err := c.call(ctx, "/api/v2/messages/"+url.PathEscape(string(id))+"?flag="+flag+"&page_size=50&msgid="+url.QueryEscape(string(before)), nil, &list)
	sort.SliceStable(list, func(i, j int) bool { return list[i].Time < list[j].Time })
	return list, err
}
func (c *Client) Members(ctx context.Context, g, id ID, offset int) ([]User, error) {
	var page struct{ Data []User }
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("/api/v2/guilds/users-v2/%s?offset=%d&perPage=50&c=%s", url.PathEscape(string(g)), offset, url.QueryEscape(string(id))), nil, &page, c.Session())
	return page.Data, err
}
func (c *Client) Send(ctx context.Context, ch Channel, text string, quote ID, nonce string) error {
	return c.createMessage(ctx, ch, 9, text, quote, nonce)
}
func (c *Client) createMessage(ctx context.Context, ch Channel, kind int, text string, quote ID, nonce string) error {
	target := ch.ID
	if ch.Direct != "" {
		target = ch.Direct
	}
	body := map[string]any{"type": kind, "target_id": target, "content": text, "nonce": nonce}
	if quote != "" {
		body["quote"] = quote
	}
	return c.call(ctx, ch.api()+"create", body, nil)
}
