package kook

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"
)

type ChannelOptions struct {
	Password *string
	Private  bool
	Roles    []ID
}

func (c *Client) ChannelDetail(ctx context.Context, id ID) (Channel, error) {
	var ch Channel
	if err := c.call(ctx, "/api/v2/channels/"+url.PathEscape(string(id)), nil, &ch); err != nil {
		return ch, err
	}
	if ch.ID != id || ch.Name == "" {
		return Channel{}, errors.New("KOOK 返回的频道详情无效")
	}
	if ch.Type == 0 {
		ch.Category = true
	}
	return ch, nil
}

func (c *Client) ConfigureChannel(ctx context.Context, guild ID, old, ch Channel, opt ChannelOptions, v GuildView, me ID) (Channel, error) {
	if !opt.Private {
		return c.saveChannel(ctx, guild, old, ch, opt.Password)
	}
	if old.ID != "" || bool(ch.Category) || me == "" || v.Permissions(me, ChannelRules{})&ManageRoles == 0 || !v.CanManage(me, Channel{}) {
		return Channel{}, errors.New("仅可在拥有管理角色权限时创建私密频道")
	}
	for _, id := range opt.Roles {
		if id == "0" || !slices.ContainsFunc(v.Roles, func(r Role) bool { return r.ID == id }) {
			return Channel{}, errors.New("私密频道的角色已变更")
		}
	}
	// 创建和授权是多次请求，切换服务器后仍须完成授权或回滚。
	op, cancel := context.WithTimeout(context.WithoutCancel(ctx), 90*time.Second)
	defer cancel()
	saved, err := c.saveChannel(op, guild, old, ch, opt.Password)
	if err != nil {
		return Channel{}, err
	}
	if slices.ContainsFunc(v.Channels, func(existing Channel) bool { return existing.ID == saved.ID }) {
		return Channel{}, errors.New("创建返回了已有频道 ID，已停止后续权限操作")
	}
	if err = c.privateRules(op, v, me, saved.ID, opt.Roles); err == nil {
		return saved, nil
	}
	rollback, stop := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
	defer stop()
	if undo := c.DeleteChannel(rollback, saved.ID); undo != nil {
		return saved, fmt.Errorf("私密权限设置失败：%w，频道 %s 回滚失败，请立即检查可见范围：%w", err, saved.ID, undo)
	}
	return Channel{}, fmt.Errorf("私密权限设置失败，已撤销本次创建：%w", err)
}

func (c *Client) privateRules(ctx context.Context, v GuildView, me, id ID, roles []ID) error {
	r, err := c.Rules(ctx, id)
	if err != nil {
		return err
	}
	apply := func(t PermissionRule, allow bool) error {
		if r.Index(t) < 0 {
			r, err = c.ChangeTarget(ctx, v, me, id, r, t, false)
			if err != nil {
				return err
			}
		}
		t = r.At(r.Index(t))
		t.Allow &^= ChannelView
		t.Deny &^= ChannelView
		if allow {
			t.Allow |= ChannelView
		} else {
			t.Deny |= ChannelView
		}
		r, err = c.SaveRules(ctx, v, me, id, r, r.With(t, false))
		return err
	}
	self := v.Permissions(me, ChannelRules{}) != ^VoiceAccess(0)
	if self {
		if err := apply(PermissionRule{UserID: me}, true); err != nil {
			return err
		}
	}
	if err := apply(PermissionRule{Role: "0"}, false); err != nil {
		return err
	}
	for _, role := range roles {
		if err := apply(PermissionRule{Role: role}, true); err != nil {
			return err
		}
	}
	r, err = c.Rules(ctx, id)
	if err != nil {
		return err
	}
	if r.At(r.Index(PermissionRule{Role: "0"})).Deny&ChannelView == 0 {
		return errors.New("全体成员仍可查看频道")
	}
	for _, t := range r.All() {
		if t.Allow&ChannelView != 0 && t.UserID != me && !slices.Contains(roles, t.Role) {
			return errors.New("频道继承了额外的查看权限")
		}
	}
	for _, role := range roles {
		i := r.Index(PermissionRule{Role: role})
		if i < 0 || r.At(i).Allow&ChannelView == 0 {
			return fmt.Errorf("角色 %s 查看权限未生效", role)
		}
	}
	if v.Permissions(me, r)&ChannelView == 0 {
		return errors.New("创建者没有查看权限")
	}
	return nil
}
