package voice

import (
	"cdapp-go/internal/kook"
	"cdapp-go/internal/rtc"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/pion/rtp"
	w "github.com/pion/webrtc/v4"
	"maps"
	"math/rand/v2"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"
)

type Peer struct {
	Extra struct {
		Decorations struct {
			JoinVoice kook.ID `json:"join_voice"`
		}
	}
	PeerID, ID                                                       kook.ID
	DisplayName, Username, Avatar                                    string
	PermissionSay                                                    *bool
	IsServerMute, IsServerMuteHeadset, PausedProducer, PausedHeadset bool
}

func (p Peer) Key() kook.ID {
	if p.PeerID != "" {
		return p.PeerID
	}
	return p.ID
}
func (p Peer) Name() string {
	if p.DisplayName != "" {
		return p.DisplayName
	}
	if p.Username != "" {
		return p.Username
	}
	return string(p.Key())
}

func (p Peer) CanSpeak() bool { return !p.IsServerMute && (p.PermissionSay == nil || *p.PermissionSay) }

type State struct {
	GatewayMS              int
	Me                     kook.ID
	Self                   Peer
	Peers                  []Peer
	Mic, Deaf              bool
	Talking, LocalSpeaking bool
	Volume                 int
	Status                 string
	Speaking               map[kook.ID]bool
}

func (st *State) IsSpeaking(p Peer) bool {
	if p.Key() == st.Me {
		return st.LocalSpeaking && st.Mic && !st.Deaf && st.Self.CanSpeak() && !st.Self.IsServerMuteHeadset
	}
	return st.Speaking[p.Key()] && p.CanSpeak() && !p.PausedProducer
}

func (st *State) setPaused(id kook.ID, headset, paused bool) bool {
	for i := range st.Peers {
		p := &st.Peers[i]
		if p.Key() != id {
			continue
		}
		flag := &p.PausedProducer
		if headset {
			flag = &p.PausedHeadset
		}
		if *flag == paused {
			return false
		}
		*flag = paused
		return true
	}
	return false
}

func (st *State) trackEvent(p packet, cs []consumer, active map[uint32]time.Time) (bool, error) {
	var d struct {
		ConsumerID string
		PeerID     kook.ID
	}
	if err := json.Unmarshal(p.Data, &d); err != nil {
		return false, fmt.Errorf("语音通知 %s: %w", p.Method, err)
	}
	if p.Method == "pauseHeadset" || p.Method == "resumeHeadset" {
		return st.setPaused(d.PeerID, true, p.Method == "pauseHeadset"), nil
	}
	paused := p.Method == "consumerPaused"
	for _, c := range cs {
		if c.ID != d.ConsumerID {
			continue
		}
		if c.closed {
			return false, nil
		}
		d.PeerID = c.PeerID
		if paused {
			delete(active, c.RtpParameters.Encodings[0].SSRC)
		}
		break
	}
	if paused && st.Speaking[d.PeerID] {
		st.Speaking = maps.Clone(st.Speaking)
		delete(st.Speaking, d.PeerID)
	}
	return st.setPaused(d.PeerID, false, paused), nil
}

type Command struct {
	Peer  kook.ID
	Kind  string
	Value int
}
type packet struct {
	Request, Response, OK bool
	ID                    json.RawMessage
	Method                string
	Data                  json.RawMessage
	ErrorCode             int
}
type socket struct {
	conn    *websocket.Conn
	in      chan packet
	seq     int
	pending []packet
}

func (s *socket) read(ctx context.Context) {
	defer close(s.in)
	for {
		var p packet
		if err := wsjson.Read(ctx, s.conn, &p); err != nil {
			return
		}
		if p.Request {
			if err := s.write(ctx, obj{"response": true, "id": p.ID, "ok": true, "data": obj{}}); err != nil {
				return
			}
		}
		select {
		case s.in <- p:
		case <-ctx.Done():
			return
		}
	}
}
func (s *socket) write(ctx context.Context, v obj) error {
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := wsjson.Write(deadline, s.conn, v); err != nil {
		return errors.New("语音信令发送失败")
	}
	return nil
}
func (s *socket) call(ctx context.Context, method string, data obj, out any) error {
	s.seq++
	if err := s.write(ctx, obj{"request": true, "method": method, "id": s.seq, "data": data}); err != nil {
		return err
	}
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return fmt.Errorf("%s 超时", method)
		case p, ok := <-s.in:
			if !ok {
				return errors.New("语音网关断开")
			}
			if !p.Response {
				if len(s.pending) > 512 {
					return errors.New("语音事件积压")
				}
				s.pending = append(s.pending, p)
				continue
			}
			if string(p.ID) != fmt.Sprint(s.seq) {
				continue
			}
			if !p.OK {
				return fmt.Errorf("%s 被拒绝 (%d)", method, p.ErrorCode)
			}
			if out != nil {
				return json.Unmarshal(p.Data, out)
			}
			return nil
		}
	}
}

