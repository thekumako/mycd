package rtc

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestInstalledMedia(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Fatal("需要 Windows x64")
	}
	if unsafe.Sizeof(Source{}) != 552 || unsafe.Sizeof(Live{}) != 72 || unsafe.Sizeof(Watch{}) != 48 {
		t.Fatal("原生参数布局与 C++ 不一致")
	}
	for _, v := range []int32{0, 1} {
		if err := SDK(v); err != nil {
			t.Fatal(err)
		}
	}
	sources := make([]Source, 256)
	n := Sources(&sources[0], int32(len(sources)))
	if n < 1 {
		t.Fatalf("未能枚举共享源 %d", n)
	}
	t.Logf("共享源数量 %d", n)
}
