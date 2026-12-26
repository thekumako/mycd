package kook

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

type Game struct {
	ID      int64
	Name    string
	Type    int
	Hidden  bool
	Shown   *bool           `json:"activity_shown"`
	Kind    int             `json:"game_type"`
	Window  string          `json:"window_name"`
	Class   string          `json:"window_class_name"`
	Process json.RawMessage `json:"process_name"`
	Names   []string        `json:"-"`
}

func (c *Client) Games(ctx context.Context) ([]Game, error) {
	var games []Game
	if err := c.call(ctx, "/api/v2/games", nil, &games); err != nil {
		return nil, err
	}
	for i := range games {
		g := &games[i]
		if len(g.Process) == 0 {
			continue
		}
		if g.Process[0] == '"' {
			var name string
			if err := json.Unmarshal(g.Process, &name); err != nil {
				return nil, err
			}
			g.Names = []string{name}
		} else if err := json.Unmarshal(g.Process, &g.Names); err != nil {
			return nil, fmt.Errorf("进程格式错误 %d: %w", g.ID, err)
		}
		for j, n := range g.Names {
			g.Names[j] = strings.TrimSuffix(strings.ToLower(filepath.Base(strings.TrimSpace(n))), ".exe")
		}
	}
	return games, nil
}
func (c *Client) SaveGame(ctx context.Context, name, process string) error {
	return c.call(ctx, "/api/v2/games", map[string]any{"name": name, "process_name": process, "start_time": time.Now().Unix()}, nil)
}
func (c *Client) HideGame(ctx context.Context, g Game) error {
	return c.call(ctx, "/api/v3/game/set-custom-info-hidden", map[string]any{"game_id": fmt.Sprint(g.ID), "hidden": !g.Hidden}, nil)
}
func (c *Client) DeleteGame(ctx context.Context, id int64) error {
	return c.request(ctx, http.MethodDelete, fmt.Sprintf("/api/v2/games/%d", id), nil, nil, "")
}

type Track struct {
	Software string `json:"software,omitempty"`
	Singer   string `json:"singer,omitempty"`
	Title    string `json:"music_name,omitempty"`
}

func (c *Client) Session() string {
	if p := c.session.Load(); p != nil {
		return *p
	}
	return ""
}
func (c *Client) ReportGame(ctx context.Context, id int64, sid string) error {
	return c.request(ctx, http.MethodPatch, fmt.Sprintf("/api/v2/games/activity/%d", id), nil, nil, sid)
}
func (c *Client) ReportMusic(ctx context.Context, track Track, sid string) error {
	return c.request(ctx, http.MethodPost, "/api/v2/games/music-activity", track, nil, sid)
}