type Switches struct {
	Mic, Deaf bool
	TalkKey   int32
}

type Mix struct {
	Switches    Switches
	OnSwitch    func(Switches)
	Gains       <-chan map[kook.ID]int32
	NoiseFailed func(kook.ID, error)
	Talk        *TalkControl
	Levels      map[kook.ID]int32
	Filters     map[kook.ID]bool
}

func (m Mix) setNoise(id kook.ID, on int32, tracks []consumer, start int) {
	m.Filters[id] = on != 0
	for _, track := range tracks[start:] {
		if track.closed || track.PeerID != id {
			continue
		}
		key := track.RtpParameters.Encodings[0].SSRC
		if rc := rtc.PeerNoise(key, on); rc != 0 {
			m.Filters[id] = false
			err := fmt.Errorf("成员 %s 降噪初始化失败 (%d)", id, rc)
			for _, active := range tracks {
				if !active.closed && active.PeerID == id {
					if code := rtc.PeerNoise(active.RtpParameters.Encodings[0].SSRC, 0); code != 0 {
						err = fmt.Errorf("%w，关闭降噪失败 (%d)", err, code)
					}
				}
			}
			m.NoiseFailed(id, err)
			return
		}
	}
}

func Run(ctx context.Context, c *kook.Client, id kook.ID, password string, volume int, mix Mix, commands <-chan Command, notify func(State)) error {
	if err := rtc.Load(); err != nil {
		return err
	}
	for retry := 0; ; retry++ {
		err := attempt(ctx, c, id, password, volume, &mix, commands, notify)
		if ctx.Err() != nil {
			return nil
		}
		var lost *offline
		if !errors.As(err, &lost) || retry >= 3 {
			return err
		}
		notify(State{Status: "连接中断，正在重连"})
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second << retry):
		}
	}
}

type offline struct{ error }

