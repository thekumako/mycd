package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var preferenceFile = regexp.MustCompile(`^(motion|theme|activity|audio|(emoji|voice|folders)-[0-9a-f]+)\.json$`)

func defaultStorage() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "cdapp-go"), nil
}

func storageRoot() (string, error) {
	base, err := defaultStorage()
	if err != nil {
		return "", err
	}
	file := filepath.Join(base, "location.json")
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return base, nil
	}
	if err != nil {
		return "", err
	}
	var root string
	if err = json.Unmarshal(b, &root); err != nil {
		return "", fmt.Errorf("读取 %s 失败: %w", file, err)
	}
	if strings.EqualFold(base, root) {
		return base, nil
	}
	if !filepath.IsAbs(root) || !strings.HasPrefix(filepath.Base(root), "mycd-data-") {
		return "", fmt.Errorf("%s 的数据路径无效", file)
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s 不是目录", root)
	}
	marker, err := os.ReadFile(filepath.Join(root, ".mycd"))
	if err != nil {
		return "", err
	}
	if string(marker) != "mycd" {
		return "", fmt.Errorf("数据目录标记无效 %s", root)
	}
	return root, nil
}

func saveLocation(base, root string) error {
	if err := os.MkdirAll(base, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(base, "location-*.tmp")
	if err != nil {
		return err
	}
	writeErr := json.NewEncoder(f).Encode(root)
	if err = errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(base, "location.json"))
}

func (a *state) relocate(parent string) error {
	base, err := defaultStorage()
	if err != nil {
		return err
	}
	source := filepath.Dir(a.config)
	if strings.EqualFold(filepath.Clean(parent), source) {
		return errors.New("已是当前数据位置")
	}
	if err = os.MkdirAll(base, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	dest, err := os.MkdirTemp(parent, "mycd-data-")
	if err != nil {
		return err
	}
	for _, item := range entries {
		name := item.Name()
		if !preferenceFile.MatchString(name) {
			continue
		}
		path := filepath.Join(source, name)
		if !item.Type().IsRegular() {
			return fmt.Errorf("设置文件类型无效 %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !json.Valid(data) {
			return fmt.Errorf("设置文件损坏 %s", path)
		}
		if err = os.WriteFile(filepath.Join(dest, name), data, 0600); err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(dest, ".mycd"), []byte("mycd"), 0600); err != nil {
		return err
	}
	if err = saveLocation(base, dest); err != nil {
		return err
	}
	for _, path := range []*string{&a.config, &a.rail.path, &a.media.prefsPath, &a.emojis.path} {
		if *path != "" {
			*path = filepath.Join(dest, filepath.Base(*path))
		}
	}
	return nil
}

func (a *state) storagePanel() {
	base, err := defaultStorage()
	if err != nil {
		note(err.Error())
		return
	}
	current := ui.NewSignal(filepath.Dir(a.config))
	target := ui.NewSignal("")
	status := ui.NewSignal("")
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	choose := func() {
		win := a.window()
		async(ctx, func() ([]string, error) {
			return mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Directory: true, CreateDirectories: true, Title: "选择数据位置"})
		}, func(paths []string, err error) {
			if err != nil {
				status.Set(err.Error())
				return
			}
			if len(paths) > 0 {
				target.Set(paths[0])
				status.Set("")
			}
		})
	}
	settingsGroup(func() {
		settingRow("数据位置", func() {
			a.action("复制路径", nil, func() { ui.Current().Clipboard().SetText(current.Peek()); status.Set("已复制路径") })
		})
		ui.Text(current.Get).Style(s.TextColor(soft), s.MaxLines(3), s.Ellipsis("…"))
		divider()
		ui.Row().Style(s.Gap(10)).Children(func() {
			a.action("更改位置", nil, choose)
			ui.Show(func() bool {
				return !strings.EqualFold(current.Get(), base) && !strings.EqualFold(filepath.Dir(current.Get()), base)
			}, func() {
				a.action("恢复默认位置", nil, func() { target.Set(base); status.Set("") })
			})
		})
	})
	note("包含外观、语音、提示音、动态、最近表情和服务器文件夹设置。")
	note("登录凭证和音视频组件保留在原位置。")
	ui.Text(status.Get).Style(s.TextColor(soft))
	ui.Dynamic(func() {
		path := target.Get()
		if path == "" {
			return
		}
		ui.Overlay(func() {
			ui.Box().Modal().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Hex("#05080F").Alpha(.63))).Children(func() {
				closePanel := func() { target.Set("") }
				ui.Shortcut(0, ui.KeyEscape, closePanel)
				ui.Column().Style(a.dialogMotion(), s.Width(440), s.Padding(22), s.Gap(14), s.Radius(10), s.Background(panel), s.TextColor(white)).Children(func() {
					title("更改数据位置")
					ui.Text(path).Style(s.MaxLines(4), s.Ellipsis("…")).Tooltip(path)
					note("将在这里新建文件夹并切换到新副本，原文件保留。")
					ui.Row().Style(s.Justify(s.End), s.Gap(10)).Children(func() {
						a.action("取消", nil, closePanel)
						a.action("确认迁移", nil, func() {
							closePanel()
							if err := a.relocate(path); err != nil {
								status.Set("迁移失败 " + err.Error())
								return
							}
							current.Set(filepath.Dir(a.config))
							status.Set("新位置已生效")
						}).Style(s.Background(blue), s.TextColor(s.Hex("#FFFFFF")))
					})
				})
			})
		})
	})
}

func (a *state) storageRecovery() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(panel), s.TextColor(white), s.Gap(14)).Children(func() {
		title("无法打开数据目录")
		ui.Text(a.notice.Get).Style(s.MaxWidth(680))
		a.action("重新启动", nil, func() { mygo.App.Relaunch() })
		confirm := ui.NewSignal(false)
		ui.Show(confirm.Get, func() {
			note("将读取初始默认目录中的设置并重启，不会删除其他副本。")
			ui.Row().Style(s.Gap(8)).Children(func() {
				a.action("取消", nil, func() { confirm.Set(false) })
				a.action("确认并重启", nil, func() {
					base, err := defaultStorage()
					if err == nil {
						err = saveLocation(base, base)
					}
					if err != nil {
						a.notice.Set(err.Error())
						return
					}
					mygo.App.Relaunch()
				})
			})
		}, func() { a.action("使用初始默认目录", nil, func() { confirm.Set(true) }) })
		a.action("退出", nil, func() { mygo.App.Quit() })
	})
}
