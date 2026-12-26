package app

import (
	"bytes"
	"cdapp-go/internal/kook"
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
)

const localSession = "mycd-v1\n"

func loginSource() ([]byte, error) {
	base, err := defaultStorage()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(base, "auto-login"))
	if errors.Is(err, os.ErrNotExist) {
		return []byte("on"), nil
	}
	if err != nil {
		return nil, err
	}
	if string(data) == "on" || string(data) == "off" || bytes.HasPrefix(data, []byte(localSession)) {
		return data, nil
	}
	return nil, errors.New("自动登录设置损坏，请重新选择登录方式")
}

func automaticLogin() (bool, error) {
	data, err := loginSource()
	return err == nil && string(data) != "off", err
}

func saveLogin(data []byte) error {
	base, err := defaultStorage()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(base, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(base, "login-*.tmp")
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	if err = errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(base, "auto-login"))
}

func setAutomaticLogin(enabled bool) error {
	if enabled {
		return saveLogin([]byte("on"))
	}
	return saveLogin([]byte("off"))
}

func rememberLogin(c *kook.Client, remember bool) error {
	if !remember {
		return setAutomaticLogin(false)
	}
	encrypted, err := c.ProtectedSession()
	if err != nil {
		return err
	}
	return saveLogin(append([]byte(localSession), encrypted...))
}

func restoreLogin(ctx context.Context) (*kook.Client, []kook.Guild, error) {
	data, err := loginSource()
	if err != nil {
		return nil, nil, err
	}
	switch string(data) {
	case "off":
		return nil, nil, nil
	case "on":
		return kook.Restore(ctx)
	}
	c, err := kook.OpenSession(data[len(localSession):])
	if err != nil {
		return nil, nil, err
	}
	guilds, err := c.Guilds(ctx)
	return c, guilds, err
}

func (a *state) startLogin() {
	enabled, err := automaticLogin()
	if err != nil {
		a.notice.Set(err.Error())
	}
	if enabled {
		a.restore()
		return
	}
	a.status.Set("请选择登录方式")
	a.retry.Set(true)
}

func (a *state) useOriginal() {
	if err := setAutomaticLogin(true); err != nil {
		a.notice.Set(err.Error())
		return
	}
	a.restore()
}

func (a *state) logout(restart func()) error {
	for _, q := range a.outgoing {
		if q.busy || len(q.pending) > 0 {
			return errors.New("请先处理待发消息再退出登录")
		}
		for _, edit := range q.edits {
			if edit.saving.Peek() {
				return errors.New("请等待消息保存完成")
			}
		}
	}
	if err := setAutomaticLogin(false); err != nil {
		return fmt.Errorf("关闭自动登录失败: %w", err)
	}
	if a.loginCancel != nil {
		a.loginCancel()
	}
	a.media.leave()
	restart()
	return nil
}

func (a *state) accountPanel() {
	confirm := ui.NewSignal(false)
	settingsGroup(func() {
		title("平台账号")
		ui.Dynamic(func() {
			connected := a.account.Get() != nil
			u := a.me.Get()
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.PaddingY(10)).Children(func() {
				if connected && u.ID != "" {
					avatar(u.Avatar, u.Name(), 44)
					ui.Column().Style(s.Gap(4), s.Grow(1), s.Width(0)).Children(func() {
						ui.Text(u.Name()).Style(s.MaxLines(1), s.Ellipsis("…"), s.FontWeight(s.Bold))
						note("KOOK ID " + string(u.ID))
					})
					a.action("复制用户 ID", nil, func() { ui.Current().Clipboard().SetText(string(u.ID)) })
				} else {
					ui.Text("KOOK")
					if connected {
						note("正在读取资料")
					} else {
						note("未登录")
					}
					ui.Spacer()
				}
				if connected {
					a.action("退出登录", nil, func() { confirm.Set(true) }).Style(s.TextColor(s.Palette.Danger))
				} else {
					a.action("扫码登录", nil, func() { a.settings.Set(false); a.login() })
				}
			})
		})
	})
	ui.Show(confirm.Get, func() {
		ui.Overlay(func() {
			ui.Box().Modal().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex("#05080F").Alpha(.63))).Children(func() {
				closePanel := func() { confirm.Set(false) }
				ui.Shortcut(0, ui.KeyEscape, closePanel)
				ui.Column().Style(a.dialogMotion(), s.Width(430), s.Padding(22), s.Gap(14), s.Radius(10), s.Background(panel), s.TextColor(white)).Children(func() {
					title("退出登录")
					ui.Text("退出将断开语音和共享，清空未保存的草稿，并重启到登录页。")
					note("原版 cdapp 的登录状态不受影响。")
					ui.Row().Style(s.Justify(s.End), s.Gap(10)).Children(func() {
						a.action("取消", nil, closePanel)
						a.action("确认退出登录", nil, func() {
							closePanel()
							if err := a.logout(func() { mygo.App.Relaunch() }); err != nil {
								a.notice.Set(err.Error())
							}
						}).Style(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#FFFFFF")))
					})
				})
			})
		})
	})
}