func attempt(parent context.Context, c *kook.Client, id kook.ID, password string, volume int, mix *Mix, commands <-chan Command, notify func(State)) (result error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	endpoint, err := c.VoiceURL(ctx, id, password)
	if err != nil {
		return err
	}
	dial, stop := context.WithTimeout(ctx, 12*time.Second)
	conn, _, err := websocket.Dial(dial, endpoint, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://www.kookapp.cn"}}})
	stop()
	if err != nil {
		return &offline{errors.New("语音网关连接失败")}
	}
	conn.SetReadLimit(2 << 20)
	s := socket{conn: conn, in: make(chan packet, 128)}
	// 读协程取消时会关闭 WebSocket，需等 exit 先发出。
	readCtx, stopRead := context.WithCancel(context.WithoutCancel(parent))
	go s.read(readCtx)
	defer func() {
		if parent.Err() != nil {
			if err := s.write(context.Background(), obj{"request": true, "id": s.seq + 1, "method": "exit", "data": obj{}}); err != nil {
				result = errors.Join(result, err)
			}
		}
		stopRead()
		if err := conn.CloseNow(); err != nil && !errors.Is(err, net.ErrClosed) {
			result = errors.Join(result, err)
		}
	}()
	var j join
	j.RtpConfig.Audio.Ptime = 60
	j.RtpConfig.Audio.Usedtx = 1
	if err = s.call(ctx, "quickJoin", obj{"transport": "webrtc", "forceTcp": false, "forceRelay": false}, &j); err != nil {
		return err
	}
	pt := j.RtpConfig.Audio.Ptime
	if pt != 10 && pt != 20 && pt != 40 && pt != 60 {
		return fmt.Errorf("不支持语音帧长 %d", pt)
	}
	tx, rx, err := peers()
	if err != nil {
		return err
	}
	var readers sync.WaitGroup
	var guard sync.Mutex
	closed := false
	defer func() {
		guard.Lock()
		closed = true
		guard.Unlock()
		cancel()
		result = errors.Join(result, rx.Close(), tx.Close())
		readers.Wait()
		rtc.Mic(0)
		rtc.Speaker(0)
	}()
	if rc := rtc.Speaker(1); rc != 0 {
		return fmt.Errorf("扬声器启动失败 %d", rc)
	}
	rtc.Volume(0)
	signal := make(chan uint32, 64)
	faults := make(chan error, 1)
	fail := func(e error) {
		select {
		case faults <- e:
		default:
		}
	}
	rx.OnTrack(func(t *w.TrackRemote, _ *w.RTPReceiver) {
		guard.Lock()
		if closed {
			guard.Unlock()
			return
		}
		readers.Add(1)
		guard.Unlock()
		defer readers.Done()
		key := uint32(t.SSRC())
		defer rtc.Decode(key, nil, 0)
		for {
			p, _, e := t.ReadRTP()
			if e != nil {
				return
			}
			if len(p.Payload) == 0 {
				continue
			}
			peak := rtc.Decode(key, &p.Payload[0], int32(len(p.Payload)))
			if peak < 0 {
				fail(fmt.Errorf("Opus 解码错误 %d", peak))
				return
			}
			if peak > 900 {
				select {
				case signal <- key:
				default:
				}
			}
		}
	})
	for _, pc := range []*w.PeerConnection{tx, rx} {
		pc.OnConnectionStateChange(func(v w.PeerConnectionState) {
			if v == w.PeerConnectionStateFailed {
				fail(&offline{errors.New("语音传输中断")})
			}
		})
	}
	track, data, err := offer(tx, j)
	if err != nil {
		return err
	}
	var init struct {
		Peer     Peer
		Peers    []Peer
		Producer struct{ ID string }
	}
	if err = s.call(ctx, "initSpeaking", data, &init); err != nil {
		return err
	}
	if init.Peer.Key() == "" {
		return errors.New("语音服务未返回用户 ID")
	}
	answer, err := j.PTransport.session(nil, 1)
	if err != nil {
		return err
	}
	if err = tx.SetRemoteDescription(answer); err != nil {
		return fmt.Errorf("建立上行语音: %w", err)
	}
	st := State{Me: init.Peer.Key(), Self: init.Peer, Peers: init.Peers, Volume: volume, Status: "连接中"}
	var gate talkGate
	var headset headsetSwitch
	stopMic := func() {
		rtc.Mic(0)
		st.Mic = false
		st.Talking = false
		gate = talkGate{}
		headset.temporary = false
	}
	pauseMic := func() error {
		stopMic()
		return s.call(ctx, "pauseProducer", obj{"producerId": init.Producer.ID}, nil)
	}
	resumeMic := func(key int32) error {
		if err := s.call(ctx, "resumeProducer", obj{"producerId": init.Producer.ID}, nil); err != nil {
			return err
		}
		mode := int32(1)
		if key != 0 {
			mode = 2
		}
		if rc := rtc.Mic(mode); rc != 0 {
			return fmt.Errorf("开启麦克风失败 %d", rc)
		}
		gate = talkGate{key: key}
		st.Mic = true
		return nil
	}
	setHeadset := func(method string) error { return s.call(ctx, method, obj{}, nil) }
	applyVolume := func() {
		if st.Deaf || st.Self.IsServerMuteHeadset {
			rtc.Volume(0)
		} else {
			rtc.Volume(int32(st.Volume))
		}
	}
	if mix.Switches.Deaf {
		if err := headset.control(&st, "deaf", mix.Talk.Key.Load(), 0, pauseMic, resumeMic, setHeadset); err != nil {
			return err
		}
		headset.restore = mix.Switches.Mic && st.Deaf
		headset.key = mix.Switches.TalkKey
	}
	applyVolume()
	emit := func() {
		if !st.Mic || st.Deaf || !st.Self.CanSpeak() || st.Self.IsServerMuteHeadset || gate.key != 0 && !st.Talking {
			st.LocalSpeaking = false
		}
		v := st
		v.Peers = slices.Clone(st.Peers)
		notify(v)
	}
	var cs []consumer
	levels, filters := mix.Levels, mix.Filters
	version := 0
	active := map[uint32]time.Time{}
	handle := func(p packet) error {
		switch p.Method {
		case "disconnect":
			return errors.New("语音服务器已断开会话")
		case "peerPermissionChanged", "peerInfoChanged":
			var update struct {
				PeerID                                                                          kook.ID
				PermissionSay, IsServerMute, IsServerMuteHeadset, PausedProducer, PausedHeadset *bool
				DisplayName                                                                     string
			}
			if err := json.Unmarshal(p.Data, &update); err != nil {
				return err
			}
			if update.PeerID != st.Me {
				for i := range st.Peers {
					if st.Peers[i].Key() == update.PeerID {
						peer := &st.Peers[i]
						if update.PermissionSay != nil {
							peer.PermissionSay = update.PermissionSay
						}
						if update.IsServerMute != nil {
							peer.IsServerMute = *update.IsServerMute
						}
						if update.IsServerMuteHeadset != nil {
							peer.IsServerMuteHeadset = *update.IsServerMuteHeadset
						}
						if update.PausedProducer != nil {
							peer.PausedProducer = *update.PausedProducer
						}
						if update.PausedHeadset != nil {
							peer.PausedHeadset = *update.PausedHeadset
						}
						if update.DisplayName != "" {
							peer.DisplayName = update.DisplayName
						}
						emit()
						break
					}
				}
			}
			if update.PeerID == st.Me {
				if update.PermissionSay != nil {
					st.Self.PermissionSay = update.PermissionSay
				}
				if update.IsServerMute != nil {
					st.Self.IsServerMute = *update.IsServerMute
				}
				if update.IsServerMuteHeadset != nil {
					if *update.IsServerMuteHeadset && st.Talking {
						rtc.Talk(0)
						st.Talking = false
						gate.ready = false
					}
					st.Self.IsServerMuteHeadset = *update.IsServerMuteHeadset
					applyVolume()
				}
				if !st.Self.CanSpeak() || st.Self.IsServerMuteHeadset {
					headset.restore = false
				}
				if st.Mic && !st.Self.CanSpeak() {
					stopMic()
				}
				emit()
			}
			return nil
		case "consumerPaused", "consumerResumed", "pauseHeadset", "resumeHeadset":
			changed, err := st.trackEvent(p, cs, active)
			if changed {
				emit()
			}
			return err
		case "newPeer", "peerClosed":
			var peer Peer
			if err := json.Unmarshal(p.Data, &peer); err != nil {
				return err
			}
			st.Peers = slices.DeleteFunc(st.Peers, func(v Peer) bool { return v.Key() == peer.Key() })
			if p.Method == "newPeer" {
				st.Peers = append(st.Peers, peer)
			}
			emit()
			return nil
		case "newConsumer":
			var item consumer
			if err := json.Unmarshal(p.Data, &item); err != nil {
				return err
			}
			if item.ID == "" || len(item.RtpParameters.Codecs) == 0 || len(item.RtpParameters.Encodings) == 0 {
				return errors.New("无效的远端音轨")
			}
			if slices.ContainsFunc(cs, func(c consumer) bool { return c.ID == item.ID }) {
				return nil
			}
			key := item.RtpParameters.Encodings[0].SSRC
			if gain, ok := levels[item.PeerID]; ok {
				rtc.PeerGain(key, gain)
			}
			cs = append(cs, item)
			if st.setPaused(item.PeerID, false, item.ProducerPaused || item.Paused) {
				emit()
			}
			if filters[item.PeerID] {
				mix.setNoise(item.PeerID, 1, cs, len(cs)-1)
			}
		case "consumerClosed":
			var d struct{ ConsumerID string }
			if err := json.Unmarshal(p.Data, &d); err != nil {
				return err
			}
			i := slices.IndexFunc(cs, func(c consumer) bool { return c.ID == d.ConsumerID })
			if i < 0 {
				return nil
			}
			cs[i].closed = true
			delete(active, cs[i].RtpParameters.Encodings[0].SSRC)
			if !slices.ContainsFunc(cs, func(c consumer) bool { return !c.closed && c.PeerID == cs[i].PeerID }) && st.setPaused(cs[i].PeerID, false, true) {
				emit()
			}
		default:
			return nil
		}
		version++
		remote, err := j.CTransport.session(cs, version)
		if err != nil {
			return err
		}
		if err = rx.SetRemoteDescription(remote); err != nil {
			return fmt.Errorf("建立下行音轨: %w", err)
		}
		local, err := rx.CreateAnswer(nil)
		if err != nil {
			return err
		}
		return rx.SetLocalDescription(local)
	}
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	status := time.NewTicker(250 * time.Millisecond)
	defer status.Stop()
	latency := make(chan int, 1)
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	measureLatency := func() {
		timeout, stop := context.WithTimeout(readCtx, 8*time.Second)
		defer stop()
		start := time.Now()
		if err := conn.Ping(timeout); err != nil {
			fail(&offline{errors.New("语音心跳超时")})
			return
		}
		select {
		case latency <- max(1, int(time.Since(start).Milliseconds())):
		case <-ctx.Done():
		}
	}
	go measureLatency()
	var buf [4000]byte
	seq, ts := uint16(rand.Uint32()), rand.Uint32()
	var level byte
	var lastLocalVoice time.Time
	started := time.Now()
	for {
		if len(s.pending) > 0 {
			p := s.pending[0]
			s.pending = s.pending[1:]
			if err = handle(p); err != nil {
				return err
			}
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-faults:
			return err
		case ms := <-latency:
			st.GatewayMS = ms
			emit()
		case <-ping.C:
			go measureLatency()
		case p, ok := <-s.in:
			if !ok {
				return &offline{errors.New("语音连接中断")}
			}
			if err = handle(p); err != nil {
				return err
			}
		case key := <-signal:
			active[key] = time.Now()
		case <-status.C:
			if tx.ConnectionState() != w.PeerConnectionStateConnected {
				if time.Since(started) > 25*time.Second {
					return &offline{errors.New("语音传输连接超时")}
				}
				continue
			}
			started = time.Now()
			before, old := st.Status, st.Speaking
			st.Status = "已连接"
			if before != st.Status && mix.Switches.Mic && !mix.Switches.Deaf && st.Self.CanSpeak() && !st.Self.IsServerMuteHeadset {
				if key := mix.Talk.Key.Load(); key == mix.Switches.TalkKey {
					if err := resumeMic(key); err != nil {
						return err
					}
				}
			}
			st.Speaking = map[kook.ID]bool{}
			for _, c := range cs {
				if !c.closed && time.Since(active[c.RtpParameters.Encodings[0].SSRC]) < 450*time.Millisecond {
					st.Speaking[c.PeerID] = true
				}
			}
			if before != st.Status || !maps.Equal(old, st.Speaking) {
				emit()
			}
		case gains := <-mix.Gains:
			maps.Copy(levels, gains)
			for _, track := range cs {
				if gain, ok := gains[track.PeerID]; ok && !track.closed {
					rtc.PeerGain(track.RtpParameters.Encodings[0].SSRC, gain)
				}
			}
		case cmd := <-commands:
			switch cmd.Kind {
			case "noise":
				mix.setNoise(cmd.Peer, int32(cmd.Value), cs, 0)
				continue
			case "hold", "release", "mic", "deaf":
				key := mix.Talk.Key.Load()
				if err := headset.control(&st, cmd.Kind, key, gate.key, pauseMic, resumeMic, setHeadset); err != nil {
					return err
				}
				if cmd.Kind == "mic" || cmd.Kind == "deaf" {
					mix.Switches = Switches{Mic: st.Mic || headset.restore, Deaf: st.Deaf, TalkKey: key}
					mix.OnSwitch(mix.Switches)
				}
			case "volume":
				st.Volume = min(200, max(0, cmd.Value))
			}
			applyVolume()
			emit()
		case now := <-tick.C:
			if st.LocalSpeaking && now.Sub(lastLocalVoice) > 320*time.Millisecond {
				st.LocalSpeaking = false
				emit()
			}
			if headset.restore && headset.key != mix.Talk.Key.Load() {
				headset.restore = false
			}
			if st.Mic {
				if gate.key != mix.Talk.Key.Load() {
					if err = pauseMic(); err != nil {
						return err
					}
					emit()
					continue
				}
				if gate.key != 0 {
					open := gate.allow(&st, mix.Talk.pressed(gate.key), time.Now())
					if open != st.Talking {
						if open {
							rtc.Talk(1)
						} else {
							rtc.Talk(0)
						}
						st.Talking = open
						emit()
					}
					if !open {
						continue
					}
				}
				n := rtc.Encode(&buf[0], int32(len(buf)), int32(pt*48), &level)
				if n < 0 {
					return fmt.Errorf("Opus 编码错误 %d", n)
				}
				if n > 0 {
					if gate.key != mix.Talk.Key.Load() || gate.key != 0 && !gate.allow(&st, mix.Talk.pressed(gate.key), time.Now()) {
						if st.Talking {
							rtc.Talk(0)
							st.Talking = false
							emit()
						}
						continue
					}
					packet := rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: 111, SequenceNumber: seq, Timestamp: ts}, Payload: buf[:n]}
					seq++
					ts += uint32(pt * 48)
					if err = packet.SetExtension(1, []byte("0")); err != nil {
						return err
					}
					if err = packet.SetExtension(2, []byte{level}); err != nil {
						return err
					}
					if err = track.WriteRTP(&packet); err != nil {
						return fmt.Errorf("发送语音: %w", err)
					}
					if level&0x80 != 0 && !st.Deaf && !st.Self.IsServerMuteHeadset {
						lastLocalVoice = now
						if !st.LocalSpeaking {
							st.LocalSpeaking = true
							emit()
						}
					}
				}
			}
		}
	}
}
