package rtc

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCacheRepair(t *testing.T) {
	root := t.TempDir()
	dir, err := unpack(root)
	if err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(dir, "agora", "4.6.2.70", "agora_rtc_sdk.dll")
	damaged := filepath.Join(dir, "cdapp-media.dll")
	missing := filepath.Join(dir, "volc", "3.58.1.100", "AUDIO_MODEL", "models", "crn.model")
	before, err := os.ReadFile(damaged)
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(1600000000, 0)
	if err = os.Chtimes(good, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(damaged, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(missing, missing+".test"); err != nil {
		t.Fatal(err)
	}
	again, err := unpack(root)
	if err != nil {
		t.Fatal(err)
	}
	if again != dir {
		t.Fatal("相同版本缓存路径发生变化")
	}
	after, err := os.ReadFile(damaged)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("损坏组件未恢复")
	}
	if _, err = os.Stat(missing); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(good)
	if err != nil {
		t.Fatal(err)
	}
	if !st.ModTime().Equal(stamp) {
		t.Fatal("完好组件被重复释放")
	}
}
