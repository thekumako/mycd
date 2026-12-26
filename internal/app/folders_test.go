package app

import (
	"cdapp-go/internal/kook"
	"reflect"
	"testing"
)

func TestGuildFolderDrop(t *testing.T) {
	base := []kook.Folder{
		{ID: "a", Guilds: []kook.ID{"1", "2", "3"}},
		standalone("4"),
		{ID: "b", Guilds: []kook.ID{"5"}},
	}
	drag := func(i, j int) guildDrag { return guildDrag{&base, i, j} }
	for _, tc := range []struct {
		name     string
		src, dst guildDrag
		zone     int
		want     string
	}{
		{"组内移到末尾", drag(0, 0), drag(0, 2), 1, "a:231/:4/b:5/"},
		{"组内移到开头", drag(0, 2), drag(0, 0), -1, "a:312/:4/b:5/"},
		{"移入另一组", drag(0, 1), drag(2, -1), 0, "a:13/:4/b:52/"},
		{"移出至组前", drag(0, 1), drag(0, -1), -1, ":2/a:13/:4/b:5/"},
		{"移出最后一项", drag(2, 0), drag(2, -1), 1, "a:123/:4/:5/"},
		{"跨组插入", drag(2, 0), drag(0, 1), 1, "a:1253/:4/"},
		{"移动整组", drag(0, -1), drag(2, -1), 1, ":4/b:5/a:123/"},
		{"顶层插入组内", drag(1, -1), drag(0, 2), -1, "a:1243/b:5/"},
		{"禁止嵌套", drag(0, -1), drag(2, -1), 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list := moveGuild(tc.src, tc.dst, tc.zone)
			got := ""
			for _, f := range list {
				got += string(f.ID) + ":"
				for _, id := range f.Guilds {
					got += string(id)
				}
				got += "/"
			}
			if got != tc.want {
				t.Fatalf("排序结果 %q，预期 %q", got, tc.want)
			}
			if !reflect.DeepEqual(base[0].Guilds, []kook.ID{"1", "2", "3"}) || base[2].Guilds[0] != "5" {
				t.Fatal("原始顺序被修改，无法回滚")
			}
		})
	}
}
