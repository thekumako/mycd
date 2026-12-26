package kook

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const ManageRoles VoiceAccess = 1 << 10

func (v GuildView) Permissions(me ID, rules ChannelRules) VoiceAccess {
	if me != "" && me == v.Owner {
		return ^VoiceAccess(0)
	}
	return v.access.access(me, rules)
}

func (r PermissionRule) target() (map[string]any, error) {
	if r.UserID != "" && r.Role == "" {
		return map[string]any{"user_id": r.UserID}, nil
	}
	n, err := strconv.ParseUint(string(r.Role), 10, 63)
	if err != nil || r.UserID != "" {
		return nil, errors.New("权限目标无效")
	}
	return map[string]any{"role_id": n}, nil
}

func (r ChannelRules) All() []PermissionRule { return slices.Concat(r.Roles, r.Users) }
func (r ChannelRules) At(i int) PermissionRule {
	if i < len(r.Roles) {
		return r.Roles[i]
	}
	return r.Users[i-len(r.Roles)]
}
func (r ChannelRules) Index(t PermissionRule) int {
	for i, v := range r.Roles {
		if t.Role != "" && v.Role == t.Role {
			return i
		}
	}
	for i, v := range r.Users {
		if t.UserID != "" && v.UserID == t.UserID {
			return len(r.Roles) + i
		}
	}
	return -1
}
func (r ChannelRules) With(t PermissionRule, remove bool) ChannelRules {
	i := r.Index(t)
	var list *[]PermissionRule
	if t.Role != "" {
		list = &r.Roles
	} else {
		list = &r.Users
		if i >= 0 {
			i -= len(r.Roles)
		}
	}
	*list = slices.Clone(*list)
	switch {
	case remove:
		*list = slices.Delete(*list, i, i+1)
	case i < 0:
		*list = append(*list, t)
	default:
		(*list)[i] = t
	}
	return r
}

func (c *Client) Rules(ctx context.Context, id ID) (ChannelRules, error) {
	var r ChannelRules
	if err := c.call(ctx, "/api/v2/channel-roles?channel_id="+url.QueryEscape(string(id)), nil, &r); err != nil {
		return r, err
	}
	err := r.normalize()
	return r, err
}

func (r *ChannelRules) normalize() error {
	for i := range r.Users {
		u := &r.Users[i]
		if u.UserID == "" {
			u.UserID = u.User.ID
		}
		if u.UserID == "" {
			return errors.New("成员权限缺少用户 ID")
		}
	}
	for _, role := range r.Roles {
		if role.Role == "" {
			return errors.New("角色权限缺少角色 ID")
		}
	}
	if r.Index(PermissionRule{Role: "0"}) < 0 {
		r.Roles = append([]PermissionRule{{Role: "0"}}, r.Roles...)
	}
	return nil
}

func (c *Client) PermissionMembers(ctx context.Context, guild ID, query string, page int) ([]User, error) {
	q := url.Values{"guild_id": {string(guild)}, "page": {strconv.Itoa(page)}, "page_size": {"20"}}
	if text := strings.TrimSpace(query); text != "" {
		q.Set("search", text)
	}
	var data struct{ Items []User }
	err := c.call(ctx, "/api/v3/guild/user-list?"+q.Encode(), nil, &data)
	return data.Items, err
}

var errSelfLock = errors.New("不可移除自己的权限管理能力")

func (c *Client) ChangeTarget(ctx context.Context, v GuildView, me, id ID, r ChannelRules, t PermissionRule, remove bool) (ChannelRules, error) {
	if t.Role == "0" {
		return r, errors.New("不能增删全体成员")
	}
	if remove != (r.Index(t) >= 0) {
		return r, errors.New("权限目标已变更，请重新加载")
	}
	body, err := t.target()
	if err != nil {
		return r, err
	}
	t.Allow, t.Deny = 0, 0
	next := r.With(t, remove)
	if v.Permissions(me, r)&ManageRoles == 0 || v.Permissions(me, next)&ManageRoles == 0 {
		return r, errSelfLock
	}
	path, method := "/api/v2/channel-roles", http.MethodPost
	if remove {
		path += "/" + url.PathEscape(string(id))
		method = http.MethodDelete
	} else {
		body["channel_id"] = id
	}
	if err = c.request(ctx, method, path, body, nil, ""); err != nil {
		return r, err
	}
	next.Sync = false
	return next, nil
}

func (c *Client) SyncRules(ctx context.Context, v GuildView, me ID, ch Channel, r ChannelRules) (ChannelRules, error) {
	if ch.Parent == "" || ch.Parent == "0" {
		return r, errors.New("频道没有上级分组")
	}
	parent, err := c.Rules(ctx, ch.Parent)
	if err != nil {
		return r, err
	}
	if v.Permissions(me, r)&ManageRoles == 0 || v.Permissions(me, parent)&ManageRoles == 0 {
		return r, errSelfLock
	}
	next := ChannelRules{Sync: true}
	if err = c.request(ctx, http.MethodPatch, "/api/v2/channel-roles/sync/"+url.PathEscape(string(ch.ID)), nil, &next, ""); err != nil {
		return r, err
	}
	if err = next.normalize(); err != nil {
		return r, err
	}
	return next, nil
}

func (v GuildView) ruleOrder(me ID, r, draft ChannelRules) ([]PermissionRule, error) {
	var pending, order []PermissionRule
	base := r.All()
	access := v.Permissions(me, r)
	if access&ManageRoles == 0 {
		return nil, errors.New("没有管理权限")
	}
	for _, t := range draft.All() {
		i := r.Index(t)
		if i < 0 {
			return nil, errors.New("权限目标已变更")
		}
		old := base[i]
		mask := (old.Allow ^ t.Allow) | (old.Deny ^ t.Deny)
		if mask&^access != 0 {
			return nil, errors.New("不能调整自己未拥有的权限")
		}
		if mask != 0 {
			pending = append(pending, t)
		}
	}
	// 逐项 PATCH 时，每一步都要能继续管理后面的目标。
	for len(pending) > 0 {
		i := slices.IndexFunc(pending, func(t PermissionRule) bool { return v.Permissions(me, r.With(t, false))&ManageRoles != 0 })
		if i < 0 {
			return nil, errSelfLock
		}
		t := pending[i]
		order = append(order, t)
		r = r.With(t, false)
		pending = slices.Delete(pending, i, i+1)
	}
	return order, nil
}

func (c *Client) SaveRules(ctx context.Context, v GuildView, me, id ID, r, draft ChannelRules) (ChannelRules, error) {
	order, err := v.ruleOrder(me, r, draft)
	if err != nil {
		return r, err
	}
	for _, t := range order {
		body, err := t.target()
		if err != nil {
			return r, err
		}
		t.Allow &^= t.Deny
		body["allow"], body["deny"] = t.Allow, t.Deny
		result := struct{ Allow, Deny VoiceAccess }{t.Allow, t.Deny}
		if err = c.request(ctx, http.MethodPatch, "/api/v2/channel-roles/"+url.PathEscape(string(id)), body, &result, ""); err != nil {
			return r, fmt.Errorf("保存权限失败: %w", err)
		}
		t.Allow, t.Deny = result.Allow, result.Deny
		r = r.With(t, false)
		r.Sync = false
		if v.Permissions(me, r)&ManageRoles == 0 {
			return r, errSelfLock
		}
	}
	return r, nil
}
