package app

import (
	"cdapp-go/internal/kook"
	"context"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

//go:embed emoji.json
var emojiData []byte

var smileIcon = glyph("M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M8 14q4 5 8 0M9 9v1M15 9v1")
var emojiCategories = []string{"笑脸与情感", "人与身体", "", "动物与自然", "食物与饮料", "旅行与地点", "活动", "物品", "符号", "旗帜"}

type emojiCache struct {
	account *kook.Client
	groups  []kook.EmojiGroup
	recent  []string
	path    string
}

type unicodeEntry struct {
	Unicode, Label string
	Tags           []string
	Group          *int
	Order          int
}
type unicodeList struct {
	groups [][]kook.Emoji
	tags   map[string]string
}

var loadUnicode = sync.OnceValues(func() (*unicodeList, error) {
	var data struct{ Items []unicodeEntry }
	if err := json.Unmarshal(emojiData, &data); err != nil {
		return nil, fmt.Errorf("解析中文表情数据: %w", err)
	}
	slices.SortStableFunc(data.Items, func(a, b unicodeEntry) int { return a.Order - b.Order })
	out := &unicodeList{groups: make([][]kook.Emoji, len(emojiCategories)), tags: map[string]string{}}
	for _, item := range data.Items {
		if item.Group == nil || *item.Group < 0 || *item.Group >= len(emojiCategories) || emojiCategories[*item.Group] == "" || item.Unicode == "" {
			continue
		}
		i := *item.Group
		out.groups[i] = append(out.groups[i], kook.Emoji{ID: item.Unicode, Name: item.Label})
		out.tags[item.Unicode] = strings.ToLower(strings.Join(item.Tags, " "))
	}
	return out, nil
})

func (a *state) emojiCache() *emojiCache {
	c, id := a.account.Peek(), a.me.Peek().ID
	path := ""
	if a.config != "" && id != "" {
		path = filepath.Join(filepath.Dir(a.config), "emoji-"+hex.EncodeToString([]byte(id))+".json")
	}
	if a.emojis.account != c || a.emojis.path != path {
		a.emojis = emojiCache{account: c, path: path}
		if path != "" {
			b, err := os.ReadFile(path)
			if err == nil {
				err = json.Unmarshal(b, &a.emojis.recent)
			}
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				a.notice.Set("读取最近表情失败 " + err.Error())
			}
		}
	}
	return &a.emojis
}
func (c *emojiCache) remember(id string) error {
	c.recent = append([]string{id}, slices.DeleteFunc(c.recent, func(k string) bool { return k == id })...)
	c.recent = c.recent[:min(len(c.recent), 24)]
	if c.path == "" {
		return nil
	}
	b, err := json.Marshal(c.recent)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(c.path), 0700); err != nil {
		return err
	}
	return os.WriteFile(c.path, b, 0600)
}

func emojiSearch(groups []kook.EmojiGroup, tags map[string]string, query string) []kook.Emoji {
	var buckets [4][]kook.Emoji
	q := strings.ToLower(strings.Trim(strings.TrimSpace(query), ":"))
	if q == "" {
		return nil
	}
	for _, g := range groups {
		for _, e := range g.Items {
			name := strings.ToLower(e.Name)
			var rank int
			switch {
			case name == q || e.ID == q:
				rank = 0
			case strings.HasPrefix(name, q):
				rank = 1
			case strings.Contains(name, q):
				rank = 2
			case strings.Contains(tags[e.ID], q):
				rank = 3
			default:
				continue
			}
			buckets[rank] = append(buckets[rank], e)
		}
	}
	out := slices.Concat(buckets[:]...)
	return out[:min(160, len(out))]
}

func emojiRestriction(e kook.Emoji, guild kook.ID) string {
	if e.Guild == "" || e.Guild == guild {
		return ""
	}
	if guild == "" {
		return "私信中不能使用服务器表情"
	}
	return "只能在所属服务器中使用"
}

