package voice

import (
	"golang.org/x/sys/windows"
	"sync/atomic"
	"time"
)

type TalkControl struct {
	Key         atomic.Int32
	Mouse       atomic.Bool
	Recording   atomic.Bool
	waitRelease bool
}

var keyState = windows.NewLazySystemDLL("user32.dll").NewProc("GetAsyncKeyState")

func (t *TalkControl) pressed(key int32) bool {
	if t.Recording.Load() {
		t.waitRelease = true
		return false
	}
	held := keyDown(key & 255)
	if !held {
		t.waitRelease = false
	}
	if t.Mouse.Load() {
		return true
	}
	if t.waitRelease || !held {
		return false
	}
	if key < 256 && (key < 0x70 || key > 0x7B) {
		return true
	}
	return keyDown(0x11) == (key&TalkCtrl != 0) && keyDown(0x12) == (key&TalkAlt != 0) && keyDown(0x10) == (key&TalkShift != 0) && (keyDown(0x5b) || keyDown(0x5c)) == (key&TalkSuper != 0)
}

const (
	TalkCtrl int32 = 1 << (8 + iota)
	TalkAlt
	TalkShift
	TalkSuper
)

func keyDown(vk int32) bool {
	value, _, _ := keyState.Call(uintptr(vk))
	return value&0x8000 != 0
}

type talkGate struct {
	key   int32
	ready bool
	last  time.Time
}

func (g *talkGate) allow(st *State, pressed bool, now time.Time) bool {
	stalled := st.Talking && now.Sub(g.last) > 150*time.Millisecond
	g.last = now
	if stalled {
		g.ready = false
	}
	if !st.Mic || st.Status != "已连接" || !st.Self.CanSpeak() || st.Deaf || st.Self.IsServerMuteHeadset {
		g.ready = false
		return false
	}
	if !pressed {
		g.ready = true
	}
	return g.ready && pressed
}
