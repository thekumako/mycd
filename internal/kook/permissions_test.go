package kook

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestManageOwnPermissions(t *testing.T) {
	v := GuildView{access: voiceRoles{Mine: []ID{"7"}}}
	r := ChannelRules{Roles: []PermissionRule{{Role: "0", Allow: ManageRoles}, {Role: "7"}}}
	locked := r.With(PermissionRule{Role: "0", Deny: ManageRoles}, false)
	if _, err := v.ruleOrder("2", r, locked); !errors.Is(err, errSelfLock) {
		t.Fatalf("未阻止撤销自身权限 %v", err)
	}
	draft := locked.With(PermissionRule{Role: "7", Allow: ManageRoles}, false)
	order, err := v.ruleOrder("2", r, draft)
	if err != nil || len(order) != 2 || order[0].Role != "7" {
		t.Fatalf("保存顺序将导致失去管理权限 %v %v", order, err)
	}
	if _, err = v.ruleOrder("2", r, r.With(PermissionRule{Role: "7", Allow: ChannelSend}, false)); err == nil {
		t.Fatal("允许授予自己没有的权限")
	}
	if _, err = new(Client).ChangeTarget(t.Context(), v, "2", "4", draft, draft.Roles[1], true); !errors.Is(err, errSelfLock) {
		t.Fatal("允许移除自身管理角色")
	}
	if _, err = new(Client).ChangeTarget(t.Context(), v, "2", "4", r, r.Roles[0], true); err == nil {
		t.Fatal("允许删除全体成员")
	}
	old := transport
	defer func() { transport = old }()
	transport = &http.Client{Transport: voiceFixture(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.RequestURI() != "/api/v2/channel-roles?channel_id=3" {
			t.Fatalf("错误同步分组权限 %s", req.Method)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"permission_overwrites":[{"role_id":0,"deny":1024}],"permission_users":[]}`))}, nil
	})}
	if _, err = new(Client).SyncRules(t.Context(), v, "2", Channel{ID: "4", Parent: "3"}, r); !errors.Is(err, errSelfLock) {
		t.Fatalf("未阻止同步导致的权限丢失 %v", err)
	}
}
