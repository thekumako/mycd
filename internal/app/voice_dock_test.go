package app

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/voice"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestBeforeJoinSwitches(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	w := ui.NewTester(func() {
		a = newState()
		a.audio = &audioPrefs{cfg: ui.NewSignal(audioConfig{TalkKey: 5, Gain: 100, Output: 100})}
		a.loadMix("11")
		ui.Column().Style(s.Width(376), s.Height(500)).Children(func() { ui.Spacer(); a.accountDock() })
	}, 450, 500)
	defer w.Close()
	w.Advance(time.Second)
	click := func(name string) {
		t.Helper()
		if err := w.Click(name); err != nil {
			t.Fatal(err)
		}
		w.Advance(time.Second)
	}
	click("进房时开启麦克风")
	click("进房时停止收听")
	before := a.initialMix().Switches
	if !before.Mic || !before.Deaf || before.TalkKey != 5 || a.media.voice.Peek() != nil {
		t.Fatal("进房前的开关设置异常")
	}
	a.loadMix("12")
	if v := a.initialMix().Switches; v.Mic || v.Deaf {
		t.Fatal("沿用了其他账号的开关")
	}
	a.loadMix("11")
	w.Advance(time.Second)
	if a.initialMix().Switches != before {
		t.Fatal("账号开关未恢复")
	}
	click("进房时恢复收听")
	if v := a.initialMix().Switches; !v.Mic || v.Deaf {
		t.Fatal("恢复耳机后麦克风预设有误")
	}
	a.chooseTalkKey(0)
	a.loadMix("11")
	if a.initialMix().Switches.Mic {
		t.Fatal("改成自由说话后不应沿用开麦预设")
	}
}

func TestVoiceDirectoryJoin(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	ch := kook.Channel{ID: "5", Name: "训练场", Type: 2, Locked: true, ChannelRules: &kook.ChannelRules{Users: []kook.PermissionRule{{UserID: "11", Allow: kook.ChannelView | kook.VoiceConnect}}}}
	other := kook.Channel{ID: "6", Name: "休息室", Type: 2, Locked: true, ChannelRules: &kook.ChannelRules{Users: []kook.PermissionRule{{UserID: "11", Allow: kook.ChannelView}}}}
	w := ui.NewTester(func() {
		a = newState()
		a.me.Set(kook.User{ID: "11"})
		a.guild.Set(kook.Guild{ID: "1"})
		a.occupants.Set(&kook.Occupants{"5": {{ID: "12", Nickname: "小周"}}, "6": {}})
		ui.Column().Style(s.Width(300)).Children(func() {
			a.voiceChannel(ch)
			a.voiceChannel(other)
			ui.Button("其他控件")
		})
	}, 400, 440)
	defer w.Close()
	w.Advance(time.Second)
	click := func(name string) {
		t.Helper()
		if err := w.Click(name); err != nil {
			t.Fatal(err, w.Texts())
		}
		w.Frame()
	}
	if !w.HasText("小周") || a.media.voice.Peek() != nil {
		t.Fatal("未进入语音时的成员名单异常")
	}
	click("训练场")
	if !w.HasText("再次点击加入") || a.media.passwordDialog.Peek() != nil {
		t.Fatal("单击误入")
	}
	click("其他控件")
	if w.HasText("再次点击加入") {
		t.Fatal("失焦后仍然等待进入")
	}
	click("休息室")
	click("休息室")
	if a.media.passwordDialog.Peek() != nil {
		t.Fatal("无连接权限")
	}
	click("训练场")
	var ev kook.VoiceEvent
	ev.Type = "joined_channel"
	ev.Body.Channel.ID = "5"
	ev.Body.ID = "13"
	ev.Body.Username = "新成员"
	a.presence(ev)
	w.Frame()
	if !w.HasText("新成员") || !w.HasText("再次点击加入") {
		t.Fatal("成员更新导致选择丢失", w.Texts())
	}
	click("训练场")
	if a.media.passwordDialog.Peek() == nil {
		t.Fatal("第二次点击未进入密码框")
	}
	a.media.passwordDialog.Set(nil)
	click("训练场")
	w.Key(0, ui.KeyEnter)
	w.Frame()
	if a.media.passwordDialog.Peek() == nil {
		t.Fatal("键盘加入失败")
	}
}

