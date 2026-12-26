package voice

import (
	"cdapp-go/internal/kook"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"fmt"
	w "github.com/pion/webrtc/v4"
	"strings"
)

type obj = map[string]any

const midURI = "urn:ietf:params:rtp-hdrext:sdes:mid"
const levelURI = "urn:ietf:params:rtp-hdrext:ssrc-audio-level"

type transport struct {
	IceParameters struct{ UsernameFragment, Password string }
	IceCandidates []struct {
		Foundation         any
		Protocol, IP, Type string
		Priority           uint64
		Port               uint16
	}
	DtlsParameters struct {
		Fingerprints []struct{ Algorithm, Value string }
	}
}
type join struct {
	PTransport, CTransport transport
	RtpConfig              struct{ Audio struct{ Ptime, Usedtx int } }
}
type consumer struct {
	Paused, ProducerPaused bool
	ID                     string
	PeerID                 kook.ID
	RtpParameters          struct {
		Codecs []struct {
			PayloadType int
			MimeType    string
		}
		Encodings []struct{ SSRC uint32 }
		RTCP      struct{ Cname string }
	}
	closed bool
}

func (t transport) session(cs []consumer, version int) (w.SessionDescription, error) {
	var fp string
	for _, f := range t.DtlsParameters.Fingerprints {
		if strings.EqualFold(f.Algorithm, "sha-256") {
			fp = f.Value
		}
	}
	if fp == "" || len(t.IceCandidates) == 0 || t.IceParameters.Password == "" || t.IceParameters.UsernameFragment == "" {
		return w.SessionDescription{}, errors.New("语音传输参数不完整")
	}
	var lines []string
	add := func(format string, args ...any) { line := fmt.Sprintf(format, args...); lines = append(lines, line) }
	add("v=0")
	add("o=- 2 %d IN IP4 0.0.0.0", version)
	add("s=-")
	add("t=0 0")
	add("a=ice-lite")
	mids := make([]string, max(1, len(cs)))
	for i := range mids {
		mids[i] = fmt.Sprint(i)
	}
	add("a=group:BUNDLE %s", strings.Join(mids, " "))
	typ := w.SDPTypeAnswer
	for i, mid := range mids {
		pt, setup, dir := 111, "passive", "recvonly"
		if len(cs) > 0 {
			typ = w.SDPTypeOffer
			pt = cs[i].RtpParameters.Codecs[0].PayloadType
			setup = "actpass"
			dir = "sendonly"
			if cs[i].closed {
				dir = "inactive"
			}
		}
		add("m=audio 9 UDP/TLS/RTP/SAVPF %d", pt)
		add("c=IN IP4 0.0.0.0")
		add("a=mid:%s", mid)
		add("a=ice-ufrag:%s", t.IceParameters.UsernameFragment)
		add("a=ice-pwd:%s", t.IceParameters.Password)
		add("a=fingerprint:sha-256 %s", fp)
		add("a=setup:%s", setup)
		for _, c := range t.IceCandidates {
			tcp := ""
			if strings.EqualFold(c.Protocol, "tcp") {
				tcp = " tcptype passive"
			}
			add("a=candidate:%v 1 %s %d %s %d typ %s%s", c.Foundation, c.Protocol, c.Priority, c.IP, c.Port, c.Type, tcp)
		}
		add("a=end-of-candidates")
		add("a=%s", dir)
		add("a=rtcp-mux")
		add("a=rtpmap:%d opus/48000/2", pt)
		add("a=fmtp:%d minptime=10;useinbandfec=1", pt)
		if len(cs) == 0 {
			add("a=extmap:1 %s", midURI)
			add("a=extmap:2 %s", levelURI)
			add("a=rtcp-fb:111 transport-cc")
		} else if !cs[i].closed {
			c := cs[i]
			add("a=ssrc:%d cname:%s", c.RtpParameters.Encodings[0].SSRC, c.RtpParameters.RTCP.Cname)
			add("a=msid:%s %s", c.ID, c.ID)
		}
	}
	for _, line := range lines {
		if strings.ContainsAny(line, "\r\n") {
			return w.SessionDescription{}, errors.New("语音参数包含非法换行")
		}
	}
	return w.SessionDescription{Type: typ, SDP: strings.Join(lines, "\r\n") + "\r\n"}, nil
}
func peers() (*w.PeerConnection, *w.PeerConnection, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	cert, err := w.GenerateCertificate(key)
	if err != nil {
		return nil, nil, err
	}
	cfg := w.Configuration{Certificates: []w.Certificate{*cert}}
	var se w.SettingEngine
	if err = se.SetAnsweringDTLSRole(w.DTLSRoleClient); err != nil {
		return nil, nil, err
	}
	create := func() (*w.PeerConnection, error) {
		m := new(w.MediaEngine)
		if err := m.RegisterCodec(w.RTPCodecParameters{RTPCodecCapability: w.RTPCodecCapability{MimeType: w.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: "minptime=10;useinbandfec=1", RTCPFeedback: []w.RTCPFeedback{{Type: "transport-cc"}}}, PayloadType: 111}, w.RTPCodecTypeAudio); err != nil {
			return nil, err
		}
		for _, uri := range []string{midURI, levelURI} {
			if err := m.RegisterHeaderExtension(w.RTPHeaderExtensionCapability{URI: uri}, w.RTPCodecTypeAudio); err != nil {
				return nil, err
			}
		}
		return w.NewAPI(w.WithMediaEngine(m), w.WithSettingEngine(se)).NewPeerConnection(cfg)
	}
	tx, err := create()
	if err != nil {
		return nil, nil, err
	}
	rx, err := create()
	if err != nil {
		return nil, nil, errors.Join(err, tx.Close())
	}
	return tx, rx, nil
}
func offer(tx *w.PeerConnection, j join) (*w.TrackLocalStaticRTP, obj, error) {
	track, err := w.NewTrackLocalStaticRTP(w.RTPCodecCapability{MimeType: w.MimeTypeOpus, ClockRate: 48000, Channels: 2}, "mic", "cdapp")
	if err != nil {
		return nil, nil, err
	}
	sender, err := tx.AddTrack(track)
	if err != nil {
		return nil, nil, err
	}
	go func() {
		for {
			if _, _, err := sender.ReadRTCP(); err != nil {
				return
			}
		}
	}()
	o, err := tx.CreateOffer(nil)
	if err != nil {
		return nil, nil, err
	}
	if err = tx.SetLocalDescription(o); err != nil {
		return nil, nil, err
	}
	var fp, cname string
	var ssrc uint32
	for _, line := range strings.Split(o.SDP, "\r\n") {
		if v, ok := strings.CutPrefix(line, "a=fingerprint:sha-256 "); ok {
			fp = v
		}
		if strings.HasPrefix(line, "a=ssrc:") && strings.Contains(line, " cname:") {
			if _, err = fmt.Sscanf(line, "a=ssrc:%d cname:%s", &ssrc, &cname); err != nil {
				return nil, nil, err
			}
		}
	}
	if fp == "" || cname == "" || ssrc == 0 {
		return nil, nil, errors.New("本地语音参数不完整")
	}
	dtls := obj{"role": "client", "fingerprints": []obj{{"algorithm": "sha-256", "value": strings.ToUpper(fp)}}}
	audio := j.RtpConfig.Audio
	rtp := obj{"mid": "0", "codecs": []obj{{"mimeType": "audio/opus", "payloadType": 111, "clockRate": 48000, "channels": 2, "parameters": obj{"minptime": 10, "useinbandfec": 1, "sprop-stereo": 0, "usedtx": audio.Usedtx, "ptime": audio.Ptime}, "rtcpFeedback": []obj{{"type": "transport-cc", "parameter": ""}}}},
		"headerExtensions": []obj{{"uri": midURI, "id": 1, "encrypt": false, "parameters": obj{}}, {"uri": levelURI, "id": 2, "encrypt": false, "parameters": obj{}}},
		"encodings":        []obj{{"ssrc": ssrc, "dtx": false}}, "rtcp": obj{"cname": cname, "reducedSize": true}}
	return track, obj{"pauseHeadSet": false, "pauseMic": true, "startAiReduce": false, "startAccompaniment": false, "rtpParameters": rtp, "pDtls": dtls, "cDtls": dtls}, nil
}
