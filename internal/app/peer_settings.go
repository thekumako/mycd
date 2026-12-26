package app

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/voice"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
)

type peerSettings struct {
	Switches                     voice.Switches
	ScreenAudio, WindowAudio     bool
	Levels, ShareLevels, Restore map[kook.ID]int
	Noise                        map[kook.ID]bool
}

func (a *state) loadMix(id kook.ID) {
	m := a.media
	if id == "" || a.config == "" {
		return
	}
	path := filepath.Join(filepath.Dir(a.config), "voice-"+hex.EncodeToString([]byte(id))+".json")
	var cfg peerSettings
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &cfg)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		a.notice.Set("读取成员音量失败 " + err.Error())
		return
	}
	m.prefsPath = path
	if a.audio == nil || cfg.Switches.TalkKey != a.audio.cfg.Peek().TalkKey {
		cfg.Switches.Mic = false
	}
	m.switches.Set(cfg.Switches)
	m.audio.Set(cfg.ScreenAudio)
	m.windowSound.Set(cfg.WindowAudio)
	clear(m.levels)
	clear(m.noise)
	clear(m.shareLevels)
	clear(m.restore)
	for k, v := range cfg.Levels {
		m.levels[k] = min(200, max(0, v))
	}
	for k, v := range cfg.ShareLevels {
		m.shareLevels[k] = min(100, max(0, v))
	}
	for k, v := range cfg.Restore {
		m.restore[k] = min(200, max(0, v))
	}
	maps.Copy(m.noise, cfg.Noise)
}
func (a *state) initialMix() voice.Mix {
	m := a.media
	mix := voice.Mix{Switches: m.switches.Peek(), Levels: make(map[kook.ID]int32), Filters: maps.Clone(m.noise)}
	for id, v := range m.levels {
		mix.Levels[id] = int32(v)
	}
	return mix
}
func (a *state) saveMix() {
	m := a.media
	if m.prefsPath == "" {
		return
	}
	b, err := json.Marshal(peerSettings{Switches: m.switches.Peek(), ScreenAudio: m.audio.Peek(), WindowAudio: m.windowSound.Peek(), Levels: m.levels, ShareLevels: m.shareLevels, Restore: m.restore, Noise: m.noise})
	if err == nil {
		err = os.MkdirAll(filepath.Dir(m.prefsPath), 0700)
	}
	if err == nil {
		err = os.WriteFile(m.prefsPath, b, 0600)
	}
	if err != nil {
		a.notice.Set("保存成员音量失败 " + err.Error())
	}
}
func (a *state) openDirect(id kook.ID, name string) {
	c := a.account.Peek()
	ctx := context.Background()
	async(ctx, func() (kook.ID, error) { return c.OpenDialog(ctx, id) }, func(code kook.ID, err error) {
		if a.account.Peek() != c {
			return
		}
		if err != nil {
			a.notice.Set(err.Error())
			return
		}
		a.openInbox()
		a.open(kook.Channel{ID: code, Direct: id, Name: name, Type: 1})
	})
}
