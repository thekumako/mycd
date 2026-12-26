package rtc

import (
	"fmt"
	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"

	"os"
	"path/filepath"
	"sync"
)

type Source struct {
	Kind                     int32
	ID                       uint64
	PID, Primary, X, Y, W, H int32
	Name, App                [256]byte
}
type Live struct {
	App, Room, UID, Token  *byte
	Kind                   int32
	ID                     uint64
	W, H, FPS, Kbps, Audio int32
}
type Watch struct {
	App, Room, UID, Token, Liver *byte
	Volume                       int32
}
type Event struct{ Kind, A, B, C, D int32 }

var (
	Loop                              func(int32, uint64) int32
	ListDevices                       func(int32, *byte, int32) int32
	SelectDevice, Filter              func(int32, int32) int32
	PeerNoise                         func(uint32, int32) int32
	Effect                            func(*byte, int32, int32) int32
	PeerGain                          func(uint32, int32) int32
	Speaker, Mic, Talk, Volume, Meter func(int32) int32
	LoopError, AIPrepare, AIStatus    func() int32
	Decode                            func(uint32, *byte, int32) int32
	Encode                            func(*byte, int32, int32, *byte) int32
	initSDK                           func(int32, *uint16, *uint32) int32
	PreviewOpen, PreviewClose         func() int32
	Thumbnail                         func(int32, uint64, int32, int32, *byte, *int32, *int32) int32
	Sources                           func(*Source, int32) int32
	Poll                              func(int32, *Event) int32
	Audience                          func(int32, *byte, int32) int32
	ViewerNames                       func(*uint16) int32
	LocalView                         func(uintptr) int32
	Push                              func(int32, *Live, int32, *int32) int32
	View                              func(int32, *Watch, *int32, *uint16, uintptr) int32
	Viewer                            func(int32, int32) int32
	Viewport                          func(int32, int32, int32, int32) int32
	Stop                              func(int32) int32
	Publish, Subscribe                func(*int32) int32
	PauseVideo                        func(int32, int32) int32
	Gain                              func(int32, *int32) int32
	Encoder, Low                      func(int32, int32, int32, int32, *int32) int32
	Renew                             func(int32, *byte, *int32) int32
)

var Load = sync.OnceValue(func() error {
	dir, err := mediaDir()
	if err != nil {
		return err
	}
	dll, err := windows.LoadDLL(filepath.Join(dir, "cdapp-media.dll"))
	if err != nil {
		return fmt.Errorf("加载音视频组件: %w", err)
	}
	for name, fn := range map[string]any{
		"ai_prepare": &AIPrepare, "ai_status": &AIStatus, "meter": &Meter, "filter": &Filter, "select_device": &SelectDevice, "list_devices": &ListDevices, "peer_gain": &PeerGain, "peer_noise": &PeerNoise, "effect": &Effect, "speaker": &Speaker, "mic": &Mic, "talk": &Talk, "volume": &Volume, "loop": &Loop, "loop_error": &LoopError, "decode": &Decode, "encode": &Encode,
		"init": &initSDK, "sources": &Sources, "preview_open": &PreviewOpen, "preview_close": &PreviewClose, "thumbnail": &Thumbnail, "poll": &Poll, "audience": &Audience, "viewer_names": &ViewerNames, "push": &Push, "watch": &View, "local_view": &LocalView, "viewer": &Viewer, "viewport": &Viewport, "stop": &Stop, "publish": &Publish, "subscribe": &Subscribe, "gain": &Gain, "pause_video": &PauseVideo, "encoder": &Encoder, "low": &Low, "renew": &Renew,
	} {
		proc, err := dll.FindProc("cd_" + name)
		if err != nil {
			return err
		}
		purego.RegisterFunc(fn, proc.Addr())
	}
	return nil
})
var sdkMu sync.Mutex
var loaded [2]bool

func SDK(agora int32) error {
	sdkMu.Lock()
	defer sdkMu.Unlock()
	if loaded[agora] {
		return nil
	}
	if err := Load(); err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	root, err := unpackPart(cache, []string{"volc/", "agora/"}[agora])
	if err != nil {
		return err
	}
	sub := []string{"volc/3.58.1.100", "agora/4.6.2.70"}[agora]
	dir := filepath.Join(root, sub)
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	var win uint32
	if rc := initSDK(agora, path, &win); rc != 0 {
		return fmt.Errorf("加载 %s 失败 %d (Windows %d)", dir, rc, win)
	}
	loaded[agora] = true
	return nil
}