func TestDockVolume(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	w := ui.NewTester(func() {
		a = newState()
		a.audio = &audioPrefs{cfg: ui.NewSignal(audioConfig{Output: 100, Gain: 86})}
		a.media.commands = make(chan voice.Command, 8)
		a.media.voice.Set(&voice.State{Status: "已连接", Mic: true})
		ui.Column().Style(s.Width(376), s.Height(500)).Children(func() { ui.Spacer(); a.accountDock() })
	}, 450, 500)
	defer w.Close()
	w.Advance(time.Second)
	if err := w.Hover("静音"); err != nil {
		t.Fatal(err)
	}
	w.Advance(time.Second)
	r, ok := w.Find("麦克风音量")
	if !ok {
		t.Fatal(w.Texts())
	}
	w.Drag(r.Center(), ui.Point{X: r.Center().X, Y: r.Y + 39})
	w.Frame()
	if a.audio.cfg.Peek().Gain != 150 || len(a.media.commands) != 0 {
		t.Fatal("调节麦克风不应触发静音")
	}
	if err := w.Hover("停止收听"); err != nil {
		t.Fatal(err)
	}
	w.Advance(time.Second)
	r, ok = w.Find("扬声器音量")
	if !ok || w.HasText("麦克风音量") {
		t.Fatal(w.Texts())
	}
	w.Scroll(r.Center(), 0, -40)
	w.Frame()
	if a.audio.cfg.Peek().Output != 105 {
		t.Fatal("输出音量未改变")
	}
	w.MoveTo(ui.Point{X: 50, Y: 60})
	w.Advance(time.Second)
	if w.HasText("扬声器音量") {
		t.Fatal("离开控件后滑块仍显示")
	}
}

func TestVoiceMemberSliders(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	var a *state
	w := ui.NewTester(func() {
		a = newState()
		a.me.Set(kook.User{ID: "11", Username: "自己"})
		m := a.media
		m.room = kook.Room{Guild: "1", Channel: "5", Me: "11"}
		m.voice.Set(&voice.State{Me: "11", Status: "已连接", Peers: []voice.Peer{{PeerID: "12", Username: "小周"}, {PeerID: "13", Username: "小林"}}})
		m.commands = make(chan voice.Command, 8)
		list := kook.Occupants{"5": {{ID: "12", Username: "小周"}, {ID: "13", Username: "小林"}}}
		list["5"][0].Live.On = true
		a.occupants.Set(&list)
		m.roomLive.Set(&list)
		ui.Column().Style(s.Width(300)).Children(func() { a.voiceChannel(kook.Channel{ID: "5", Type: 2, Name: "大厅"}) })
	}, 680, 540)
	defer w.Close()
	m := a.media
	w.Advance(time.Second)
	menu := func(name string) ui.Point {
		t.Helper()
		if err := w.RightClick(name); err != nil {
			t.Fatal(err)
		}
		w.Advance(time.Second)
		slider, ok := w.AccessByRole(ui.RoleSlider, "用户音量")
		if !ok {
			t.Fatal(w.Texts())
		}
		return slider.Bounds.Center()
	}
	p := menu("小周")
	shareSlider, ok := w.AccessByRole(ui.RoleSlider, "屏幕共享音量")
	if !ok {
		t.Fatal(w.Texts())
	}
	w.Scroll(shareSlider.Bounds.Center(), 0, 40)
	w.Frame()
	if m.shareLevels["12"] != 95 {
		t.Fatal("共享音量没有独立调节", m.shareLevels)
	}
	for range 14 {
		w.Scroll(p, 0, -40)
		w.Frame()
	}
	if m.levels["12"] != 170 || len(m.commands) != 0 {
		t.Fatal("连续调节时丢失音量或挤占语音控制", m.levels)
	}
	if err := w.Click("静音"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if m.levels["12"] != 0 {
		t.Fatal("静音失败")
	}
	if err := w.Click("取消静音"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if m.levels["12"] != 170 || m.shareLevels["12"] != 95 {
		t.Fatal("取消静音未分别恢复音量")
	}
	w.ClickAt(ui.Point{X: 12, Y: 490})
	w.Advance(time.Second)
	p = menu("小林")
	w.Drag(p, ui.Point{X: p.X - 42, Y: p.Y})
	w.Frame()
	if len(m.gains) == 0 {
		t.Fatal("没有收到音量变更")
	}
	gains := <-m.gains
	if gains["12"] != 170 || gains["13"] <= 0 || gains["13"] >= 100 || int(gains["13"]) != m.levels["13"] {
		t.Fatal(gains, m.levels)
	}
}
