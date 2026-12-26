package app

import (
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageSwitch(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	base, err := defaultStorage()
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	var a *state
	w := ui.NewTester(func() { a = newState(); a.render() }, 1000, 660)
	defer w.Close()
	w.Advance(time.Second)
	a.reduce.Set(true)
	w.Frame()
	for _, name := range []string{"audio.json", "activity.json", "voice-3131.json", "emoji-3131.json", "folders-3131.json", "unrelated.json"} {
		if err := os.WriteFile(filepath.Join(base, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a.emojis.path = filepath.Join(base, "emoji-3131.json")
	a.rail.path = filepath.Join(base, "folders-3131.json")
	a.media.prefsPath = filepath.Join(base, "voice-3131.json")
	if err := a.relocate(dest); err != nil {
		t.Fatal(err)
	}
	root, err := storageRoot()
	if err != nil || filepath.Dir(root) != dest {
		t.Fatal(root, err)
	}
	for _, path := range []string{a.config, a.emojis.path, a.rail.path, a.media.prefsPath, filepath.Join(root, "audio.json"), filepath.Join(root, "activity.json")} {
		if filepath.Dir(path) != root {
			t.Fatal(path)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = os.Stat(filepath.Join(root, "unrelated.json")); !os.IsNotExist(err) {
		t.Fatal("复制了无关文件", err)
	}
	a.reduce.Set(false)
	w.Frame()
	old, err := os.ReadFile(filepath.Join(base, "motion.json"))
	if err != nil || string(old) != "true" {
		t.Fatal("旧副本被改写", err)
	}
	click := func(name string) {
		t.Helper()
		if err := w.Click(name); err != nil {
			t.Fatal(err, w.Texts())
		}
		w.Advance(time.Second)
	}
	click("设置")
	click("存储")
	click("恢复默认位置")
	click("取消")
	if filepath.Dir(a.config) != root {
		t.Fatal("取消时不应切换目录")
	}
	click("恢复默认位置")
	click("确认迁移")
	next, err := storageRoot()
	if err != nil || filepath.Dir(next) != base || !w.HasText("新位置已生效") {
		t.Fatal(err, next, w.Texts())
	}
	b, err := os.ReadFile(filepath.Join(next, "motion.json"))
	if err != nil || string(b) != "false" {
		t.Fatal("迁移丢失最新设置", err)
	}
	if err := a.relocate(filepath.Join(dest, "missing")); err == nil {
		t.Fatal("目标路径不存在")
	}
	if dir, err := storageRoot(); err != nil || dir != next {
		t.Fatal(dir, err)
	}
	if err := saveLocation(base, filepath.Join(dest, "mycd-data-missing")); err != nil {
		t.Fatal(err)
	}
	if _, err := storageRoot(); !os.IsNotExist(err) {
		t.Fatal("目录不可用时必须报错", err)
	}
}
