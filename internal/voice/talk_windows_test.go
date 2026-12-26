package voice

import (
	"testing"
	"time"
)

func TestTalkGate(t *testing.T) {
	for _, block := range []string{"静音", "耳机", "服务器禁麦", "服务器禁听", "断线", "频道权限", "卡顿"} {
		t.Run(block, func(t *testing.T) {
			st := State{Mic: true, Status: "已连接"}
			gate := talkGate{key: 5}
			now := time.Now()
			step := func(pressed, want bool) {
				t.Helper()
				now = now.Add(20 * time.Millisecond)
				st.Talking = gate.allow(&st, pressed, now)
				if st.Talking != want {
					t.Fatalf("按下 %v 发言 %v", pressed, st.Talking)
				}
			}
			step(true, false)
			step(false, false)
			step(true, true)
			switch block {
			case "静音":
				st.Mic = false
			case "耳机":
				st.Deaf = true
			case "服务器禁麦":
				st.Self.IsServerMute = true
			case "服务器禁听":
				st.Self.IsServerMuteHeadset = true
			case "频道权限":
				st.Self.PermissionSay = new(bool)
			case "断线":
				st.Status = "连接中断，正在重连"
			case "卡顿":
				now = now.Add(time.Second)
			}
			step(true, false)
			st = State{Mic: true, Status: "已连接"}
			step(true, false)
			step(false, false)
			step(true, true)
			step(false, false)
		})
	}
}
