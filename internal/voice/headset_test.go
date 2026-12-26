package voice

import (
	"strings"
	"testing"
)

func TestDeafenMic(t *testing.T) {
	for _, tc := range []struct {
		name     string
		commands string
		want     string
	}{
		{"开麦后关耳机再恢复", "mic deaf deaf", "on off pauseHeadset resumeHeadset on"},
		{"静音后关耳机再恢复", "deaf deaf", "pauseHeadset resumeHeadset"},
		{"临时发言时关耳机", "hold deaf release deaf", "on off pauseHeadset resumeHeadset"},
		{"关耳机时切换发言方式", "mic deaf change deaf", "on off pauseHeadset resumeHeadset"},
		{"主动开麦同时恢复收听", "deaf mic", "pauseHeadset resumeHeadset on"},
		{"禁止发言", "mic deaf forbid deaf", "on off pauseHeadset resumeHeadset"},
		{"迟到的松手操作", "hold deaf mic release", "on off pauseHeadset resumeHeadset on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := State{Status: "已连接"}
			var h headsetSwitch
			var key, active int32
			var calls []string
			for _, cmd := range strings.Fields(tc.commands) {
				if cmd == "change" {
					key = 5
					continue
				}
				if cmd == "forbid" {
					st.Self.IsServerMute = true
					continue
				}
				err := h.control(&st, cmd, key, active, func() error { calls = append(calls, "off"); st.Mic = false; h.temporary = false; return nil }, func(k int32) error { calls = append(calls, "on"); st.Mic = true; active = k; return nil }, func(method string) error {
					if st.Mic {
						t.Fatal("切换耳机时仍在采集")
					}
					calls = append(calls, method)
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				if st.Deaf && st.Mic {
					t.Fatal("停止收听时麦克风仍开启")
				}
			}
			if got := strings.Join(calls, " "); got != tc.want {
				t.Fatal(got)
			}
		})
	}
}
