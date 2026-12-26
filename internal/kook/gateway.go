package kook

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/coder/websocket"
	"io"
	"net/http"
	"time"
)

func (c *Client) Listen(ctx context.Context, event func(ID, bool), presence func(VoiceEvent), directory func(DirectoryEvent), notification func(Notification, error)) error {
	var gateway struct{ URL string }
	if err := c.call(ctx, "/api/v3/gateway/index?compress=1", nil, &gateway); err != nil {
		return err
	}
	conn, _, err := websocket.Dial(ctx, gateway.URL, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {base}}})
	if err != nil {
		return errors.New("实时连接失败")
	}
	defer conn.CloseNow()
	conn.SetReadLimit(2 << 20)
	var sn int64
	last := time.Now()
	type frame struct {
		S  int
		Sn int64
		D  struct {
			Extra       json.RawMessage
			Session     string `json:"session_id"`
			Code        int
			ChannelType string `json:"channel_type"`
			Target      ID     `json:"target_id"`
		}
	}
	frames := make(chan frame)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		defer close(frames)
		for {
			kind, b, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if kind == websocket.MessageBinary {
				zr, err := zlib.NewReader(bytes.NewReader(b))
				if err != nil {
					return
				}
				b, err = io.ReadAll(io.LimitReader(zr, 4<<20))
				if closeErr := zr.Close(); err != nil || closeErr != nil {
					return
				}
			}
			var f frame
			if json.Unmarshal(b, &f) != nil {
				return
			}
			select {
			case frames <- f:
			case <-ctx.Done():
				return
			}
		}
	}()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
			if time.Since(last) > 45*time.Second {
				return errors.New("网关心跳超时")
			}
			if err := conn.Write(ctx, websocket.MessageText, fmt.Appendf(nil, `{"s":2,"sn":%d}`, sn)); err != nil {
				return errors.New("发送心跳失败")
			}
		case f, ok := <-frames:
			if !ok {
				return errors.New("网关断开或数据异常")
			}
			switch f.S {
			case 1:
				if f.D.Code != 0 {
					return fmt.Errorf("网关错误 %d", f.D.Code)
				}
				sid := f.D.Session
				c.session.Store(&sid)
				defer c.session.CompareAndSwap(&sid, nil)
				event("", false)
			case 0:
				if f.Sn > sn {
					sn = f.Sn
				}
				if bytes.Contains(f.D.Extra, []byte(`"desktop_notification"`)) {
					n, ok, err := parseNotification(f.D.Extra)
					if ok || err != nil {
						notification(n, err)
					}
				}
				if e, ok := voiceEvent(f.D.Extra); ok {
					presence(e)
					continue
				}
				if update, ok := directoryEvent(f.D.Target, f.D.Extra); ok {
					directory(update)
					continue
				}
				if f.D.Target != "" {
					event(f.D.Target, f.D.ChannelType == "PERSON")
				}
			case 3:
				last = time.Now()
			case 5:
				return errors.New("网关要求重新连接")
			}
		}
	}
}