var emojiFont = sync.OnceValues(func() (font.Cmap, error) {
	dir, err := windows.GetWindowsDirectory()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(dir, "Fonts", "seguiemj.ttf"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	loader, err := opentype.NewLoader(f)
	if err != nil {
		return nil, err
	}
	raw, err := loader.RawTable(opentype.MustNewTag("cmap"))
	if err != nil {
		return nil, err
	}
	table, _, err := tables.ParseCmap(raw)
	if err != nil {
		return nil, err
	}
	cmap, _, err := font.ProcessCmap(table, 0)
	return cmap, err
})

func emojiGlyph(e kook.Emoji, size float32) {
	if src := kook.EmojiURL(e.ID); src != "" {
		picture(src, 96, func(img *ui.ImageElement, _, _ float32) { img.Fit(ui.Contain).Style(s.Size(size)) })
	} else {
		if cmap, err := emojiFont(); err == nil {
			first, _ := utf8.DecodeRuneInString(e.ID)
			if _, ok := cmap.Lookup(first); !ok {
				ui.Text(e.Name).Style(s.FontSize(11), s.MaxWidth(36), s.MaxLines(2), s.Ellipsis("…"))
				return
			}
		}
		ui.Text(e.ID).Style(s.FontSize(size-3), s.MaxLines(1))
	}
}

func (a *state) emojiPicker(anchor ui.Element, open *ui.Signal[bool], ch kook.Channel, pick func(kook.Emoji)) {
	ui.Popover(anchor, open, func(box ui.Element) {
		box.Style(s.Width(472), s.Height(384), s.Padding(10), s.Gap(8), s.Background(panel), s.Radius(10))
		library, err := loadUnicode()
		if err != nil {
			note(err.Error())
			return
		}
		if _, err := emojiFont(); err != nil {
			a.notice.Set("无法读取系统表情字体 " + err.Error())
		}
		guild := a.guild.Peek().ID
		if ch.Direct != "" {
			guild = ""
		}
		cache := a.emojiCache()
		custom := ui.NewSignal(&cache.groups)
		failure, loading := ui.NewSignal(""), ui.NewSignal(false)
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		load := func() {
			client := cache.account
			loading.Set(true)
			failure.Set("")
			async(ctx, func() ([]kook.EmojiGroup, error) { return client.Emojis(ctx) }, func(groups []kook.EmojiGroup, err error) {
				loading.Set(false)
				if err != nil {
					failure.Set(err.Error())
				} else if cache.account == client {
					cache.groups = groups
				}
				custom.Set(&groups)
			})
		}
		if cache.groups == nil {
			load()
		}
		query, tab := ui.NewSignal(""), ui.NewSignal("最近")
		activeIndex := ui.NewSignal(0)
		var items []kook.Emoji
		var grid *ui.ListElement[int, int]
		var input *ui.TextInputElement
		choose := func(i int) {
			if i < 0 || i >= len(items) {
				return
			}
			e := items[i]
			if emojiRestriction(e, guild) != "" {
				return
			}
			open.Set(false)
			if err := cache.remember(e.ID); err != nil {
				a.notice.Set("保存最近表情失败 " + err.Error())
			}
			pick(e)
		}
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			input = ui.TextInput(query).Placeholder("搜索表情").OnSubmit(func() { choose(activeIndex.Peek()) })
			input.AutoFocus().Style(s.Grow(1), s.Width(0), s.Background(ink)).OnKey(func(e ui.KeyEvent) bool {
				if input.Composing() || len(items) == 0 {
					return false
				}
				step := map[ui.Key]int{ui.KeyLeft: -1, ui.KeyRight: 1, ui.KeyDown: 8, ui.KeyUp: -8}[e.Key]
				if step == 0 || query.Peek() != "" && (step == 1 || step == -1) {
					return false
				}
				n := max(0, min(len(items)-1, activeIndex.Peek()+step))
				activeIndex.Set(n)
				grid.ScrollTo(n/8, s.Center)
				return true
			})
			tool("刷新表情", refreshIcon, nil, load).Disabled(loading.Get)
		})
		ui.Dynamic(func() {
			groups := slices.Clone(*custom.Get())
			all := map[string]kook.Emoji{}
			for i, name := range emojiCategories {
				if name != "" {
					groups = append(groups, kook.EmojiGroup{Name: name, Items: library.groups[i]})
				}
			}
			for _, g := range groups {
				for _, e := range g.Items {
					all[e.ID] = e
				}
			}
			var recent []kook.Emoji
			for _, id := range cache.recent {
				if e, ok := all[id]; ok {
					recent = append(recent, e)
				}
			}
			ui.Row().Style(s.Grow(1), s.Height(0), s.Gap(8), s.Align(s.Stretch)).Children(func() {
				ui.ScrollView().Style(s.Width(112), s.Shrink(0)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						button := func(key, name string) {
							a.action(name, func() bool { return tab.Get() == key && query.Get() == "" }, func() { query.Set(""); tab.Set(key); input.Focus() }).Style(s.PaddingX(6), s.Height(30), s.Overflow(s.Clip))
						}
						button("最近", "最近使用")
						for _, g := range groups {
							if !g.Unlisted || g.Guild == guild {
								button(string(g.Guild)+g.Name, g.Name)
							}
						}
					})
				})
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(5)).Children(func() {
					ui.Dynamic(func() {
						q, key := strings.TrimSpace(query.Get()), tab.Get()
						items = nil
						activeIndex.Set(0)
						if q != "" {
							items = emojiSearch(groups, library.tags, q)
						} else if key == "最近" {
							items = recent
							if len(items) == 0 {
								items = library.groups[0]
								note("笑脸与情感")
							}
						} else {
							for _, g := range groups {
								if string(g.Guild)+g.Name == key {
									items = g.Items
									break
								}
							}
						}
						if len(items) == 0 {
							note("暂无匹配的表情")
							return
						}
						visible := items
						rows := make([]int, (len(visible)+7)/8)
						for i := range rows {
							rows[i] = i
						}
						grid = ui.List(func() []int { return rows }, func(i int) int { return i }, func(r int, _ ui.ListRow) {
							ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
								for i := r * 8; i < min(len(visible), r*8+8); i++ {
									idx := i
									item := visible[idx]
									reason := emojiRestriction(item, guild)
									hint := item.Name
									if reason != "" {
										hint += "  " + reason
									}
									cell := ui.Box().Label(item.Name).Tooltip(hint).Style(s.Size(38), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Background(func() s.Color {
										if activeIndex.Get() == idx {
											return active
										}
										return panel
									})).OnHover(func(on bool) {
										if on {
											activeIndex.Set(idx)
										}
									})
									if reason != "" {
										cell.Style(s.Opacity(.38))
									} else {
										cell.Style(s.Cursor(s.CursorPointer)).OnClick(func() { choose(idx) })
									}
									cell.Children(func() { emojiGlyph(item, 27) })
								}
							})
						}).RowHeight(40).RowStyle(s.Of(s.Padding(0))).Style(s.Grow(1), s.Height(0), s.Padding(0), s.Background(panel))
						ui.Text(func() string {
							e := visible[min(activeIndex.Get(), len(visible)-1)]
							return strings.TrimSpace(e.Name + "  " + emojiRestriction(e, guild))
						}).Style(s.MaxLines(1), s.TextColor(soft), s.FontSize(13))
					})
				})
			})
		})
		ui.Dynamic(func() {
			if loading.Get() {
				note("正在加载自定义表情")
			} else if msg := failure.Get(); msg != "" {
				ui.Text(msg).Tooltip(msg).Style(s.MaxLines(1), s.Ellipsis("…"), s.TextColor(soft))
			}
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 7})
}

var reactionCode = regexp.MustCompile(`\[#([0-9]{1,7});\]`)

func reactionText(value string) string {
	return reactionCode.ReplaceAllStringFunc(value, func(code string) string {
		n, err := strconv.Atoi(code[2 : len(code)-2])
		if err != nil || n < 32 || !utf8.ValidRune(rune(n)) {
			return code
		}
		return string(rune(n))
	})
}
